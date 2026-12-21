package health

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func TestManagedRuntimeSetupIsLocalOriginBoundAndSerialized(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	server.runtimeSupported = true // Exercise the HTTP contract on every CI platform.
	server.checkSetup = func(context.Context) windowsdirectml.SetupReport {
		return windowsdirectml.SetupReport{RuntimeTarget: "Intel UHD 620", LocalGpuSmokePass: true}
	}
	started := make(chan struct{})
	finish := make(chan struct{})
	server.provisionRuntime = func(_ context.Context, progress func(string)) (string, error) {
		progress("Downloading verified wheels")
		close(started)
		<-finish
		return `C:\managed\Scripts\python.exe`, nil
	}
	request := func(origin, action string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/runtime/install", nil)
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Hyperlooms-Setup", action)
		return req
	}
	getState := func() runtimeInstallState {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:9091/api/setup/runtime/install", nil)
		req.RemoteAddr = "127.0.0.1:50000"
		response := httptest.NewRecorder()
		server.handler().ServeHTTP(response, req)
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected runtime status response: %d", response.Code)
		}
		var state runtimeInstallState
		if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	if got := getState(); got.State != "not_started" {
		t.Fatalf("unexpected initial state: %+v", got)
	}
	for _, denied := range []*http.Request{
		request("http://attacker.example", "runtime-install"),
		request("http://localhost:9091", ""),
	} {
		response := httptest.NewRecorder()
		server.handler().ServeHTTP(response, denied)
		if response.Code != http.StatusForbidden {
			t.Fatalf("untrusted setup request accepted: %d", response.Code)
		}
	}
	remote := request("http://localhost:9091", "runtime-install")
	remote.RemoteAddr = "192.0.2.1:50000"
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, remote)
	if response.Code != http.StatusForbidden {
		t.Fatalf("remote peer started runtime setup: %d", response.Code)
	}
	server.setupMu.Lock()
	server.setupResult = &windowsdirectml.SetupReport{LocalGpuSmokePass: true}
	server.setupMu.Unlock()
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://localhost:9091", "runtime-install"))
	if response.Code != http.StatusAccepted {
		t.Fatalf("runtime setup did not start: %d %s", response.Code, response.Body.String())
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("runtime setup worker did not start")
	}
	if got := getState(); got.State != "running" || !strings.Contains(got.Detail, "verified") {
		t.Fatalf("runtime setup progress not visible: %+v", got)
	}
	server.setupMu.RLock()
	stale := server.setupResult
	server.setupMu.RUnlock()
	if stale != nil {
		t.Fatal("stale GPU check remained visible during runtime replacement")
	}
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request("http://localhost:9091", "runtime-install"))
	if response.Code != http.StatusConflict {
		t.Fatalf("concurrent runtime setup accepted: %d", response.Code)
	}
	check := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/check", nil)
	check.RemoteAddr = "127.0.0.1:50000"
	check.Header.Set("Origin", "http://localhost:9091")
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, check)
	if response.Code != http.StatusConflict {
		t.Fatalf("GPU check raced with runtime setup: %d", response.Code)
	}
	close(finish)
	deadline := time.Now().Add(2 * time.Second)
	for getState().State != "complete" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := getState(); got.State != "complete" || got.PythonPath == "" {
		t.Fatalf("completed runtime setup not visible: %+v", got)
	}
	server.setupMu.RLock()
	defer server.setupMu.RUnlock()
	if server.setupResult == nil || !server.setupResult.LocalGpuSmokePass || server.trialUntil.Load() != 0 {
		t.Fatal("setup should automatically check the GPU without granting consent")
	}
}

func TestManagedRuntimeSetupFailureRemainsUnqualified(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	server.provisionRuntime = func(context.Context, func(string)) (string, error) {
		return "", context.Canceled
	}
	server.installRuntime(context.Background())
	server.provisionMu.RLock()
	state := server.provisionState
	server.provisionMu.RUnlock()
	if state.State != "failed" || state.PythonPath != "" {
		t.Fatalf("failed install looked complete: %+v", state)
	}
}

func TestManagedRuntimeSetupExplainsExplicitPythonOverride(t *testing.T) {
	t.Setenv("HYPERLOOMS_DIRECTML_PYTHON", `C:\private\python.exe`)
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	server.runtimeSupported = true
	server.provisionRuntime = func(context.Context, func(string)) (string, error) {
		t.Fatal("managed installer started despite explicit override")
		return "", nil
	}
	get := httptest.NewRequest(http.MethodGet, "http://localhost:9091/api/setup/runtime/install", nil)
	get.RemoteAddr = "127.0.0.1:50000"
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, get)
	var state runtimeInstallState
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &state) != nil ||
		state.State != "unavailable" || !strings.Contains(state.Detail, "HYPERLOOMS_DIRECTML_PYTHON") {
		t.Fatalf("override not explained: %d %+v", response.Code, state)
	}
	post := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/runtime/install", nil)
	post.RemoteAddr = "127.0.0.1:50000"
	post.Header.Set("Origin", "http://localhost:9091")
	post.Header.Set("X-Hyperlooms-Setup", "runtime-install")
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, post)
	if response.Code != http.StatusConflict {
		t.Fatalf("installer accepted explicit override: %d", response.Code)
	}
}

func TestManagedRuntimeWorkerStopsWithAgentContext(t *testing.T) {
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)))
	server.runtimeSupported = true
	ctx, cancel := context.WithCancel(context.Background())
	server.provisionMu.Lock()
	server.runContext = ctx
	server.provisionMu.Unlock()
	started := make(chan struct{})
	server.provisionRuntime = func(ctx context.Context, _ func(string)) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	}
	request := httptest.NewRequest(http.MethodPost, "http://localhost:9091/api/setup/runtime/install", nil)
	request.RemoteAddr = "127.0.0.1:50000"
	request.Header.Set("Origin", "http://localhost:9091")
	request.Header.Set("X-Hyperlooms-Setup", "runtime-install")
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("runtime setup did not start: %d", response.Code)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("runtime worker did not start")
	}
	cancel()
	finished := make(chan struct{})
	go func() { server.provisionWorkers.Wait(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("runtime worker did not stop after agent cancellation")
	}
	server.provisionMu.RLock()
	state := server.provisionState
	server.provisionMu.RUnlock()
	if state.State != "failed" || state.PythonPath != "" {
		t.Fatalf("cancelled setup looked complete: %+v", state)
	}
}
