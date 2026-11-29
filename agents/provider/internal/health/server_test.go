package health

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func TestReadinessReflectsServerState(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))

	notReadyRequest := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	notReadyResponse := httptest.NewRecorder()
	server.readiness(notReadyResponse, notReadyRequest)
	if notReadyResponse.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 before readiness, got %d", notReadyResponse.Code)
	}

	server.SetReady(true)
	readyRequest := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	readyResponse := httptest.NewRecorder()
	server.readiness(readyResponse, readyRequest)
	if readyResponse.Code != http.StatusOK {
		t.Fatalf("expected 200 after readiness, got %d", readyResponse.Code)
	}
}

func TestConsoleIsLoopbackOnlyAndReportsLiveState(t *testing.T) {
	state := status.New("provider-a", "test-version", "node-a", "control.example:9090")
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)), state)
	state.ReportGPUs([]status.GPU{{UUID: "GPU-a", Model: "Test GPU", VRAMBytes: 8589934592}})
	state.Connected()

	request := httptest.NewRequest(http.MethodGet, "http://localhost:9091/api/status", nil)
	request.RemoteAddr = "127.0.0.1:50000"
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected local status response: %d", response.Code)
	}
	var got status.Snapshot
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.AgentID != "provider-a" || got.Connection != "connected" || len(got.GPUs) != 1 {
		t.Fatalf("unexpected status response: %+v", got)
	}

	request.RemoteAddr = "192.0.2.1:50000"
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("expected non-local peer to be denied, got %d", response.Code)
	}

	request.RemoteAddr = "127.0.0.1:50000"
	request.Host = "attacker.example:9091"
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("expected DNS rebinding host to be denied, got %d", response.Code)
	}
}

func TestConsoleAssetsAreEmbedded(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	for _, path := range []string{"/", "/console.css", "/console.js"} {
		request := httptest.NewRequest(http.MethodGet, "http://localhost:9091"+path, nil)
		request.RemoteAddr = "127.0.0.1:50000"
		response := httptest.NewRecorder()
		server.handler().ServeHTTP(response, request)
		if response.Code != http.StatusOK || response.Body.Len() == 0 {
			t.Fatalf("asset %s was unavailable: %d", path, response.Code)
		}
	}
}

func TestLocalSetupCheckRequiresSameOriginAndSerializesRuns(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	calls := 0
	server.checkSetup = func(context.Context) windowsdirectml.SetupReport {
		calls++
		return windowsdirectml.SetupReport{LocalGpuSmokePass: true, AdapterName: "AMD Radeon RX 6500M"}
	}
	request := func(origin string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/check", nil)
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Origin", origin)
		return req
	}
	getState := func() (int, string) {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:9091/api/setup/check", nil)
		req.RemoteAddr = "127.0.0.1:50000"
		response := httptest.NewRecorder()
		server.handler().ServeHTTP(response, req)
		return response.Code, response.Body.String()
	}
	if code, body := getState(); code != http.StatusOK || !strings.Contains(body, `"state":"not_run"`) {
		t.Fatalf("expected initial not-run state: %d %s", code, body)
	}
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://attacker.example"))
	if response.Code != http.StatusForbidden || calls != 0 {
		t.Fatalf("cross-origin setup request was accepted: %d calls=%d", response.Code, calls)
	}
	server.setupBusy.Store(true)
	if code, body := getState(); code != http.StatusOK || !strings.Contains(body, `"state":"running"`) {
		t.Fatalf("expected running setup state: %d %s", code, body)
	}
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://localhost:9091"))
	if response.Code != http.StatusConflict || calls != 0 {
		t.Fatalf("concurrent setup request was accepted: %d calls=%d", response.Code, calls)
	}
	server.setupBusy.Store(false)
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://localhost:9091"))
	if response.Code != http.StatusOK || calls != 1 ||
		!strings.Contains(response.Body.String(), `"localGpuSmokePass":true`) {
		t.Fatalf("local setup check failed: %d calls=%d body=%s", response.Code, calls, response.Body.String())
	}
	if code, body := getState(); code != http.StatusOK ||
		!strings.Contains(body, `"state":"complete"`) ||
		!strings.Contains(body, `"localGpuSmokePass":true`) {
		t.Fatalf("completed setup result not available after reload: %d %s", code, body)
	}
}

func TestRuntimeChangeDuringSetupCannotPublishStaleResult(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	server.checkSetup = func(context.Context) windowsdirectml.SetupReport {
		server.setupMu.Lock()
		server.setupGeneration++
		server.setupMu.Unlock()
		return windowsdirectml.SetupReport{LocalGpuSmokePass: true}
	}
	request := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/check", nil)
	request.RemoteAddr = "127.0.0.1:50000"
	request.Header.Set("Origin", "http://localhost:9091")
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("setup check failed: %d", response.Code)
	}
	server.setupMu.RLock()
	result := server.setupResult
	server.setupMu.RUnlock()
	if result != nil {
		t.Fatal("result from previous runtime generation was cached")
	}
}

func TestRuntimeSelectionIsLocalSameOriginAndWindowsOnly(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	request := func(origin string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/runtime",
			strings.NewReader(`{"pythonPath":"relative/python.exe"}`))
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Origin", origin)
		return req
	}
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://attacker.example"))
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin runtime selection accepted: %d", response.Code)
	}
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://localhost:9091"))
	if response.Code != http.StatusBadRequest && response.Code != http.StatusNotFound {
		t.Fatalf("invalid or non-Windows runtime selection accepted: %d", response.Code)
	}
}

func TestWindowsRuntimeSelectionPersistsThroughLocalConsole(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("installed Windows runtime selection")
	}
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	prior, existed := os.LookupEnv("HYPERLOOMS_DIRECTML_PYTHON")
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv("HYPERLOOMS_DIRECTML_PYTHON", prior)
		} else {
			_ = os.Unsetenv("HYPERLOOMS_DIRECTML_PYTHON")
		}
	})
	_ = os.Unsetenv("HYPERLOOMS_DIRECTML_PYTHON")
	python := filepath.Join(root, "venv", "python.exe")
	if err := os.MkdirAll(filepath.Dir(python), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(python, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	post := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/runtime",
		strings.NewReader(`{"pythonPath":`+jsonString(python)+`}`))
	post.RemoteAddr = "127.0.0.1:50000"
	post.Header.Set("Origin", "http://localhost:9091")
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, post)
	if response.Code != http.StatusOK {
		t.Fatalf("runtime selection failed: %d %s", response.Code, response.Body.String())
	}
	get := httptest.NewRequest(http.MethodGet, "http://localhost:9091/api/setup/runtime", nil)
	get.RemoteAddr = "127.0.0.1:50000"
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, get)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), jsonString(python)) {
		t.Fatalf("runtime selection was not persisted: %d %s", response.Code, response.Body.String())
	}
}

func jsonString(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func TestLocalIdentityRequestNeverReturnsPrivateKey(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	root := filepath.Join(t.TempDir(), "identity")
	server.createIdentity = func(nodeID string) (enrollment.Request, error) {
		return enrollment.EnsureRequest(root, nodeID)
	}
	request := func(origin, body string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/identity",
			strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Origin", origin)
		return req
	}
	const valid = `{"nodeId":"cafe0000-0000-4000-8000-000000000001"}`
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://attacker.example", valid))
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin key generation was accepted: %d", response.Code)
	}
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://localhost:9091", `{"nodeId":"../other"}`))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid node ID was accepted: %d", response.Code)
	}
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://localhost:9091", valid))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "BEGIN CERTIFICATE REQUEST") ||
		strings.Contains(response.Body.String(), "PRIVATE KEY") ||
		strings.Contains(response.Body.String(), "client.key") {
		t.Fatalf("unsafe identity response: %d %s", response.Code, response.Body.String())
	}
	first := response.Body.String()
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://localhost:9091", valid))
	if response.Code != http.StatusOK || response.Body.String() != first {
		t.Fatalf("repeated setup rotated a device key: %d %s", response.Code, response.Body.String())
	}
}

func TestLocalActivationRequiresSameOriginAndSignalsConnection(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	calls := 0
	activated := 0
	server.importSigned = func(input enrollment.Activation) (config.ConnectionFile, error) {
		calls++
		return config.ConnectionFile{NodeID: input.NodeID}, nil
	}
	server.OnConnectionActivated(func() { activated++ })
	request := func(origin string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/activate",
			strings.NewReader(`{"nodeId":"cafe0000-0000-4000-8000-000000000001"}`))
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Origin", origin)
		return req
	}
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://attacker.example"))
	if response.Code != http.StatusForbidden || calls != 0 || activated != 0 {
		t.Fatalf("cross-origin activation accepted: %d", response.Code)
	}
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://localhost:9091"))
	if response.Code != http.StatusAccepted || calls != 1 || activated != 1 ||
		!strings.Contains(response.Body.String(), `"state":"configured"`) {
		t.Fatalf("local activation failed: %d %s", response.Code, response.Body.String())
	}
}
