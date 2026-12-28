package enrollment

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/nativegpu"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/qualification"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

var errTrial = errors.New("Job not authorized or stopped. Check workspace approval, job status and system time.")

const circleSample = windowsdirectml.CircleSample

func allowedCircleInput(input []byte, model string) bool {
	part := qualification.Part(input)
	return part == 2 || (part != 0 && model != windowsdirectml.Intel620Model)
}

type trialPacket struct {
	Batch   bool   `json:"batch,omitempty"`
	Circle  string `json:"circle,omitempty"`
	Driver  string `json:"driver"`
	Runtime string `json:"runtime"`
	Action  string `json:"action"`
	Grant   string `json:"grantId"`
	GPU     string `json:"gpu"`
	Model   string `json:"model,omitempty"`
	VRAM    uint64 `json:"vram"`
	Digest  string `json:"digest,omitempty"`
	Lease   string `json:"leaseId,omitempty"`
	Token   int64  `json:"token,omitempty"`
	Result  []byte `json:"result,omitempty"`
	Hash    string `json:"sha256,omitempty"`
}

type trialReply struct {
	Status string `json:"status"`
	Lease  string `json:"leaseId"`
	Token  int64  `json:"token"`
	Input  []byte `json:"input"`
	Hash   string `json:"sha256"`
}

type trialClient struct {
	prepareCircle func(context.Context, string, string) (*windowsdirectml.CircleWorker, error)
	client        *http.Client
	origin, node  string
	key           ed25519.PrivateKey
	heartbeat     func()
	mu            sync.Mutex
	last          int64
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Serialize renewals with process startup. The server accepts only increasing timestamps.
func (c *trialClient) send(ctx context.Context, p trialPacket, action string) (trialReply, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil {
		return trialReply{}, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var out trialReply
	p.Action = action
	data, err := json.Marshal(p)
	if err != nil || len(data) > 32768 {
		return out, errTrial
	}
	c.last = max(c.last+1, time.Now().UnixMilli())
	stamp := strconv.FormatInt(c.last, 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+"/api/v1/presence/trial", bytes.NewReader(data))
	if err != nil || req.URL.Scheme != "https" {
		return out, errTrial
	}
	message := "HL2/trial/" + c.node + "/" + stamp + "/" + digest(data)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-HL-Node", c.node)
	req.Header.Set("X-HL-Time", stamp)
	req.Header.Set("X-HL-Proof", base64.RawURLEncoding.EncodeToString(ed25519.Sign(c.key, []byte(message))))
	res, err := c.client.Do(req)
	if err != nil {
		return out, errHosted
	}
	defer res.Body.Close()
	response, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if res.StatusCode == 502 || res.StatusCode == 503 || res.StatusCode == 504 ||
		(res.StatusCode == http.StatusOK && err != nil) {
		return out, errHosted
	}
	if err != nil || res.StatusCode != http.StatusOK || len(response) > 65536 || json.Unmarshal(response, &out) != nil {
		return out, errTrial
	}
	c.heartbeat()
	return out, nil
}

// Retry terminal messages only, with a fresh signature over the same grant,
// lease, fencing token and bytes. Never replay pickup or execution.
func (c *trialClient) terminal(ctx context.Context, p trialPacket, action string) (trialReply, error) {
	if action != "finish" && action != "stop" {
		return trialReply{}, errTrial
	}
	for attempt := 0; ; attempt++ {
		reply, err := c.send(ctx, p, action)
		if !errors.Is(err, errHosted) || attempt >= 2 {
			return reply, err
		}
		if action == "finish" {
			action = "retry-finish"
		}
		select {
		case <-ctx.Done():
			return trialReply{}, ctx.Err()
		case <-time.After(time.Duration(1<<attempt) * 250 * time.Millisecond):
		}
	}
}

type runDirectML func(context.Context, []byte, string, string, string, time.Duration, func(context.Context) error) ([]byte, error)

// RunHosted normally sends presence every 25s. Keep that cadence while
// staging, without opening the grant or suggesting the GPU is available.
// Join before the first trial proof because both use one replay counter.
func (c *trialClient) setupPresence(ctx context.Context, interval time.Duration) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if hostedHeartbeat(ctx, c.client, c.origin, c.node, c.key) == nil {
					c.heartbeat()
				}
				c.last = max(c.last, time.Now().UnixMilli())
			}
		}
	}()
	return done
}

func (c *trialClient) run(parent context.Context, grant config.Trial, event func(string), run runDirectML, interval time.Duration) (runErr error) {
	defer grant.Done()
	if (grant.Circle != "" && grant.Circle != "preview") || grant.NodeID != c.node || grant.GPUUUID == "" || grant.Deadline.Before(time.Now()) || time.Until(grant.Deadline) > 15*time.Minute {
		return errTrial
	}
	ctx, cancel := grant.Bind(parent)
	defer cancel()
	if ctx.Err() != nil {
		return errTrial
	}
	if grant.Circle == "preview" {
		event("Checking DirectML inside Windows AppContainer. No Circle offer yet.")
		prepare := c.prepareCircle
		if prepare == nil {
			prepare = windowsdirectml.PrepareCircle
		}
		setup, done := context.WithTimeout(ctx, windowsdirectml.CircleSetupTimeout)
		presence := c.setupPresence(setup, 25*time.Second)
		worker, err := prepare(setup, grant.Model, grant.GPUUUID)
		timedOut := errors.Is(setup.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)
		done()
		<-presence
		if err != nil {
			if ctx.Err() != nil {
				return errors.New("Circle preparation stopped. No offer sent.")
			}
			if timedOut {
				return errors.New("Circle setup timed out. Close unused apps and retry. No offer sent.")
			}
			return errors.New("Circle isolation check failed. Check the managed runtime, DirectML and 2 GiB free space. No offer sent.")
		}
		defer func() {
			if worker.Close() != nil {
				runErr = errors.New("Circle cleanup incomplete. Check the temporary runtime before sharing again.")
			}
		}()
		if timedOut || ctx.Err() != nil {
			return errors.New("Circle preparation stopped or expired. No offer sent.")
		}
		run = worker.Run
	}
	var id [16]byte
	rand.Read(id[:])
	id[6] = (id[6] & 15) | 64
	id[8] = (id[8] & 63) | 128
	grantID := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	p := trialPacket{Circle: grant.Circle, Driver: grant.Driver, Runtime: grant.Runtime, Grant: grantID, GPU: grant.GPUUUID, Model: grant.Model, VRAM: grant.VRAMBytes, Digest: windowsdirectml.TrialDigest(grant.Model)}
	if grant.NativeDigits {
		if grant.Circle != "" || grant.VRAMBytes != 0 {
			return errTrial
		}
		p.Digest = nativegpu.Digest
		run = func(ctx context.Context, input []byte, gpu, repo, hash string, limit time.Duration, start func(context.Context) error) ([]byte, error) {
			if repo != nativegpu.Repository || hash != nativegpu.Digest {
				return nil, errTrial
			}
			return nativegpu.Run(ctx, input, gpu, grant.Driver, grant.Runtime, grant.Model, start)
		}
	}
	withdraw := false
	// A canceled poll may already have reserved a job. Withdraw the signed
	// grant even if we never received a lease. Never include the result.
	defer func() {
		if runErr == nil {
			return
		}
		interrupted := ctx.Err() != nil || (grant.Consent != nil && grant.Consent.Err() != nil)
		if !interrupted && !errors.Is(runErr, errHosted) && !withdraw {
			return
		}
		stop, release := context.WithTimeout(context.WithoutCancel(parent), 4*time.Second)
		defer release()
		p.Result, p.Hash = nil, ""
		ack, err := c.terminal(stop, p, "stop")
		if err != nil || ack.Status != "stopped" {
			runErr = errors.New("Stopped locally. Server confirmation unavailable. Check Job activity.")
		} else if interrupted {
			runErr = errors.New("Sharing stopped. Check Job activity for any result already submitted.")
		}
	}()
	p.Batch = grant.Circle == "preview"
	reply, err := c.send(ctx, p, "open")
	if err != nil {
		return err
	}
	withdraw = true
	if reply.Status != "waiting" {
		return errTrial
	}
	if grant.Circle == "preview" {
		event("AppContainer check passed. Waiting for one fixed Circle sample.")
	} else {
		event("Ready for one approved GPU job. Choose Send job on this PC in Machines.")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for reply.Status == "waiting" {
		select {
		case <-ctx.Done():
			return errTrial
		case <-ticker.C:
		}
		reply, err = c.send(ctx, p, "poll")
		if err != nil {
			return err
		}
	}
	if (grant.Circle != "" && !allowedCircleInput(reply.Input, grant.Model)) || reply.Status != "start" || !nodeIDPattern.MatchString(reply.Lease) || reply.Token < 1 ||
		len(reply.Input) == 0 || len(reply.Input) > 32768 || reply.Hash != digest(reply.Input) {
		return errTrial
	}
	p.Lease, p.Token = reply.Lease, reply.Token
	if ctx.Err() != nil || (grant.AcceptLease != nil && !grant.AcceptLease()) {
		return errTrial
	}
	event("Job received. Rechecking the approved GPU.")
	output, err := c.execute(ctx, p, reply.Input, run, interval, event)
	if err != nil {
		if ctx.Err() == nil && (grant.Consent == nil || grant.Consent.Err() == nil) {
			ack, failErr := c.send(ctx, p, "fail")
			withdraw = failErr != nil || ack.Status != "ok"
		}
		return err
	}
	if grant.Consent != nil && grant.Consent.Err() != nil {
		return errTrial
	}
	p.Result, p.Hash = output, digest(output)
	event("Confirming the result with the workspace. The job will not run again.")
	ack, err := c.terminal(ctx, p, "finish")
	if err != nil || ack.Status != "stored" || ack.Hash != p.Hash {
		return errors.New("Result storage was not confirmed. Check Job activity before retrying.")
	}
	event("Result received and verified by the workspace.")
	return nil
}

func (c *trialClient) execute(ctx context.Context, p trialPacket, input []byte, run runDirectML, interval time.Duration, event func(string)) ([]byte, error) {
	// Never run past the server's 180-second limit. Cancellation or a failed
	// authorization check also stops Python through the Windows Job Object.
	work, stop := context.WithTimeout(ctx, 165*time.Second)
	defer stop()
	check := func(action string) error {
		ack, err := c.send(work, p, action)
		if err != nil || ack.Status != "ok" {
			return errTrial
		}
		return nil
	}
	done := make(chan struct{})
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-work.Done():
				return
			case <-done:
				return
			case <-t.C:
				if check("renew") != nil {
					stop()
					return
				}
			}
		}
	}()
	repository := windowsdirectml.BuiltinRepository
	if p.Model == windowsdirectml.Intel620Model {
		repository = windowsdirectml.IntelRepository
	}
	if p.Digest == nativegpu.Digest {
		repository = nativegpu.Repository
	}
	output, err := run(work, input, p.GPU, repository, p.Digest, 165*time.Second, func(context.Context) error {
		if err := check("running"); err != nil {
			return err
		}
		if p.Digest == nativegpu.Digest {
			event("Classifying digit images on the approved GPU.")
		} else {
			event("Training the built-in linear regression model on DirectML.")
		}
		return nil
	})
	close(done)
	<-joined
	if work.Err() != nil {
		return nil, errTrial
	}
	if err != nil || len(output) == 0 || len(output) > 16384 {
		return nil, errors.New("GPU execution failed. Rerun the local GPU check.")
	}
	return output, nil
}
