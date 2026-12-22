//go:build !windows

package windowsdirectml

import (
	"context"
	"errors"
)

func PrepareCircle(context.Context, string, string) (*CircleWorker, error) {
	return nil, errors.New("Circle AppContainer requires Windows x64")
}
