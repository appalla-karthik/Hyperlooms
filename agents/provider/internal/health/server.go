package health

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

const shutdownTimeout = 5 * time.Second

type Server struct {
	address           string
	logger            *slog.Logger
	ready             atomic.Bool
	state             *status.Store
	setupBusy         atomic.Bool
	pairingBusy       atomic.Bool
	setupOpMu         sync.Mutex
	setupMu           sync.RWMutex
	setupResult       *windowsdirectml.SetupReport
	setupGeneration   uint64
	checkedAt         time.Time
	registration      *enrollment.Registration
	checkSetup        func(context.Context) windowsdirectml.SetupReport
	provisionBusy     atomic.Bool
	provisionMu       sync.RWMutex
	provisionWorkers  sync.WaitGroup
	provisionState    runtimeInstallState
	provisionRuntime  func(context.Context, func(string)) (string, error)
	runtimeSupported  bool
	runContext        context.Context
	createIdentity    func(string) (enrollment.Request, error)
	importSigned      func(enrollment.Activation) (config.ConnectionFile, error)
	onActivated       func()
	onShutdown        func()
	shutdownRequested atomic.Bool
	trials            chan<- config.Trial
	trialUntil        atomic.Int64
	trialMu           sync.Mutex
	trialID           string
	trialCancel       context.CancelFunc
	trialStopping     bool
	trialAccepted     bool
	trialPauseID      string
}

type response struct {
	Status string `json:"status"`
	Phase  string `json:"phase"`
}

func NewServer(address string, logger *slog.Logger, shared ...*status.Store) *Server {
	state := status.New("local-agent", "development", "", "")
	if len(shared) != 0 && shared[0] != nil {
		state = shared[0]
	}
	installState := runtimeInstallState{State: "not_started", Detail: "Managed runtime setup has not started."}
	if path, err := windowsdirectml.SelectedManagedRuntime(); err == nil && path != "" {
		installState = runtimeInstallState{State: "selected",
			Detail:     "Managed runtime is selected on this PC. Run the local GPU check to verify compute.",
			PythonPath: path}
	}
	return &Server{address: address, logger: logger, state: state,
		checkSetup:       windowsdirectml.CheckSetup,
		provisionRuntime: windowsdirectml.ProvisionRuntime,
		provisionState:   installState,
		runtimeSupported: runtime.GOOS == "windows" && runtime.GOARCH == "amd64",
		runContext:       context.Background(),
		createIdentity: func(nodeID string) (enrollment.Request, error) {
			root, err := enrollment.DefaultRoot()
			if err != nil {
				return enrollment.Request{}, err
			}
			return enrollment.EnsureRequest(root, nodeID)
		},
		importSigned: func(input enrollment.Activation) (config.ConnectionFile, error) {
			root, err := enrollment.DefaultRoot()
			if err != nil {
				return config.ConnectionFile{}, err
			}
			return enrollment.ImportSigned(root, input)
		}}
}

func (s *Server) OnConnectionActivated(callback func()) {
	s.onActivated = callback
}

func (s *Server) OnShutdown(callback func()) {
	s.onShutdown = callback
}

func (s *Server) SetReady(ready bool) {
	s.ready.Store(ready)
	s.state.SetReady(ready)
}

func (s *Server) Run(ctx context.Context) error {
	runCtx, cancelRuntime := context.WithCancel(ctx)
	defer func() {
		cancelRuntime()
		s.provisionWorkers.Wait()
	}()
	s.provisionMu.Lock()
	s.runContext = runCtx
	s.provisionMu.Unlock()
	httpServer := &http.Server{
		Addr:              s.address,
		Handler:           s.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      90 * time.Second, // bounded local DirectML setup smoke
		IdleTimeout:       30 * time.Second,
	}

	result := make(chan error, 1)
	go func() {
		s.logger.Info("agent health server listening", "address", s.address)
		result <- httpServer.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		cancelRuntime()
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(shutdownContext); err != nil {
			return err
		}
		return nil
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func (s *Server) live(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("X-Hyperlooms-Agent", "provider-v1")
	writeJSON(writer, http.StatusOK, response{Status: "UP", Phase: "FOUNDATION"})
}

func (s *Server) readiness(writer http.ResponseWriter, _ *http.Request) {
	if !s.ready.Load() {
		writeJSON(writer, http.StatusServiceUnavailable, response{Status: "NOT_READY", Phase: "FOUNDATION"})
		return
	}
	writeJSON(writer, http.StatusOK, response{Status: "READY", Phase: "FOUNDATION"})
}

func writeJSON(writer http.ResponseWriter, status int, payload response) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
