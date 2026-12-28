package nativegpu

import "github.com/ebitengine/purego"

func symbol(library, name string) uintptr {
	if library == "hip" || library == "hiprtc" {
		base := "libamdhip64.so"
		if library == "hiprtc" {
			base = "libhiprtc.so"
		}
		for _, suffix := range []string{"", ".7", ".6", ".5"} {
			h, e := purego.Dlopen("/opt/rocm/lib/"+base+suffix, purego.RTLD_NOW|purego.RTLD_LOCAL)
			if e == nil {
				p, _ := purego.Dlsym(h, name)
				return p
			}
		}
		return 0
	}
	path := "libOpenCL.so.1"
	if library == "nvcuda" {
		path = "libcuda.so.1"
	}
	h, e := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if e != nil {
		return 0
	}
	p, _ := purego.Dlsym(h, name)
	return p
}

func extras(m map[string]runner) { m["hip"] = hip }
