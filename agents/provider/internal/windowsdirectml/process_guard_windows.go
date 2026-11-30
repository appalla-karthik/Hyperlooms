//go:build windows

package windowsdirectml

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var processLifetime struct {
	sync.Once
	err error
	// The non-inheritable handle intentionally stays open until this agent exits.
	// Closing it kills the agent and every process it placed in this job.
	handle windows.Handle
}

// armProcessLifetime places this agent in a non-breakaway Windows Job Object
// before any DirectML Python process is started. Child processes inherit job
// membership, so an abrupt agent exit closes the last job handle and kills them.
// It is a lifecycle guard, not an isolation boundary for untrusted workloads.
func armProcessLifetime() error {
	processLifetime.Do(func() {
		job, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			processLifetime.err = fmt.Errorf("create job object: %w", err)
			return
		}
		var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
		if err == nil {
			err = windows.AssignProcessToJobObject(job, windows.CurrentProcess())
		}
		if err != nil {
			windows.CloseHandle(job)
			processLifetime.err = fmt.Errorf("configure or join job object: %w", err)
			return
		}
		processLifetime.handle = job
	})
	return processLifetime.err
}
