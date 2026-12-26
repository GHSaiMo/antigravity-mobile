//go:build windows

package main

import (
	"testing"
	"unsafe"
)

func TestWindowsCOMStructLayouts(t *testing.T) {
	ptrSize := unsafe.Sizeof(uintptr(0))
	if ptrSize == 8 {
		if got := unsafe.Sizeof(winCOMVariant{}); got != 24 {
			t.Fatalf("sizeof(winCOMVariant) = %d, want 24 on 64-bit", got)
		}
		if got := unsafe.Sizeof(winCOMDispParams{}); got != 24 {
			t.Fatalf("sizeof(winCOMDispParams) = %d, want 24 on 64-bit", got)
		}
		if got := unsafe.Sizeof(winCOMExcepInfo{}); got != 64 {
			t.Fatalf("sizeof(winCOMExcepInfo) = %d, want 64 on 64-bit", got)
		}
		if got := unsafe.Offsetof(winCOMExcepInfo{}.scode); got != 56 {
			t.Fatalf("offsetof(winCOMExcepInfo.scode) = %d, want 56 on 64-bit", got)
		}
	} else if ptrSize == 4 {
		if got := unsafe.Sizeof(winCOMVariant{}); got != 16 {
			t.Fatalf("sizeof(winCOMVariant) = %d, want 16 on 32-bit", got)
		}
		if got := unsafe.Sizeof(winCOMDispParams{}); got != 16 {
			t.Fatalf("sizeof(winCOMDispParams) = %d, want 16 on 32-bit", got)
		}
		if got := unsafe.Sizeof(winCOMExcepInfo{}); got != 32 {
			t.Fatalf("sizeof(winCOMExcepInfo) = %d, want 32 on 32-bit", got)
		}
		if got := unsafe.Offsetof(winCOMExcepInfo{}.scode); got != 28 {
			t.Fatalf("offsetof(winCOMExcepInfo.scode) = %d, want 28 on 32-bit", got)
		}
	}
}
