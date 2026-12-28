package health

import (
	"context"
	"embed"
	"encoding/json"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/nativegpu"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

//go:embed console.html console.css console.js dm-sans.woff2 dm-sans-LICENSE.txt
var consoleFiles embed.FS

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", s.live)
	mux.HandleFunc("GET /health/ready", s.readiness)
	mux.HandleFunc("GET /{$}", s.localOnly(s.console))
	mux.HandleFunc("GET /console.css", s.localOnly(s.consoleCSS))
	mux.HandleFunc("GET /console.js", s.localOnly(s.consoleJS))
	mux.HandleFunc("GET /dm-sans.woff2", s.localOnly(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "font/woff2")
		serveConsoleFile(w, "dm-sans.woff2")
	}))
	mux.HandleFunc("GET /dm-sans-LICENSE.txt", s.localOnly(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		serveConsoleFile(w, "dm-sans-LICENSE.txt")
	}))
	mux.HandleFunc("GET /api/status", s.localOnly(s.status))
	mux.HandleFunc("POST /api/setup/trial", s.localOnly(s.startTrial))
	mux.HandleFunc("POST /api/setup/trial/stop", s.localOnly(s.stopTrial))
	mux.HandleFunc("POST /api/setup/trial/pause", s.localOnly(s.pauseTrial))
	mux.HandleFunc("POST /api/setup/trial/resume", s.localOnly(s.resumeTrial))
	mux.HandleFunc("POST /api/agent/stop", s.localOnly(s.stopAgent))
	mux.HandleFunc("GET /api/setup/progress", s.localOnly(s.setupProgress))
	mux.HandleFunc("GET /api/setup/check", s.localOnly(s.setupCheckState))
	mux.HandleFunc("POST /api/setup/check", s.localOnly(s.setupCheck))
	mux.HandleFunc("GET /api/setup/runtime", s.localOnly(s.runtimeSelection))
	mux.HandleFunc("POST /api/setup/runtime", s.localOnly(s.saveRuntimeSelection))
	mux.HandleFunc("GET /api/setup/runtime/install", s.localOnly(s.runtimeInstallStatus))
	mux.HandleFunc("POST /api/setup/runtime/install", s.localOnly(s.startRuntimeInstall))
	mux.HandleFunc("POST /api/setup/identity", s.localOnly(s.identityRequest))
	mux.HandleFunc("POST /api/setup/workspace", s.localOnly(s.changeWorkspace))
	mux.HandleFunc("POST /api/setup/pair", s.localOnly(s.pair))
	mux.HandleFunc("POST /api/setup/register", s.localOnly(s.registerDevice))
	mux.HandleFunc("POST /api/setup/activate", s.localOnly(s.activateConnection))
	return mux
}

func (s *Server) runtimeSelection(writer http.ResponseWriter, _ *http.Request) {
	if runtime.GOOS != "windows" {
		http.Error(writer, "DirectML setup requires Windows", http.StatusNotFound)
		return
	}
	path, err := windowsdirectml.ConfiguredPython()
	if err != nil {
		http.Error(writer, err.Error(), http.StatusConflict)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(struct {
		PythonPath string `json:"pythonPath"`
	}{PythonPath: path})
}

func (s *Server) saveRuntimeSelection(writer http.ResponseWriter, request *http.Request) {
	if !sameOrigin(request) {
		http.Error(writer, "same-origin setup request required", http.StatusForbidden)
		return
	}
	if runtime.GOOS != "windows" {
		http.Error(writer, "DirectML setup requires Windows", http.StatusNotFound)
		return
	}
	s.setupOpMu.Lock()
	defer s.setupOpMu.Unlock()
	if s.trialUntil.Load() != 0 {
		http.Error(writer, "Runtime locked during a job session", http.StatusConflict)
		return
	}
	if s.provisionBusy.Load() || s.setupBusy.Load() {
		http.Error(writer, "another setup action is running", http.StatusConflict)
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 2048)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input struct {
		PythonPath string `json:"pythonPath"`
	}
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(writer, "invalid Python runtime selection", http.StatusBadRequest)
		return
	}
	if err := windowsdirectml.SavePythonSelection(input.PythonPath); err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	s.provisionMu.Lock()
	s.provisionState = runtimeInstallState{State: "not_started", Detail: "Using a manually selected Python."}
	s.provisionMu.Unlock()
	s.setupMu.Lock()
	s.setupResult = nil
	s.setupGeneration++
	s.setupMu.Unlock()
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(struct {
		PythonPath string `json:"pythonPath"`
	}{PythonPath: input.PythonPath})
}

// The console includes provider identifiers and diagnostic errors. Never serve it
// to a non-loopback peer, even if the health listener is configured on 0.0.0.0.
func (s *Server) localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		peer, _, peerErr := net.SplitHostPort(request.RemoteAddr)
		host, _, hostErr := net.SplitHostPort(request.Host)
		if hostErr != nil {
			host = request.Host
		}
		peerIP := net.ParseIP(peer)
		hostIP := net.ParseIP(strings.Trim(host, "[]"))
		if peerErr != nil || peerIP == nil || !peerIP.IsLoopback() ||
			!(strings.EqualFold(host, "localhost") || hostIP != nil && hostIP.IsLoopback()) {
			http.Error(writer, "local console only", http.StatusForbidden)
			return
		}
		writer.Header().Set("Cache-Control", "no-store")
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("X-Frame-Options", "DENY")
		next(writer, request)
	}
}

func (s *Server) console(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	serveConsoleFile(writer, "console.html")
}

func (s *Server) consoleCSS(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/css; charset=utf-8")
	serveConsoleFile(writer, "console.css")
}

func (s *Server) consoleJS(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	serveConsoleFile(writer, "console.js")
}

func (s *Server) status(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(s.consoleStatus())
}

func (s *Server) stopAgent(writer http.ResponseWriter, request *http.Request) {
	if !sameOrigin(request) || request.Header.Get("X-Hyperlooms-Action") != "stop-agent" {
		http.Error(writer, "same-origin agent action required", http.StatusForbidden)
		return
	}
	if request.ContentLength != 0 {
		http.Error(writer, "stop request must not contain a body", http.StatusBadRequest)
		return
	}
	if s.onShutdown == nil {
		http.Error(writer, "agent shutdown is unavailable", http.StatusServiceUnavailable)
		return
	}
	if s.shutdownRequested.CompareAndSwap(false, true) {
		go s.onShutdown()
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusAccepted)
	_, _ = writer.Write([]byte(`{"state":"stopping"}`))
}

func (s *Server) setupProgress(writer http.ResponseWriter, _ *http.Request) {
	s.setupMu.RLock()
	report := s.setupResult
	s.setupMu.RUnlock()
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(buildSetupProgress(s.state.Get(), report, s.setupBusy.Load() || s.provisionBusy.Load()))
}

func (s *Server) setupCheck(writer http.ResponseWriter, request *http.Request) {
	if !sameOrigin(request) {
		http.Error(writer, "same-origin setup request required", http.StatusForbidden)
		return
	}
	s.setupOpMu.Lock()
	if s.trialUntil.Load() != 0 || s.provisionBusy.Load() || !s.setupBusy.CompareAndSwap(false, true) {
		s.setupOpMu.Unlock()
		http.Error(writer, "compatibility check already running", http.StatusConflict)
		return
	}
	s.setupOpMu.Unlock()
	defer s.setupBusy.Store(false)
	s.setupMu.RLock()
	generation := s.setupGeneration
	s.setupMu.RUnlock()
	s.provisionMu.RLock()
	runContext := s.runContext
	s.provisionMu.RUnlock()
	checkContext, cancel := context.WithCancel(request.Context())
	stopForward := context.AfterFunc(runContext, cancel)
	defer func() { stopForward(); cancel() }()
	var report windowsdirectml.SetupReport
	if request.URL.Query().Get("workload") == "digits" {
		report = nativegpu.Check(checkContext)
	} else {
		report = s.checkSetup(checkContext)
	}
	if checkContext.Err() == nil {
		s.setupMu.Lock()
		if s.setupGeneration == generation {
			s.setupResult = &report
			s.checkedAt = time.Now()
		}
		s.setupMu.Unlock()
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(report)
}

func (s *Server) setupCheckState(writer http.ResponseWriter, _ *http.Request) {
	s.setupMu.RLock()
	report := s.setupResult
	s.setupMu.RUnlock()
	state := "not_run"
	if s.setupBusy.Load() {
		state = "running"
	} else if report != nil {
		state = "complete"
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(struct {
		State  string                       `json:"state"`
		Report *windowsdirectml.SetupReport `json:"report,omitempty"`
	}{State: state, Report: report})
}

func (s *Server) identityRequest(writer http.ResponseWriter, request *http.Request) {
	if !sameOrigin(request) {
		http.Error(writer, "same-origin setup request required", http.StatusForbidden)
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 1024)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input struct {
		NodeID string `json:"nodeId"`
	}
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(writer, "invalid device identity request", http.StatusBadRequest)
		return
	}
	result, err := s.createIdentity(input.NodeID)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(result)
}

func sameOrigin(request *http.Request) bool {
	return request.Header.Get("Origin") == "http://"+request.Host
}

func (s *Server) pair(writer http.ResponseWriter, request *http.Request) {
	if !sameOrigin(request) || request.Header.Get("X-Hyperlooms-Action") != "pair" {
		http.Error(writer, "same-origin pairing required", http.StatusForbidden)
		return
	}
	if runtime.GOOS != "windows" || s.onActivated == nil || s.state.Get().NodeID != "" {
		http.Error(writer, "Pairing requires an unpaired Windows agent.", http.StatusConflict)
		return
	}
	if !s.pairingBusy.CompareAndSwap(false, true) {
		http.Error(writer, "Pairing already in progress.", http.StatusConflict)
		return
	}
	defer s.pairingBusy.Store(false)
	request.Body = http.MaxBytesReader(writer, request.Body, 256)
	var input struct {
		Code string `json:"code"`
	}
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(writer, "Invalid pairing request.", http.StatusBadRequest)
		return
	}
	profile, err := enrollment.Pair(request.Context(), input.Code)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	s.connectionConfigured(writer, profile.NodeID)
}

func (s *Server) activateConnection(writer http.ResponseWriter, request *http.Request) {
	if !sameOrigin(request) {
		http.Error(writer, "same-origin setup request required", http.StatusForbidden)
		return
	}
	if !s.pairingBusy.CompareAndSwap(false, true) {
		http.Error(writer, "Pairing already in progress.", http.StatusConflict)
		return
	}
	defer s.pairingBusy.Store(false)
	request.Body = http.MaxBytesReader(writer, request.Body, 36*1024)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input enrollment.Activation
	if err := decoder.Decode(&input); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(writer, "invalid certificate import request", http.StatusBadRequest)
		return
	}
	profile, err := s.importSigned(input)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusBadRequest)
		return
	}
	s.connectionConfigured(writer, profile.NodeID)
}

func (s *Server) connectionConfigured(writer http.ResponseWriter, nodeID string) {
	if s.onActivated != nil {
		s.onActivated()
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(writer).Encode(struct {
		NodeID string `json:"nodeId"`
		State  string `json:"state"`
	}{NodeID: nodeID, State: "configured"})
}

func serveConsoleFile(writer http.ResponseWriter, name string) {
	content, err := consoleFiles.ReadFile(name)
	if err != nil {
		http.Error(writer, "console asset unavailable", http.StatusInternalServerError)
		return
	}
	_, _ = writer.Write(content)
}
