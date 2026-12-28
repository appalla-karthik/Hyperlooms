package nativegpu

import "golang.org/x/sys/windows"

func extras(map[string]runner) {}

func symbol(library, name string) uintptr {
	dll := windows.NewLazySystemDLL(library + ".dll")
	proc := dll.NewProc(name)
	if proc.Find() != nil {
		return 0
	}
	return proc.Addr()
}
