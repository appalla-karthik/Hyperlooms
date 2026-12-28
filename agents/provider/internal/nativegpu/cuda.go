//go:build windows || linux

package nativegpu

import "fmt"

// Driver JIT, no toolkit. Launch exactly one block of ten threads per image.
// PTX 6.0 / sm_50 includes the original Nano's Maxwell generation.
const ptx = `.version 6.0
.target sm_50
.address_size 64
.visible .global .align 4 .u32 pixels[2590];
.visible .global .align 4 .u32 scores[640];
.visible .entry classify() {
 .reg .b32 %r<12>;
 .reg .b64 %rd<6>;
 .reg .pred %p;
 mov.u32 %r1, %ctaid.x;
 mov.u32 %r2, %tid.x;
 mad.lo.u32 %r3, %r1, 10, %r2;
 mad.lo.u32 %r4, %r1, 140, 1400;
 mul.lo.u32 %r5, %r2, 140;
 mov.u64 %rd1, pixels;
 mov.u64 %rd2, scores;
 mov.u32 %r6, 0;
 mov.u32 %r7, 0;
again:
 cvt.u64.u32 %rd3, %r4;
 cvt.u64.u32 %rd4, %r5;
 add.u64 %rd3, %rd1, %rd3;
 add.u64 %rd4, %rd1, %rd4;
 ld.global.u32 %r8, [%rd3];
 ld.global.u32 %r9, [%rd4];
 xor.b32 %r10, %r8, %r9;
 add.u32 %r7, %r7, %r10;
 add.u32 %r4, %r4, 4;
 add.u32 %r5, %r5, 4;
 add.u32 %r6, %r6, 1;
 setp.lt.u32 %p, %r6, 35;
 @%p bra again;
 mul.wide.u32 %rd5, %r3, 4;
 add.u64 %rd5, %rd2, %rd5;
 st.global.u32 [%rd5], %r7;
 ret;
}`

func cuda(v []uint32, count int, pin string) (answer, error) {
	var initGPU func(uint32) int32
	var version, num func(*int32) int32
	var get func(*int32, int32) int32
	var name func(*byte, int32, int32) int32
	var create func(*uintptr, uint32, int32) int32
	var load func(*uintptr, string) int32
	var global func(*uintptr, *uintptr, uintptr, string) int32
	var fn func(*uintptr, uintptr, string) int32
	var write func(uintptr, *uint32, uintptr) int32
	var read func(*uint32, uintptr, uintptr) int32
	var launch func(uintptr, uint32, uint32, uint32, uint32, uint32, uint32, uint32, uintptr, uintptr, uintptr) int32
	if !bind("nvcuda", map[string]any{
		"cuInit": &initGPU, "cuDriverGetVersion": &version, "cuDeviceGetCount": &num, "cuDeviceGet": &get,
		"cuDeviceGetName": &name, "cuCtxCreate_v2": &create, "cuModuleLoadData": &load,
		"cuModuleGetFunction": &fn, "cuModuleGetGlobal_v2": &global, "cuMemcpyHtoD_v2": &write,
		"cuMemcpyDtoH_v2": &read, "cuLaunchKernel": &launch}) {
		return answer{}, unavailable
	}
	var uuid func(*byte, int32) int32
	haveUUID := bind("nvcuda", map[string]any{"cuDeviceGetUuid": &uuid})
	var n, ver int32
	if initGPU(0) != 0 || version(&ver) != 0 || num(&n) != 0 {
		return answer{}, unavailable
	}
	for i := int32(0); i < min(n, 16); i++ {
		var id int32
		var desc [256]byte
		var ctx, mod, k, a, b, al, bl uintptr
		out := make([]uint32, count)
		if get(&id, i) != 0 || name(&desc[0], 256, id) != 0 {
			continue
		}
		dev := device{ctext(desc[:]), fmt.Sprint(ver), "cuda", fmt.Sprint(id)}
		var hardware [16]byte
		if haveUUID && uuid(&hardware[0], id) == 0 && hardware != [16]byte{} {
			dev.ID = fmt.Sprintf("%x", hardware)
		}
		if !dev.allowed(pin) || create(&ctx, 0, id) != 0 || load(&mod, ptx) != 0 ||
			global(&a, &al, mod, "pixels") != 0 || global(&b, &bl, mod, "scores") != 0 || al < uintptr(len(v)*4) || bl < uintptr(count*4) ||
			fn(&k, mod, "classify") != 0 || write(a, &v[0], uintptr(len(v)*4)) != 0 ||
			launch(k, uint32(count/10), 1, 1, 10, 1, 1, 0, 0, 0, 0) != 0 || read(&out[0], b, uintptr(count*4)) != 0 {
			continue
		}
		return answer{dev, out}, nil
	}
	return answer{}, unavailable
}
