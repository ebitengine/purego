// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2023 The Ebitengine Authors

//go:build darwin || illumos || (linux && (386 || amd64 || arm || arm64 || loong64 || ppc64le || riscv64 || s390x))

package purego_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/internal/testlib"
)

// TestCallGoFromSharedLib is a test that checks for stack corruption on arm64
// when C calls Go code from a non-Go thread in a dynamically loaded share library.
func TestCallGoFromSharedLib(t *testing.T) {
	libFileName := filepath.Join(t.TempDir(), "libcbtest.so")
	t.Logf("Build %v", libFileName)

	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_test.c")); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(libFileName)

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen(%q) failed: %v", libFileName, err)
	}

	var callCallback func(p uintptr, s string) int
	purego.RegisterLibFunc(&callCallback, lib, "callCallback")

	goFunc := func(cstr *byte, n int) int {
		s := string(unsafe.Slice(cstr, n))
		t.Logf("FROM Go: %s\n", s)
		return 1
	}

	const want = 10101
	cb := purego.NewCallback(goFunc)
	for i := range 10 {
		got := callCallback(cb, "a test string")
		if got != want {
			t.Fatalf("%d: callCallback() got %v want %v", i, got, want)
		}
	}
}

func TestCallbackPreservesFloatRegisters(t *testing.T) {
	if runtime.GOARCH != "ppc64le" {
		t.Skip("callee-saved floating-point register test only applies to ppc64le")
	}

	libFileName := filepath.Join(t.TempDir(), "libcallback_fregs.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_fregs_ppc64le.S")); err != nil {
		t.Fatal(err)
	}

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}

	var check func(uintptr) uint64
	purego.RegisterLibFunc(&check, lib, "check_callback_fregs")
	data := make([]byte, 4096)
	callback := purego.NewCallback(func() {
		for range 100 {
			sha256.Sum256(data)
		}
	})

	mask := check(callback)
	for i := range 18 {
		if mask&(1<<i) != 0 {
			t.Errorf("F%d was clobbered", 14+i)
		}
	}
}

func TestCallbackPreservesVectorRegisters(t *testing.T) {
	if runtime.GOARCH != "ppc64le" {
		t.Skip("callee-saved vector register test only applies to ppc64le")
	}

	libFileName := filepath.Join(t.TempDir(), "libcallback_vregs.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_vregs_ppc64le.S")); err != nil {
		t.Fatal(err)
	}

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}

	var check func(uintptr) uint64
	purego.RegisterLibFunc(&check, lib, "check_callback_vregs")
	data := make([]byte, 4096)
	callback := purego.NewCallback(func() {
		for range 100 {
			sha256.Sum256(data)
		}
	})

	mask := check(callback)
	for i := range 12 {
		if mask&(1<<i) != 0 {
			t.Errorf("V%d was clobbered", 20+i)
		}
	}
}

func TestCallbackUsesCorrectTOC(t *testing.T) {
	if runtime.GOARCH != "ppc64le" {
		t.Skip("TOC initialization test only applies to ppc64le")
	}

	libc, err := purego.Dlopen("libc.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}

	var iterateProgramHeaders func(uintptr, unsafe.Pointer) int32
	purego.RegisterLibFunc(&iterateProgramHeaders, libc, "dl_iterate_phdr")

	called := false
	callback := func(info unsafe.Pointer, size uintptr, data unsafe.Pointer) int32 {
		called = true
		return 0
	}
	_ = purego.NewCallback(callback)
	if result := iterateProgramHeaders(purego.NewCallback(callback), nil); result != 0 {
		t.Errorf("dl_iterate_phdr returned %d, want 0", result)
	}
	if !called {
		t.Error("callback was not called")
	}
}

func TestNewCallbackFloat64(t *testing.T) {
	// This tests the maximum number of arguments a function to NewCallback can take
	const (
		expectCbTotal    = -3
		expectedCbTotalF = float64(36)
	)
	var cbTotal int
	var cbTotalF float64
	imp := purego.NewCallback(func(a1, a2, a3, a4, a5, a6, a7, a8, a9 int,
		f1, f2, f3, f4, f5, f6, f7, f8 float64,
	) {
		cbTotal = a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8 + a9
		cbTotalF = f1 + f2 + f3 + f4 + f5 + f6 + f7 + f8
	})
	var fn func(a1, a2, a3, a4, a5, a6, a7, a8, a9 int,
		f1, f2, f3, f4, f5, f6, f7, f8 float64)
	purego.RegisterFunc(&fn, imp)
	fn(1, 2, -3, 4, -5, 6, -7, 8, -9,
		1, 2, 3, 4, 5, 6, 7, 8)

	if cbTotal != expectCbTotal {
		t.Errorf("cbTotal not correct got %d but wanted %d", cbTotal, expectCbTotal)
	}
	if cbTotalF != expectedCbTotalF {
		t.Errorf("cbTotalF not correct got %f but wanted %f", cbTotalF, expectedCbTotalF)
	}
}

func TestNewCallbackFloat64AndIntMix(t *testing.T) {
	// This tests interleaving float and integer arguments to NewCallback
	const (
		expectCbTotal = 54.75
	)
	var cbTotal float64
	imp := purego.NewCallback(func(a1, a2 float64, a3, a4, a5 int, a6, a7, a8 float64, a9 int) {
		cbTotal = a1 + a2 + float64(a3) + float64(a4) + float64(a5) + a6 + a7 + a8 + float64(a9)
	})
	var fn func(a1, a2 float64, a3, a4, a5 int, a6, a7, a8 float64, a9 int)
	purego.RegisterFunc(&fn, imp)
	fn(1.25, 3.25, 4, 5, 6, 7.5, 8.25, 9.5, 10)

	if cbTotal != expectCbTotal {
		t.Errorf("cbTotal not correct got %f but wanted %f", cbTotal, expectCbTotal)
	}
}

func TestNewCallbackFloat32(t *testing.T) {
	// This tests the maximum number of float32 arguments a function to NewCallback can take
	const (
		expectCbTotal    = 6
		expectedCbTotalF = float32(45)
	)
	var cbTotal int
	var cbTotalF float32
	imp := purego.NewCallback(func(a1, a2, a3, a4, a5, a6, a7, a8 int,
		f1, f2, f3, f4, f5, f6, f7, f8, f9 float32,
	) {
		cbTotal = a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8
		cbTotalF = f1 + f2 + f3 + f4 + f5 + f6 + f7 + f8 + f9
	})
	var fn func(a1, a2, a3, a4, a5, a6, a7, a8 int,
		f1, f2, f3, f4, f5, f6, f7, f8, f9 float32)
	purego.RegisterFunc(&fn, imp)
	fn(1, 2, -3, 4, -5, 6, -7, 8,
		1, 2, 3, 4, 5, 6, 7, 8, 9)

	if cbTotal != expectCbTotal {
		t.Errorf("cbTotal not correct got %d but wanted %d", cbTotal, expectCbTotal)
	}
	if cbTotalF != expectedCbTotalF {
		t.Errorf("cbTotalF not correct got %f but wanted %f", cbTotalF, expectedCbTotalF)
	}
}

func TestNewCallbackFloat32AndFloat64(t *testing.T) {
	if runtime.GOARCH == "s390x" {
		// S390X has only 4 float registers (F0,F2,F4,F6), so 15 floats requires
		// 11 stack slots, but only 10 are available (maxArgs - numIntRegs = 15 - 5)
		t.Skip("Test requires too many stack arguments for s390x")
	}
	// This tests that calling a function with a mix of float32 and float64 arguments works
	const (
		expectedCbTotalF32 = float32(72)
		expectedCbTotalF64 = float64(48)
	)
	var cbTotalF32 float32
	var cbTotalF64 float64
	imp := purego.NewCallback(func(f1, f2, f3 float32, f4, f5, f6 float64, f7, f8, f9 float32, f10, f11, f12 float64, f13, f14, f15 float32) {
		cbTotalF32 = f1 + f2 + f3 + f7 + f8 + f9 + f13 + f14 + f15
		cbTotalF64 = f4 + f5 + f6 + f10 + f11 + f12
	})
	var fn func(f1, f2, f3 float32, f4, f5, f6 float64, f7, f8, f9 float32, f10, f11, f12 float64, f13, f14, f15 float32)
	purego.RegisterFunc(&fn, imp)
	fn(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15)

	if cbTotalF32 != expectedCbTotalF32 {
		t.Errorf("cbTotalF32 not correct got %f but wanted %f", cbTotalF32, expectedCbTotalF32)
	}
	if cbTotalF64 != expectedCbTotalF64 {
		t.Errorf("cbTotalF64 not correct got %f but wanted %f", cbTotalF64, expectedCbTotalF64)
	}
}

func TestNewCallbackInt64Result(t *testing.T) {
	// A 64-bit result needs two words: EDX:EAX on 386 and R1:R0 on arm.
	// The trampoline must forward both halves of the value.
	const mask = int64(0x0123456789abcdef)
	imp := purego.NewCallback(func(v int64) int64 { return v ^ mask })
	var fn func(v int64) int64
	purego.RegisterFunc(&fn, imp)
	for _, v := range []int64{
		0,
		-1,
		1 << 32,
		-0x7edcba9876543210,
	} {
		if got, want := fn(v), v^mask; got != want {
			t.Errorf("callback(%#x) = %#x, want %#x", uint64(v), uint64(got), uint64(want))
		}
	}
}

func TestNewCallbackUint64Result(t *testing.T) {
	// The upper half of a uint64 result must not be dropped by the trampoline.
	imp := purego.NewCallback(func(lo, hi uint32) uint64 { return uint64(hi)<<32 | uint64(lo) })
	var fn func(lo, hi uint32) uint64
	purego.RegisterFunc(&fn, imp)
	const want = uint64(0x0123456789abcdef)
	if got := fn(0x89abcdef, 0x01234567); got != want {
		t.Errorf("callback() = %#x, want %#x", got, want)
	}
}

func TestNewCallbackInt64ResultWithStackArgs(t *testing.T) {
	// On 386 all the arguments are passed on the stack, so this also checks
	// that the copied arguments do not overlap the result of the callback.
	// The number of arguments is kept small enough for ppc64le, which only
	// has maxArgs(15) slots in total, 8 of them in integer registers.
	const wantSum = 1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10 + 11 + 12
	imp := purego.NewCallback(func(a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12 int) int64 {
		return int64(a1+a2+a3+a4+a5+a6+a7+a8+a9+a10+a11+a12)<<32 | 0x0badf00d
	})
	var fn func(a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12 int) int64
	purego.RegisterFunc(&fn, imp)
	const want = int64(wantSum)<<32 | 0x0badf00d
	if got := fn(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12); got != want {
		t.Errorf("callback() = %#x, want %#x", uint64(got), uint64(want))
	}
}

func ExampleNewCallback() {
	cb := purego.NewCallback(func(a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15 int) int {
		fmt.Println(a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15)
		return a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8 + a9 + a10 + a11 + a12 + a13 + a14 + a15
	})

	var fn func(a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12, a13, a14, a15 int) int
	purego.RegisterFunc(&fn, cb)

	ret := fn(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15)
	fmt.Println(ret)

	// Output: 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15
	// 120
}

func ExampleNewCallback_cdecl() {
	fn := func(_ purego.CDecl, a int) {
		fmt.Println(a)
	}
	cb := purego.NewCallback(fn)
	purego.SyscallN(cb, 83)

	// Output: 83
}

func TestCallbackInt32Packing(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("callback tight packing only applies to darwin/arm64")
	}

	libFileName := filepath.Join(t.TempDir(), "libcbtest_packing.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_packing_test.c")); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(libFileName)

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen(%q) failed: %v", libFileName, err)
	}

	var callCallback12Int32 func(cb uintptr) int32
	purego.RegisterLibFunc(&callCallback12Int32, lib, "callCallback12Int32")

	// Go callback that sums the 12 int32 arguments (prime numbers: 2,3,5,7,11,13,17,19,23,29,31,37)
	goFunc := func(a1, a2, a3, a4, a5, a6, a7, a8, a9, a10, a11, a12 int32) int32 {
		return a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8 + a9 + a10 + a11 + a12
	}

	cb := purego.NewCallback(goFunc)
	got := callCallback12Int32(cb)
	want := int32(2 + 3 + 5 + 7 + 11 + 13 + 17 + 19 + 23 + 29 + 31 + 37) // 197
	if got != want {
		t.Errorf("callCallback12Int32() = %d, want %d", got, want)
	}
}

func TestCallbackMixedStackPacking(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("callback tight packing only applies to darwin/arm64")
	}

	libFileName := filepath.Join(t.TempDir(), "libcbtest_packing.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_packing_test.c")); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(libFileName)

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen(%q) failed: %v", libFileName, err)
	}

	var callCallbackMixedStack func(cb uintptr) int64
	purego.RegisterLibFunc(&callCallbackMixedStack, lib, "callCallbackMixedStack")

	// Go callback: 8 int64s in regs, then int32(100), int64(200), int32(300) on stack
	goFunc := func(a1, a2, a3, a4, a5, a6, a7, a8 int64, s1 int32, s2 int64, s3 int32) int64 {
		// Return sum to verify all args received correctly
		return a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8 + int64(s1) + s2 + int64(s3)
	}

	cb := purego.NewCallback(goFunc)
	got := callCallbackMixedStack(cb)
	want := int64(1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 100 + 200 + 300) // 636
	if got != want {
		t.Errorf("callCallbackMixedStack() = %d, want %d", got, want)
	}
}

func TestCallbackSmallTypesPacking(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("callback tight packing only applies to darwin/arm64")
	}

	libFileName := filepath.Join(t.TempDir(), "libcbtest_packing.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_packing_test.c")); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(libFileName)

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen(%q) failed: %v", libFileName, err)
	}

	var callCallbackSmallTypes func(cb uintptr) int64
	purego.RegisterLibFunc(&callCallbackSmallTypes, lib, "callCallbackSmallTypes")

	// Values: 1,2,3,4,5,6,7,8 (regs), true, -42, 200, -1000, 50000, 123456 (stack)
	var gotBool bool
	var gotI8 int8
	var gotU8 uint8
	var gotI16 int16
	var gotU16 uint16
	var gotI32 int32

	goFunc := func(a1, a2, a3, a4, a5, a6, a7, a8 int64,
		b bool, i8 int8, u8 uint8, i16 int16, u16 uint16, i32 int32) int64 {
		gotBool = b
		gotI8 = i8
		gotU8 = u8
		gotI16 = i16
		gotU16 = u16
		gotI32 = i32
		return a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8
	}

	cb := purego.NewCallback(goFunc)
	got := callCallbackSmallTypes(cb)

	// Check register args sum
	want := int64(1 + 2 + 3 + 4 + 5 + 6 + 7 + 8) // 36
	if got != want {
		t.Errorf("register args sum = %d, want %d", got, want)
	}

	// Check stack args
	if gotBool != true {
		t.Errorf("bool = %v, want true", gotBool)
	}
	if gotI8 != -42 {
		t.Errorf("int8 = %d, want -42", gotI8)
	}
	if gotU8 != 200 {
		t.Errorf("uint8 = %d, want 200", gotU8)
	}
	if gotI16 != -1000 {
		t.Errorf("int16 = %d, want -1000", gotI16)
	}
	if gotU16 != 50000 {
		t.Errorf("uint16 = %d, want 50000", gotU16)
	}
	if gotI32 != 123456 {
		t.Errorf("int32 = %d, want 123456", gotI32)
	}
}

func TestCallback10Int32Packing(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("callback tight packing only applies to darwin/arm64")
	}

	libFileName := filepath.Join(t.TempDir(), "libcbtest_packing.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_packing_test.c")); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(libFileName)

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen(%q) failed: %v", libFileName, err)
	}

	var callCallback10Int32 func(cb uintptr) int32
	purego.RegisterLibFunc(&callCallback10Int32, lib, "callCallback10Int32")

	goFunc := func(a1, a2, a3, a4, a5, a6, a7, a8, a9, a10 int32) int32 {
		return a1 + a2 + a3 + a4 + a5 + a6 + a7 + a8 + a9 + a10
	}

	cb := purego.NewCallback(goFunc)
	got := callCallback10Int32(cb)
	want := int32(1 + 2 + 3 + 4 + 5 + 6 + 7 + 8 + 9 + 10) // 55
	if got != want {
		t.Errorf("callCallback10Int32() = %d, want %d", got, want)
	}
}

func TestCallbackFloat64StackPacking(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("callback tight packing only applies to darwin/arm64")
	}

	libFileName := filepath.Join(t.TempDir(), "libcbtest_packing.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_packing_test.c")); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(libFileName)

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen(%q) failed: %v", libFileName, err)
	}

	var callCallback10Float64 func(cb uintptr) int64
	purego.RegisterLibFunc(&callCallback10Float64, lib, "callCallback10Float64")

	// 10 float64s: 8 in registers, 2 on stack
	// Return int64 since callbacks don't support float returns
	goFunc := func(f1, f2, f3, f4, f5, f6, f7, f8, f9, f10 float64) int64 {
		sum := f1 + f2 + f3 + f4 + f5 + f6 + f7 + f8 + f9 + f10
		return int64(sum * 10) // 60.0 * 10 = 600
	}

	cb := purego.NewCallback(goFunc)
	got := callCallback10Float64(cb)
	want := int64(600)
	if got != want {
		t.Errorf("callCallback10Float64() = %d, want %d", got, want)
	}
}

func TestCallbackFloat32StackPacking(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("callback tight packing only applies to darwin/arm64")
	}

	libFileName := filepath.Join(t.TempDir(), "libcbtest_packing.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_packing_test.c")); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(libFileName)

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen(%q) failed: %v", libFileName, err)
	}

	var callCallback12Float32 func(cb uintptr) int64
	purego.RegisterLibFunc(&callCallback12Float32, lib, "callCallback12Float32")

	// 12 float32s: 8 in registers, 4 on stack
	// Return int64 since callbacks don't support float returns
	goFunc := func(f1, f2, f3, f4, f5, f6, f7, f8, f9, f10, f11, f12 float32) int64 {
		sum := f1 + f2 + f3 + f4 + f5 + f6 + f7 + f8 + f9 + f10 + f11 + f12
		return int64(sum) // 78
	}

	cb := purego.NewCallback(goFunc)
	got := callCallback12Float32(cb)
	want := int64(78)
	if got != want {
		t.Errorf("callCallback12Float32() = %d, want %d", got, want)
	}
}

func TestRegisterFuncExpandFinalAnyArgument(t *testing.T) {
	// The last argument is expanded into the C arguments held in it,
	// whether it is declared as ...any or as []any (#506).
	cb := purego.NewCallback(func(a, b, c uintptr) uintptr {
		return a*100 + b*10 + c
	})
	const want = uintptr(123)
	t.Run("Variadic", func(t *testing.T) {
		var fn func(a uintptr, args ...any) uintptr
		purego.RegisterFunc(&fn, cb)
		if got := fn(1, uintptr(2), uintptr(3)); got != want {
			t.Errorf("func(uintptr, ...any) = %d, want %d", got, want)
		}
	})
	t.Run("Slice", func(t *testing.T) {
		var fn func(a uintptr, args []any) uintptr
		purego.RegisterFunc(&fn, cb)
		if got := fn(1, []any{uintptr(2), uintptr(3)}); got != want {
			t.Errorf("func(uintptr, []any) = %d, want %d", got, want)
		}
	})
}

func TestRegisterFuncKeepNonFinalAnyArgument(t *testing.T) {
	// A []any that isn't the last argument is a regular argument:
	// it is passed as one value and must not panic (#506).
	var first any
	var second uintptr
	cb := purego.NewCallback(func(args *any, b uintptr) uintptr {
		first = *args
		second = b
		return 0
	})
	var fn func(args []any, b uintptr) uintptr
	purego.RegisterFunc(&fn, cb)
	s := []any{uintptr(2), uintptr(3)}
	fn(s, 7)
	runtime.KeepAlive(s)
	if want := any(uintptr(2)); first != want {
		t.Errorf("the first C argument = %v, want %v", first, want)
	}
	if second != 7 {
		t.Errorf("the second C argument = %d, want 7", second)
	}
}

func TestCallbackFloatOverflow(t *testing.T) {
	libFileName := filepath.Join(t.TempDir(), "libcbtest.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "libcbtest", "callback_test.c")); err != nil {
		t.Fatal(err)
	}

	lib, err := purego.Dlopen(libFileName, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatalf("Dlopen(%q) failed: %v", libFileName, err)
	}

	t.Run("9_float32", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" || runtime.GOARCH == "s390x" {
			t.Skip("float32 stack arguments not yet supported on this platform")
		}
		var call func(cb uintptr) int64
		purego.RegisterLibFunc(&call, lib, "callCallback9Float32")
		cb := purego.NewCallback(func(f1, f2, f3, f4, f5, f6, f7, f8, f9 float32) int64 {
			sum := f1*1 + f2*2 + f3*3 + f4*4 + f5*5 + f6*6 + f7*7 + f8*8 + f9*9
			return int64(sum * 2)
		})
		const want = int64(615)
		if got := call(cb); got != want {
			t.Errorf("callCallback9Float32() = %d, want %d", got, want)
		}
	})

	t.Run("9_float64", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" {
			t.Skip("more than 8 float arguments are not yet supported on ppc64le")
		}
		var call func(cb uintptr) int64
		purego.RegisterLibFunc(&call, lib, "callCallback9Float64")
		cb := purego.NewCallback(func(f1, f2, f3, f4, f5, f6, f7, f8, f9 float64) int64 {
			sum := f1*1 + f2*2 + f3*3 + f4*4 + f5*5 + f6*6 + f7*7 + f8*8 + f9*9
			return int64(sum * 4)
		})
		const want = int64(1185)
		if got := call(cb); got != want {
			t.Errorf("callCallback9Float64() = %d, want %d", got, want)
		}
	})

	t.Run("8_int64_9_float32", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" || runtime.GOARCH == "s390x" {
			t.Skip("float32 stack arguments not yet supported on this platform")
		}
		var call func(cb uintptr) int64
		purego.RegisterLibFunc(&call, lib, "callCallback8Int64And9Float32")
		cb := purego.NewCallback(func(
			a1, a2, a3, a4, a5, a6, a7, a8 int64,
			f1, f2, f3, f4, f5, f6, f7, f8, f9 float32,
		) int64 {
			intSum := a1*1 + a2*2 + a3*3 + a4*4 + a5*5 + a6*6 + a7*7 + a8*8
			floatSum := f1*1 + f2*2 + f3*3 + f4*4 + f5*5 + f6*6 + f7*7 + f8*8 + f9*9
			return intSum + int64(floatSum*2)
		})
		const want = int64(819)
		if got := call(cb); got != want {
			t.Errorf("callCallback8Int64And9Float32() = %d, want %d", got, want)
		}
	})

	t.Run("18_float32", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" || runtime.GOARCH == "s390x" {
			t.Skip("float32 stack arguments not yet supported on this platform")
		}
		var call func(cb uintptr) int64
		purego.RegisterLibFunc(&call, lib, "callCallback18Float32")
		cb := purego.NewCallback(func(
			f1, f2, f3, f4, f5, f6, f7, f8,
			f9, f10, f11, f12, f13, f14, f15, f16,
			f17, f18 float32,
		) int64 {
			sum := f1*1 + f2*2 + f3*3 + f4*4 + f5*5 + f6*6 + f7*7 + f8*8 +
				f9*9 + f10*10 + f11*11 + f12*12 + f13*13 + f14*14 + f15*15 + f16*16 +
				f17*17 + f18*18
			return int64(sum * 2)
		})
		const want = int64(4389)
		if got := call(cb); got != want {
			t.Errorf("callCallback18Float32() = %d, want %d", got, want)
		}
	})
}
