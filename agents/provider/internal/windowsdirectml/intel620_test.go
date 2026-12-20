package windowsdirectml

import (
	"context"
	"testing"
	"time"
)

func TestIntel620RequiresHealthyMatchingWindowsAndDirectMLAdapters(t *testing.T) {
	adapters, err := parseAdapters([]byte(`[
        {"Name":"Intel(R) UHD Graphics 620","PNPDeviceID":"PCI\\VEN_8086&DEV_5917","Status":"OK"},
        {"Name":"Intel(R) HD Graphics 520","PNPDeviceID":"PCI\\VEN_8086&DEV_1916","Status":"OK"},
        {"Name":"Intel(R) UHD Graphics 620","PNPDeviceID":"PCI\\VEN_8086&DEV_0001","Status":"Error"},
        {"Name":"Intel(R) UHD Graphics 620","PNPDeviceID":"PCI\\VEN_1414&DEV_0002","Status":"OK"}
    ]`))
	if err != nil || len(adapters) != 1 || !adapters[0].SharedCandidate || adapters[0].DiscreteCandidate {
		t.Fatalf("bad detection %+v, %v", adapters, err)
	}
	const digest = "sha256:7f101f7531b1a736909b99f5aea07331e176c32ee94d4ddc98e67322d7c707bd"
	name := "Intel UHD Graphics 620"
	check := func() SetupReport {
		return checkSetupWith(context.Background(),
			func(context.Context) ([]Adapter, error) { return adapters, nil },
			func(_ context.Context, script string) (SmokeResult, error) {
				if script != intelRecipe {
					t.Fatal("wrong smoke script")
				}
				return SmokeResult{SchemaVersion: 1, Backend: "directml", VerifiedValues: 256, AdapterName: name,
					TorchVersion: "test", DirectMLVersion: "test"}, nil
			})
	}
	report := check()
	if !report.LocalGpuSmokePass || !report.SharedMemory || report.RecipeDigest != digest ||
		report.GPUUUID != adapters[0].GPUUUID || !matchesExpectedAdapter(adapters, report.GPUUUID, name) {
		t.Fatalf("incorrect Intel setup %+v", report)
	}
	name = "Intel UHD Graphics 630"
	if check().LocalGpuSmokePass {
		t.Fatal("different GPU accepted")
	}
	name = Intel620Model
	adapters = append(adapters, adapters[0])
	if check().LocalGpuSmokePass || matchesExpectedAdapter(adapters, report.GPUUUID, name) {
		t.Fatal("duplicate GPU accepted")
	}
	if _, err := ExecuteLease(context.Background(), []byte("{}"), report.GPUUUID, IntelRepository, digest, time.Minute, nil); err == nil {
		t.Fatal("Intel entered mTLS runner")
	}
	if _, err := ExecuteHostedLease(context.Background(), []byte("{}"), report.GPUUUID, IntelRepository, BuiltinDigest(), time.Minute, nil); err == nil {
		t.Fatal("wrong Intel digest accepted")
	}
}
