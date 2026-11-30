//go:build windows

package windowsdirectml

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestProcessLifetimeGuardKillsDescendantAfterOwnerExit(t *testing.T) {
	role := os.Getenv("HYPERLOOMS_TEST_JOB_ROLE")
	marker := os.Getenv("HYPERLOOMS_TEST_JOB_MARKER")
	switch role {
	case "child":
		if err := os.WriteFile(marker+".ready", []byte("ready"), 0600); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Second)
		return
	case "owner":
		if err := armProcessLifetime(); err != nil {
			t.Fatal(err)
		}
		child := exec.Command(os.Args[0], "-test.run=^TestProcessLifetimeGuardKillsDescendantAfterOwnerExit$")
		child.Env = append(os.Environ(), "HYPERLOOMS_TEST_JOB_ROLE=child")
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(marker+".pid", []byte(strconv.Itoa(child.Process.Pid)), 0600); err != nil {
			child.Process.Kill()
			t.Fatal(err)
		}
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			if _, err := os.Stat(marker + ".ready"); err == nil {
				// Deliberately bypass normal shutdown; only the OS job handle can clean up.
				os.Exit(0)
			}
			time.Sleep(25 * time.Millisecond)
		}
		child.Process.Kill()
		t.Fatal("descendant never started")
	}

	marker = filepath.Join(t.TempDir(), "descendant")
	owner := exec.Command(os.Args[0], "-test.run=^TestProcessLifetimeGuardKillsDescendantAfterOwnerExit$")
	owner.WaitDelay = 2 * time.Second
	owner.Env = append(os.Environ(), "HYPERLOOMS_TEST_JOB_ROLE=owner",
		"HYPERLOOMS_TEST_JOB_MARKER="+marker)
	output, err := owner.CombinedOutput()
	if err != nil {
		t.Fatalf("job owner did not exit cleanly: %v: %s", err, strings.TrimSpace(string(output)))
	}
	pidBytes, err := os.ReadFile(marker + ".pid")
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(pidBytes))
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE,
		false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return // The killed process object has already disappeared.
	}
	if err != nil {
		t.Fatalf("inspect descendant process %d: %v", pid, err)
	}
	defer windows.CloseHandle(handle)
	state, err := windows.WaitForSingleObject(handle, 5000)
	if err != nil {
		t.Fatal(err)
	}
	if state != windows.WAIT_OBJECT_0 {
		windows.TerminateProcess(handle, 1)
		t.Fatal(fmt.Errorf("descendant survived job-owner exit: wait state %d", state))
	}
}
