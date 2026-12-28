package enrollment

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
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

func TestTerminalRetryLimits(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ code, attempts int }{{503, 3}, {403, 1}, {200, 1}} {
		var count atomic.Int32
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			count.Add(1)
			w.WriteHeader(tc.code)
		}))
		c := trialClient{origin: server.URL, client: server.Client(), node: "test", key: key}
		_, err = c.terminal(t.Context(), trialPacket{}, "finish")
		server.Close()
		if err == nil || int(count.Load()) != tc.attempts {
			t.Fatalf("HTTP %d: %d attempts, %v", tc.code, count.Load(), err)
		}
	}
}

func TestCirclePreparationKeepsPresenceWithoutAdvertising(t *testing.T) {
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	var stamp atomic.Int64
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/presence/heartbeat" || r.Header.Get("X-HL-Proof") == "" {
			t.Error("unexpected request during preparation")
		}
		ms, err := strconv.ParseInt(r.Header.Get("X-HL-Time"), 10, 64)
		if err != nil {
			t.Error(err)
		}
		stamp.Store(ms)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	c := trialClient{origin: server.URL, client: server.Client(), node: "node", key: key, heartbeat: cancel}
	<-c.setupPresence(ctx, 25*time.Millisecond)
	if ctx.Err() != context.Canceled || stamp.Load() == 0 || c.last < stamp.Load() {
		t.Fatal("missing heartbeat or replay counter")
	}
}

func TestCirclePreparationDeadlineDoesNotOpenOffer(t *testing.T) {
	var ended bool
	var contacted atomic.Bool
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	c := trialClient{node: "node", key: key}
	c.prepareCircle = func(ctx context.Context, _, _ string) (*windowsdirectml.CircleWorker, error) {
		deadline, ok := ctx.Deadline()
		remaining := time.Until(deadline)
		if !ok || remaining <= 2*time.Minute || remaining > windowsdirectml.CircleSetupTimeout {
			t.Fatalf("unexpected staging budget: %v", remaining)
		}
		return nil, context.DeadlineExceeded
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		contacted.Store(true)
	}))
	defer server.Close()
	c.origin, c.client = server.URL, server.Client()
	grant := config.Trial{Circle: "preview", NodeID: c.node, GPUUUID: "gpu", Deadline: time.Now().Add(14 * time.Minute), Done: func() { ended = true }}
	err = c.run(t.Context(), grant, func(string) {}, nil, time.Second)
	if err == nil || !strings.Contains(err.Error(), "timed out") || !ended || contacted.Load() {
		t.Fatal("timeout must release consent without advertising")
	}
}

func TestCircleStopAndFailClosed(t *testing.T) {
	for _, mode := range []string{"isolation denied", "waiting", "training"} {
		t.Run(mode, func(t *testing.T) {
			_, key, _ := ed25519.GenerateKey(nil)
			consent, stop := context.WithCancel(t.Context())
			defer stop()
			var calls, withdrawals atomic.Int32
			var closed, ended, ran bool
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var p trialPacket
				if json.NewDecoder(r.Body).Decode(&p) != nil || p.Circle != "preview" || len(p.Result) != 0 {
					t.Error("unexpected packet")
				}
				reply := trialReply{Status: "waiting"}
				switch p.Action {
				case "open":
				case "poll":
					if mode == "waiting" {
						stop()
					} else {
						reply = trialReply{Status: "start", Lease: "4366bd9c-a572-4126-8281-e996cbd3571b", Token: 2, Input: []byte(circleSample), Hash: digest([]byte(circleSample))}
					}
				case "running", "renew":
					reply.Status = "ok"
				case "stop":
					withdrawals.Add(1)
					reply.Status = "stopped"
				default:
					t.Errorf("unexpected action %s", p.Action)
				}
				json.NewEncoder(w).Encode(reply)
			}))
			defer server.Close()
			c := trialClient{origin: server.URL, client: server.Client(), node: "node", key: key, heartbeat: func() {}}
			c.prepareCircle = func(context.Context, string, string) (*windowsdirectml.CircleWorker, error) {
				if mode == "isolation denied" {
					return nil, errors.New("no AppContainer")
				}
				return &windowsdirectml.CircleWorker{Close: func() error { closed = true; return nil }, Run: func(ctx context.Context, _ []byte, _, _, _ string, _ time.Duration, started func(context.Context) error) ([]byte, error) {
					ran = true
					if err := started(ctx); err != nil {
						return nil, err
					}
					stop()
					<-ctx.Done()
					return []byte("late output"), nil
				}}, nil
			}
			grant := config.Trial{Consent: consent, Circle: "preview", NodeID: c.node, GPUUUID: "gpu", Deadline: time.Now().Add(5 * time.Second), Done: func() { ended = true }}
			err := c.run(t.Context(), grant, func(string) {}, nil, 10*time.Millisecond)
			if err == nil || !ended || ran != (mode == "training") {
				t.Fatalf("wrong outcome %v", err)
			}
			if mode == "isolation denied" {
				if calls.Load() != 0 || closed {
					t.Fatal("advertised without isolation")
				}
			} else if !closed || withdrawals.Load() != 1 {
				t.Fatalf("missing cleanup or withdrawal %v", err)
			}
		})
	}
}
