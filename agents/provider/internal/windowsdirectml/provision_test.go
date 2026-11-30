package windowsdirectml

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestManagedRuntimeLockIsCompleteAndHashPinned(t *testing.T) {
	packages := map[string]bool{}
	for _, raw := range strings.Split(managedRuntimeLock, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, " --hash=sha256:")
		if len(parts) != 2 || len(parts[1]) != 64 || !strings.Contains(parts[0], "==") {
			t.Fatalf("managed runtime dependency is not pinned: %q", line)
		}
		for _, char := range parts[1] {
			if !strings.ContainsRune("0123456789abcdef", char) {
				t.Fatalf("invalid SHA-256 in lock: %q", line)
			}
		}
		name := strings.SplitN(parts[0], "==", 2)[0]
		if packages[name] {
			t.Fatalf("duplicate package %q", name)
		}
		packages[name] = true
	}
	if len(packages) != 13 || !packages["torch-directml"] || !packages["torch"] || !packages["numpy"] {
		t.Fatalf("unexpected managed dependency set: %v", packages)
	}
}

func TestManagedRuntimeIsNotProvisionedOnOtherPlatforms(t *testing.T) {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		t.Skip("Windows provisioning is exercised through the explicit private-preview setup")
	}
	if _, err := ProvisionRuntime(context.Background(), nil); err == nil {
		t.Fatal("non-Windows host was allowed to provision DirectML")
	}
}

func TestManagedRuntimeDoesNotInheritPythonOrPipOverrides(t *testing.T) {
	got := sanitizedRuntimeEnv([]string{
		"Path=C:\\Windows", "PYTHONPATH=C:\\foreign", "pythonhome=C:\\foreign",
		"PIP_INDEX_URL=https://untrusted.example", "TEMP=C:\\Temp",
	})
	joined := strings.Join(got, "\n")
	if strings.Contains(strings.ToUpper(joined), "FOREIGN") ||
		strings.Contains(joined, "untrusted.example") ||
		!strings.Contains(joined, "Path=C:\\Windows") ||
		!strings.Contains(joined, "PYTHONNOUSERSITE=1") ||
		!strings.Contains(joined, "PYTHONSAFEPATH=1") {
		t.Fatalf("unsafe inherited Python environment: %v", got)
	}
}

func TestManagedRuntimeRejectsHostWithoutAMDCandidateBeforeDownload(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows-only host check")
	}
	t.Setenv("LOCALAPPDATA", t.TempDir())
	_, err := provisionRuntimeWith(context.Background(), nil,
		func(context.Context) ([]Adapter, error) { return nil, nil })
	if err == nil || !strings.Contains(err.Error(), "no discrete AMD") {
		t.Fatalf("runtime provisioning did not reject an incompatible host: %v", err)
	}
}

func TestSelectedManagedRuntimeSurvivesAgentRestartWithoutClaimingGPU(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows-only managed runtime selection")
	}
	t.Setenv("LOCALAPPDATA", t.TempDir())
	preference, err := preferenceFile()
	if err != nil {
		t.Fatal(err)
	}
	python := filepath.Join(filepath.Dir(preference), "runtimes", managedRuntimeDirectory(), "Scripts", "python.exe")
	if err := os.MkdirAll(filepath.Dir(python), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(python, []byte("test executable placeholder"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SavePythonSelection(python); err != nil {
		t.Fatal(err)
	}
	if selected, err := SelectedManagedRuntime(); err != nil || selected != python {
		t.Fatalf("managed runtime selection lost: %q %v", selected, err)
	}
	t.Setenv("HYPERLOOMS_DIRECTML_PYTHON", python)
	if selected, err := SelectedManagedRuntime(); err != nil || selected != "" {
		t.Fatalf("explicit override was reported as managed: %q %v", selected, err)
	}
}

// Explicit CI-only download test. It skips physical GPU detection, but exercises
// the real Windows Python, hash-locked pip install, import, and idempotent reuse.
func TestManagedRuntimeProvisioningIntegration(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" ||
		os.Getenv("HYPERLOOMS_TEST_DIRECTML_RUNTIME") != "1" {
		t.Skip("explicit Windows runtime provisioning test only")
	}
	if _, override := os.LookupEnv("HYPERLOOMS_DIRECTML_PYTHON"); override {
		t.Fatal("runtime test must not inherit an explicit Python override")
	}
	t.Setenv("LOCALAPPDATA", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), ProvisionTimeout)
	defer cancel()
	fakeAMD := func(context.Context) ([]Adapter, error) {
		return []Adapter{{Name: "AMD Radeon RX test candidate", DiscreteCandidate: true}}, nil
	}
	path, err := provisionRuntimeWith(ctx, nil, fakeAMD)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyRuntime(ctx, path); err != nil {
		t.Fatal(err)
	}
	selected, err := ConfiguredPython()
	if err != nil || selected != path {
		t.Fatalf("managed runtime selection not saved: selected=%q err=%v", selected, err)
	}
	again, err := provisionRuntimeWith(ctx, nil, fakeAMD)
	if err != nil || again != path {
		t.Fatalf("managed runtime was not reused: path=%q err=%v", again, err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("LOCALAPPDATA"), "Hyperlooms", "agent.json")); !os.IsNotExist(err) {
		t.Fatal("runtime setup unexpectedly created a provider connection profile")
	}
}
