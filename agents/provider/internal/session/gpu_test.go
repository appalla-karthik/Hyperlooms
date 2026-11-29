package session

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func TestJetsonDiscoveryCannotInventDiscreteGPUIdentity(t *testing.T) {
	gpus, err := discoverGPUsOnPlatform(context.Background(), "linux", "arm64")
	if len(gpus) != 0 || err == nil || !strings.Contains(err.Error(), "shared system memory is not VRAM") {
		t.Fatalf("unsupported Jetson report was accepted: gpus=%v err=%v", gpus, err)
	}
}

func TestParseGPUs(t *testing.T) {
	gpus, err := parseGPUs("GPU-123, NVIDIA RTX A4000, 16376, 550.54\n", "12.4")
	if err != nil {
		t.Fatalf("parseGPUs: %v", err)
	}
	if len(gpus) != 1 || gpus[0].GetVramBytes() != 16376*1024*1024 || gpus[0].GetCudaVersion() != "12.4" {
		t.Fatalf("unexpected GPU report: %+v", gpus)
	}
}

func TestParseGPUsRejectsMalformedData(t *testing.T) {
	for _, input := range []string{"", "GPU-123, Model, nope, 550.54\n", "GPU-123, Model, 0, 550.54\n"} {
		if _, err := parseGPUs(input, "12.4"); err == nil {
			t.Fatalf("expected invalid input to fail: %q", input)
		}
	}
}

func TestWindowsRXModelMatchingRequiresSameDiscreteModel(t *testing.T) {
	if !windowsdirectml.SameRXModel("AMD Radeon(TM) RX 6500M", "AMD Radeon RX 6500M") ||
		windowsdirectml.SameRXModel("AMD Radeon RX 6500M", "AMD Radeon RX 6600M") ||
		windowsdirectml.SameRXModel("AMD Radeon Graphics", "AMD Radeon RX 6500M") {
		t.Fatal("DirectML/WMI RX model matching is unsafe")
	}
}

func TestWindowsPresenceDoesNotRequireDirectMLExecutionOptIn(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-specific presence behavior")
	}
	gpus, err := DiscoverSessionGPUs(context.Background(), config.Config{})
	if err != nil || len(gpus) != 0 {
		t.Fatalf("presence-only Windows session reported work capability: %v %v", gpus, err)
	}
}
