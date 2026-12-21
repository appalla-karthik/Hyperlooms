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
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

var errTrial = errors.New("Job not authorized or stopped. Check workspace approval, job status and Windows time.")

const circleSample = `{"schemaVersion":1,"features":[[1],[2],[3],[4]],"targets":[2,4,6,8],"epochs":20,"learningRate":0.01}`

type trialPacket struct {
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
	client       *http.Client
	origin, node string
	key          ed25519.PrivateKey
	heartbeat    func()
	mu           sync.Mutex
	last         int64
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Serialize renewals with process startup. The server accepts only increasing timestamps.
func (c *trialClient) send(ctx context.Context, p trialPacket, action string) (trialReply, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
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
	if err != nil || res.StatusCode != http.StatusOK || len(response) > 65536 || json.Unmarshal(response, &out) != nil {
		return out, errTrial
	}
	c.heartbeat()
	return out, nil
}

type runDirectML func(context.Context, []byte, string, string, string, time.Duration, func(context.Context) error) ([]byte, error)

func (c *trialClient) run(parent context.Context, grant config.Trial, event func(string), run runDirectML, interval time.Duration) error {
	defer grant.Done()
	if (grant.Circle != "" && grant.Circle != "preview") || grant.NodeID != c.node || grant.GPUUUID == "" || grant.Deadline.Before(time.Now()) || time.Until(grant.Deadline) > 15*time.Minute {
		return errTrial
	}
	ctx, cancel := context.WithDeadline(parent, grant.Deadline)
	defer cancel()
	var id [16]byte
	rand.Read(id[:])
	id[6] = (id[6] & 15) | 64
	id[8] = (id[8] & 63) | 128
	grantID := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	p := trialPacket{Circle: grant.Circle, Driver: grant.Driver, Runtime: grant.Runtime, Grant: grantID, GPU: grant.GPUUUID, Model: grant.Model, VRAM: grant.VRAMBytes, Digest: windowsdirectml.TrialDigest(grant.Model)}
	reply, err := c.send(ctx, p, "open")
	if err != nil {
		return err
	}
	if reply.Status != "waiting" {
		return errTrial
	}
	if grant.Circle == "preview" {
		event("Preview Circle sharing is on for one fixed sample.")
	} else {
		event("Ready for one built-in DirectML job. Choose Send job on this PC in Machines.")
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
	if (grant.Circle != "" && string(reply.Input) != circleSample) || reply.Status != "start" || !nodeIDPattern.MatchString(reply.Lease) || reply.Token < 1 ||
		len(reply.Input) == 0 || len(reply.Input) > 32768 || reply.Hash != digest(reply.Input) {
		return errTrial
	}
	p.Lease, p.Token = reply.Lease, reply.Token
	event("Job received. Rechecking the approved GPU.")
	output, err := c.execute(ctx, p, reply.Input, run, interval, event)
	if err != nil {
		if ctx.Err() == nil {
			_, _ = c.send(ctx, p, "fail")
		}
		return err
	}
	p.Result, p.Hash = output, digest(output)
	ack, err := c.send(ctx, p, "finish")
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
	output, err := run(work, input, p.GPU, repository, p.Digest, 165*time.Second, func(context.Context) error {
		if err := check("running"); err != nil {
			return err
		}
		event("Training the built-in linear regression model on DirectML.")
		return nil
	})
	close(done)
	<-joined
	if work.Err() != nil {
		return nil, errTrial
	}
	if err != nil || len(output) == 0 || len(output) > 16384 {
		return nil, errors.New("DirectML execution failed. Rerun the local GPU check.")
	}
	return output, nil
}
