package status

import (
	"errors"
	"testing"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

func TestConnectionAndGPUState(t *testing.T) {
	store := New("provider-1", "test", "node-1", "control.example:9090")
	if got := store.Get(); got.Connection != "connecting" || got.Ready {
		t.Fatalf("unexpected initial state: %+v", got)
	}
	store.ReportGPUs([]GPU{{UUID: "GPU-1", Model: "Example", VRAMBytes: 8589934592}})
	store.Connected()
	store.Heartbeat()
	got := store.Get()
	if got.Connection != "connected" || !got.Ready || got.LastConnected == nil || got.LastHeartbeat == nil || len(got.GPUs) != 1 {
		t.Fatalf("unexpected connected state: %+v", got)
	}
	got.GPUs[0].Model = "mutated"
	if store.Get().GPUs[0].Model != "Example" {
		t.Fatal("snapshot exposed mutable store state")
	}
	store.HardwareFailed(errors.New("nvidia-smi unavailable"))
	if hardware := store.Get(); hardware.HardwareError == "" || len(hardware.GPUs) != 0 {
		t.Fatalf("unexpected hardware failure state: %+v", hardware)
	}
	store.ReportGPUs([]GPU{{UUID: "GPU-1", Model: "Example"}})
	if store.Get().HardwareError != "" {
		t.Fatal("hardware recovery retained stale error")
	}
	if len(store.Get().Events) == 0 {
		t.Fatal("connection and hardware transitions did not create local events")
	}
	store.Disconnected(errors.New("connection unavailable"))
	got = store.Get()
	if got.Connection != "disconnected" || got.Ready || got.LastError != "connection unavailable" {
		t.Fatalf("unexpected disconnected state: %+v", got)
	}
	store.Connecting()
	store.Connected()
	if store.Get().LastError != "" {
		t.Fatal("recovered connection retained stale error")
	}
}

func TestExperimentalHardwareIsNotSchedulableAndSnapshotIsCopied(t *testing.T) {
	store := New("provider-1", "test", "", "")
	adapters := []windowsdirectml.Adapter{{Name: "AMD Radeon(TM) RX 6500M", DiscreteCandidate: true}}
	store.ReportExperimentalGPUs(adapters)
	adapters[0].Name = "changed"
	got := store.Get()
	if len(got.ExperimentalGPUs) != 1 || got.ExperimentalGPUs[0].Name != "AMD Radeon(TM) RX 6500M" || len(got.GPUs) != 0 {
		t.Fatalf("experimental inventory leaked into qualified GPUs: %+v", got)
	}
	got.ExperimentalGPUs[0].Name = "changed again"
	if store.Get().ExperimentalGPUs[0].Name != "AMD Radeon(TM) RX 6500M" {
		t.Fatal("snapshot exposed mutable experimental inventory")
	}
	store.ExperimentalHardwareFailed(errors.New("CIM unavailable"))
	if got := store.Get(); len(got.ExperimentalGPUs) != 0 || got.HardwareError == "" {
		t.Fatalf("experimental discovery failure did not clear inventory: %+v", got)
	}
}

func TestConfiguredDeviceDoesNotClaimAuthenticatedConnection(t *testing.T) {
	store := New("provider-1", "test", "", "")
	store.Configure("cafe0000-0000-4000-8000-000000000001", "192.168.1.10:9090")
	got := store.Get()
	if got.Connection != "connecting" || got.Ready || got.LastConnected != nil ||
		got.NodeID == "" || got.ControlPlane != "192.168.1.10:9090" {
		t.Fatalf("configured device claimed online status: %+v", got)
	}
}

func TestCertificateExpiryIsLocalEvidenceNotConnection(t *testing.T) {
	store := New("provider-1", "test", "node-1", "192.168.1.10:9090")
	expiresAt := time.Now().Add(12 * time.Hour).UTC()
	store.SetCertificateExpiry(expiresAt)
	got := store.Get()
	if got.CertificateExpiresAt == nil || !got.CertificateExpiresAt.Equal(expiresAt) ||
		got.Connection != "connecting" || got.Ready || len(got.Events) != 1 {
		t.Fatalf("certificate expiry claimed connection or was not visible: %+v", got)
	}
	*got.CertificateExpiresAt = got.CertificateExpiresAt.Add(24 * time.Hour)
	if !store.Get().CertificateExpiresAt.Equal(expiresAt) {
		t.Fatal("snapshot exposed mutable certificate expiry")
	}
}
