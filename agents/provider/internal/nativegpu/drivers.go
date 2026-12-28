//go:build linux || windows

package nativegpu

import (
	"bytes"
	"github.com/ebitengine/purego"
	"runtime"
)

func drivers() map[string]runner {
	if !Supported() {
		return nil
	}
	if runtime.GOARCH == "arm64" {
		return map[string]runner{"cuda": cuda}
	}
	m := map[string]runner{"cuda": cuda, "opencl": opencl}
	extras(m)
	return m
}

func bind(lib string, functions map[string]any) bool {
	for n, f := range functions {
		ptr := symbol(lib, n)
		if ptr == 0 {
			return false
		}
		purego.RegisterFunc(f, ptr)
	}
	return true
}

func ctext(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// OpenCL 1.2. Only CL_DEVICE_TYPE_GPU devices with a working compiler are used.
func opencl(v []uint32, count int, pin string) (answer, error) {
	var platforms func(uint32, *uintptr, *uint32) int32
	var devices func(uintptr, uint64, uint32, *uintptr, *uint32) int32
	var info func(uintptr, uint32, uintptr, *byte, uintptr) int32
	var context func(uintptr, uint32, *uintptr, uintptr, uintptr, *int32) uintptr
	var queue func(uintptr, uintptr, uint64, *int32) uintptr
	var program func(uintptr, uint32, **byte, uintptr, *int32) uintptr
	var build func(uintptr, uint32, *uintptr, uintptr, uintptr, uintptr) int32
	var kernel func(uintptr, string, *int32) uintptr
	var buffer func(uintptr, uint64, uintptr, *uint32, *int32) uintptr
	var arg func(uintptr, uint32, uintptr, *uintptr) int32
	var launch func(uintptr, uintptr, uint32, uintptr, *uintptr, uintptr, uint32, uintptr, uintptr) int32
	var read func(uintptr, uintptr, uint32, uintptr, uintptr, *uint32, uint32, uintptr, uintptr) int32
	if !bind("OpenCL", map[string]any{
		"clGetPlatformIDs": &platforms, "clGetDeviceIDs": &devices, "clGetDeviceInfo": &info,
		"clCreateContext": &context, "clCreateCommandQueue": &queue, "clCreateProgramWithSource": &program,
		"clBuildProgram": &build, "clCreateKernel": &kernel, "clCreateBuffer": &buffer, "clSetKernelArg": &arg,
		"clEnqueueNDRangeKernel": &launch, "clEnqueueReadBuffer": &read}) {
		return answer{}, unavailable
	}
	var ps [16]uintptr
	var np uint32
	if platforms(16, &ps[0], &np) != 0 {
		return answer{}, unavailable
	}
	for pi, p := range ps[:min(np, 16)] {
		var ids [16]uintptr
		var n uint32
		if devices(p, 4, 16, &ids[0], &n) != 0 {
			continue
		}
		for i, id := range ids[:min(n, 16)] {
			text := func(field uint32) string {
				var b [512]byte
				if info(id, field, 512, &b[0], 0) != 0 {
					return ""
				}
				return ctext(b[:])
			}
			dev := device{text(0x102b), text(0x102d), "opencl", text(0x102c) + string(rune(65+pi)) + string(rune(65+i))}
			var uuid [16]byte
			if info(id, 0x106a, 16, &uuid[0], 0) == 0 && uuid != [16]byte{} {
				dev.ID = string(uuid[:])
			}
			if !dev.allowed(pin) {
				continue
			}
			var err int32
			c := context(0, 1, &id, 0, 0, &err)
			if c == 0 || err != 0 {
				continue
			}
			q := queue(c, id, 0, &err)
			if q == 0 || err != 0 {
				continue
			}
			source := []byte("__kernel void classify(__global const uint* v,__global uint* out){uint i=get_global_id(0),s=0;for(uint j=0;j<35;j++)s+=v[(10+i/10)*35+j]^v[(i%10)*35+j];out[i]=s;}\x00")
			first := &source[0]
			prog := program(c, 1, &first, 0, &err)
			runtime.KeepAlive(source)
			if prog == 0 || err != 0 || build(prog, 1, &id, 0, 0, 0) != 0 {
				continue
			}
			k := kernel(prog, "classify", &err)
			if k == 0 || err != 0 {
				continue
			}
			// COPY_HOST_PTR copies synchronously. The short-lived worker owns all handles.
			a := buffer(c, 36, uintptr(len(v)*4), &v[0], &err)
			if a == 0 || err != 0 {
				continue
			}
			size := uintptr(count)
			b := buffer(c, 2, size*4, nil, &err)
			if b == 0 || err != 0 {
				continue
			}
			out := make([]uint32, count)
			if arg(k, 0, 8, &a) != 0 || arg(k, 1, 8, &b) != 0 || launch(q, k, 1, 0, &size, 0, 0, 0, 0) != 0 || read(q, b, 1, 0, size*4, &out[0], 0, 0, 0) != 0 {
				continue
			}
			return answer{dev, out}, nil
		}
	}
	return answer{}, unavailable
}
