package nativegpu

import (
	"fmt"
	"runtime"
)

// HIPRTC compiles only the embedded kernel for the current AMD device.
// No compiler command line, user code, headers or disk inputs.
const hipSource = `
extern "C" {
 __device__ unsigned pixels[2590];
 __device__ unsigned scores[640];
 __global__ void classify(){
   unsigned i=blockIdx.x*10+threadIdx.x, total=0;
   for(unsigned j=0;j<35;j++) total+=pixels[(10+i/10)*35+j]^pixels[(i%10)*35+j];
   scores[i]=total;
 }
}`

func hip(v []uint32, count int, pin string) (answer, error) {
	var initGPU func(uint32) int32
	var version, num func(*int32) int32
	var set func(int32) int32
	var name func(*byte, int32, int32) int32
	var program func(*uintptr, string, string, int32, uintptr, uintptr) int32
	var compile func(uintptr, int32, uintptr) int32
	var length func(uintptr, *uintptr) int32
	var code func(uintptr, *byte) int32
	var load func(*uintptr, *byte) int32
	var global func(*uintptr, *uintptr, uintptr, string) int32
	var fn func(*uintptr, uintptr, string) int32
	var write func(uintptr, *uint32, uintptr, int32) int32
	var read func(*uint32, uintptr, uintptr, int32) int32
	var launch func(uintptr, uint32, uint32, uint32, uint32, uint32, uint32, uint32, uintptr, uintptr, uintptr) int32
	if !bind("hip", map[string]any{"hipInit": &initGPU, "hipRuntimeGetVersion": &version,
		"hipGetDeviceCount": &num, "hipSetDevice": &set, "hipDeviceGetName": &name, "hipModuleLoadData": &load,
		"hipModuleGetFunction": &fn, "hipModuleGetGlobal": &global, "hipMemcpy": &write, "hipModuleLaunchKernel": &launch}) ||
		!bind("hip", map[string]any{"hipMemcpy": &read}) ||
		!bind("hiprtc", map[string]any{"hiprtcCreateProgram": &program, "hiprtcCompileProgram": &compile,
			"hiprtcGetCodeSize": &length, "hiprtcGetCode": &code}) {
		return answer{}, unavailable
	}
	var n, ver int32
	if initGPU(0) != 0 || version(&ver) != 0 || num(&n) != 0 {
		return answer{}, unavailable
	}
	for i := int32(0); i < min(n, 16); i++ {
		var desc [256]byte
		var prog, size, mod, k, a, b, al, bl uintptr
		if set(i) != 0 || name(&desc[0], 256, i) != 0 {
			continue
		}
		dev := device{ctext(desc[:]), fmt.Sprint(ver), "hip", fmt.Sprint(i)}
		if !dev.allowed(pin) || program(&prog, hipSource, "digits.hip", 0, 0, 0) != 0 ||
			compile(prog, 0, 0) != 0 || length(prog, &size) != 0 || size == 0 || size > 16777216 {
			continue
		}
		binary := make([]byte, size)
		if code(prog, &binary[0]) != 0 || load(&mod, &binary[0]) != 0 {
			continue
		}
		out := make([]uint32, count)
		if global(&a, &al, mod, "pixels") != 0 || global(&b, &bl, mod, "scores") != 0 || al < uintptr(len(v)*4) || bl < uintptr(count*4) ||
			fn(&k, mod, "classify") != 0 || write(a, &v[0], uintptr(len(v)*4), 1) != 0 ||
			launch(k, uint32(count/10), 1, 1, 10, 1, 1, 0, 0, 0, 0) != 0 || read(&out[0], b, uintptr(count*4), 2) != 0 {
			continue
		}
		runtime.KeepAlive(binary)
		return answer{dev, out}, nil
	}
	return answer{}, unavailable
}
