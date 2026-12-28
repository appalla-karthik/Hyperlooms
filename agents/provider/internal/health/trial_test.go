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

func TestNativeImagesRequireFreshPrivateConsentWithoutPython(t *testing.T) {
	state := status.New("agent", "test", "node", config.HostedOrigin)
	state.Configure("node", config.HostedOrigin)
	state.Connected()
	s := NewServer("127.0.0.1:9091", slog.Default(), state)
	s.runtimeSupported = false
	s.setupResult = &windowsdirectml.SetupReport{RuntimeTarget: "digits", SharedMemory: true,
		LocalGpuSmokePass: true, GPUUUID: "GPU-a", AdapterName: "Apple M2",
		TorchVersion: "darwin-arm64-metal", DirectMLVersion: "digits-v1"}
	trials := make(chan config.Trial, 1)
	s.EnableTrialRequests(trials)
	handler := s.handler()
	const origin = "http://127.0.0.1:9091"
	check := func(recipe, action, scope string, want int) {
		t.Helper()
		body := `{"nodeId":"node","gpuUuid":"GPU-a","vramGiB":0,"circle":"` + scope + `"}`
		r := httptest.NewRequest(http.MethodPost, origin+"/api/setup/trial", strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Hyperlooms-Action", action)
		r.Header.Set("X-Hyperlooms-Recipe", recipe)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("want %d, got %d: %s", want, w.Code, w.Body.String())
		}
	}
	check("digits-v1", "allow-one-job", "", 409)
	s.checkedAt = time.Now()
	check("", "allow-one-job", "", 409)
	check("digits-v1", "allow-one-circle-job", "preview", 409)
	check("digits-v1", "allow-one-job", "", 202)
	grant := <-trials
	defer grant.Done()
	if !grant.NativeDigits || grant.Circle != "" || grant.Runtime != "darwin-arm64-metal/digits-v1" {
		t.Fatal("wrong workload grant")
	}
}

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
	stop := func(from, action, id string, expected int) {
		t.Helper()
		path := "stop"
		if action == "pause-sharing" || action == "resume-sharing" {
			path = strings.TrimSuffix(action, "-sharing")
		}
		req := httptest.NewRequest(http.MethodPost, origin+"/api/setup/trial/"+path, nil)
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set("Origin", from)
		req.Header.Set("X-Hyperlooms-Action", action)
		req.Header.Set("X-Hyperlooms-Trial", id)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != expected {
			t.Fatalf("stop got %d, expected %d", w.Code, expected)
		}
	}
	id := s.consoleStatus().TrialID
	stop("http://example.invalid", "stop-sharing", id, 403)
	stop(origin, "", id, 403)
	stop(origin, "stop-sharing", "stale", 409)
	if grant.Consent.Err() != nil {
		t.Fatal("invalid request stopped grant")
	}
	stop(origin, "stop-sharing", id, 202)
	stop(origin, "stop-sharing", id, 202)
	if grant.Consent.Err() == nil || !s.consoleStatus().TrialStopping {
		t.Fatal("consent not revoked")
	}
	check(origin, body, 409)
	grant.Done()
	stop(origin, "stop-sharing", id, 409)
	if s.consoleStatus().TrialUntil != 0 || len(trials) != 0 {
		t.Fatal("unexpected retained consent")
	}
	for _, accepted := range []bool{false, true} {
		check(origin, body, 202)
		active := <-trials
		current := s.consoleStatus().TrialID
		stop("http://example.invalid", "pause-sharing", current, 403)
		stop(origin, "pause-sharing", id, 409)
		if accepted && !active.AcceptLease() {
			t.Fatal("failed to accept current lease")
		}
		stop(origin, "pause-sharing", current, 202)
		snap := s.consoleStatus()
		if snap.TrialPauseID == "" || snap.TrialAccepted != accepted || active.AcceptLease() || (active.Consent.Err() == nil) != accepted {
			t.Fatal("pause must drain only a previously accepted job")
		}
		stop(origin, "resume-sharing", snap.TrialPauseID, 409)
		if accepted {
			stop(origin, "stop-sharing", current, 202)
			if active.Consent.Err() == nil {
				t.Fatal("stop must override drain")
			}
		}
		active.Done()
		check(origin, body, 409)
		stop(origin, "resume-sharing", current, 409)
		stop("http://example.invalid", "resume-sharing", snap.TrialPauseID, 403)
		stop(origin, "resume-sharing", snap.TrialPauseID, 202)
		if len(trials) != 0 || s.consoleStatus().TrialUntil != 0 || active.AcceptLease() {
			t.Fatal("resume created consent")
		}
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
	grant.Done()
	stop(origin, "stop-sharing", id, 409)
	if intel.Consent.Err() != nil || s.consoleStatus().TrialID == id || s.consoleStatus().TrialStopping {
		t.Fatal("stale stop affected the new grant")
	}
	if intel.Model != windowsdirectml.Intel620Model || intel.VRAMBytes != 0 {
		t.Fatal("shared GPU claimed dedicated memory")
	}
}
