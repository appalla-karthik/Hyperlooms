package health

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func TestTrialRequiresLocalConsentAndCheckedConnectedGPU(t *testing.T) {
	path := filepath.Join(t.TempDir(), "python.exe")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HYPERLOOMS_DIRECTML_PYTHON", path)
	state := status.New("agent", "test", "node", "operator:9090")
	s := NewServer("127.0.0.1:9091", slog.Default(), state)
	s.runtimeSupported = true
	trials := make(chan config.Trial, 1)
	s.EnableTrialRequests(trials)
	handler := s.handler()
	const origin = "http://127.0.0.1:9091"
	const body = `{"nodeId":"node","gpuUuid":"GPU-a","vramGiB":4}`
	check := func(from, payload string, want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, origin+"/api/setup/trial", strings.NewReader(payload))
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Origin", from)
		r.Header.Set("X-Hyperlooms-Action", "allow-one-job")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("want %d, got %d: %s", want, w.Code, w.Body.String())
		}
	}
	check("http://example.invalid", body, 403)
	check(origin, strings.Replace(body, ":4", ":65", 1), 400)
	check(origin, body, 409)
	state.Configure("node", config.HostedOrigin)
	state.Connected()
	if !s.consoleStatus().TrialSupported {
		t.Fatal("hosted PC must offer a gated trial")
	}
	check(origin, body, 409)
	s.setupResult = &windowsdirectml.SetupReport{LocalGpuSmokePass: true, GPUUUID: "GPU-a", AdapterName: "AMD Radeon RX 6500M"}
	check(origin, strings.Replace(body, "GPU-a", "GPU-b", 1), 409)
	check(origin, strings.Replace(body, `:"node"`, `:"other"`, 1), 409)
	check(origin, body, 202)
	grant := <-trials
	if grant.Model != "AMD Radeon RX 6500M" || grant.VRAMBytes != 4<<30 || grant.GPUUUID != "GPU-a" || time.Until(grant.Deadline) > 15*time.Minute || s.consoleStatus().TrialUntil == 0 {
		t.Fatal("incorrect trial grant")
	}
	check(origin, body, 409)
	grant.Done()
	if s.consoleStatus().TrialUntil != 0 || len(trials) != 0 {
		t.Fatal("unexpected retained consent")
	}
	zero := strings.Replace(body, ":4", ":0", 1)
	check(origin, zero, 400)
	s.setupResult = &windowsdirectml.SetupReport{LocalGpuSmokePass: true, GPUUUID: "GPU-a", AdapterName: windowsdirectml.Intel620Model, SharedMemory: true}
	check(origin, body, 400)
	state.Configure("node", "operator:9090")
	state.Connected()
	check(origin, zero, 400)
	state.Configure("node", config.HostedOrigin)
	state.Connected()
	check(origin, zero, 202)
	intel := <-trials
	defer intel.Done()
	if intel.Model != windowsdirectml.Intel620Model || intel.VRAMBytes != 0 {
		t.Fatal("shared GPU claimed dedicated memory")
	}
}
