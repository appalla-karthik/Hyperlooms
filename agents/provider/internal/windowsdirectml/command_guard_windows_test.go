//go:build windows

package windowsdirectml

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestCommandGuardTerminatesDescendantsOnCancellation(t *testing.T) {
	role := os.Getenv("HYPERLOOMS_TEST_COMMAND_ROLE")
	marker := os.Getenv("HYPERLOOMS_TEST_COMMAND_MARKER")
	switch role {
	case "descendant":
		if err := os.WriteFile(marker+".ready", []byte("ready"), 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Second)
		return
	case "parent":
		child := exec.Command(os.Args[0], "-test.run=^TestCommandGuardTerminatesDescendantsOnCancellation$")
		child.Env = append(os.Environ(), "HYPERLOOMS_TEST_COMMAND_ROLE=descendant")
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(marker+".pid", []byte(strconv.Itoa(child.Process.Pid)), 0600); err != nil {
			child.Process.Kill()
			t.Fatal(err)
		}
		time.Sleep(30 * time.Second)
		return
	}

	if err := armProcessLifetime(); err != nil {
		t.Fatal(err)
	}
	marker = filepath.Join(t.TempDir(), "descendant")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	parent := exec.Command(os.Args[0], "-test.run=^TestCommandGuardTerminatesDescendantsOnCancellation$")
	parent.Env = append(os.Environ(), "HYPERLOOMS_TEST_COMMAND_ROLE=parent",
		"HYPERLOOMS_TEST_COMMAND_MARKER="+marker)
	done := make(chan error, 1)
	go func() { done <- runGuardedCommand(ctx, parent) }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(marker + ".ready"); err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if _, err := os.Stat(marker + ".ready"); err != nil {
		cancel()
		<-done
		t.Fatal("guarded descendant never started")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled command returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("guarded command did not stop after cancellation")
	}
	pidBytes, err := os.ReadFile(marker + ".pid")
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE,
		false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(handle)
	state, err := windows.WaitForSingleObject(handle, 5000)
	if err != nil {
		t.Fatal(err)
	}
	if state != windows.WAIT_OBJECT_0 {
		windows.TerminateProcess(handle, 1)
		t.Fatalf("descendant survived cancellation: wait state %d", state)
	}
}
