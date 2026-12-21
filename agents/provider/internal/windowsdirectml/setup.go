package windowsdirectml

import (
	"context"
	"errors"
	"fmt"
	"runtime"
)

// SetupReport is a local installer diagnostic, never enrollment or GPU approval.
type SetupReport struct {
	HostOS            string       `json:"hostOs"`
	HostArch          string       `json:"hostArch"`
	RuntimeRequired   bool         `json:"runtimeRequired,omitempty"`
	RuntimeTarget     string       `json:"runtimeTarget,omitempty"`
	DriverVersion     string       `json:"driverVersion,omitempty"`
	VerifiedValues    int          `json:"verifiedValues,omitempty"`
	LocalGpuSmokePass bool         `json:"localGpuSmokePass"`
	SharedMemory      bool         `json:"sharedMemory,omitempty"`
	RecipeDigest      string       `json:"recipeDigest,omitempty"`
	AdapterName       string       `json:"adapterName,omitempty"`
	GPUUUID           string       `json:"gpuUuid,omitempty"`
	TorchVersion      string       `json:"torchVersion,omitempty"`
	DirectMLVersion   string       `json:"directmlVersion,omitempty"`
	Checks            []SetupCheck `json:"checks"`
	Qualification     string       `json:"qualification"`
}

type SetupCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

var errRuntimeRequired = errors.New("set up a private DirectML runtime or select a compatible Python")

func CheckSetup(ctx context.Context) SetupReport {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return SetupReport{HostOS: runtime.GOOS, HostArch: runtime.GOARCH,
			Checks:        []SetupCheck{{Name: "host_platform", Detail: "private DirectML test requires native Windows amd64"}},
			Qualification: "Local setup check only; this host is not in the Windows DirectML test lane."}
	}
	return checkSetupWith(ctx, Discover, func(ctx context.Context, script string) (SmokeResult, error) {
		// The console starts discovery automatically. Never launch a Store
		// alias or a project's interpreter just because it is on PATH.
		path, err := ConfiguredPython()
		if err != nil {
			return SmokeResult{}, err
		}
		if path == "" {
			return SmokeResult{}, errRuntimeRequired
		}
		return smokeWith(ctx, script)
	})
}

func checkSetupWith(ctx context.Context,
	discover func(context.Context) ([]Adapter, error),
	smoke func(context.Context, string) (SmokeResult, error)) SetupReport {
	report := SetupReport{HostOS: "windows", HostArch: "amd64", Checks: []SetupCheck{},
		Qualification: "Local GPU smoke only; enrollment, operator GPU review, remote execution, isolation and recovery remain separate gates."}
	adapters, err := discover(ctx)
	if err != nil {
		report.Checks = append(report.Checks, SetupCheck{Name: "gpu_discovery", Detail: err.Error()})
		return report
	}
	var discrete, shared int
	for _, adapter := range adapters {
		if adapter.DiscreteCandidate {
			discrete++
		} else if adapter.SharedCandidate {
			shared++
		}
	}
	report.Checks = append(report.Checks, SetupCheck{Name: "gpu_discovery", Passed: discrete+shared > 0,
		Detail: fmt.Sprintf("%d Radeon RX and %d Intel UHD 620 candidate(s) found", discrete, shared)})
	if discrete+shared == 0 {
		return report
	}
	// Keep the existing Radeon path on dual-adapter laptops.
	script := approvedRecipe
	report.RuntimeTarget = "Radeon RX"
	if discrete == 0 {
		script = intelRecipe
		report.RuntimeTarget = "Intel UHD 620"
	}
	result, err := smoke(ctx, script)
	if errors.Is(err, errRuntimeRequired) {
		report.RuntimeRequired = true
		return report
	}
	if err != nil {
		report.Checks = append(report.Checks, SetupCheck{Name: "directml_smoke", Detail: err.Error()})
		return report
	}
	if result.SchemaVersion != 1 || result.Backend != "directml" ||
		result.VerifiedValues != 256 || result.AdapterName == "" ||
		result.TorchVersion == "" || result.DirectMLVersion == "" {
		report.Checks = append(report.Checks, SetupCheck{Name: "directml_smoke",
			Detail: "DirectML smoke returned an invalid result"})
		return report
	}
	var matched *Adapter
	for index := range adapters {
		adapter := &adapters[index]
		if adapter.SharedCandidate != (discrete == 0) || !adapter.matches(result.AdapterName) {
			continue
		}
		if matched != nil {
			report.Checks = append(report.Checks, SetupCheck{Name: "adapter_match",
				Detail: "DirectML result matches more than one Windows adapter"})
			return report
		}
		matched = adapter
	}
	if matched == nil {
		report.Checks = append(report.Checks, SetupCheck{Name: "adapter_match",
			Detail: "DirectML smoke did not run on a matching Windows adapter"})
		return report
	}
	report.Checks = append(report.Checks, SetupCheck{Name: "directml_smoke", Passed: true,
		Detail: "256 GPU values computed and verified"},
		SetupCheck{Name: "adapter_match", Passed: true,
			Detail: "DirectML smoke matched one Windows adapter"})
	report.LocalGpuSmokePass = true
	report.DriverVersion = matched.DriverVersion
	report.VerifiedValues = result.VerifiedValues
	report.AdapterName = matched.Name
	report.SharedMemory = matched.SharedCandidate
	report.RecipeDigest = TrialDigest(matched.Name)
	report.GPUUUID = matched.GPUUUID
	report.TorchVersion = result.TorchVersion
	report.DirectMLVersion = result.DirectMLVersion
	return report
}
