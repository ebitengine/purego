// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Ebitengine Authors

package objc_test

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// blockHeader is the start of a block literal.
type blockHeader struct {
	isa        uintptr
	flags      uint32
	reserved   uint32
	invoke     uintptr
	descriptor uintptr
}

func readBlockHeader(b objc.Block) blockHeader {
	return **(**blockHeader)(unsafe.Pointer(&b))
}

// atStackDepth calls f with n extra frames on the stack.
//
//go:noinline
func atStackDepth(n int, f func()) byte {
	var pad [128]byte
	pad[n%len(pad)] = byte(n)
	if n == 0 {
		f()
		return pad[0]
	}
	return atStackDepth(n-1, f) + pad[(n*7)%len(pad)]
}

// dirtyStack fills n frames with a recognizable byte.
//
//go:noinline
func dirtyStack(n int) byte {
	var pad [512]byte
	for i := range pad {
		pad[i] = 0x41
	}
	if n == 0 {
		return pad[0]
	}
	return dirtyStack(n-1) + pad[(n*13)%len(pad)]
}

// TestNewBlockStackGrowth creates blocks at many stack depths, so that for some of
// them the goroutine stack grows and moves inside NewBlock, while other goroutines
// overwrite the stacks that were freed. The blocks must not be copied from there.
func TestNewBlockStackGrowth(t *testing.T) {
	fn := func(objc.Block) {}
	ref := objc.NewBlock(fn)
	defer ref.Release()
	want := readBlockHeader(ref)

	stop := make(chan struct{})
	var dirtying sync.WaitGroup
	for range runtime.NumCPU() {
		dirtying.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				var wg sync.WaitGroup
				wg.Go(func() { dirtyStack(40) })
				wg.Wait()
			}
		})
	}

	var corrupt atomic.Int64
	for range 20 {
		var wg sync.WaitGroup
		for depth := range 200 {
			wg.Go(func() {
				atStackDepth(depth, func() {
					b := objc.NewBlock(fn)
					got := readBlockHeader(b)
					if got.invoke != want.invoke || got.descriptor != want.descriptor {
						// Do not release it: that would call through the corrupt descriptor.
						corrupt.Add(1)
						return
					}
					b.Release()
				})
			})
		}
		wg.Wait()
	}
	close(stop)
	dirtying.Wait()
	if n := corrupt.Load(); n != 0 {
		t.Errorf("%d blocks were not copied from the block layout", n)
	}
}
