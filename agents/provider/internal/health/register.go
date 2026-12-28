package health

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
)

func (s *Server) registerDevice(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) || r.Header.Get("X-Hyperlooms-Action") != "register-pc" {
		http.Error(w, "Local confirmation required.", 403)
		return
	}
	var input struct {
		Action, Challenge, GPU, Node string
		GiB                          int
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid registration request.", 400)
		return
	}
	if !s.pairingBusy.CompareAndSwap(false, true) {
		http.Error(w, "Another connection change is in progress.", 409)
		return
	}
	defer s.pairingBusy.Store(false)
	s.setupOpMu.Lock()
	defer s.setupOpMu.Unlock()
	if input.Action == "cancel" {
		s.registration = nil
		w.WriteHeader(204)
		return
	}
	s.setupMu.RLock()
	report, checked := s.setupResult, s.checkedAt
	s.setupMu.RUnlock()
	cur := s.state.Get()
	if s.onActivated == nil || (!s.runtimeSupported && (report == nil || report.RuntimeTarget != "digits")) || s.setupBusy.Load() || s.provisionBusy.Load() ||
		s.shutdownRequested.Load() || s.trialUntil.Load() != 0 || cur.NodeID != input.Node ||
		(cur.NodeID != "" && cur.ControlPlane != config.HostedOrigin) || report == nil || !report.LocalGpuSmokePass ||
		report.GPUUUID != input.GPU || time.Since(checked) > 15*time.Minute {
		http.Error(w, "Pass the local GPU check within 15 minutes and stop sharing before registration.", 409)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if input.Action == "start" {
		reg, err := enrollment.BeginRegistration(cur.NodeID, *report, checked, input.GiB)
		if err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		s.registration = reg
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"challenge": reg.Challenge})
		return
	}
	reg := s.registration
	if reg == nil || reg.Node != cur.NodeID || reg.Challenge != input.Challenge || !reg.Checked.Equal(checked) {
		http.Error(w, "This check or account changed. Start registration again.", 409)
		return
	}
	switch input.Action {
	case "check":
		account, err := reg.CheckAccount(r.Context())
		if err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"account": account})
	case "finish":
		node, err := reg.Finish(r.Context())
		if err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		s.registration = nil
		if cur.NodeID == "" {
			s.connectionConfigured(w, node)
		} else {
			w.WriteHeader(204)
		}
	default:
		http.Error(w, "Unknown registration action.", 400)
	}
}
