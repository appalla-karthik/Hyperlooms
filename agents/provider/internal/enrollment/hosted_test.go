package enrollment

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
)

func TestHostedPairAndHeartbeat(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "agent.json")
	t.Setenv("HYPERLOOMS_AGENT_CONFIG_FILE", file)
	const node = "93e7069e-2782-442c-b54a-717023b15210"
	code := "HL2-" + base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	var public ed25519.PublicKey
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Error("wrong method")
		}
		decode := func(name string) []byte { v, _ := base64.RawURLEncoding.DecodeString(r.Header.Get(name)); return v }
		var message string
		switch r.URL.Path {
		case "/api/v1/presence/pair":
			if r.Header.Get("X-HL-Code") != code {
				t.Error("missing code")
			}
			k, e := x509.ParsePKIXPublicKey(decode("X-HL-Key"))
			if e != nil {
				t.Error(e)
				return
			}
			public = k.(ed25519.PublicKey)
			message = "HL2/pair/" + code
		case "/api/v1/presence/heartbeat":
			if r.Header.Get("X-HL-Node") != node || r.Header.Get("X-HL-Code") != "" {
				t.Error("wrong heartbeat headers")
			}
			message = "HL2/heartbeat/" + node + "/" + r.Header.Get("X-HL-Time")
		default:
			t.Error("unexpected endpoint")
			return
		}
		if !ed25519.Verify(public, []byte(message), decode("X-HL-Proof")) {
			t.Error("invalid proof")
		}
		if r.URL.Path == "/api/v1/presence/pair" {
			fmt.Fprintf(w, `{"nodeId":"%s"}`, node)
		} else {
			w.WriteHeader(204)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	if _, e := pairHosted(ctx, code+"!", dir, server.Client(), server.URL); e != ErrCode {
		t.Fatal("bad code accepted")
	}
	if _, e := pairHosted(ctx, code, dir, server.Client(), server.URL); e != nil {
		t.Fatal(e)
	}
	cfg, e := config.Load()
	if e != nil || !cfg.Hosted || cfg.NodeID != node || cfg.GrpcAddress != "" {
		t.Fatalf("reload: %v", e)
	}
	seed, e := os.ReadFile(cfg.ClientKey)
	if e != nil {
		t.Fatal(e)
	}
	profile, e := os.ReadFile(file)
	if e != nil || bytes.Contains(profile, []byte(code)) || bytes.Contains(profile, seed) {
		t.Fatal("unexpected profile contents")
	}
	key := ed25519.NewKeyFromSeed(seed)
	if e := hostedHeartbeat(ctx, server.Client(), server.URL, node, key); e != nil {
		t.Fatal(e)
	}
	if e := hostedHeartbeat(ctx, server.Client(), "http://localhost", node, key); e != errHosted {
		t.Fatal("plaintext accepted")
	}
	if hostedClient().CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("redirect allowed")
	}
}
