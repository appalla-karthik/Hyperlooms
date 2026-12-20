package health

import (
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalWorkspaceHandoff(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "agent.json")
	t.Setenv("HYPERLOOMS_AGENT_CONFIG_FILE", path)
	const node = "11111111-1111-4111-8111-111111111111"
	profile := config.ConnectionFile{SchemaVersion: 2, NodeID: node, ClientKey: filepath.Join(root, "key"), StateDir: filepath.Join(root, "state")}
	if err := config.SaveConnection(path, profile); err != nil {
		t.Fatal(err)
	}
	state := status.New("local", "test", node, config.HostedOrigin)
	s := NewServer("127.0.0.1:9091", slog.Default(), state)
	s.OnConnectionActivated(state.ResetConnection)
	const origin = "http://127.0.0.1:9091"
	post := func(from, action, id, code string, want int) {
		t.Helper()
		body := strings.NewReader(`{"action":"` + action + `","nodeId":"` + id + `","code":"` + code + `"}`)
		req := httptest.NewRequest("POST", origin+"/api/setup/workspace", body)
		req.RemoteAddr = "127.0.0.1:9912"
		req.Header.Set("Origin", from)
		req.Header.Set("X-Hyperlooms-Action", "change-workspace")
		w := httptest.NewRecorder()
		s.handler().ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
	}
	post("https://example.com", "unpair", node, "", 403)
	post(origin, "unpair", "stale", "", 409)
	post(origin, "switch", node, "", 400)
	post(origin, "switch", node, "HL2-"+strings.Repeat("!", 43), 400)
	s.trialUntil.Store(10)
	post(origin, "unpair", node, "", 409)
	s.trialUntil.Store(0)
	if state.Get().NodeID != node {
		t.Fatal("lost connection")
	}
	post(origin, "unpair", node, "", 204)
	if _, err := os.Stat(path); !os.IsNotExist(err) || state.Get().NodeID != "" {
		t.Fatal("not unpaired")
	}
}
