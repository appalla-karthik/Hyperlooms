//go:build windows && amd64

package windowsdirectml

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestSandboxJobCPUCap(t *testing.T) {
	job, err := newSandboxJob()
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(job)
	var got cpuRateLimit
	if err := windows.QueryInformationJobObject(job, windows.JobObjectCpuRateControlInformation, uintptr(unsafe.Pointer(&got)), uint32(unsafe.Sizeof(got)), nil); err != nil {
		t.Fatal(err)
	}
	if got.Flags&cpuEnableHardCap != cpuEnableHardCap || got.Rate != 5000 {
		t.Fatalf("unexpected job CPU policy: %+v", got)
	}
}

func TestCancelDuringStaging(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	src := strings.NewReader("abcd")
	reader := stagingReader{ctx, src}
	if _, err := io.CopyN(io.Discard, reader, 2); err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := io.CopyN(io.Discard, reader, 2); !errors.Is(err, context.Canceled) || src.Len() != 2 {
		t.Fatal("continued staging after cancellation")
	}
}

func TestCircleRestrictedWorker(t *testing.T) {
	if len(os.Args) < 4 || os.Args[2] != "circle-test" {
		return
	}
	if os.Args[3] == "block" {
		time.Sleep(30 * time.Second)
		os.Exit(9)
	}
	if os.Args[3] == "oversize" {
		os.Stdout.WriteString(strings.Repeat("x", 20000))
		os.Exit(0)
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil || string(data) != "ping" || os.Getenv("HL_CANARY") != "" {
		os.Exit(2)
	}
	if _, err = os.ReadFile(os.Args[3]); !errors.Is(err, os.ErrPermission) {
		os.Exit(3)
	}
	if err = os.WriteFile("forbidden", data, 0600); !errors.Is(err, os.ErrPermission) {
		os.Exit(4)
	}
	// Exercise the real job and AppContainer policy against local test fixtures.
	// No external address or installed application is involved.
	if child := exec.Command(os.Args[0], "-test.run=^$"); child.Start() == nil {
		_ = child.Wait()
		os.Exit(5)
	}
	if conn, err := net.DialTimeout("tcp4", os.Args[4], 3*time.Second); err == nil {
		conn.Close()
		os.Exit(6)
	} else if !errors.Is(err, windows.WSAEACCES) && !errors.Is(err, os.ErrPermission) &&
		!errors.Is(err, windows.WSAETIMEDOUT) && !errors.Is(err, os.ErrDeadlineExceeded) {
		os.Stdout.WriteString(err.Error())
		os.Exit(0) // Parent rejects any output other than "isolated".
	}
	os.Stdout.WriteString("isolated")
	os.Exit(0)
}

func TestCircleBoxBoundary(t *testing.T) {
	t.Setenv("HL_CANARY", "must not be inherited")
	src := t.TempDir()
	canary := filepath.Join(t.TempDir(), "canary")
	if err := os.WriteFile(canary, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(src, "probe.exe"), bin, 0700); err != nil {
		t.Fatal(err)
	}
	b, err := newCircleBox()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := b.close(); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(b.root); !os.IsNotExist(err) {
			t.Error("staging directory not removed")
		}
	}()
	if err = b.stage(t.Context(), src); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()
	control, err := net.DialTimeout("tcp4", addr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	control.Close()
	probe := func(mode string, d time.Duration) ([]byte, error) {
		ctx, cancel := context.WithTimeout(t.Context(), d)
		defer cancel()
		return b.invoke(ctx, []string{filepath.Join(b.root, "probe.exe"), "-test.run=^TestCircleRestrictedWorker$", "circle-test", mode, addr}, []byte("ping"))
	}
	if out, err := probe(canary, 30*time.Second); err != nil || string(out) != "isolated" {
		t.Fatalf("probe %q: %v", out, err)
	}
	if _, err := probe("oversize", 30*time.Second); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("oversized output accepted")
	}
	if _, err := probe("block", 500*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}

// Explicit opt-in for a checksum-pinned download into a test directory.
// Exercises Python startup and the actual input/output pipes without a GPU.
func TestCirclePythonBoundary(t *testing.T) {
	if os.Getenv("HYPERLOOMS_TEST_CIRCLE_PYTHON") != "1" {
		t.Skip("requires the pinned Python download")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	source := t.TempDir()
	if err := installPython(ctx, source); err != nil {
		t.Fatal(err)
	}
	box, err := newCircleBox()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := box.close(); err != nil {
			t.Error(err)
		}
	}()
	if err := box.stage(ctx, filepath.Join(source, "python")); err != nil {
		t.Fatal(err)
	}
	script := `import json, sys
data = json.load(sys.stdin)
assert sys.flags.isolated and sys.dont_write_bytecode
assert data['targets'] == [2, 4, 6, 8]
print('ok')`
	output, err := box.invoke(ctx, []string{filepath.Join(box.root, "python.exe"), "-I", "-B", "-c", script}, []byte(CircleSample))
	if err != nil || strings.TrimSpace(string(output)) != "ok" {
		t.Fatalf("Python boundary: %q %v", output, err)
	}
}

// Use the same pinned install as the provisioning test. No hardware is
// advertised or enrolled. Importing the GPU libraries does not qualify a GPU.
func TestCircleManagedImports(t *testing.T) {
	if os.Getenv("HYPERLOOMS_TEST_CIRCLE_IMPORTS") != "1" {
		t.Skip("requires a disposable managed PyTorch install")
	}
	ctx, cancel := context.WithTimeout(t.Context(), ProvisionTimeout)
	defer cancel()
	source := t.TempDir()
	var python string
	t.Run("provision", func(t *testing.T) {
		t.Setenv("LOCALAPPDATA", source)
		var err error
		python, err = provisionRuntimeWith(ctx, func(detail string) { t.Log(detail) }, func(context.Context) ([]Adapter, error) {
			return []Adapter{{Name: Intel620Model, SharedCandidate: true}}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
	if t.Failed() {
		return
	}
	box, err := newCircleBox()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := box.close(); err != nil {
			t.Error(err)
		}
	}()
	setup, done := context.WithTimeout(ctx, CircleSetupTimeout)
	defer done()
	start := time.Now()
	if err := box.stage(setup, filepath.Dir(python)); err != nil {
		t.Fatal(err)
	}
	t.Log("Staged runtime in", time.Since(start))
	script := `import sys, traceback
try:
    import torch, torch_directml, numpy
    assert torch.tensor([2., 4.]).sum().item() == 6.
    print("ok")
except Exception:
    traceback.print_exc(file=sys.stdout)`
	cold := time.Now()
	args := []string{filepath.Join(box.root, "python.exe"), "-I", "-B", "-c", script}
	output, err := box.invoke(setup, args, nil)
	if err != nil || strings.TrimSpace(string(output)) != "ok" {
		t.Fatalf("isolated runtime imports: %q %v", output, err)
	}
	t.Log("Cold imports in", time.Since(cold))
	warm := time.Now()
	recheck, stop := context.WithTimeout(ctx, time.Minute)
	defer stop()
	output, err = box.invoke(recheck, args, nil)
	if err != nil || strings.TrimSpace(string(output)) != "ok" {
		t.Fatalf("isolated runtime recheck: %q %v", output, err)
	}
	t.Log("Warm imports in", time.Since(warm))
}
