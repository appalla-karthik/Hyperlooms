package containerruntime

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/qualification"
)

const localSocket = "unix:///var/run/docker.sock"
const linearRecipe = "ghcr.io/appalla-karthik/hyperlooms-linear-regression-v1"

type runFunc func(context.Context, Spec) (Result, error)

// Run the public fixture in its own disposable container before exposing the
// real input. Never share an authorization callback or workspace with the probe.
func qualify(ctx context.Context, s Spec, verify func(context.Context, string) error, run runFunc) error {
	repo, _, ok := imageParts(s.Image)
	if !ok || repo != linearRecipe {
		return fmt.Errorf("no qualification fixture for this image repository")
	}
	if err := verify(ctx, s.Image); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.InputJSON = []byte(qualification.Sample)
	s.OnStarted = nil
	s.MaxRuntime = min(s.MaxRuntime, 90*time.Second)
	result, err := run(ctx, s)
	if err != nil {
		return fmt.Errorf("GPU qualification failed: %w", err)
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("GPU qualification exited with status %d", result.ExitCode)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return qualification.Check(result.OutputJSON, "cuda")
}

func runQualified(ctx context.Context, s Spec, verify func(context.Context, string) error, run runFunc) (Result, error) {
	if s.OnStarted == nil {
		return Result{}, fmt.Errorf("missing workload start authorization")
	}
	if err := qualify(ctx, s, verify, run); err != nil {
		return Result{}, err
	}
	return run(ctx, s)
}

// CheckCUDA is a local-only rehearsal. Synthetic labels are outside an
// enrolled machine's namespace and cannot advance a real server lease.
func CheckCUDA(ctx context.Context, gpu, digest string) error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return fmt.Errorf("CUDA qualification requires linux/amd64")
	}
	const probe = "00000000-0000-4000-8000-000000000000"
	s := Spec{NodeID: probe, LeaseID: probe, GPUUUID: gpu, Image: linearRecipe + "@" + digest, MemoryBytes: 2 << 30, MaxRuntime: 90 * time.Second, LeaseExpiresAt: time.Now().Add(150 * time.Second)}
	if err := validate(s); err != nil {
		return err
	}
	return qualify(ctx, s, verifyImage, runContainer)
}
