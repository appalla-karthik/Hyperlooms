package session

import (
	"context"
	"encoding/csv"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	agentv1 "github.com/appalla-karthik/Hyperlooms/agents/provider/gen/hyperlooms/agent/v1"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

var cudaVersion = regexp.MustCompile(`CUDA Version:\s*([0-9.]+)`)

// DiscoverGPUs reads local NVIDIA driver output. These are unverified claims.
func DiscoverGPUs(ctx context.Context) ([]*agentv1.GpuCapability, error) {
	return discoverGPUsOnPlatform(ctx, runtime.GOOS, runtime.GOARCH)
}

// DiscoverSessionGPUs is opt-in on Windows. A manual memory claim is still
// unverified until an operator approves the exact report and enables the node.
func DiscoverSessionGPUs(ctx context.Context, cfg config.Config) ([]*agentv1.GpuCapability, error) {
	if runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
		// Jetson may prove device presence, but its shared-memory GPU is not
		// a schedulable discrete NVIDIA capability in this protocol yet.
		return nil, nil
	}
	if runtime.GOOS != "windows" {
		gpus, err := DiscoverGPUs(ctx)
		if err != nil && !cfg.ExecutionEnabled {
			// Hardware diagnostics remain visible in the local console. A
			// missing driver must not prevent an authenticated, offline node
			// from appearing in its owner's dashboard.
			return nil, nil
		}
		return gpus, err
	}
	if !cfg.WindowsDirectMLExecutionEnabled {
		return nil, nil // Presence only; never invent an execution-qualified GPU.
	}
	adapters, err := windowsdirectml.Discover(ctx)
	if err != nil {
		return nil, err
	}
	smoke, err := windowsdirectml.Smoke(ctx)
	if err != nil {
		return nil, fmt.Errorf("DirectML provider smoke: %w", err)
	}
	var candidate *windowsdirectml.Adapter
	for index := range adapters {
		adapter := &adapters[index]
		if !adapter.DiscreteCandidate || !windowsdirectml.SameRXModel(adapter.Name, smoke.AdapterName) {
			continue
		}
		if candidate != nil {
			return nil, fmt.Errorf("more than one matching discrete AMD adapter")
		}
		candidate = adapter
	}
	if candidate == nil || cfg.WindowsAMDVRAMBytes == 0 {
		return nil, fmt.Errorf("no uniquely matched AMD DirectML adapter or memory claim")
	}
	return []*agentv1.GpuCapability{{
		GpuUuid: candidate.GPUUUID, Model: candidate.Name,
		VramBytes: cfg.WindowsAMDVRAMBytes, DriverVersion: candidate.DriverVersion,
		ExecutionBackend: agentv1.ExecutionBackend_EXECUTION_BACKEND_WINDOWS_DIRECTML,
		RuntimeVersion:   smoke.DirectMLVersion,
	}}, nil
}

func discoverGPUsOnPlatform(ctx context.Context, hostOS, hostArch string) ([]*agentv1.GpuCapability, error) {
	if hostOS == "linux" && hostArch == "arm64" {
		return nil, fmt.Errorf("ARM64/Jetson GPU reporting is not yet supported: shared system memory is not VRAM and no discrete GPU UUID is available; use preflight for local diagnostics")
	}
	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	info, err := exec.CommandContext(probeCtx, "nvidia-smi").Output()
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi unavailable: %w", err)
	}
	match := cudaVersion.FindStringSubmatch(string(info))
	if len(match) != 2 {
		return nil, fmt.Errorf("nvidia-smi did not report a CUDA version")
	}
	data, err := exec.CommandContext(probeCtx, "nvidia-smi", "--query-gpu=uuid,name,memory.total,driver_version", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil, fmt.Errorf("nvidia-smi GPU query failed: %w", err)
	}
	return parseGPUs(string(data), match[1])
}

func parseGPUs(data, cuda string) ([]*agentv1.GpuCapability, error) {
	records, err := csv.NewReader(strings.NewReader(data)).ReadAll()
	if err != nil || len(records) == 0 || len(records) > 16 {
		return nil, fmt.Errorf("expected 1-16 NVIDIA GPU records")
	}
	gpus := make([]*agentv1.GpuCapability, 0, len(records))
	for _, row := range records {
		if len(row) != 4 {
			return nil, fmt.Errorf("unexpected NVIDIA GPU query fields")
		}
		uuid, model, memoryMiB, driver := strings.TrimSpace(row[0]), strings.TrimSpace(row[1]), strings.TrimSpace(row[2]), strings.TrimSpace(row[3])
		mib, err := strconv.ParseUint(memoryMiB, 10, 64)
		if err != nil || mib == 0 || mib > ^uint64(0)/(1024*1024) {
			return nil, fmt.Errorf("invalid NVIDIA GPU memory capacity")
		}
		if uuid == "" || model == "" || driver == "" || cuda == "" {
			return nil, fmt.Errorf("incomplete NVIDIA GPU capability")
		}
		gpus = append(gpus, &agentv1.GpuCapability{
			GpuUuid: uuid, Model: model, VramBytes: mib * 1024 * 1024,
			DriverVersion: driver, CudaVersion: cuda,
		})
	}
	return gpus, nil
}
