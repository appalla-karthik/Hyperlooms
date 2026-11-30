package health

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func TestSetupProgressKeepsInstallationConnectionAndGPUChecksSeparate(t *testing.T) {
	tests := []struct {
		name       string
		snapshot   status.Snapshot
		report     *windowsdirectml.SetupReport
		checking   bool
		stage      string
		stepStates [4]string
	}{
		{name: "installed only", snapshot: status.Snapshot{Connection: "not_configured"}, stage: "pairing_required", stepStates: [4]string{"complete", "pending", "pending", "pending"}},
		{name: "hardware observed is not qualified", snapshot: status.Snapshot{Connection: "not_configured", GPUs: []status.GPU{{Model: "GPU"}}}, stage: "pairing_required", stepStates: [4]string{"complete", "observed", "pending", "pending"}},
		{name: "credentials imported not authenticated", snapshot: status.Snapshot{NodeID: "node", ControlPlane: "server:9090", Connection: "connecting"}, stage: "connecting", stepStates: [4]string{"complete", "pending", "complete", "running"}},
		{name: "connected with zero GPUs", snapshot: status.Snapshot{NodeID: "node", ControlPlane: "server:9090", Connection: "connected"}, stage: "connected", stepStates: [4]string{"complete", "pending", "complete", "complete"}},
		{name: "local smoke without enrollment", snapshot: status.Snapshot{Connection: "not_configured"}, report: &windowsdirectml.SetupReport{LocalGpuSmokePass: true}, stage: "pairing_required", stepStates: [4]string{"complete", "complete", "pending", "pending"}},
		{name: "local smoke failure", snapshot: status.Snapshot{Connection: "not_configured"}, report: &windowsdirectml.SetupReport{}, stage: "pairing_required", stepStates: [4]string{"complete", "attention", "pending", "pending"}},
		{name: "check in progress", snapshot: status.Snapshot{Connection: "not_configured"}, report: &windowsdirectml.SetupReport{LocalGpuSmokePass: true}, checking: true, stage: "pairing_required", stepStates: [4]string{"complete", "running", "pending", "pending"}},
		{name: "connection failed", snapshot: status.Snapshot{NodeID: "node", ControlPlane: "server:9090", Connection: "disconnected"}, stage: "connection_attention", stepStates: [4]string{"complete", "pending", "complete", "attention"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := buildSetupProgress(test.snapshot, test.report, test.checking)
			if got.Stage != test.stage || len(got.Steps) != 4 {
				t.Fatalf("unexpected progress: %+v", got)
			}
			for i, step := range got.Steps {
				if step.ID != [...]string{"software", "compute", "identity", "network"}[i] {
					t.Errorf("step %d has unexpected identity %s", i, step.ID)
				}
				if step.State != test.stepStates[i] {
					t.Errorf("step %s: got %s, want %s", step.ID, step.State, test.stepStates[i])
				}
			}
		})
	}
}

func TestSetupProgressAPIIsLocalOnlyAndDoesNotExposeApproval(t *testing.T) {
	state := status.New("agent", "test", "node", "server:9090")
	state.Connected()
	server := NewServer("127.0.0.1:0", slog.New(slog.NewTextHandler(io.Discard, nil)), state)
	request := httptest.NewRequest(http.MethodGet, "http://localhost:9091/api/setup/progress", nil)
	request.RemoteAddr = "127.0.0.1:50000"
	response := httptest.NewRecorder()
	server.handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected local response: %d", response.Code)
	}
	var progress SetupProgress
	if err := json.Unmarshal(response.Body.Bytes(), &progress); err != nil {
		t.Fatal(err)
	}
	if progress.Steps[3].State != "complete" || progress.Steps[1].State != "pending" {
		t.Fatalf("connected node was presented as GPU checked: %+v", progress)
	}
	request.RemoteAddr = "192.0.2.1:50000"
	response = httptest.NewRecorder()
	server.handler().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-local peer got setup progress: %d", response.Code)
	}
}
