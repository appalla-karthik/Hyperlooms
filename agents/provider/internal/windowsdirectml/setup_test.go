package windowsdirectml

import (
	"context"
	"errors"
	"testing"
)

func TestSetupRecommendsRuntimeBeforePythonIsAvailable(t *testing.T) {
	intel := Adapter{Name: Intel620Model, SharedCandidate: true}
	radeon := Adapter{Name: "AMD Radeon RX 6500M", DiscreteCandidate: true}
	for _, tc := range []struct {
		adapters       []Adapter
		target, recipe string
	}{
		{[]Adapter{intel}, "Intel UHD 620", intelRecipe},
		{[]Adapter{intel, radeon}, "Radeon RX", approvedRecipe},
		{[]Adapter{{Name: "Unsupported"}}, "", ""},
	} {
		report := checkSetupWith(context.Background(), func(context.Context) ([]Adapter, error) {
			return tc.adapters, nil
		}, func(_ context.Context, script string) (SmokeResult, error) {
			if tc.recipe == "" || script != tc.recipe {
				t.Fatal("unexpected GPU recipe")
			}
			return SmokeResult{}, errRuntimeRequired
		})
		if report.RuntimeTarget != tc.target || report.RuntimeRequired != (tc.target != "") ||
			report.LocalGpuSmokePass || report.GPUUUID != "" || report.RecipeDigest != "" {
			t.Fatalf("incorrect pre-install state: %+v", report)
		}
	}
}

func TestSetupCheckRequiresSuccessfulSmokeOnMatchingDiscreteAdapter(t *testing.T) {
	adapters := []Adapter{
		{Name: "AMD Radeon(TM) Graphics"},
		{Name: "AMD Radeon(TM) RX 6500M", GPUUUID: "GPU-test", DiscreteCandidate: true},
	}
	discover := func(context.Context) ([]Adapter, error) { return adapters, nil }
	smoke := func(context.Context, string) (SmokeResult, error) {
		return SmokeResult{SchemaVersion: 1, Backend: "directml",
			AdapterName: "AMD Radeon RX 6500M", VerifiedValues: 256,
			TorchVersion: "test", DirectMLVersion: "test"}, nil
	}
	report := checkSetupWith(context.Background(), discover, smoke)
	if !report.LocalGpuSmokePass || report.GPUUUID != "GPU-test" || len(report.Checks) != 3 {
		t.Fatalf("unexpected passing setup report: %+v", report)
	}

	smoke = func(context.Context, string) (SmokeResult, error) {
		return SmokeResult{AdapterName: "AMD Radeon RX 6600M"}, nil
	}
	if checkSetupWith(context.Background(), discover, smoke).LocalGpuSmokePass {
		t.Fatal("accepted smoke on a different adapter")
	}
	smoke = func(context.Context, string) (SmokeResult, error) {
		return SmokeResult{}, errors.New("runtime unavailable")
	}
	if checkSetupWith(context.Background(), discover, smoke).LocalGpuSmokePass {
		t.Fatal("accepted failed smoke")
	}
	smoke = func(context.Context, string) (SmokeResult, error) {
		return SmokeResult{SchemaVersion: 1, Backend: "directml",
			AdapterName: "AMD Radeon RX 6500M", VerifiedValues: 256,
			TorchVersion: "test", DirectMLVersion: "test"}, nil
	}
	duplicate := append(adapters, Adapter{Name: "AMD Radeon RX 6500M", DiscreteCandidate: true})
	if checkSetupWith(context.Background(),
		func(context.Context) ([]Adapter, error) { return duplicate, nil }, smoke).LocalGpuSmokePass {
		t.Fatal("accepted ambiguous duplicate discrete adapters")
	}
}

func TestSetupCheckDoesNotSmokeWithoutDiscreteCandidate(t *testing.T) {
	called := false
	report := checkSetupWith(context.Background(),
		func(context.Context) ([]Adapter, error) { return []Adapter{{Name: "AMD Radeon Graphics"}}, nil },
		func(context.Context, string) (SmokeResult, error) { called = true; return SmokeResult{}, nil })
	if called || report.LocalGpuSmokePass || len(report.Checks) != 1 {
		t.Fatalf("unexpected setup report %+v; smoke called=%v", report, called)
	}
}
