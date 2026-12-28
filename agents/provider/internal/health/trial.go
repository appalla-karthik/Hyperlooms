package health

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func (s *Server) EnableTrialRequests(requests chan<- config.Trial) {
	s.trials = requests
}

type consoleSnapshot struct {
	status.Snapshot
	CanChangeWorkspace bool   `json:"canChangeWorkspace"`
	TrialSupported     bool   `json:"trialSupported"`
	TrialUntil         int64  `json:"trialUntil"`
	TrialID            string `json:"trialId,omitempty"`
	TrialStopping      bool   `json:"trialStopping"`
	TrialPauseID       string `json:"trialPauseId,omitempty"`
	TrialAccepted      bool   `json:"trialAccepted"`
	RecipeDigest       string `json:"recipeDigest,omitempty"`
}

func (s *Server) consoleStatus() consoleSnapshot {
	s.trialMu.Lock()
	data := consoleSnapshot{Snapshot: s.state.Get(), TrialSupported: s.trials != nil, TrialUntil: s.trialUntil.Load(), TrialID: s.trialID, TrialStopping: s.trialStopping}
	data.TrialPauseID, data.TrialAccepted = s.trialPauseID, s.trialAccepted
	s.trialMu.Unlock()
	data.CanChangeWorkspace = s.onActivated != nil && data.NodeID != "" && data.ControlPlane == config.HostedOrigin
	if data.TrialSupported {
		s.setupMu.RLock()
		if s.setupResult != nil {
			data.RecipeDigest = s.setupResult.RecipeDigest
		}
		s.setupMu.RUnlock()
	}
	return data
}

func (s *Server) stopTrial(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) || r.Header.Get("X-Hyperlooms-Action") != "stop-sharing" {
		http.Error(w, "Same-origin stop required.", http.StatusForbidden)
		return
	}
	s.trialMu.Lock()
	defer s.trialMu.Unlock()
	if s.trialCancel == nil || r.Header.Get("X-Hyperlooms-Trial") != s.trialID {
		http.Error(w, "Sharing session changed. Refresh status.", http.StatusConflict)
		return
	}
	s.trialStopping = true
	s.trialCancel()
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) pauseTrial(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) || r.Header.Get("X-Hyperlooms-Action") != "pause-sharing" {
		http.Error(w, "Same-origin pause required.", http.StatusForbidden)
		return
	}
	s.trialMu.Lock()
	defer s.trialMu.Unlock()
	if s.state.Get().ControlPlane != config.HostedOrigin || s.trialCancel == nil || s.trialStopping ||
		s.trialPauseID != "" || r.Header.Get("X-Hyperlooms-Trial") != s.trialID {
		http.Error(w, "Sharing session changed. Refresh status.", http.StatusConflict)
		return
	}
	s.trialPauseID = rand.Text()
	if !s.trialAccepted {
		s.trialStopping = true
		s.trialCancel()
		s.state.JobEvent("Paused. Withdrawing the unused offer.")
	} else {
		s.state.JobEvent("Paused. Finishing the accepted job only.")
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) resumeTrial(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) || r.Header.Get("X-Hyperlooms-Action") != "resume-sharing" {
		http.Error(w, "Same-origin resume required.", http.StatusForbidden)
		return
	}
	s.trialMu.Lock()
	defer s.trialMu.Unlock()
	if s.trialCancel != nil || s.trialPauseID == "" || r.Header.Get("X-Hyperlooms-Trial") != s.trialPauseID {
		http.Error(w, "Pause changed or work is still active. Refresh status.", http.StatusConflict)
		return
	}
	s.trialPauseID = ""
	s.state.JobEvent("Ready for a new request. Sharing is still off.")
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) startTrial(w http.ResponseWriter, r *http.Request) {
	action := r.Header.Get("X-Hyperlooms-Action")
	if !sameOrigin(r) || (action != "allow-one-job" && action != "allow-one-circle-job") {
		http.Error(w, "same-origin consent required", http.StatusForbidden)
		return
	}
	var input struct {
		Circle  string `json:"circle"`
		NodeID  string `json:"nodeId"`
		GPUUUID string `json:"gpuUuid"`
		VRAMGiB int    `json:"vramGiB"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || input.VRAMGiB < 0 || input.VRAMGiB > 64 || input.NodeID == "" || input.GPUUUID == "" {
		http.Error(w, "Check the device and dedicated GPU memory (1–64 GiB).", http.StatusBadRequest)
		return
	}
	s.setupOpMu.Lock()
	defer s.setupOpMu.Unlock()
	current := s.state.Get()
	s.setupMu.RLock()
	report, checked := s.setupResult, s.checkedAt
	s.setupMu.RUnlock()
	if (input.Circle != "" && (input.Circle != "preview" || current.ControlPlane != config.HostedOrigin)) ||
		(action == "allow-one-circle-job") != (input.Circle == "preview") {
		http.Error(w, "Explicit Circle consent required.", http.StatusForbidden)
		return
	}
	native := report != nil && report.RuntimeTarget == "digits"
	if native && (input.Circle != "" || current.ControlPlane != config.HostedOrigin || time.Since(checked) > 15*time.Minute || r.Header.Get("X-Hyperlooms-Recipe") != "digits-v1") {
		http.Error(w, "Run a fresh digits check and confirm a private image job.", 409)
		return
	}
	if (!s.runtimeSupported && !native) || s.trials == nil || s.shutdownRequested.Load() || s.trialUntil.Load() != 0 ||
		s.provisionBusy.Load() || s.setupBusy.Load() || !current.Ready || current.Connection != "connected" ||
		current.NodeID != input.NodeID || report == nil || !report.LocalGpuSmokePass || report.GPUUUID != input.GPUUUID {
		http.Error(w, "Connect this PC and pass the local GPU check before allowing a job.", http.StatusConflict)
		return
	}
	shared := native || report.AdapterName == windowsdirectml.Intel620Model
	if shared != report.SharedMemory || shared != (input.VRAMGiB == 0) || (shared && current.ControlPlane != config.HostedOrigin) {
		http.Error(w, "Check hosted pairing and the selected GPU memory type.", http.StatusBadRequest)
		return
	}
	if !native {
		path, err := windowsdirectml.ConfiguredPython()
		if err != nil || !filepath.IsAbs(path) {
			http.Error(w, "Select an absolute Python path or install the managed runtime, then rerun the GPU check.", http.StatusConflict)
			return
		}
		if input.Circle != "" {
			if managed, err := windowsdirectml.SelectedManagedRuntime(); err != nil || managed == "" {
				http.Error(w, "Circle isolation requires the managed runtime. Use automatic setup first.", http.StatusConflict)
				return
			}
		}
	}
	deadline := time.Now().Add(15 * time.Minute)
	s.trialMu.Lock()
	defer s.trialMu.Unlock()
	if s.trialPauseID != "" {
		http.Error(w, "Resume before allowing a new job.", http.StatusConflict)
		return
	}
	consent, cancel := context.WithCancel(context.Background())
	id := rand.Text()
	s.trialID, s.trialCancel = id, cancel
	s.trialUntil.Store(deadline.Unix())
	grant := config.Trial{NativeDigits: native, Consent: consent, Circle: input.Circle, Driver: report.DriverVersion, Runtime: report.TorchVersion + "/" + report.DirectMLVersion, Model: report.AdapterName, NodeID: input.NodeID, GPUUUID: input.GPUUUID, VRAMBytes: uint64(input.VRAMGiB) << 30, Deadline: deadline,
		AcceptLease: func() bool {
			s.trialMu.Lock()
			defer s.trialMu.Unlock()
			if s.trialID != id || s.trialPauseID != "" || s.trialStopping || s.trialAccepted || consent.Err() != nil || !time.Now().Before(deadline) {
				return false
			}
			s.trialAccepted = true
			return true
		},
		Done: func() {
			s.trialMu.Lock()
			defer s.trialMu.Unlock()
			if s.trialID != id {
				return
			}
			cancel()
			s.trialID, s.trialCancel, s.trialStopping = "", nil, false
			s.trialAccepted = false
			s.state.JobEvent("Sharing is off. This PC stays paired.")
			s.trialUntil.Store(0)
		}}
	select {
	case s.trials <- grant:
		if input.Circle != "" {
			s.state.JobEvent("Preparing the isolated Circle sample.")
		} else {
			s.state.JobEvent("One private GPU job allowed for up to 15 minutes.")
		}
		w.WriteHeader(http.StatusAccepted)
	default:
		cancel()
		s.trialID, s.trialCancel = "", nil
		s.trialUntil.Store(0)
		http.Error(w, "Session is changing. Wait for the agent to reconnect.", http.StatusConflict)
	}
}
