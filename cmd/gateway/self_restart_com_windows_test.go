//go:build windows

package main

import (
	"testing"
	"unsafe"

	"antigravity-mobile/internal/wincom"
)

func TestWindowsCOMStructLayouts(t *testing.T) {
	ptrSize := unsafe.Sizeof(uintptr(0))
	if ptrSize == 8 {
		if got := unsafe.Sizeof(wincom.Variant{}); got != 24 {
			t.Fatalf("sizeof(wincom.Variant) = %d, want 24 on 64-bit", got)
		}
		if got := unsafe.Sizeof(wincom.DispParams{}); got != 24 {
			t.Fatalf("sizeof(wincom.DispParams) = %d, want 24 on 64-bit", got)
		}
		if got := unsafe.Sizeof(wincom.ExcepInfo{}); got != 64 {
			t.Fatalf("sizeof(wincom.ExcepInfo) = %d, want 64 on 64-bit", got)
		}
		if got := unsafe.Offsetof(wincom.ExcepInfo{}.SCode); got != 56 {
			t.Fatalf("offsetof(wincom.ExcepInfo.SCode) = %d, want 56 on 64-bit", got)
		}
	} else if ptrSize == 4 {
		if got := unsafe.Sizeof(wincom.Variant{}); got != 16 {
			t.Fatalf("sizeof(wincom.Variant) = %d, want 16 on 32-bit", got)
		}
		if got := unsafe.Sizeof(wincom.DispParams{}); got != 16 {
			t.Fatalf("sizeof(wincom.DispParams) = %d, want 16 on 32-bit", got)
		}
		if got := unsafe.Sizeof(wincom.ExcepInfo{}); got != 32 {
			t.Fatalf("sizeof(wincom.ExcepInfo) = %d, want 32 on 32-bit", got)
		}
		if got := unsafe.Offsetof(wincom.ExcepInfo{}.SCode); got != 28 {
			t.Fatalf("offsetof(wincom.ExcepInfo.SCode) = %d, want 28 on 32-bit", got)
		}
	}
}
