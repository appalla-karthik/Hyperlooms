//go:build !windows && !linux && !darwin

package nativegpu

func drivers() map[string]runner { return nil }
