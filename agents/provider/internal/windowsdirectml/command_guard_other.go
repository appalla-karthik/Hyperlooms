//go:build !windows

package windowsdirectml

import (
	"context"
	"errors"
	"os/exec"
)

func runGuardedCommand(context.Context, *exec.Cmd) error {
	return errors.New("DirectML command guard requires Windows")
}
