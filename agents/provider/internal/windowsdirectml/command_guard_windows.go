//go:build windows

package windowsdirectml

import (
	"context"
	"fmt"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// runGuardedCommand puts one Python invocation in a nested, non-breakaway job.
// Closing that job kills any descendants, both on cancellation and after the
// command returns. The agent's outer job remains the crash-lifetime fallback.
func runGuardedCommand(ctx context.Context, command *exec.Cmd) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create DirectML command job: %w", err)
	}
	defer func() {
		if job != 0 {
			windows.CloseHandle(job)
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return fmt.Errorf("configure DirectML command job: %w", err)
	}
	if err := command.Start(); err != nil {
		return err
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false, uint32(command.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, process)
		windows.CloseHandle(process)
	}
	if err != nil {
		// The process has not been admitted to the per-command job. Never let it
		// continue executing the recipe after a failed assignment.
		command.Process.Kill()
		command.Wait()
		return fmt.Errorf("assign DirectML process to command job: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	select {
	case err = <-done:
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	case <-ctx.Done():
		terminateErr := windows.TerminateJobObject(job, 1)
		// Also close the kill-on-close handle before waiting on output pipes.
		windows.CloseHandle(job)
		job = 0
		<-done
		if terminateErr != nil {
			return fmt.Errorf("terminate DirectML command job: %w", terminateErr)
		}
		return ctx.Err()
	}
}
