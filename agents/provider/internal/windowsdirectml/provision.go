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
	finalPython := filepath.Join(final, "python", "python.exe")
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
	free, err := availableDiskBytes(root)
	if err != nil || free < minimumFreeBytes {
		return "", errors.New("at least 2 GiB of free space is required for the private DirectML runtime")
	}
	temporary, err := os.MkdirTemp(root, ".directml-install-*")
	if err != nil {
		return "", fmt.Errorf("create temporary runtime: %w", err)
	}
	defer os.RemoveAll(temporary) // Only the exact app-created temporary directory.
	progressStep(progress, "Downloading and checking private Python 3.11 (24 MiB)")
	if err := installPython(ctx, temporary); err != nil {
		return "", fmt.Errorf("prepare private Python: %w", err)
	}
	python := filepath.Join(temporary, "python", "python.exe")
	lockFile := filepath.Join(temporary, "requirements.lock")
	if err := os.WriteFile(lockFile, []byte(managedRuntimeLock), 0600); err != nil {
		return "", fmt.Errorf("write pinned runtime manifest: %w", err)
	}
	progressStep(progress, "Downloading and verifying pinned PyTorch wheels")
	if err := runProvisionCommand(ctx, "install pinned DirectML dependencies", python, "-I", "-m", "pip", "--isolated",
		"install", "--no-compile", "--no-warn-script-location", "--require-hashes", "--only-binary=:all:", "--no-input", "--no-cache-dir",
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
	progressStep(progress, "Private DirectML runtime installed")
	return finalPython, nil
}

func managedRuntimeDirectory() string {
	digest := sha256.Sum256([]byte(pythonSHA256 + managedRuntimeLock))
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
	expected := filepath.Join(filepath.Dir(preference), "runtimes", managedRuntimeDirectory(), "python", "python.exe")
	if !strings.EqualFold(filepath.Clean(selected), expected) {
		return "", nil
	}
	return selected, nil
}

func verifyRuntime(ctx context.Context, python string) error {
	if err := validatePythonPath(python); err != nil {
		return err
	}
	return runProvisionCommand(ctx, "verify pinned DirectML imports", python, "-I", "-c",
		"import sys, torch, torch_directml, numpy; assert sys.version_info[:3] == (3, 11, 18) and sys.maxsize > 2**32; from importlib.metadata import version; assert version('torch') == '2.4.1' and version('torch-directml') == '0.2.5.dev240914' and version('numpy') == '1.26.4'")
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
	var diagnostic cappedBuffer
	command.Stderr = &diagnostic
	if err := runGuardedCommand(ctx, command); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Keep package-manager output, local paths and proxy URLs private.
		switch detail := diagnostic.String(); {
		case strings.Contains(detail, "MemoryError"), strings.Contains(detail, "WinError 1455"),
			strings.Contains(detail, "WinError 8]"):
			return fmt.Errorf("%s ran out of memory. Close unused apps and retry setup", label)
		case strings.Contains(detail, "No space left"), strings.Contains(detail, "WinError 112"):
			return fmt.Errorf("%s ran out of disk space. Free space on the Windows drive and retry", label)
		case strings.Contains(detail, "DO NOT MATCH THE HASHES"):
			return errors.New("runtime package checksum mismatch. Installation stopped")
		case strings.Contains(detail, "ConnectionError"), strings.Contains(detail, "Timeout"),
			strings.Contains(detail, "Retrying"):
			return errors.New("runtime download failed. Check your connection to PyPI and retry")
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
		if strings.HasPrefix(upper, "PIP_") || strings.HasPrefix(upper, "PYTHON") || upper == "VIRTUAL_ENV" || upper == "CONDA_PREFIX" {
			continue
		}
		result = append(result, entry)
	}
	return append(result, "PYTHONNOUSERSITE=1", "PYTHONSAFEPATH=1", "PIP_CONFIG_FILE="+os.DevNull)
}

// ProvisionTimeout bounds network transfer and installation on a single host.
const ProvisionTimeout = 20 * time.Minute
