package windowsdirectml

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed requirements-windows-py311.lock
var managedRuntimeLock string

const minimumFreeBytes = 2 * 1024 * 1024 * 1024

// ProvisionRuntime installs a fixed, hash-locked DirectML Python environment
// for the private Windows lane. It never enrolls the node or enables jobs.
// The caller owns the cancellation context and must not start concurrent runs.
func ProvisionRuntime(ctx context.Context, progress func(string)) (string, error) {
	return provisionRuntimeWith(ctx, progress, Discover)
}

func provisionRuntimeWith(ctx context.Context, progress func(string),
	discover func(context.Context) ([]Adapter, error)) (string, error) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return "", errors.New("managed DirectML runtime requires native Windows x64")
	}
	if _, overridden := os.LookupEnv("HYPERLOOMS_DIRECTML_PYTHON"); overridden {
		return "", errors.New("remove the explicit Python override before installing a managed runtime")
	}
	preference, err := preferenceFile()
	if err != nil {
		return "", err
	}
	root := filepath.Join(filepath.Dir(preference), "runtimes")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", fmt.Errorf("create private runtime directory: %w", err)
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("managed runtime directory is not a real directory")
	}
	final := filepath.Join(root, managedRuntimeDirectory())
	finalPython := filepath.Join(final, "Scripts", "python.exe")
	if _, err := os.Lstat(final); err == nil {
		progressStep(progress, "Checking existing managed runtime")
		if err := verifyRuntime(ctx, finalPython); err != nil {
			return "", errors.New("existing managed runtime is invalid; it was preserved for inspection")
		}
		if err := SavePythonSelection(finalPython); err != nil {
			return "", err
		}
		return finalPython, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("inspect managed runtime: %w", err)
	}
	progressStep(progress, "Checking local DirectML hardware")
	adapters, err := discover(ctx)
	if err != nil {
		return "", fmt.Errorf("read local DirectML adapters: %w", err)
	}
	compatibleCandidate := false
	for _, adapter := range adapters {
		compatibleCandidate = compatibleCandidate || adapter.DiscreteCandidate || adapter.SharedCandidate
	}
	if !compatibleCandidate {
		return "", errors.New("no discrete AMD RX or Intel UHD 620 candidate was found; no runtime was downloaded")
	}
	progressStep(progress, "Checking Python 3.11 x64 and disk space")
	basePython, baseArgs, err := findPython311(ctx)
	if err != nil {
		return "", err
	}
	free, err := availableDiskBytes(root)
	if err != nil || free < minimumFreeBytes {
		return "", errors.New("at least 2 GiB of free space is required for the private DirectML runtime")
	}
	temporary, err := os.MkdirTemp(root, ".directml-install-*")
	if err != nil {
		return "", fmt.Errorf("create temporary runtime: %w", err)
	}
	defer os.RemoveAll(temporary) // Only the exact app-created temporary directory.
	progressStep(progress, "Creating isolated Python environment")
	venvArgs := append(append([]string{}, baseArgs...), "-m", "venv", temporary)
	if err := runProvisionCommand(ctx, "create Python environment", basePython, venvArgs...); err != nil {
		return "", err
	}
	python := filepath.Join(temporary, "Scripts", "python.exe")
	lockFile := filepath.Join(temporary, "requirements.lock")
	if err := os.WriteFile(lockFile, []byte(managedRuntimeLock), 0600); err != nil {
		return "", fmt.Errorf("write pinned runtime manifest: %w", err)
	}
	progressStep(progress, "Downloading and verifying pinned PyTorch wheels")
	if err := runProvisionCommand(ctx, "install pinned DirectML dependencies", python, "-m", "pip", "--isolated",
		"install", "--require-hashes", "--only-binary=:all:", "--no-input", "--no-cache-dir",
		"--disable-pip-version-check", "--index-url", "https://pypi.org/simple", "-r", lockFile); err != nil {
		return "", err
	}
	if err := os.Remove(lockFile); err != nil {
		return "", fmt.Errorf("remove install manifest: %w", err)
	}
	progressStep(progress, "Verifying installed PyTorch runtime")
	if err := verifyRuntime(ctx, python); err != nil {
		return "", err
	}
	if err := os.Rename(temporary, final); err != nil {
		return "", fmt.Errorf("publish managed runtime: %w", err)
	}
	if err := verifyRuntime(ctx, finalPython); err != nil {
		return "", fmt.Errorf("verify published managed runtime: %w", err)
	}
	if err := SavePythonSelection(finalPython); err != nil {
		return "", err
	}
	progressStep(progress, "Runtime installed; run the local GPU check")
	return finalPython, nil
}

func findPython311(ctx context.Context) (string, []string, error) {
	probe := "import sys; assert sys.version_info[:2] == (3, 11) and sys.maxsize > 2**32"
	for _, candidate := range []struct {
		binary string
		prefix []string
	}{
		{binary: "py.exe", prefix: []string{"-3.11"}},
		{binary: "python.exe"},
	} {
		args := append(append([]string{}, candidate.prefix...), "-c", probe)
		if runProvisionCommand(ctx, "Python 3.11 check", candidate.binary, args...) == nil {
			return candidate.binary, candidate.prefix, nil
		}
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
	}
	return "", nil, errors.New("Python 3.11 x64 is required before runtime setup")
}

func managedRuntimeDirectory() string {
	digest := sha256.Sum256([]byte(managedRuntimeLock))
	return "directml-py311-" + hex.EncodeToString(digest[:6])
}

// SelectedManagedRuntime reports only the app-owned, pinned runtime currently
// selected on this PC. It does not establish that a GPU smoke test passed.
func SelectedManagedRuntime() (string, error) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return "", nil
	}
	if _, overridden := os.LookupEnv("HYPERLOOMS_DIRECTML_PYTHON"); overridden {
		return "", nil
	}
	preference, err := preferenceFile()
	if err != nil {
		return "", err
	}
	selected, err := readPythonSelection(preference)
	if err != nil || selected == "" {
		return "", err
	}
	expected := filepath.Join(filepath.Dir(preference), "runtimes", managedRuntimeDirectory(), "Scripts", "python.exe")
	if !strings.EqualFold(filepath.Clean(selected), expected) {
		return "", nil
	}
	return selected, nil
}

func verifyRuntime(ctx context.Context, python string) error {
	if err := validatePythonPath(python); err != nil {
		return err
	}
	return runProvisionCommand(ctx, "verify pinned DirectML imports", python, "-c",
		"import torch, torch_directml, numpy; from importlib.metadata import version; assert version('torch') == '2.4.1' and version('torch-directml') == '0.2.5.dev240914' and version('numpy') == '1.26.4'")
}

func progressStep(report func(string), detail string) {
	if report != nil {
		report(detail)
	}
}

func runProvisionCommand(ctx context.Context, label, binary string, args ...string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := armProcessLifetime(); err != nil {
		return fmt.Errorf("Windows process lifetime guard unavailable: %w", err)
	}
	command := exec.Command(binary, args...)
	command.WaitDelay = 3 * time.Second
	hideProvisionWindow(command)
	command.Env = sanitizedRuntimeEnv(os.Environ())
	command.Stdout = nil
	command.Stderr = nil
	if err := runGuardedCommand(ctx, command); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s failed: %w", label, err)
	}
	return nil
}

func sanitizedRuntimeEnv(inherited []string) []string {
	result := make([]string, 0, len(inherited)+2)
	for _, entry := range inherited {
		name, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "PIP_") || strings.HasPrefix(upper, "PYTHON") {
			continue
		}
		result = append(result, entry)
	}
	return append(result, "PYTHONNOUSERSITE=1", "PYTHONSAFEPATH=1")
}

// ProvisionTimeout bounds network transfer and installation on a single host.
const ProvisionTimeout = 20 * time.Minute
