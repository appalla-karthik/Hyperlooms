//go:build !windows

package windowsdirectml

import "errors"

func armProcessLifetime() error {
	return errors.New("Windows Job Objects are unavailable on this host")
}
