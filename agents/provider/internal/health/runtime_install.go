package health

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

type runtimeInstallState struct {
	State      string `json:"state"`
	Detail     string `json:"detail"`
	PythonPath string `json:"pythonPath,omitempty"`
}

func (s *Server) runtimeInstallStatus(writer http.ResponseWriter, _ *http.Request) {
	if !s.runtimeSupported {
		http.Error(writer, "managed runtime setup requires Windows x64", http.StatusNotFound)
		return
	}
	if _, overridden := os.LookupEnv("HYPERLOOMS_DIRECTML_PYTHON"); overridden {
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(runtimeInstallState{State: "unavailable",
			Detail: "Managed install is unavailable while HYPERLOOMS_DIRECTML_PYTHON overrides the runtime."})
		return
	}
	s.provisionMu.RLock()
	state := s.provisionState
	s.provisionMu.RUnlock()
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(state)
}

func (s *Server) startRuntimeInstall(writer http.ResponseWriter, request *http.Request) {
	if !sameOrigin(request) || request.Header.Get("X-Hyperlooms-Setup") != "runtime-install" {
		http.Error(writer, "same-origin setup action required", http.StatusForbidden)
		return
	}
	if !s.runtimeSupported {
		http.Error(writer, "managed runtime setup requires Windows x64", http.StatusNotFound)
		return
	}
	if _, overridden := os.LookupEnv("HYPERLOOMS_DIRECTML_PYTHON"); overridden {
		http.Error(writer, "remove HYPERLOOMS_DIRECTML_PYTHON before managed install", http.StatusConflict)
		return
	}
	s.setupOpMu.Lock()
	if s.trialUntil.Load() != 0 || s.setupBusy.Load() || !s.provisionBusy.CompareAndSwap(false, true) {
		s.setupOpMu.Unlock()
		http.Error(writer, "another setup action is running", http.StatusConflict)
		return
	}
	s.provisionMu.Lock()
	s.provisionState = runtimeInstallState{State: "running", Detail: "Preparing managed DirectML runtime."}
	runContext := s.runContext
	s.provisionMu.Unlock()
	s.setupMu.Lock()
	s.setupResult = nil
	s.setupGeneration++ // A check started before provisioning cannot publish a stale result.
	s.setupMu.Unlock()
	s.setupOpMu.Unlock()
	s.provisionWorkers.Add(1)
	go func() {
		defer s.provisionWorkers.Done()
		s.installRuntime(runContext)
	}()
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(writer).Encode(runtimeInstallState{State: "running",
		Detail: "Preparing managed DirectML runtime."})
}

func (s *Server) installRuntime(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, windowsdirectml.ProvisionTimeout)
	defer cancel()
	progress := func(detail string) {
		s.provisionMu.Lock()
		s.provisionState.Detail = detail
		s.provisionMu.Unlock()
	}
	path, err := s.provisionRuntime(ctx, progress)
	if err == nil && ctx.Err() == nil {
		// Keep the setup lock through the smoke test even if the browser closes.
		progress("Runtime ready. Checking the GPU locally. Sharing stays off.")
		report := s.checkSetup(ctx)
		if ctx.Err() == nil {
			s.setupMu.Lock()
			s.setupResult = &report
			s.checkedAt = time.Now()
			s.setupMu.Unlock()
		}
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	s.provisionMu.Lock()
	if err != nil {
		s.provisionState = runtimeInstallState{State: "failed", Detail: err.Error()}
	} else {
		s.provisionState = runtimeInstallState{State: "complete",
			Detail: "Private runtime ready. See GPU compatibility for the local test result.", PythonPath: path}
	}
	s.provisionMu.Unlock()
	s.provisionBusy.Store(false)
}
