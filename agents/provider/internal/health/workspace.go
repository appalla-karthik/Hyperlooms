package health

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
)

func (s *Server) changeWorkspace(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) || r.Header.Get("X-Hyperlooms-Action") != "change-workspace" {
		http.Error(w, "Local confirmation required.", 403)
		return
	}
	var input struct{ Action, NodeID, Code string }
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || !((input.Action == "unpair" && input.Code == "") || (input.Action == "switch" && strings.HasPrefix(input.Code, "HL2-") && len(input.Code) == 47)) {
		http.Error(w, "Enter a hosted HL2- pairing code.", 400)
		return
	}
	if !s.pairingBusy.CompareAndSwap(false, true) {
		http.Error(w, "Pairing in progress.", 409)
		return
	}
	defer s.pairingBusy.Store(false)
	s.setupOpMu.Lock()
	defer s.setupOpMu.Unlock()
	current := s.consoleStatus()
	if !current.CanChangeWorkspace || current.NodeID != input.NodeID || current.TrialUntil != 0 || s.shutdownRequested.Load() {
		http.Error(w, "Refresh the console and wait for any active sharing to finish.", 409)
		return
	}
	if input.Action == "switch" {
		if enrollment.SwitchHosted(r.Context(), input.NodeID, input.Code) != nil {
			http.Error(w, "Could not switch. Check the code and connection. Your current pairing is unchanged.", 400)
			return
		}
	} else if config.ChangeHosted(input.NodeID, nil) != nil {
		http.Error(w, "Could not disconnect this PC. Refresh the console.", 409)
		return
	}
	s.onActivated()
	w.WriteHeader(http.StatusNoContent)
}
