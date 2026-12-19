package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
		fmt.Fprintln(os.Stderr, "usage: hyperlooms-agent directml-provision | directml-setup-check | directml-smoke | directml-recipe | directml-run <local-request.json>")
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
	if lock != nil {
		defer func() {
			if err := lock.Close(); err != nil {
				logger.Error("release provider agent lock", "error", err)
			}
		}()
	}
	if cfg.RuntimeRecoveryEnabled {
		logger.Info("managed container startup recovery complete", "removed", recovered)
	}

	state := status.New(cfg.AgentID, version, cfg.NodeID, cfg.GrpcAddress)
	if cfg.ClientCert != "" {
		if expiresAt, expiryErr := config.ClientCertificateExpiry(cfg.ClientCert); expiryErr == nil {
			state.SetCertificateExpiry(expiresAt)
		} else {
			logger.Warn("client certificate expiry unavailable", "error", expiryErr)
		}
	}
	server := health.NewServer(cfg.HealthAddress, logger, state)
	server.OnShutdown(stop)
	var trials chan config.Trial
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && !cfg.ExecutionEnabled && !cfg.RuntimeRecoveryEnabled {
		trials = make(chan config.Trial)
		server.EnableTrialRequests(trials)
	}
	server.SetReady(cfg.GrpcAddress == "" && !cfg.Hosted)
	runSession := func(current config.Config) {
		if current.Hosted {
			state.Configure(current.NodeID, config.HostedOrigin)
			enrollment.RunHosted(ctx, current, server.SetReady, state, trials)
			return
		}
		session.Run(ctx, current, version, logger, server.SetReady, state, trials)
	}
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		probeHardware(ctx, state)
	}()
	if cfg.GrpcAddress != "" || cfg.Hosted {
		workers.Add(1)
		go func() {
			defer workers.Done()
			runSession(cfg)
		}()
	} else {
		activated := make(chan struct{}, 1)
		server.OnConnectionActivated(func() {
			select {
			case activated <- struct{}{}:
			default:
			}
		})
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case <-activated:
				}
				enrolled, err := config.Load()
				if err != nil {
					state.Disconnected(fmt.Errorf("read installed connection: %w", err))
					continue
				}
				if enrolled.GrpcAddress == "" && !enrolled.Hosted {
					state.Disconnected(errors.New("installed connection is incomplete"))
					continue
				}
				lock, _, err := prepareAgent(ctx, enrolled, startupServices{
					acquire: func(dir string) (io.Closer, error) { return singleinstance.Acquire(dir) },
					recover: containerruntime.RecoverOrphans,
				})
				if err != nil {
					state.Disconnected(err)
					continue
				}
				if !enrolled.Hosted {
					state.Configure(enrolled.NodeID, enrolled.GrpcAddress)
					if expiresAt, expiryErr := config.ClientCertificateExpiry(enrolled.ClientCert); expiryErr == nil {
						state.SetCertificateExpiry(expiresAt)
					} else {
						logger.Warn("client certificate expiry unavailable", "error", expiryErr)
					}
				}
				server.SetReady(false)
				runSession(enrolled)
				if lock != nil {
					if closeErr := lock.Close(); closeErr != nil {
						logger.Error("release enrolled provider lock", "error", closeErr)
					}
				}
				return
			}
		}()
	}

	logger.Info("provider agent foundation starting",
		"agent_id", cfg.AgentID,
		"version", version,
		"commit", commit,
		"health_address", cfg.HealthAddress,
		"phase", "phase-one-agent-session")

	serveErr := server.Run(ctx)
	stop()
	workers.Wait() // Keep the state lock until both background workers have exited.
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
