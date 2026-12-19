// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2023 The Ebitengine Authors

package purego_test

import (
	"bytes"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"structs"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/internal/load"
	"github.com/ebitengine/purego/internal/testlib"
)

func getSystemLibrary() (string, error) {
	switch runtime.GOOS {
	case "android":
		return "libc.so", nil
	case "darwin", "ios":
		return "/usr/lib/libSystem.B.dylib", nil
	case "freebsd":
		return "libc.so.7", nil
	case "illumos":
		return "libc.so.1", nil
	case "linux":
		return "libc.so.6", nil
	case "netbsd":
		return "libc.so", nil
	case "windows":
		return "ucrtbase.dll", nil
	default:
		return "", fmt.Errorf("GOOS=%s is not supported", runtime.GOOS)
	}
}

func TestRegisterFunc_ConcurrentPointerReturn(t *testing.T) {
	library, err := getSystemLibrary()
	if err != nil {
		t.Fatalf("couldn't get system library: %s", err)
	}
	libc, err := load.OpenLibrary(library)
	if err != nil {
		t.Fatalf("failed to dlopen: %s", err)
	}

	var alloc func(uint64) *byte
	var free func(*byte)
	purego.RegisterLibFunc(&alloc, libc, "malloc")
	purego.RegisterLibFunc(&free, libc, "free")

	var wg sync.WaitGroup

	for i := range runtime.NumCPU() {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for range 400_000 {
				ptr := alloc(5)
				if ptr == nil {
					continue
				}
				free(ptr)
			}
		}(i)
	}

	wg.Wait()
}

func TestRegisterFunc(t *testing.T) {
	library, err := getSystemLibrary()
	if err != nil {
		t.Fatalf("couldn't get system library: %s", err)
	}
	libc, err := load.OpenLibrary(library)
	if err != nil {
		t.Fatalf("failed to dlopen: %s", err)
	}
	var puts func(string)
	purego.RegisterLibFunc(&puts, libc, "puts")
	puts("Calling C from from Go without Cgo!")
}

func Test_qsort(t *testing.T) {
	if runtime.GOARCH != "arm" && runtime.GOARCH != "arm64" && runtime.GOARCH != "386" && runtime.GOARCH != "amd64" && runtime.GOARCH != "loong64" && runtime.GOARCH != "ppc64le" && runtime.GOARCH != "riscv64" && runtime.GOARCH != "s390x" {
		t.Skip("Platform doesn't support Floats")
		return
	}
	library, err := getSystemLibrary()
	if err != nil {
		t.Fatalf("couldn't get system library: %s", err)
	}
	libc, err := load.OpenLibrary(library)
	if err != nil {
		t.Fatalf("failed to dlopen: %s", err)
	}

	data := []int{88, 56, 100, 2, 25}
	sorted := []int{2, 25, 56, 88, 100}
	compare := func(_ purego.CDecl, a, b *int) int {
		return *a - *b
	}
	var qsort func(data []int, nitms uintptr, size uintptr, compar func(_ purego.CDecl, a, b *int) int)
	purego.RegisterLibFunc(&qsort, libc, "qsort")
	qsort(data, uintptr(len(data)), unsafe.Sizeof(int(0)), compare)
	for i := range data {
		if data[i] != sorted[i] {
			t.Errorf("got %d wanted %d at %d", data[i], sorted[i], i)
		}
	}
}

func TestRegisterFunc_Floats(t *testing.T) {
	if runtime.GOARCH != "arm" && runtime.GOARCH != "arm64" && runtime.GOARCH != "386" && runtime.GOARCH != "amd64" && runtime.GOARCH != "loong64" && runtime.GOARCH != "ppc64le" && runtime.GOARCH != "riscv64" && runtime.GOARCH != "s390x" {
		t.Skip("Platform doesn't support Floats")
		return
	}
	if runtime.GOOS == "windows" && runtime.GOARCH == "386" {
		t.Skip("need a 32bit gcc to run this test") // TODO: find 32bit gcc for test
	}
	library, err := getSystemLibrary()
	if err != nil {
		t.Fatalf("couldn't get system library: %s", err)
	}
	libc, err := load.OpenLibrary(library)
	if err != nil {
		t.Fatalf("failed to dlopen: %s", err)
	}
	{
		var strtof func(arg string) float32
		purego.RegisterLibFunc(&strtof, libc, "strtof")
		const (
			arg = "2"
		)
		got := strtof(arg)
		expected := float32(2)
		if got != expected {
			t.Errorf("strtof failed. got %f but wanted %f", got, expected)
		}
	}
	{
		var strtod func(arg string, ptr **byte) float64
		purego.RegisterLibFunc(&strtod, libc, "strtod")
		const (
			arg = "1"
		)
		got := strtod(arg, nil)
		expected := float64(1)
		if got != expected {
			t.Errorf("strtod failed. got %f but wanted %f", got, expected)
		}
	}
}

func TestRegisterLibFunc_Bool(t *testing.T) {
	if runtime.GOARCH != "arm" && runtime.GOARCH != "arm64" && runtime.GOARCH != "386" && runtime.GOARCH != "amd64" && runtime.GOARCH != "loong64" && runtime.GOARCH != "ppc64le" && runtime.GOARCH != "riscv64" && runtime.GOARCH != "s390x" {
		t.Skip("Platform doesn't support callbacks")
		return
	}
	// this callback recreates the state where the return register
	// contains other information but the least significant byte is false
	cbFalse := purego.NewCallback(func() uintptr {
		x := uint64(0x7F5948AE9A00)
		return uintptr(x)
	})
	var runFalse func() bool
	purego.RegisterFunc(&runFalse, cbFalse)
	expected := false
	if got := runFalse(); got != expected {
		t.Errorf("runFalse failed. got %t but wanted %t", got, expected)
	}
}

func TestNewCallback_NotAFunction(t *testing.T) {
	for _, tc := range []struct {
		name string
		fn   any
	}{
		{"nil", nil},
		{"int", 42},
		{"string", "not a function"},
		{"pointer", new(int)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				r := recover()
				if r == nil {
					t.Fatal("NewCallback did not panic")
				}
				const want = "purego: the type must be a function but was not"
				if got := fmt.Sprint(r); got != want {
					t.Fatalf("panic mismatch:\n  got:  %q\n  want: %q", got, want)
				}
			}()
			purego.NewCallback(tc.fn)
		})
	}
}

func TestRegisterFunc_InvalidFunctionPointer(t *testing.T) {
	for _, tc := range []struct {
		name string
		fptr any
		want string
	}{
		{"nil", nil, "purego: fptr must be a non-nil function pointer"},
		{"non_pointer", 42, "purego: fptr must be a non-nil function pointer"},
		{"function_value", func() {}, "purego: fptr must be a non-nil function pointer"},
		{"nil_function_pointer", (*func())(nil), "purego: fptr must be a non-nil function pointer"},
		{"pointer_to_non_function", new(int), "purego: fptr must be a function pointer"},
		{"pointer_to_function_pointer", new(*func()), "purego: fptr must be a function pointer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				r := recover()
				if r == nil {
					t.Fatal("RegisterFunc did not panic")
				}
				if got := fmt.Sprint(r); got != tc.want {
					t.Fatalf("panic mismatch:\n  got:  %q\n  want: %q", got, tc.want)
				}
			}()
			purego.RegisterFunc(tc.fptr, 1)
		})
	}
}

func TestRegisterFunc_StackCallback(t *testing.T) {
	if runtime.GOARCH != "arm" && runtime.GOARCH != "arm64" && runtime.GOARCH != "386" && runtime.GOARCH != "amd64" && runtime.GOARCH != "loong64" && runtime.GOARCH != "ppc64le" && runtime.GOARCH != "riscv64" && runtime.GOARCH != "s390x" {
		t.Skip("Platform doesn't support callbacks")
	}
	libFileName := filepath.Join(t.TempDir(), "abitest.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "abitest", "abi_test.c")); err != nil {
		t.Fatal(err)
	}
	lib, err := load.OpenLibrary(libFileName)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := load.CloseLibrary(lib); err != nil {
			t.Error(err)
		}
	}()
	var fn func(a1, a2, a3, a4, a5, a6, a7, a8 uintptr, callback func(purego.CDecl, uintptr, uintptr) uintptr, a, b int32) int32
	purego.RegisterLibFunc(&fn, lib, "stack_callback")
	got := fn(1, 2, 3, 4, 5, 6, 7, 8, func(_ purego.CDecl, a, b uintptr) uintptr { return a + b }, 40, 2)
	if got != 78 {
		t.Errorf("stack callback returned %d, want 78", got)
	}
}

func TestRegisterFunc_StackAlignment(t *testing.T) {
	if runtime.GOARCH != "amd64" && (runtime.GOOS != "linux" || runtime.GOARCH != "386") {
		t.Skip("stack alignment is checked only on amd64 and linux/386")
	}
	libFileName := filepath.Join(t.TempDir(), "abitest.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "abitest", "abi_test.c")); err != nil {
		t.Fatal(err)
	}
	lib, err := load.OpenLibrary(libFileName)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := load.CloseLibrary(lib); err != nil {
			t.Error(err)
		}
	}()
	var fn func() uint32
	purego.RegisterLibFunc(&fn, lib, "stack_misalignment")
	if got := fn(); got != 0 {
		t.Errorf("stack pointer modulo 16 at the C call: got %d, want 0", got)
	}
}

func TestABI(t *testing.T) {
	libFileName := filepath.Join(t.TempDir(), "abitest.so")
	t.Logf("Build %v", libFileName)

	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "abitest", "abi_test.c")); err != nil {
		t.Fatal(err)
	}

	lib, err := load.OpenLibrary(libFileName)
	if err != nil {
		t.Fatalf("Dlopen(%q) failed: %v", libFileName, err)
	}
	defer func() {
		if err := load.CloseLibrary(lib); err != nil {
			t.Fatalf("failed to close library: %s", err)
		}
	}()
	{
		var fn func(a1, a2, a3, a4, a5, a6, a7, a8 uintptr, p []int32, x int32) int32
		purego.RegisterLibFunc(&fn, lib, "stack_slice")
		got := fn(0, 0, 0, 0, 0, 0, 0, 0, []int32{40}, 2)
		if got != 42 {
			t.Errorf("stack slice returned %d, want 42", got)
		}
	}
	{
		const cName = "stack_uint8_t"
		const expect = 2047
		var fn func(a, b, c, d, e, f, g, h uint32, i, j uint8, k uint32) uint32
		purego.RegisterLibFunc(&fn, lib, cName)
		res := fn(256, 512, 4, 8, 16, 32, 64, 128, 1, 2, 1024)
		if res != expect {
			t.Fatalf("%s: got %d, want %d", cName, res, expect)
		}
	}
	{
		const cName = "reg_uint8_t"
		const expect = 1027
		var fn func(a, b uint8, c uint32) uint32
		purego.RegisterLibFunc(&fn, lib, cName)
		res := fn(1, 2, 1024)
		if res != expect {
			t.Fatalf("%s: got %d, want %d", cName, res, expect)
		}
	}
	{
		const cName = "stack_string"
		const expect = 255
		var fn func(a, b, c, d, e, f, g, h uint32, i string) uint32
		purego.RegisterLibFunc(&fn, lib, cName)
		res := fn(1, 2, 4, 8, 16, 32, 64, 128, "test")
		if res != expect {
			t.Fatalf("%s: got %d, want %d", cName, res, expect)
		}
	}
	{
		const cName = "stack_8i32_3strings"
		var fn func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, string, string, string)
		purego.RegisterLibFunc(&fn, lib, cName)
		buf := make([]byte, 256)
		fn(&buf[0], uintptr(len(buf)), 1, 2, 3, 4, 5, 6, 7, 8, "foo", "bar", "baz")
		res := string(buf[:bytes.IndexByte(buf, 0)])
		const want = "1:2:3:4:5:6:7:8:foo:bar:baz"
		if res != want {
			t.Fatalf("%s: got %q, want %q", cName, res, want)
		}
	}
	{
		const cName = "return_func_ptr"
		var fn func() func(a, b int32) int32
		purego.RegisterLibFunc(&fn, lib, cName)
		add := fn()
		const expect = 5
		if res := add(2, 3); res != expect {
			t.Fatalf("%s: got %d, want %d", cName, res, expect)
		}
	}
	{
		const cName = "return_null_func_ptr"
		var fn func() func(a, b int32) int32
		purego.RegisterLibFunc(&fn, lib, cName)
		if fn() != nil {
			t.Fatalf("%s: got a non-nil func, want nil", cName)
		}
	}
}

func TestABI_ArgumentPassing(t *testing.T) {
	libFileName := filepath.Join(t.TempDir(), "abitest.so")
	if err := testlib.BuildSharedLib(t, "CC", libFileName, filepath.Join("testdata", "abitest", "abi_test.c")); err != nil {
		t.Fatal(err)
	}
	lib, err := load.OpenLibrary(libFileName)
	if err != nil {
		t.Fatalf("Failed to open library %q: %v", libFileName, err)
	}
	t.Cleanup(func() {
		if err := load.CloseLibrary(lib); err != nil {
			t.Errorf("Failed to close library: %v", err)
		}
	})

	tests := []struct {
		name string
		fn   any
		cFn  string
		call func(any) string
		want string
	}{
		{
			name: "10_int32_baseline",
			fn:   new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32)),
			cFn:  "stack_10_int32",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32)))(&buf[0], 256, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10)
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:9:10",
		},
		{
			name: "11_int32",
			fn:   new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32)),
			cFn:  "stack_11_int32",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32)))(&buf[0], 256, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11)
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:9:10:11",
		},
		{
			name: "10_float32",
			fn:   new(func(*byte, uintptr, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32)),
			cFn:  "stack_10_float32",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, float32, float32, float32, float32, float32, float32, float32, float32, float32, float32)))(&buf[0], 256, 1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0, 9.0, 10.0)
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1.0:2.0:3.0:4.0:5.0:6.0:7.0:8.0:9.0:10.0",
		},
		{
			name: "mixed_stack_strings",
			fn:   new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, string, bool, int32, string)),
			cFn:  "stack_mixed_stack_4args",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, string, bool, int32, string)))(&buf[0], 256, 1, 2, 3, 4, 5, 6, 7, 8, "foo", false, 99, "bar")
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:foo:0:99:bar",
		},
		{
			name: "20_int32",
			fn:   new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32)),
			cFn:  "stack_20_int32",
			call: func(f any) string {
				buf := make([]byte, 512)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32, int32)))(&buf[0], 512, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20)
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:9:10:11:12:13:14:15:16:17:18:19:20",
		},
		{
			name: "8int_hfa2_stack",
			fn:   new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct{ x, y float32 })),
			cFn:  "stack_8int_hfa2_stack",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct{ x, y float32 })))(&buf[0], 256, 1, 2, 3, 4, 5, 6, 7, 8, struct{ x, y float32 }{10.0, 20.0})
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:10.0:20.0",
		},
		{
			name: "8int_2structs_stack",
			fn:   new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct{ x, y int32 }, struct{ x, y int32 })),
			cFn:  "stack_8int_2structs_stack",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct{ x, y int32 }, struct{ x, y int32 })))(&buf[0], 256, 1, 2, 3, 4, 5, 6, 7, 8, struct{ x, y int32 }{9, 10}, struct{ x, y int32 }{11, 12})
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:9:10:11:12",
		},
		{
			name: "8float_hfa2_stack",
			fn:   new(func(*byte, uintptr, float32, float32, float32, float32, float32, float32, float32, float32, struct{ x, y float32 })),
			cFn:  "stack_8float_hfa2_stack",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, float32, float32, float32, float32, float32, float32, float32, float32, struct{ x, y float32 })))(&buf[0], 256, 1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0, struct{ x, y float32 }{9.0, 10.0})
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1.0:2.0:3.0:4.0:5.0:6.0:7.0:8.0:9.0:10.0",
		},
		{
			name: "8int_hfa2_floatregs",
			fn:   new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct{ x, y float32 })),
			cFn:  "stack_8int_hfa2_floatregs",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct{ x, y float32 })))(&buf[0], 256, 1, 2, 3, 4, 5, 6, 7, 8, struct{ x, y float32 }{10.0, 20.0})
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:10.0:20.0",
		},
		{
			name: "8int_int_struct_int",
			fn:   new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, int32, struct{ x, y int32 }, int32)),
			cFn:  "stack_8int_int_struct_int",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, int32, struct{ x, y int32 }, int32)))(&buf[0], 256, 1, 2, 3, 4, 5, 6, 7, 8, 9, struct{ x, y int32 }{10, 11}, 12)
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:9:10:11:12",
		},
		{
			name: "8int_hfa4_stack",
			fn: new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct {
				_          structs.HostLayout
				x, y, z, w float32
			})),
			cFn: "stack_8int_hfa4_stack",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct {
					_          structs.HostLayout
					x, y, z, w float32
				})))(&buf[0], 256, 1, 2, 3, 4, 5, 6, 7, 8, struct {
					_          structs.HostLayout
					x, y, z, w float32
				}{x: 10.0, y: 20.0, z: 30.0, w: 40.0})
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:10.0:20.0:30.0:40.0",
		},
		{
			name: "8int_mixed_struct",
			fn: new(func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct {
				_ structs.HostLayout
				a int32
				b float32
			})),
			cFn: "stack_8int_mixed_struct",
			call: func(f any) string {
				buf := make([]byte, 256)
				(*f.(*func(*byte, uintptr, int32, int32, int32, int32, int32, int32, int32, int32, struct {
					_ structs.HostLayout
					a int32
					b float32
				})))(&buf[0], 256, 1, 2, 3, 4, 5, 6, 7, 8, struct {
					_ structs.HostLayout
					a int32
					b float32
				}{a: 9, b: 10.0})
				return string(buf[:bytes.IndexByte(buf, 0)])
			},
			want: "1:2:3:4:5:6:7:8:9:10.0",
		},
		{
			// check if unaligned 64bit argument and 64bit returned value is properly passed via registers
			// arm-specific but must work everywhere
			name: "arm_int64_unaligned_in_registers",
			fn:   new(func(uintptr, int64) int64),
			cFn:  "arm_int64_unaligned_in_registers",
			call: func(f any) string {
				fn := *(f).(*func(x uintptr, y int64) int64)
				return strconv.FormatInt(fn(456, math.MaxInt32+1500), 10)
			},
			want: strconv.FormatInt(456*123+math.MaxInt32+1500, 10),
		},
		{
			// check if unaligned 64bit argument and 64bit returned value is properly passed via stack
			// arm-specific but must work everywhere
			name: "arm_int64_unaligned_on_stack",
			fn:   new(func(uintptr, uintptr, uintptr, uintptr, uintptr, int64) int64),
			cFn:  "arm_int64_unaligned_on_stack",
			call: func(f any) string {
				fn := *(f).(*func(a1, a2, a3, a4, a5 uintptr, a6 int64) int64)
				return strconv.FormatInt(fn(12, 34, 56, 78, 90, math.MaxInt32+1500), 10)
			},
			want: strconv.FormatInt(12*1+34*2+56*3+78*4+90*5+math.MaxInt32+1500, 10),
		},
		{
			// check if unaligned 64bit argument and 64bit returned value is properly passed via stack when it's occupied by floats
			// arm-specific but must work everywhere
			name: "arm_int64_unaligned_on_stack_after_floats",
			fn: new(func(
				uintptr, uintptr, uintptr, uintptr,
				float32, float32, float32, float32,
				float32, float32, float32, float32,
				float32, float32, float32, float32,
				float32, float32, float32, float32,
				float32, int64,
			) int64),
			cFn: "arm_int64_unaligned_on_stack_after_floats",
			call: func(f any) string {
				fn := *(f).(*func(
					a1, a2, a3, a4 uintptr,
					f1, f2, f3, f4 float32,
					f5, f6, f7, f8 float32,
					f9, f10, f11, f12 float32,
					f13, f14, f15, f16 float32,
					f17 float32, a5 int64,
				) int64)
				return strconv.FormatInt(fn(
					12, 34, 56, 78,
					0, 0, 0, 0,
					0, 0, 0, 0,
					0, 0, 0, 0,
					0, 0, 0, 0,
					0, math.MaxInt32+1500,
				), 10)
			},
			want: strconv.FormatInt(12*1+34*2+56*3+78*4+math.MaxInt32+1500, 10),
		},
		{
			// check if unaligned float 64bit argument and float 64bit returned value is properly passed via registers
			// arm-softfloat-specific but must work everywhere
			name: "arm_float64_unaligned_in_registers",
			fn:   new(func(uintptr, float64) float64),
			cFn:  "arm_float64_unaligned_in_registers",
			call: func(f any) string {
				fn := *(f).(*func(x uintptr, y float64) float64)
				return strconv.FormatFloat(fn(456, math.MaxFloat32+1500), 'b', 10, 64)
			},
			want: strconv.FormatFloat(456*123.5+math.MaxFloat32+1500, 'b', 10, 64),
		},
		{
			// check if unaligned float 64bit argument and float 64bit returned value is properly passed via stack
			// arm-softfloat-specific but must work everywhere
			name: "arm_float64_unaligned_on_stack",
			fn:   new(func(uintptr, uintptr, uintptr, uintptr, uintptr, float64) float64),
			cFn:  "arm_float64_unaligned_on_stack",
			call: func(f any) string {
				fn := *(f).(*func(a1, a2, a3, a4, a5 uintptr, a6 float64) float64)
				return strconv.FormatFloat(fn(12, 34, 56, 78, 90, math.MaxFloat32+1500), 'b', 10, 64)
			},
			want: strconv.FormatFloat(12*1+34*2+56*3+78*4+90*5+math.MaxFloat32+1500, 'b', 10, 64),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "20_int32" && runtime.GOARCH == "ppc64le" {
				t.Skip("ppc64le retains the 15-argument limit")
			}
			if (tt.name == "10_float32" || tt.name == "arm_int64_unaligned_on_stack_after_floats") &&
				(runtime.GOARCH == "ppc64le" || runtime.GOARCH == "s390x") {
				t.Skip("float32 stack arguments not yet supported on this platform")
			}
			// Struct tests require Darwin ARM64 or AMD64
			if strings.HasPrefix(tt.name, "8int_") && (runtime.GOOS != "darwin" || (runtime.GOARCH != "arm64" && runtime.GOARCH != "amd64")) {
				t.Skip("struct argument tests only supported on Darwin ARM64/AMD64")
			}
			if strings.HasPrefix(tt.name, "8float_") && (runtime.GOOS != "darwin" || (runtime.GOARCH != "arm64" && runtime.GOARCH != "amd64")) {
				t.Skip("struct argument tests only supported on Darwin ARM64/AMD64")
			}

			purego.RegisterLibFunc(tt.fn, lib, tt.cFn)
			got := tt.call(tt.fn)
			if got != tt.want {
				t.Errorf("%s\n  got:  %q\n  want: %q", tt.cFn, got, tt.want)
			}
		})
	}

	t.Run("20_uintptr", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" {
			t.Skip("ppc64le retains the 15-argument limit")
		}
		var fn func(uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr) uintptr
		purego.RegisterLibFunc(&fn, lib, "stack_20_uintptr")
		got := fn(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20)
		const want = uintptr(210)
		if got != want {
			t.Fatalf("stack_20_uintptr: got %d, want %d", got, want)
		}
	})

	t.Run("32_uintptr", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" {
			t.Skip("ppc64le retains the 15-argument limit")
		}
		var fn func(
			uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr,
			uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr,
			uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr,
			uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr,
		) uintptr
		purego.RegisterLibFunc(&fn, lib, "stack_32_uintptr")
		got := fn(
			1, 2, 3, 4, 5, 6, 7, 8,
			9, 10, 11, 12, 13, 14, 15, 16,
			17, 18, 19, 20, 21, 22, 23, 24,
			25, 26, 27, 28, 29, 30, 31, 32,
		)
		const want = uintptr(528)
		if got != want {
			t.Fatalf("stack_32_uintptr: got %d, want %d", got, want)
		}
	})

	t.Run("syscalln_20_uintptr", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" {
			t.Skip("ppc64le retains the 15-argument limit")
		}
		fn, err := load.OpenSymbol(lib, "stack_20_uintptr")
		if err != nil {
			t.Fatalf("OpenSymbol(stack_20_uintptr) failed: %v", err)
		}
		got, _, _ := purego.SyscallN(fn,
			1, 2, 3, 4, 5, 6, 7, 8, 9, 10,
			11, 12, 13, 14, 15, 16, 17, 18, 19, 20,
		)
		const want = uintptr(210)
		if got != want {
			t.Fatalf("stack_20_uintptr SyscallN: got %d, want %d", got, want)
		}
	})

	t.Run("syscalln_32_uintptr", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" {
			t.Skip("ppc64le retains the 15-argument limit")
		}
		fn, err := load.OpenSymbol(lib, "stack_32_uintptr")
		if err != nil {
			t.Fatalf("OpenSymbol(stack_32_uintptr) failed: %v", err)
		}
		got, _, _ := purego.SyscallN(fn,
			1, 2, 3, 4, 5, 6, 7, 8,
			9, 10, 11, 12, 13, 14, 15, 16,
			17, 18, 19, 20, 21, 22, 23, 24,
			25, 26, 27, 28, 29, 30, 31, 32,
		)
		const want = uintptr(528)
		if got != want {
			t.Fatalf("stack_32_uintptr SyscallN: got %d, want %d", got, want)
		}
	})

	t.Run("syscall_fixed", func(t *testing.T) {
		calls := []func(fn uintptr) uintptr{
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall0(fn)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall1(fn, 1)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall2(fn, 1, 2)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall3(fn, 1, 2, 3)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall4(fn, 1, 2, 3, 4)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall5(fn, 1, 2, 3, 4, 5)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall6(fn, 1, 2, 3, 4, 5, 6)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall7(fn, 1, 2, 3, 4, 5, 6, 7)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall8(fn, 1, 2, 3, 4, 5, 6, 7, 8)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall9(fn, 1, 2, 3, 4, 5, 6, 7, 8, 9)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall10(fn, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall11(fn, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall12(fn, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall13(fn, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall14(fn, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14)
				return r
			},
			func(fn uintptr) uintptr {
				r, _, _ := purego.Syscall15(fn, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15)
				return r
			},
		}
		for k, call := range calls {
			name := fmt.Sprintf("fixed_arity_%d", k)
			fn, err := load.OpenSymbol(lib, name)
			if err != nil {
				t.Fatalf("OpenSymbol(%s) failed: %v", name, err)
			}
			// With the arguments 1..k, fixed_arity_k returns 1*1 + 2*2 + ... + k*k.
			want := uintptr(k * (k + 1) * (2*k + 1) / 6)
			if k == 0 {
				want = 42
			}
			got := call(fn)
			if got != want {
				t.Errorf("Syscall%d: got %d, want %d", k, got, want)
			}
		}

		// Avoiding the allocation of SyscallN's variadic slice is the point of the fixed-arity variants.
		fn3, err := load.OpenSymbol(lib, "fixed_arity_3")
		if err != nil {
			t.Fatalf("OpenSymbol(fixed_arity_3) failed: %v", err)
		}
		if n := testing.AllocsPerRun(100, func() { purego.Syscall3(fn3, 1, 2, 3) }); n != 0 {
			t.Errorf("Syscall3: got %v allocs per call, want 0", n)
		}
	})

	t.Run("32_mixed_int_float", func(t *testing.T) {
		if unsafe.Sizeof(uintptr(0)) == 4 {
			t.Skip("requires 64-bit uintptr slots")
		}
		if runtime.GOARCH == "ppc64le" {
			t.Skip("mixed int/float stack arguments are not yet supported on ppc64le")
		}

		var fn func(
			uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr,
			uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr,
			float64, float64, float64, float64, float64, float64, float64, float64,
			float64, float64, float64, float64, float64, float64, float64, float64,
		) float64
		purego.RegisterLibFunc(&fn, lib, "stack_32_mixed_int_float")
		got := fn(
			1, 2, 3, 4, 5, 6, 7, 8,
			9, 10, 11, 12, 13, 14, 15, 16,
			1, 2, 3, 4, 5, 6, 7, 8,
			9, 10, 11, 12, 13, 14, 15, 16,
		)
		const want = 5168.0
		if got != want {
			t.Fatalf("stack_32_mixed_int_float: got %f, want %f", got, want)
		}
	})

	t.Run("float_overflow_9_f32", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" || runtime.GOARCH == "s390x" {
			t.Skip("float32 stack arguments not yet supported on this platform")
		}
		var fn func(float32, float32, float32, float32, float32, float32, float32, float32, float32) float32
		purego.RegisterLibFunc(&fn, lib, "float_overflow_9_f32")
		got := fn(1.5, 2.5, 3.5, 4.5, 5.5, 6.5, 7.5, 8.5, 9.5)
		const want = float32(307.5)
		if got != want {
			t.Fatalf("float_overflow_9_f32: got %v, want %v", got, want)
		}
	})

	t.Run("float_overflow_9_f64", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" {
			t.Skip("more than 8 float arguments are not yet supported on ppc64le")
		}
		var fn func(float64, float64, float64, float64, float64, float64, float64, float64, float64) float64
		purego.RegisterLibFunc(&fn, lib, "float_overflow_9_f64")
		got := fn(1.25, 2.25, 3.25, 4.25, 5.25, 6.25, 7.25, 8.25, 9.25)
		const want = float64(296.25)
		if got != want {
			t.Fatalf("float_overflow_9_f64: got %v, want %v", got, want)
		}
	})

	t.Run("float_overflow_8_i64_9_f32", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" || runtime.GOARCH == "s390x" {
			t.Skip("float32 stack arguments not yet supported on this platform")
		}
		var fn func(
			int64, int64, int64, int64, int64, int64, int64, int64,
			float32, float32, float32, float32, float32, float32, float32, float32,
			float32,
		) float32
		purego.RegisterLibFunc(&fn, lib, "float_overflow_8_i64_9_f32")
		got := fn(
			1, 2, 3, 4, 5, 6, 7, 8,
			1.5, 2.5, 3.5, 4.5, 5.5, 6.5, 7.5, 8.5,
			9.5,
		)
		const want = float32(511.5)
		if got != want {
			t.Fatalf("float_overflow_8_i64_9_f32: got %v, want %v", got, want)
		}
	})

	t.Run("float_overflow_18_f32", func(t *testing.T) {
		if runtime.GOARCH == "ppc64le" || runtime.GOARCH == "s390x" {
			t.Skip("float32 stack arguments not yet supported on this platform")
		}
		var fn func(
			float32, float32, float32, float32, float32, float32, float32, float32,
			float32, float32, float32, float32, float32, float32, float32, float32,
			float32, float32,
		) float32
		purego.RegisterLibFunc(&fn, lib, "float_overflow_18_f32")
		got := fn(
			1.5, 2.5, 3.5, 4.5, 5.5, 6.5, 7.5, 8.5,
			9.5, 10.5, 11.5, 12.5, 13.5, 14.5, 15.5, 16.5,
			17.5, 18.5,
		)
		const want = float32(2194.5)
		if got != want {
			t.Fatalf("float_overflow_18_f32: got %v, want %v", got, want)
		}
	})
}

func TestABI_TooManyArguments(t *testing.T) {
	mustPanic := func(t *testing.T, want string, f func()) {
		t.Helper()
		defer func() {
			r := recover()
			if r == nil {
				t.Fatalf("expected panic %q, got none", want)
			}
			got := fmt.Sprint(r)
			if got != want {
				t.Fatalf("panic mismatch:\n  got:  %q\n  want: %q", got, want)
			}
		}()
		f()
	}

	// 33 int64 parameters exceeds maxArgs=32.
	t.Run("registerfunc_33_int64_exceeds_limit", func(t *testing.T) {
		mustPanic(t, "purego: too many stack arguments", func() {
			var fn func(
				int64, int64, int64, int64, int64, int64, int64, int64,
				int64, int64, int64, int64, int64, int64, int64, int64,
				int64, int64, int64, int64, int64, int64, int64, int64,
				int64, int64, int64, int64, int64, int64, int64, int64,
				int64,
			)
			purego.RegisterFunc(&fn, 1)
		})
	})

	t.Run("registerfunc_16_int64_exceeds_ppc64le_limit", func(t *testing.T) {
		if runtime.GOARCH != "ppc64le" {
			t.Skip("ppc64le retains the 15-argument limit")
		}
		mustPanic(t, "purego: too many stack arguments", func() {
			var fn func(
				int64, int64, int64, int64, int64, int64, int64, int64,
				int64, int64, int64, int64, int64, int64, int64, int64,
			)
			purego.RegisterFunc(&fn, 1)
		})
	})

	t.Run("registerfunc_lp64d_float_overflow_limit", func(t *testing.T) {
		if runtime.GOARCH != "loong64" && runtime.GOARCH != "riscv64" {
			t.Skip("LP64D float-to-GPR overflow limit only applies to loong64 and riscv64")
		}
		// 8 FPRs + 8 GPRs + 24 stack slots = 40 float64 arguments fit within maxArgs=32.
		in40 := make([]reflect.Type, 40)
		for i := range in40 {
			in40[i] = reflect.TypeFor[float64]()
		}
		purego.RegisterFunc(reflect.New(reflect.FuncOf(in40, nil, false)).Interface(), 1)

		// 41 float64 arguments need 25 stack slots, exceeding the 24-slot limit.
		in41 := make([]reflect.Type, 41)
		for i := range in41 {
			in41[i] = reflect.TypeFor[float64]()
		}
		mustPanic(t, "purego: too many stack arguments", func() {
			purego.RegisterFunc(reflect.New(reflect.FuncOf(in41, nil, false)).Interface(), 1)
		})

		// A callback func argument consumes one integer register, leaving only 7 GPRs
		// for overflowing floats, so func() + 40 float64s needs 25 stack slots and must panic.
		inFuncAnd40 := make([]reflect.Type, 41)
		inFuncAnd40[0] = reflect.TypeFor[func()]()
		for i := 1; i < len(inFuncAnd40); i++ {
			inFuncAnd40[i] = reflect.TypeFor[float64]()
		}
		mustPanic(t, "purego: too many stack arguments", func() {
			purego.RegisterFunc(reflect.New(reflect.FuncOf(inFuncAnd40, nil, false)).Interface(), 1)
		})
	})

	t.Run("syscalln_33_uintptr_exceeds_limit", func(t *testing.T) {
		mustPanic(t, "purego: too many arguments to SyscallN", func() {
			purego.SyscallN(1,
				1, 2, 3, 4, 5, 6, 7, 8,
				9, 10, 11, 12, 13, 14, 15, 16,
				17, 18, 19, 20, 21, 22, 23, 24,
				25, 26, 27, 28, 29, 30, 31, 32,
				33,
			)
		})
	})

	t.Run("syscalln_16_uintptr_exceeds_ppc64le_limit", func(t *testing.T) {
		if runtime.GOARCH != "ppc64le" {
			t.Skip("ppc64le retains the 15-argument limit")
		}
		mustPanic(t, "purego: too many arguments to SyscallN", func() {
			purego.SyscallN(1,
				1, 2, 3, 4, 5, 6, 7, 8,
				9, 10, 11, 12, 13, 14, 15, 16,
			)
		})
	})
}

func TestABI_StructReturnHiddenPointer(t *testing.T) {
	// A struct returned in memory is passed a hidden pointer as the first
	// integer argument, so maxArgs integer arguments plus it need one more slot
	// than sysargs holds and RegisterFunc must reject the registration.
	type bigStruct struct{ A, B, C uint64 } // larger than two eightbytes

	if !purego.StructReturnInMemory(reflect.TypeFor[bigStruct]()) {
		t.Skipf("GOARCH=%s does not return large structs via a hidden integer argument", runtime.GOARCH)
	}

	in := make([]reflect.Type, purego.MaxArgs)
	for i := range in {
		in[i] = reflect.TypeFor[uintptr]()
	}
	fnType := reflect.FuncOf(in, []reflect.Type{reflect.TypeFor[bigStruct]()}, false)
	fptr := reflect.New(fnType)

	defer func() {
		switch r := recover(); {
		case r == nil:
			t.Fatal("RegisterFunc accepted the call; the hidden struct-return pointer was not counted against the stack limit")
		case strings.Contains(fmt.Sprint(r), "too many stack arguments"):
			// Expected: the guard fired.
		case strings.Contains(fmt.Sprint(r), "only supported on"):
			t.Skipf("struct returns are unsupported on this platform: %v", r)
		default:
			t.Fatalf("unexpected panic: %v", r)
		}
	}()

	// A non-zero cfn passes the nil check; the panic fires during the preflight
	// argument count, before the function is ever called.
	purego.RegisterFunc(fptr.Interface(), uintptr(1))
}
