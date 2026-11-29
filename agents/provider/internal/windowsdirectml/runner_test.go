package windowsdirectml

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestLocalRunnerRejectsInvalidArtifacts(t *testing.T) {
	valid := `{"schemaVersion":1,"device":"directml","epochs":2,"weights":[1.5],"bias":0,"meanSquaredError":0.1}`
	if err := validateRecipeResult([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		strings.Replace(valid, "directml", "cuda", 1),
		strings.Replace(valid, `"weights":[1.5]`, `"weights":[]`, 1),
		strings.Replace(valid, `"meanSquaredError":0.1`, `"meanSquaredError":-1`, 1),
		valid + valid,
		strings.Replace(valid, `"bias":0`, `"bias":0,"unknown":1`, 1),
	} {
		if err := validateRecipeResult([]byte(invalid)); err == nil {
			t.Fatalf("accepted invalid DirectML result: %s", invalid)
		}
	}
}

func TestLocalRunnerRejectsEmptyOrOversizedInputBeforeStartingPython(t *testing.T) {
	for _, input := range [][]byte{nil, make([]byte, maxArtifactBytes+1)} {
		if _, err := RunLocalApprovedRecipe(context.Background(), input); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
}

func TestRemoteRunnerRejectsUnpinnedRecipeBeforeStartingPython(t *testing.T) {
	if len(BuiltinDigest()) != 71 || !strings.HasPrefix(BuiltinDigest(), "sha256:") {
		t.Fatalf("invalid embedded recipe digest: %s", BuiltinDigest())
	}
	if _, err := ExecuteLease(context.Background(), []byte(`{}`), "GPU-test", BuiltinRepository,
		"sha256:"+strings.Repeat("0", 64), time.Minute, nil); err == nil {
		t.Fatal("accepted a remote command with a different recipe digest")
	}
}

func TestExpectedAdapterMustMatchLeasedWindowsGPU(t *testing.T) {
	adapters := []Adapter{{Name: "AMD Radeon(TM) RX 6500M", GPUUUID: "GPU-one", DiscreteCandidate: true}}
	if !matchesExpectedAdapter(adapters, "GPU-one", "AMD Radeon RX 6500M") ||
		matchesExpectedAdapter(adapters, "GPU-two", "AMD Radeon RX 6500M") ||
		matchesExpectedAdapter(adapters, "GPU-one", "AMD Radeon RX 6600M") {
		t.Fatal("DirectML runner accepted a different leased GPU")
	}
}
