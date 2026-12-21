package health

import (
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
	RecipeDigest       string `json:"recipeDigest,omitempty"`
}

func (s *Server) consoleStatus() consoleSnapshot {
	data := consoleSnapshot{Snapshot: s.state.Get(), TrialSupported: s.trials != nil, TrialUntil: s.trialUntil.Load()}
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
	report := s.setupResult
	s.setupMu.RUnlock()
	if (input.Circle != "" && (input.Circle != "preview" || current.ControlPlane != config.HostedOrigin)) ||
		(action == "allow-one-circle-job") != (input.Circle == "preview") {
		http.Error(w, "Explicit Circle consent required.", http.StatusForbidden)
		return
	}
	if !s.runtimeSupported || s.trials == nil || s.shutdownRequested.Load() || s.trialUntil.Load() != 0 ||
		s.provisionBusy.Load() || s.setupBusy.Load() || !current.Ready || current.Connection != "connected" ||
		current.NodeID != input.NodeID || report == nil || !report.LocalGpuSmokePass || report.GPUUUID != input.GPUUUID {
		http.Error(w, "Connect this PC and pass the local GPU check before allowing a job.", http.StatusConflict)
		return
	}
	shared := report.AdapterName == windowsdirectml.Intel620Model
	if shared != report.SharedMemory || shared != (input.VRAMGiB == 0) || (shared && current.ControlPlane != config.HostedOrigin) {
		http.Error(w, "Check hosted pairing and the selected GPU memory type.", http.StatusBadRequest)
		return
	}
	path, err := windowsdirectml.ConfiguredPython()
	if err != nil || !filepath.IsAbs(path) {
		http.Error(w, "Select an absolute Python path or install the managed runtime, then rerun the GPU check.", http.StatusConflict)
		return
	}
	deadline := time.Now().Add(15 * time.Minute)
	s.trialUntil.Store(deadline.Unix())
	grant := config.Trial{Circle: input.Circle, Driver: report.DriverVersion, Runtime: report.TorchVersion + "/" + report.DirectMLVersion, Model: report.AdapterName, NodeID: input.NodeID, GPUUUID: input.GPUUUID, VRAMBytes: uint64(input.VRAMGiB) << 30, Deadline: deadline,
		Done: func() {
			s.state.JobEvent("Private job session ended. Sharing is off.")
			s.trialUntil.Store(0)
		}}
	select {
	case s.trials <- grant:
		s.state.JobEvent("One private DirectML job allowed for up to 15 minutes")
		w.WriteHeader(http.StatusAccepted)
	default:
		s.trialUntil.Store(0)
		http.Error(w, "Session is changing. Wait for the agent to reconnect.", http.StatusConflict)
	}
}
