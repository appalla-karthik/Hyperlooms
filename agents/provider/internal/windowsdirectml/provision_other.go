//go:build !windows

package windowsdirectml

import (
	"errors"
	"os/exec"
)

func availableDiskBytes(string) (uint64, error) {
	return 0, errors.New("Windows disk check is unavailable")
}

func hideProvisionWindow(*exec.Cmd) {}
