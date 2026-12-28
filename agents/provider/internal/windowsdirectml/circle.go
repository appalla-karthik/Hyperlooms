package windowsdirectml

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/qualification"
)

const CircleSample = qualification.Sample

// Staging thousands of files can take minutes on a low-memory PC. This
// budget is inside the existing consent deadline and precedes any offer.
const CircleSetupTimeout = 9 * time.Minute

type CircleWorker struct {
	Run   func(context.Context, []byte, string, string, string, time.Duration, func(context.Context) error) ([]byte, error)
	Close func() error
}

type circleInvoke func(context.Context, string, []byte) ([]byte, error)

// CheckCircle runs only the public four-row fixture. It neither connects
// to the control plane nor reads the provider's identity or credentials.
func CheckCircle(ctx context.Context) (result []byte, err error) {
	adapters, err := Discover(ctx)
	if err != nil {
		return nil, err
	}
	var selected *Adapter
	for i := range adapters {
		a := &adapters[i]
		if a.DiscreteCandidate || (selected == nil && a.SharedCandidate) {
			selected = a
		}
	}
	if selected == nil {
		return nil, errors.New("no eligible Radeon RX or Intel UHD 620 adapter")
	}
	setup, done := context.WithTimeout(ctx, CircleSetupTimeout)
	worker, err := PrepareCircle(setup, selected.Name, selected.GPUUUID)
	done()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, worker.Close()) }()
	repo := BuiltinRepository
	if selected.SharedCandidate {
		repo = IntelRepository
	}
	return worker.Run(ctx, []byte(CircleSample), selected.GPUUUID, repo, TrialDigest(selected.Name), 165*time.Second, func(ctx context.Context) error { return ctx.Err() })
}

// Check the adapter inside the boundary before offering and again at pickup.
func newCircleWorker(ctx context.Context, model, gpu, repository string, invoke circleInvoke, cleanup func() error) (*CircleWorker, error) {
	check := func(ctx context.Context) error {
		adapters, err := Discover(ctx)
		if err != nil {
			return err
		}
		output, err := invoke(ctx, "--smoke", nil)
		if err != nil {
			return err
		}
		smoke, err := parseSmoke(output)
		if err != nil || !matchesExpectedAdapter(adapters, gpu, smoke.AdapterName) {
			return errors.New("isolated GPU check failed")
		}
		return nil
	}
	// The first import starts from a cold copy and shares the setup deadline.
	// The second check is inside the much shorter, already matched lease.
	if err := check(ctx); err != nil {
		return nil, err
	}
	// A tensor smoke alone cannot establish that this particular recipe runs.
	// Rehearse only the public fixture before advertising any capacity.
	probe, err := invoke(ctx, "--run", []byte(CircleSample))
	if err != nil {
		return nil, err
	}
	if err := qualification.Check(probe, "directml"); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	worker := &CircleWorker{Close: cleanup}
	var consumed atomic.Bool
	worker.Run = func(ctx context.Context, input []byte, expected, repo, digest string, limit time.Duration, started func(context.Context) error) ([]byte, error) {
		part := qualification.Part(input)
		if expected != gpu || repository != repo || digest != TrialDigest(model) || part == 0 || (repo != BuiltinRepository && part != 2) || limit <= 0 || limit > 3*time.Minute || started == nil {
			return nil, errors.New("invalid isolated sample")
		}
		if !consumed.CompareAndSwap(false, true) {
			return nil, errors.New("isolated worker already used")
		}
		ctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		recheck, done := context.WithTimeout(ctx, time.Minute)
		err := check(recheck)
		done()
		if err != nil {
			return nil, err
		}
		if err := started(ctx); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result, err := invoke(ctx, "--run", input)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		if err = qualification.CheckPart(result, "directml", part); err != nil {
			return nil, err
		}
		return result, nil
	}
	return worker, nil
}
