//go:build windows

package wincom

import (
	"testing"
	"unsafe"
)

func TestCOMStructLayouts(t *testing.T) {
	ptrSize := unsafe.Sizeof(uintptr(0))
	if ptrSize == 8 {
		if got := unsafe.Sizeof(Variant{}); got != 24 {
			t.Fatalf("sizeof(Variant) = %d, want 24 on 64-bit", got)
		}
		if got := unsafe.Sizeof(DispParams{}); got != 24 {
			t.Fatalf("sizeof(DispParams) = %d, want 24 on 64-bit", got)
		}
		if got := unsafe.Sizeof(ExcepInfo{}); got != 64 {
			t.Fatalf("sizeof(ExcepInfo) = %d, want 64 on 64-bit", got)
		}
		if got := unsafe.Offsetof(ExcepInfo{}.SCode); got != 56 {
			t.Fatalf("offsetof(ExcepInfo.SCode) = %d, want 56 on 64-bit", got)
		}
	} else if ptrSize == 4 {
		if got := unsafe.Sizeof(Variant{}); got != 16 {
			t.Fatalf("sizeof(Variant) = %d, want 16 on 32-bit", got)
		}
		if got := unsafe.Sizeof(DispParams{}); got != 16 {
			t.Fatalf("sizeof(DispParams) = %d, want 16 on 32-bit", got)
		}
		if got := unsafe.Sizeof(ExcepInfo{}); got != 32 {
			t.Fatalf("sizeof(ExcepInfo) = %d, want 32 on 32-bit", got)
		}
		if got := unsafe.Offsetof(ExcepInfo{}.SCode); got != 28 {
			t.Fatalf("offsetof(ExcepInfo.SCode) = %d, want 28 on 32-bit", got)
		}
	}
}

func TestInvokeErrorEffectiveHRESULT(t *testing.T) {
	exc := &InvokeError{
		Method: "GetTask",
		HR:     DispEException,
		SCode:  0x80070002,
	}
	if got := exc.EffectiveHRESULT(); got != 0x80070002 {
		t.Fatalf("EffectiveHRESULT() = 0x%08x, want 0x80070002", got)
	}
	direct := &InvokeError{
		Method: "GetTask",
		HR:     0x80070005,
	}
	if got := direct.EffectiveHRESULT(); got != 0x80070005 {
		t.Fatalf("EffectiveHRESULT() = 0x%08x, want 0x80070005", got)
	}
}
