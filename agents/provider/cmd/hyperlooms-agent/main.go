package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/nativegpu"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/containerruntime"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/health"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/preflight"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/session"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/singleinstance"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

var (
	version = "development"
	commit  = "unknown"
)

func main() {
	os.Exit(run())
}

func run() int {
	if len(os.Args) == 3 && os.Args[1] == "native-gpu-worker" {
		if nativegpu.Worker(os.Args[2], os.Stdin, os.Stdout) != nil {
			return 1
		}
		return 0
	}
	if len(os.Args) == 2 && os.Args[1] == "native-gpu-check" {
		r := nativegpu.Check(context.Background())
		_ = json.NewEncoder(os.Stdout).Encode(r)
		if !r.LocalGpuSmokePass {
			return 1
		}
		return 0
	}
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Printf("hyperlooms-agent %s (%s)\n", version, commit)
		return 0
	}
	if len(os.Args) == 2 && os.Args[1] == "configure" {
		profile, err := io.ReadAll(io.LimitReader(os.Stdin, 16*1024+1))
		if err != nil {
			fmt.Fprintln(os.Stderr, "could not read connection profile")
			return 1
		}
		if err := config.InstallConnectionProfile(profile); err != nil {
			fmt.Fprintf(os.Stderr, "connection profile rejected: %v\n", err)
			return 1
		}
		fmt.Println("Connection profile installed; restart the agent to connect.")
		return 0
	}
	if len(os.Args) == 2 && os.Args[1] == "preflight" {
		report := preflight.CheckHost(context.Background())
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			fmt.Fprintf(os.Stderr, "preflight output error: %v\n", err)
			return 1
		}
		if !report.PrerequisitesObserved {
			return 1
		}
		return 0
	}
	if len(os.Args) >= 2 && os.Args[1] == "cuda-sandbox-check" {
		if len(os.Args) != 4 {
			fmt.Fprintln(os.Stderr, "usage: hyperlooms-agent cuda-sandbox-check GPU-UUID sha256:DIGEST")
			return 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
		defer cancel()
		if err := containerruntime.CheckCUDA(ctx, os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintf(os.Stderr, "CUDA sample check failed: %v\n", err)
			return 1
		}
		if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"gpu": os.Args[2], "digest": os.Args[3], "backend": "cuda", "referenceMatched": true, "epochs": 20}); err != nil {
			return 1
		}
		return 0
	}
	if len(os.Args) == 2 && os.Args[1] == "circle-sandbox-check" {
		ctx, cancel := context.WithTimeout(context.Background(), windowsdirectml.CircleSetupTimeout+3*time.Minute)
		defer cancel()
		result, err := windowsdirectml.CheckCircle(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Circle isolation check failed: %v\n", err)
			return 1
		}
		fmt.Println(string(result))
		return 0
	}
	if len(os.Args) == 2 && os.Args[1] == "directml-smoke" {
		result, err := windowsdirectml.Smoke(context.Background())
		if err != nil {
			fmt.Fprintf(os.Stderr, "DirectML smoke failed: %v\n", err)
			return 1
		}
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			fmt.Fprintf(os.Stderr, "DirectML smoke output failed: %v\n", err)
			return 1
		}
		return 0
	}
	if len(os.Args) == 2 && os.Args[1] == "directml-setup-check" {
		report := windowsdirectml.CheckSetup(context.Background())
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			fmt.Fprintf(os.Stderr, "DirectML setup-check output failed: %v\n", err)
			return 1
		}
		if !report.LocalGpuSmokePass {
			return 1
		}
		return 0
	}
	if len(os.Args) == 2 && os.Args[1] == "directml-provision" {
		ctx, cancel := context.WithTimeout(context.Background(), windowsdirectml.ProvisionTimeout)
		defer cancel()
		path, err := windowsdirectml.ProvisionRuntime(ctx, func(stage string) {
			fmt.Fprintln(os.Stderr, stage)
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "DirectML runtime setup failed: %v\n", err)
			return 1
		}
		fmt.Printf("Managed DirectML Python: %s\n", path)
		return 0
	}
	if len(os.Args) == 2 && os.Args[1] == "directml-recipe" {
		fmt.Printf("repository=%s\ndigest=%s\n", windowsdirectml.BuiltinRepository,
			windowsdirectml.BuiltinDigest())
		return 0
	}
	if len(os.Args) == 3 && os.Args[1] == "directml-run" {
		file, err := os.Open(os.Args[2])
		if err != nil {
			fmt.Fprintf(os.Stderr, "open local recipe input: %v\n", err)
			return 1
		}
		input, readErr := io.ReadAll(io.LimitReader(file, 1_048_577))
		closeErr := file.Close()
		if readErr != nil || closeErr != nil {
			fmt.Fprintf(os.Stderr, "read local recipe input: %v %v\n", readErr, closeErr)
			return 1
		}
		output, err := windowsdirectml.RunLocalApprovedRecipe(context.Background(), input)
		if err != nil {
			fmt.Fprintf(os.Stderr, "DirectML local recipe failed: %v\n", err)
			return 1
		}
		if _, err := os.Stdout.Write(output); err != nil {
			fmt.Fprintf(os.Stderr, "DirectML result output failed: %v\n", err)
			return 1
		}
		return 0
	}
	if len(os.Args) > 1 && strings.HasPrefix(os.Args[1], "directml-") {
		fmt.Fprintln(os.Stderr, "usage: hyperlooms-agent directml-provision | directml-setup-check | directml-smoke | circle-sandbox-check | directml-recipe | directml-run <local-request.json>")
		return 2
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		return 2
	}

	logger := newLogger(cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	lock, recovered, err := prepareAgent(ctx, cfg, startupServices{
		acquire: func(dir string) (io.Closer, error) { return singleinstance.Acquire(dir) },
		recover: containerruntime.RecoverOrphans,
	})
	if err != nil {
		logger.Error("provider agent startup blocked", "error", err)
		return 1
	}
	if cfg.RuntimeRecoveryEnabled {
		logger.Info("managed container startup recovery complete", "removed", recovered)
	}
	state := status.New(cfg.AgentID, version, cfg.NodeID, cfg.GrpcAddress)
	server := health.NewServer(cfg.HealthAddress, logger, state)
	server.OnShutdown(stop)
	var trials chan config.Trial
	if nativegpu.Supported() && !cfg.ExecutionEnabled && !cfg.RuntimeRecoveryEnabled {
		trials = make(chan config.Trial)
		server.EnableTrialRequests(trials)
	}
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		probeHardware(ctx, state)
	}()
	// Drain the previous session and release its lock before switching identities.
	var sessionMu sync.Mutex
	var stopSession = func() {}
	startSession := func(current config.Config, held io.Closer) {
		if !current.Hosted && current.GrpcAddress == "" {
			server.SetReady(true)
			return
		}
		sessionCtx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		stopSession = func() { cancel(); <-done }
		if current.Hosted {
			state.Configure(current.NodeID, config.HostedOrigin)
		} else {
			state.Configure(current.NodeID, current.GrpcAddress)
			if expiry, e := config.ClientCertificateExpiry(current.ClientCert); e == nil {
				state.SetCertificateExpiry(expiry)
			}
		}
		server.SetReady(false)
		go func() {
			defer close(done)
			defer func() {
				if err := held.Close(); err != nil {
					logger.Error("release session lock", "error", err)
				}
			}()
			if current.Hosted {
				enrollment.RunHosted(sessionCtx, current, server.SetReady, state, trials)
				return
			}
			session.Run(sessionCtx, current, version, logger, server.SetReady, state, trials)
		}()
	}
	startSession(cfg, lock)
	if cfg.GrpcAddress == "" {
		server.OnConnectionActivated(func() {
			sessionMu.Lock()
			defer sessionMu.Unlock()
			if ctx.Err() != nil {
				return
			}
			stopSession()
			state.ResetConnection()
			server.SetReady(false)
			current, e := config.Load()
			if e != nil {
				state.Disconnected(e)
				return
			}
			held, _, e := prepareAgent(ctx, current, startupServices{
				acquire: func(dir string) (io.Closer, error) { return singleinstance.Acquire(dir) },
				recover: containerruntime.RecoverOrphans,
			})
			if e != nil {
				state.Disconnected(e)
				return
			}
			startSession(current, held)
		})
	}

	logger.Info("provider agent foundation starting",
		"agent_id", cfg.AgentID,
		"version", version,
		"commit", commit,
		"health_address", cfg.HealthAddress,
		"phase", "phase-one-agent-session")

	serveErr := server.Run(ctx)
	stop()
	sessionMu.Lock()
	stopSession()
	sessionMu.Unlock()
	workers.Wait()
	if serveErr != nil {
		logger.Error("provider agent stopped unexpectedly", "error", serveErr)
		return 1
	}

	logger.Info("provider agent stopped cleanly", "agent_id", cfg.AgentID)
	return 0
}

type startupServices struct {
	acquire func(string) (io.Closer, error)
	recover func(context.Context, string) (int, error)
}

func prepareAgent(ctx context.Context, cfg config.Config, services startupServices) (io.Closer, int, error) {
	if cfg.GrpcAddress == "" && !cfg.Hosted {
		return nil, 0, nil
	}
	lock, err := services.acquire(cfg.StateDir)
	if err != nil {
		return nil, 0, fmt.Errorf("single-instance state lock: %w", err)
	}
	if !cfg.RuntimeRecoveryEnabled {
		return lock, 0, nil
	}
	count, err := services.recover(ctx, cfg.NodeID)
	if err != nil {
		closeErr := lock.Close()
		if closeErr != nil {
			return nil, 0, errors.Join(fmt.Errorf("container recovery: %w", err),
				fmt.Errorf("release lock: %w", closeErr))
		}
		return nil, 0, fmt.Errorf("container recovery: %w", err)
	}
	return lock, count, nil
}

func probeHardware(ctx context.Context, state *status.Store) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if runtime.GOOS == "windows" {
			gpus, err := windowsdirectml.Discover(ctx)
			if err != nil {
				state.ExperimentalHardwareFailed(err)
			} else {
				state.ReportExperimentalGPUs(gpus)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			continue
		}
		gpus, err := session.DiscoverGPUs(ctx)
		if err != nil {
			state.HardwareFailed(err)
		} else {
			state.ReportGPUs(session.StatusGPUs(gpus))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func newLogger(levelName string) *slog.Logger {
	var level slog.Level
	if err := level.UnmarshalText([]byte(levelName)); err != nil {
		level = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
}
