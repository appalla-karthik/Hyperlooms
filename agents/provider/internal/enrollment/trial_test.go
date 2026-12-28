package enrollment

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func TestCirclePartsStayWithinAdapterContract(t *testing.T) {
	other := []byte(strings.Replace(circleSample, "2,4,6,8", "3,6,9,12", 1))
	if !allowedCircleInput([]byte(circleSample), windowsdirectml.Intel620Model) ||
		allowedCircleInput(other, windowsdirectml.Intel620Model) ||
		!allowedCircleInput(other, "AMD Radeon RX 6500M") ||
		allowedCircleInput([]byte("{}"), "AMD Radeon RX 6500M") {
		t.Fatal("circle allowlist changed")
	}
}

func TestHostedTrial(t *testing.T) {
	for _, mode := range []string{"success", "intel", "circle", "custom", "tamper", "stop", "reject", "upload", "lost-reply", "pause", "lost-poll"} {
		t.Run(mode, func(t *testing.T) {
			var withdrawals, retries atomic.Int32
			pub, priv, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			const node = "47fc7339-9785-4486-8f57-00daa36aca19"
			const lease = "4366bd9c-a572-4126-8281-e996cbd3571b"
			model, memory, repository := "AMD Radeon RX 6500M", uint64(4<<30), windowsdirectml.BuiltinRepository
			if mode == "intel" {
				model, memory, repository = windowsdirectml.Intel620Model, 0, windowsdirectml.IntelRepository
			}
			input := []byte(`{"schemaVersion":1,"features":[[1],[2]],"targets":[2,4],"epochs":5,"learningRate":0.01}`)
			output := []byte(`{"schemaVersion":1,"device":"directml","epochs":5,"weights":[1.99],"bias":0.01,"meanSquaredError":0.002}`)
			if mode == "intel" {
				input = []byte(`{"schemaVersion":1,"features":[[1],[2],[3],[4]],"targets":[2,4,6,8],"epochs":20,"learningRate":0.01}`)
				output = []byte(`{"schemaVersion":1,"device":"directml","epochs":20,"weights":[1.758315],"bias":0.558448,"meanSquaredError":0.075109}`)
			}
			scope := ""
			if mode == "circle" || mode == "custom" {
				scope = "preview"
			}
			if mode == "circle" {
				input = []byte(circleSample)
			}
			var running, stored atomic.Bool
			var last atomic.Int64
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				stamp := r.Header.Get("X-HL-Time")
				ms, _ := strconv.ParseInt(stamp, 10, 64)
				proof, _ := base64.RawURLEncoding.DecodeString(r.Header.Get("X-HL-Proof"))
				msg := "HL2/trial/" + node + "/" + stamp + "/" + digest(body)
				var p trialPacket
				if err != nil || r.Method != "POST" || r.URL.Path != "/api/v1/presence/trial" || r.Header.Get("X-HL-Node") != node ||
					!ed25519.Verify(pub, []byte(msg), proof) || ms <= last.Swap(ms) ||
					json.Unmarshal(body, &p) != nil || p.Batch != (scope == "preview") || !nodeIDPattern.MatchString(p.Grant) || p.GPU != "GPU-test" || p.Model != model || p.VRAM != memory || p.Circle != scope || p.Digest != windowsdirectml.TrialDigest(model) {
					t.Error("invalid signed packet")
					w.WriteHeader(403)
					return
				}
				reply := trialReply{Status: "ok"}
				switch p.Action {
				case "open":
					if mode == "reject" {
						w.WriteHeader(403)
						return
					}
					reply.Status = "waiting"
				case "poll":
					if mode == "lost-poll" {
						w.WriteHeader(502)
						return
					}
					reply = trialReply{Status: "start", Lease: lease, Token: 7, Input: input, Hash: digest(input)}
					if mode == "tamper" {
						reply.Hash = "bad"
					}
				case "running":
					running.Store(true)
				case "renew":
					if mode == "stop" && running.Load() {
						w.WriteHeader(403)
						return
					}
				case "fail":
				case "stop":
					if (mode != "pause" && mode != "lost-poll" && mode != "custom" && mode != "tamper" && mode != "upload") || p.Result != nil || p.Hash != "" {
						t.Error("unexpected withdrawal")
					}
					if withdrawals.Add(1) == 1 {
						w.WriteHeader(503)
						return
					}
					reply.Status = "stopped"
				case "retry-finish":
					if mode != "lost-reply" || retries.Add(1) != 1 || !stored.Load() || p.Lease != lease || p.Token != 7 || string(p.Result) != string(output) || p.Hash != digest(output) {
						t.Error("incorrect completion replay")
					}
					reply.Status, reply.Hash = "stored", p.Hash
				case "finish":
					if !running.Load() || p.Lease != lease || p.Token != 7 || string(p.Result) != string(output) || p.Hash != digest(output) || stored.Swap(true) {
						t.Error("invalid result")
					}
					if mode == "lost-reply" {
						w.WriteHeader(504)
						return
					}
					reply.Status = "stored"
					if mode != "upload" {
						reply.Hash = p.Hash
					}
				default:
					t.Errorf("unexpected action %s", p.Action)
				}
				if err := json.NewEncoder(w).Encode(reply); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			c := trialClient{client: server.Client(), origin: server.URL, node: node, key: priv, heartbeat: func() {}}
			calls, ended := 0, 0
			grant := config.Trial{Circle: scope, NodeID: node, GPUUUID: "GPU-test", Model: model, VRAMBytes: memory, Deadline: time.Now().Add(8 * time.Second), Done: func() { ended++ }}
			runner := func(ctx context.Context, data []byte, gpu, repo, hash string, limit time.Duration, started func(context.Context) error) ([]byte, error) {
				calls++
				if string(data) != string(input) || gpu != grant.GPUUUID || repo != repository || hash != windowsdirectml.TrialDigest(model) || limit > 180*time.Second {
					t.Error("runner arguments changed")
				}
				if e := started(ctx); e != nil {
					return nil, e
				}
				if mode == "stop" {
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-time.After(2 * time.Second):
						t.Error("lost lease did not stop runner")
					}
				}
				return output, nil
			}
			closed := false
			var native runDirectML = runner
			if scope != "" {
				native = nil // no native fallback allowed for Circle jobs
				c.prepareCircle = func(context.Context, string, string) (*windowsdirectml.CircleWorker, error) {
					return &windowsdirectml.CircleWorker{Run: runner, Close: func() error { closed = true; return nil }}, nil
				}
			}
			grant.AcceptLease = func() bool { return mode != "pause" }
			err = c.run(context.Background(), grant, func(string) {}, native, 20*time.Millisecond)
			if closed != (scope != "") {
				t.Fatal("unexpected sandbox cleanup")
			}
			success := mode == "success" || mode == "circle" || mode == "intel" || mode == "lost-reply"
			withdrawn := mode == "pause" || mode == "lost-poll" || mode == "custom" || mode == "tamper" || mode == "upload"
			skipped := (withdrawn && mode != "upload") || mode == "reject"
			if (err == nil) != success || ended != 1 || (calls == 0) != skipped || calls > 1 || stored.Load() != (success || mode == "upload") || (withdrawals.Load() == 2) != withdrawn || (retries.Load() == 1) != (mode == "lost-reply") {
				t.Fatalf("unexpected err=%v calls=%d ended=%d stored=%t", err, calls, ended, stored.Load())
			}
		})
	}
}
