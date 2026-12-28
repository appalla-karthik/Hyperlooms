package nativegpu

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func drivers() map[string]runner {
	if !Supported() {
		return nil
	}
	return map[string]runner{"metal": metal}
}

const msl = `#include <metal_stdlib>
using namespace metal;
kernel void classify(device const uint* v [[buffer(0)]],device uint* out [[buffer(1)]],uint i [[thread_position_in_grid]]){
 uint s=0;
 for(uint j=0;j<35;j++)s+=v[(10+i/10)*35+j]^v[(i%10)*35+j];
 out[i]=s;
}`

func metal(v []uint32, count int, pin string) (answer, error) {
	framework, e := purego.Dlopen("/System/Library/Frameworks/Metal.framework/Metal", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if e != nil {
		return answer{}, unavailable
	}
	var get func() objc.ID
	purego.RegisterLibFunc(&get, framework, "MTLCreateSystemDefaultDevice")
	sel := objc.RegisterName
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	d := get()
	if d == 0 {
		return answer{}, unavailable
	}
	name := objc.Send[string](d.Send(sel("name")), sel("UTF8String"))
	os := objc.ID(objc.GetClass("NSProcessInfo")).Send(sel("processInfo")).Send(sel("operatingSystemVersionString"))
	dev := device{name, objc.Send[string](os, sel("UTF8String")), "metal", fmt.Sprint(d.Send(sel("registryID")))}
	if !dev.allowed(pin) {
		return answer{}, unavailable
	}
	str := func(s string) objc.ID {
		return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), s)
	}
	lib := d.Send(sel("newLibraryWithSource:options:error:"), str(msl), 0, 0)
	f := lib.Send(sel("newFunctionWithName:"), str("classify"))
	if f == 0 {
		return answer{}, unavailable
	}
	pipeline := d.Send(sel("newComputePipelineStateWithFunction:error:"), f, 0)
	q := d.Send(sel("newCommandQueue"))
	cmd := q.Send(sel("commandBuffer"))
	enc := cmd.Send(sel("computeCommandEncoder"))
	a := d.Send(sel("newBufferWithBytes:length:options:"), &v[0], len(v)*4, 0)
	runtime.KeepAlive(v)
	b := d.Send(sel("newBufferWithLength:options:"), count*4, 0)
	if pipeline == 0 || enc == 0 || a == 0 || b == 0 {
		return answer{}, unavailable
	}
	enc.Send(sel("setComputePipelineState:"), pipeline)
	enc.Send(sel("setBuffer:offset:atIndex:"), a, 0, 0)
	enc.Send(sel("setBuffer:offset:atIndex:"), b, 0, 1)
	type size struct{ X, Y, Z uintptr }
	enc.Send(sel("dispatchThreads:threadsPerThreadgroup:"), size{uintptr(count), 1, 1}, size{10, 1, 1})
	enc.Send(sel("endEncoding"))
	cmd.Send(sel("commit"))
	cmd.Send(sel("waitUntilCompleted"))
	if cmd.Send(sel("status")) != 4 {
		return answer{}, unavailable
	}
	ptr := objc.Send[unsafe.Pointer](b, sel("contents"))
	if ptr == nil {
		return answer{}, unavailable
	}
	scores := append([]uint32{}, unsafe.Slice((*uint32)(ptr), count)...)
	return answer{dev, scores}, nil
}
