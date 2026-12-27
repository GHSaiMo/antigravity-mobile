//go:build windows

package wincom

import (
	"fmt"
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// GUID matches Windows GUID / CLSID / IID layout.
type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// Vtbl maps standard IUnknown / IDispatch / Shell COM vtable function pointers
// without uintptr-to-unsafe.Pointer arithmetic.
type Vtbl struct {
	Slots [32]uintptr
}

// Object represents a COM interface pointer whose first field is its vtable pointer.
type Object struct {
	Vtbl *Vtbl
}

// Variant matches Windows VARIANT layout on both 64-bit (24 bytes) and 32-bit (16 bytes).
type Variant struct {
	VT   uint16
	R1   uint16
	R2   uint16
	R3   uint16
	Val1 uintptr
	Val2 uintptr
}

// DispatchObj extracts an IDispatch *Object from a VT_DISPATCH Variant.
func (v *Variant) DispatchObj() *Object {
	if v == nil || v.VT != VTDispatch || v.Val1 == 0 {
		return nil
	}
	return *(**Object)(unsafe.Pointer(&v.Val1))
}

// Clear releases any owned COM resources inside v via oleaut32!VariantClear.
func (v *Variant) Clear() {
	VariantClear(v)
}

// Int extracts an integer value from VT_I4 / VT_UI4 / VT_I2 / VT_I8 / VT_UI8 Variants.
func (v Variant) Int() (int, bool) {
	return VariantInt(v)
}

// BSTR decodes a VT_BSTR Variant into an independent Go string.
func (v Variant) BSTR() (string, bool) {
	if v.VT != VTBSTR {
		return "", false
	}
	if v.Val1 == 0 {
		return "", true
	}
	n, _, _ := procSysStringLen.Call(v.Val1)
	if n == 0 {
		return "", true
	}
	const maxBSTRCodeUnits = 4 * 1024 * 1024 // 8 MiB UTF-16 safety cap
	if n > maxBSTRCodeUnits {
		return "", false
	}
	ptr := *(**uint16)(unsafe.Pointer(&v.Val1))
	units := unsafe.Slice(ptr, int(n))
	return string(utf16.Decode(units)), true
}

// DispParams matches OLE Automation DISPPARAMS layout.
type DispParams struct {
	RGVArg            *Variant
	RGDispIDNamedArgs *int32
	CArgs             uint32
	CNamedArgs        uint32
}

// ExcepInfo matches OLE Automation EXCEPINFO on both 64-bit (64 bytes) and 32-bit (32 bytes).
type ExcepInfo struct {
	WCode             uint16
	WReserved         uint16
	BSTRSource        uintptr
	BSTRDescription   uintptr
	BSTRHelpFile      uintptr
	DWHelpContext     uint32
	PVReserved        uintptr
	PFNDeferredFillIn uintptr
	SCode             int32
}

// InvokeError describes a failed IDispatch::Invoke call while preserving both the
// direct HRESULT and any EXCEPINFO scode/wCode for locale-independent classification.
type InvokeError struct {
	Method string
	HR     uint32
	SCode  uint32
	WCode  uint16
	ArgErr uint32
}

func (e *InvokeError) Error() string {
	if e == nil {
		return ""
	}
	if e.HR == DispEException && (e.SCode != 0 || e.WCode != 0) {
		return fmt.Sprintf("Invoke(%s): hr=0x%08x scode=0x%08x wCode=%d argErr=%d", e.Method, e.HR, e.SCode, e.WCode, e.ArgErr)
	}
	return fmt.Sprintf("Invoke(%s): hr=0x%08x argErr=%d", e.Method, e.HR, e.ArgErr)
}

// EffectiveHRESULT returns SCode when Invoke failed with DISP_E_EXCEPTION and a
// non-zero scode; otherwise it returns HR.
func (e *InvokeError) EffectiveHRESULT() uint32 {
	if e == nil {
		return 0
	}
	if e.HR == DispEException && e.SCode != 0 {
		return e.SCode
	}
	return e.HR
}

const (
	COINITApartmentThreaded = 0x2
	CLSCTXInprocServer      = 0x1
	CLSCTXLocalServer       = 0x4
	CLSCTXAll               = CLSCTXInprocServer | CLSCTXLocalServer
	RPCEChangedMode         = 0x80010106
	DispEException          = 0x80020009
	LocaleUserDefault       = 0x0400

	DispatchMethod         = 0x1
	DispatchPropertyGet    = 0x2
	DispatchPropertyPut    = 0x4
	DispatchPropertyPutRef = 0x8
	DispidPropertyPut      = int32(-3)

	VTEmpty    = 0
	VTNull     = 1
	VTI4       = 3
	VTBSTR     = 8
	VTDispatch = 9
	VTUI4      = 19
)

var (
	modOle32             = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize   = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")

	modOleAut32        = syscall.NewLazyDLL("oleaut32.dll")
	procSysAllocString = modOleAut32.NewProc("SysAllocString")
	procSysFreeString  = modOleAut32.NewProc("SysFreeString")
	procSysStringLen   = modOleAut32.NewProc("SysStringLen")
	procVariantClear   = modOleAut32.NewProc("VariantClear")

	// IIDIDispatch is the standard COM IDispatch interface GUID.
	IIDIDispatch = GUID{0x00020400, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	// IIDNull is GUID_NULL.
	IIDNull = GUID{}
)

// CoCreateInstance creates an instance of clsid requesting iid.
func CoCreateInstance(clsid *GUID, clsCtx uint32, iid *GUID) (*Object, uint32) {
	var obj *Object
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(clsid)),
		0,
		uintptr(clsCtx),
		uintptr(unsafe.Pointer(iid)),
		uintptr(unsafe.Pointer(&obj)),
	)
	if int32(hr) < 0 || obj == nil {
		return nil, uint32(hr)
	}
	return obj, uint32(hr)
}

// Release calls IUnknown::Release on obj.
func Release(obj *Object) {
	if obj != nil && obj.Vtbl != nil {
		_, _, _ = syscall.SyscallN(obj.Vtbl.Slots[2], uintptr(unsafe.Pointer(obj)))
	}
}

// QueryInterface calls IUnknown::QueryInterface on obj.
func QueryInterface(obj *Object, iid *GUID) (*Object, error) {
	if obj == nil || obj.Vtbl == nil {
		return nil, fmt.Errorf("QueryInterface: nil object")
	}
	var out *Object
	hr, _, _ := syscall.SyscallN(
		obj.Vtbl.Slots[0],
		uintptr(unsafe.Pointer(obj)),
		uintptr(unsafe.Pointer(iid)),
		uintptr(unsafe.Pointer(&out)),
	)
	if int32(hr) < 0 || out == nil {
		return nil, fmt.Errorf("QueryInterface: hr=0x%08x", uint32(hr))
	}
	return out, nil
}

// AllocBSTR allocates a COM BSTR from a Go string.
func AllocBSTR(s string) (uintptr, error) {
	u16, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return 0, err
	}
	b, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(u16)))
	if b == 0 && s != "" {
		return 0, fmt.Errorf("SysAllocString failed")
	}
	return b, nil
}

// FreeBSTR releases a COM BSTR allocated by AllocBSTR.
func FreeBSTR(b uintptr) {
	if b != 0 {
		_, _, _ = procSysFreeString.Call(b)
	}
}

// VariantClear releases any resources held by v.
func VariantClear(v *Variant) {
	if v != nil && v.VT != VTEmpty {
		_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(v)))
	}
}

// GetDispID resolves a member name via IDispatch::GetIDsOfNames.
func GetDispID(disp *Object, name string) (int32, error) {
	if disp == nil || disp.Vtbl == nil {
		return 0, fmt.Errorf("GetIDsOfNames(%s): nil object", name)
	}
	u16, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	var dispID int32
	hr, _, _ := syscall.SyscallN(
		disp.Vtbl.Slots[5], // IDispatch::GetIDsOfNames
		uintptr(unsafe.Pointer(disp)),
		uintptr(unsafe.Pointer(&IIDNull)),
		uintptr(unsafe.Pointer(&u16)),
		1,
		LocaleUserDefault,
		uintptr(unsafe.Pointer(&dispID)),
	)
	if int32(hr) < 0 {
		return 0, fmt.Errorf("GetIDsOfNames(%s): hr=0x%08x", name, uint32(hr))
	}
	return dispID, nil
}

// Invoke calls IDispatch::Invoke on disp.
// Callers pass args in natural left-to-right order; this helper reverses them for COM.
func Invoke(disp *Object, name string, flags uint16, args ...Variant) (Variant, error) {
	var res Variant
	dispID, err := GetDispID(disp, name)
	if err != nil {
		return res, err
	}
	var params DispParams
	var reversed []Variant
	var namedArg int32
	if len(args) > 0 {
		reversed = make([]Variant, len(args))
		for i := range args {
			reversed[len(args)-1-i] = args[i]
		}
		params.RGVArg = &reversed[0]
		params.CArgs = uint32(len(reversed))
	}
	isPropPut := flags&(DispatchPropertyPut|DispatchPropertyPutRef) != 0
	if isPropPut {
		namedArg = DispidPropertyPut
		params.RGDispIDNamedArgs = &namedArg
		params.CNamedArgs = 1
	}
	var argErr uint32
	var excep ExcepInfo
	var resPtr *Variant
	if !isPropPut {
		resPtr = &res
	}
	hr, _, _ := syscall.SyscallN(
		disp.Vtbl.Slots[6], // IDispatch::Invoke
		uintptr(unsafe.Pointer(disp)),
		uintptr(dispID),
		uintptr(unsafe.Pointer(&IIDNull)),
		LocaleUserDefault,
		uintptr(flags),
		uintptr(unsafe.Pointer(&params)),
		uintptr(unsafe.Pointer(resPtr)),
		uintptr(unsafe.Pointer(&excep)),
		uintptr(unsafe.Pointer(&argErr)),
	)
	runtime.KeepAlive(reversed)
	runtime.KeepAlive(params)
	runtime.KeepAlive(namedArg)
	if uint32(hr) == DispEException && excep.PFNDeferredFillIn != 0 {
		_, _, _ = syscall.SyscallN(excep.PFNDeferredFillIn, uintptr(unsafe.Pointer(&excep)))
	}
	FreeBSTR(excep.BSTRSource)
	FreeBSTR(excep.BSTRDescription)
	FreeBSTR(excep.BSTRHelpFile)
	if int32(hr) < 0 {
		VariantClear(&res)
		return Variant{}, &InvokeError{
			Method: name,
			HR:     uint32(hr),
			SCode:  uint32(excep.SCode),
			WCode:  excep.WCode,
			ArgErr: argErr,
		}
	}
	return res, nil
}

// VariantInt extracts an integer value from supported integer Variant types.
func VariantInt(v Variant) (int, bool) {
	switch v.VT {
	case VTI4, VTUI4:
		return int(int32(v.Val1)), true
	case 2: // VT_I2
		return int(int16(v.Val1)), true
	case 20, 21: // VT_I8, VT_UI8
		return int(v.Val1), true
	default:
		return 0, false
	}
}

// WithApartment locks the current OS thread, initializes a COM STA apartment if needed,
// executes fn, and balances CoUninitialize on exit.
func WithApartment(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, COINITApartmentThreaded)
	coInitOK := int32(hr) >= 0
	if !coInitOK && uint32(hr) != RPCEChangedMode {
		return fmt.Errorf("CoInitializeEx: hr=0x%08x", uint32(hr))
	}
	if coInitOK {
		defer procCoUninitialize.Call()
	}
	return fn()
}
