package enrollment

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

var errHosted = errors.New("Cannot reach Hyperlooms. The service may be starting. Retry in a minute.")
var errProof = errors.New("Device authentication failed. Check Windows time sync or contact the workspace owner.")

func hostedClient() *http.Client {
	return &http.Client{Timeout: 78 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func devicePost(ctx context.Context, client *http.Client, origin, path string, headers map[string]string, key ed25519.PrivateKey, message string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/v1/presence/"+path, nil)
	if err != nil || req.URL.Scheme != "https" {
		return nil, errHosted
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("X-HL-Proof", base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte(message))))
	res, err := client.Do(req)
	if err != nil {
		return nil, errHosted
	}
	return res, nil
}

func pairHosted(ctx context.Context, code, root string, client *http.Client, origin string) (config.ConnectionFile, error) {
	var empty config.ConnectionFile
	profile, err := redeemHosted(ctx, code, root, client, origin)
	if err != nil {
		return empty, err
	}
	encoded, err := json.Marshal(profile)
	if err != nil || config.EnsureConnectionProfile(encoded) != nil {
		return empty, ErrProfile
	}
	return profile, nil
}

// Redeem first so a rejected invitation never disconnects the current PC.
func SwitchHosted(ctx context.Context, node, code string) error {
	root, err := DefaultRoot()
	if err != nil {
		return ErrProfile
	}
	client := hostedClient()
	defer client.CloseIdleConnections()
	return switchHosted(ctx, node, code, root, client, config.HostedOrigin)
}

func switchHosted(ctx context.Context, node, code, root string, client *http.Client, origin string) error {
	next, err := redeemHosted(ctx, strings.TrimSpace(code), root, client, origin)
	if err != nil {
		return err
	}
	return config.ChangeHosted(node, &next)
}

// Persist the seed before sending a proof so the same PC can recover a lost pairing response.
func redeemHosted(ctx context.Context, code, root string, client *http.Client, origin string) (config.ConnectionFile, error) {
	var empty config.ConnectionFile
	token, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimPrefix(code, "HL2-"))
	if err != nil || len(token) != 32 || len(code) != 47 || !strings.HasPrefix(code, "HL2-") {
		return empty, ErrCode
	}
	dir := filepath.Join(root, fmt.Sprintf("hosted-%x", sha256.Sum256(token)))
	if os.MkdirAll(dir, 0700) != nil {
		return empty, ErrProfile
	}
	path := filepath.Join(dir, "device.seed")
	seed, err := readBounded(path)
	if os.IsNotExist(err) {
		seed = make([]byte, ed25519.SeedSize)
		if _, err = rand.Read(seed); err != nil || writeNew(path, seed) != nil {
			return empty, ErrProfile
		}
	} else if err != nil || len(seed) != ed25519.SeedSize {
		return empty, ErrProfile
	}
	key := ed25519.NewKeyFromSeed(seed)
	pub, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		return empty, ErrProfile
	}
	res, err := devicePost(ctx, client, origin, "pair", map[string]string{"X-HL-Code": code, "X-HL-Key": base64.RawURLEncoding.EncodeToString(pub)}, key, "HL2/pair/"+code)
	if err != nil {
		return empty, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusForbidden {
		return empty, ErrDenied
	}
	var paired struct{ NodeID string }
	data, err := io.ReadAll(io.LimitReader(res.Body, 1025))
	if res.StatusCode != http.StatusOK || err != nil || len(data) > 1024 || json.Unmarshal(data, &paired) != nil || !nodeIDPattern.MatchString(paired.NodeID) {
		return empty, errHosted
	}
	profile := config.ConnectionFile{SchemaVersion: 2, NodeID: paired.NodeID, ClientKey: path, StateDir: filepath.Join(dir, "state")}
	return profile, nil
}

func hostedHeartbeat(ctx context.Context, client *http.Client, origin, node string, key ed25519.PrivateKey) error {
	stamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	res, err := devicePost(ctx, client, origin, "heartbeat", map[string]string{"X-HL-Node": node, "X-HL-Time": stamp}, key, "HL2/heartbeat/"+node+"/"+stamp)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusForbidden {
		return errProof
	}
	if res.StatusCode != http.StatusNoContent {
		return errHosted
	}
	return nil
}

// RunHosted is presence-only until this PC explicitly grants a single job.
func RunHosted(ctx context.Context, cfg config.Config, ready func(bool), state *status.Store, trials <-chan config.Trial) {
	seed, err := readBounded(cfg.ClientKey)
	if err != nil || len(seed) != ed25519.SeedSize {
		state.Disconnected(ErrProfile)
		ready(false)
		return
	}
	key := ed25519.NewKeyFromSeed(seed)
	client := hostedClient()
	defer client.CloseIdleConnections()
	online := false
	for ctx.Err() == nil {
		if !online {
			state.Connecting()
		}
		err = hostedHeartbeat(ctx, client, config.HostedOrigin, cfg.NodeID, key)
		if err == nil {
			if !online {
				state.Connected()
			}
			state.Heartbeat()
		} else {
			state.Disconnected(err)
		}
		online = err == nil
		ready(online)
		select {
		case <-ctx.Done():
			return
		case grant := <-trials:
			if !online {
				grant.Done()
				continue
			}
			device := trialClient{client: client, origin: config.HostedOrigin, node: cfg.NodeID, key: key, heartbeat: state.Heartbeat, last: time.Now().UnixMilli()}
			if err := device.run(ctx, grant, state.JobEvent, windowsdirectml.ExecuteHostedLease, 5*time.Second); err != nil {
				state.JobEvent(err.Error())
			}
			// Keep the next presence timestamp strictly newer than the trial proof.
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
		case <-time.After(25 * time.Second):
		}
	}
}
