//go:build windows

package main

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

type winCOMGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// winCOMVtbl maps standard IUnknown / IDispatch / Shell COM vtable function pointers
// without uintptr-to-unsafe.Pointer arithmetic.
type winCOMVtbl struct {
	slots [32]uintptr
}

type winCOMObject struct {
	vtbl *winCOMVtbl
}

// winCOMVariant matches Windows VARIANT layout on both 64-bit (24 bytes) and 32-bit (16 bytes).
type winCOMVariant struct {
	vt   uint16
	r1   uint16
	r2   uint16
	r3   uint16
	val1 uintptr
	val2 uintptr
}

func (v *winCOMVariant) dispatchObj() *winCOMObject {
	if v == nil || v.vt != winVTDispatch || v.val1 == 0 {
		return nil
	}
	return *(**winCOMObject)(unsafe.Pointer(&v.val1))
}

type winCOMDispParams struct {
	rgvarg            *winCOMVariant
	rgdispidNamedArgs *int32
	cArgs             uint32
	cNamedArgs        uint32
}

// winCOMExcepInfo matches OLE Automation EXCEPINFO on both 64-bit (64 bytes) and 32-bit (32 bytes).
type winCOMExcepInfo struct {
	wCode             uint16
	wReserved         uint16
	bstrSource        uintptr
	bstrDescription   uintptr
	bstrHelpFile      uintptr
	dwHelpContext     uint32
	pvReserved        uintptr
	pfnDeferredFillIn uintptr
	scode             int32
}

const (
	winCOINITApartmentThreaded = 0x2
	winCLSCTXInprocServer      = 0x1
	winCLSCTXLocalServer       = 0x4
	winCLSCTXAll               = winCLSCTXInprocServer | winCLSCTXLocalServer
	winRPCEChangedMode         = 0x80010106
	winDispEException          = 0x80020009
	winLocaleUserDefault       = 0x0400

	winDispatchMethod         = 0x1
	winDispatchPropertyGet    = 0x2
	winDispatchPropertyPut    = 0x4
	winDispatchPropertyPutRef = 0x8
	winDispidPropertyPut      = int32(-3)

	winVTEmpty    = 0
	winVTNull     = 1
	winVTI4       = 3
	winVTBSTR     = 8
	winVTDispatch = 9
	winVTUI4      = 19

	winSWCDesktop       = 8
	winSWFONeedDispatch = 1
	winSVGIOBackground  = 0
	winSWHide           = 0
)

var (
	modOle32Restart      = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = modOle32Restart.NewProc("CoInitializeEx")
	procCoUninitialize   = modOle32Restart.NewProc("CoUninitialize")
	procCoCreateInstance = modOle32Restart.NewProc("CoCreateInstance")

	modOleAut32Restart = syscall.NewLazyDLL("oleaut32.dll")
	procSysAllocString = modOleAut32Restart.NewProc("SysAllocString")
	procSysFreeString  = modOleAut32Restart.NewProc("SysFreeString")
	procVariantClear   = modOleAut32Restart.NewProc("VariantClear")

	// Explorer ShellWindows -> Desktop ShellView -> IShellDispatch2.ShellExecute
	guidCLSIDShellWindows    = winCOMGUID{0x9BA05972, 0xF6A8, 0x11CF, [8]byte{0xA4, 0x42, 0x00, 0xA0, 0xC9, 0x0A, 0x8F, 0x39}}
	guidIIDIShellWindows     = winCOMGUID{0x85CB6900, 0x4D95, 0x11CF, [8]byte{0x96, 0x0C, 0x00, 0x80, 0xC7, 0xF4, 0xEE, 0x85}}
	guidIIDIServiceProvider  = winCOMGUID{0x6D5140C1, 0x7436, 0x11CE, [8]byte{0x80, 0x34, 0x00, 0xAA, 0x00, 0x60, 0x09, 0xFA}}
	guidSIDSTopLevelBrowser  = winCOMGUID{0x4C96BE40, 0x915C, 0x11CF, [8]byte{0x99, 0xD3, 0x00, 0xAA, 0x00, 0x4A, 0xE8, 0x37}}
	guidIIDIShellBrowser     = winCOMGUID{0x000214E2, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	guidIIDIDispatch         = winCOMGUID{0x00020400, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	guidIIDIShellFolderViewD = winCOMGUID{0xE7A1AF80, 0x4D96, 0x11CF, [8]byte{0x96, 0x0C, 0x00, 0x80, 0xC7, 0xF4, 0xEE, 0x85}}

	// Task Scheduler 2.0 COM: Schedule.Service (CLSID_TaskScheduler)
	guidCLSIDTaskScheduler = winCOMGUID{0x0F87369F, 0xA4E5, 0x4CFC, [8]byte{0xBD, 0x3E, 0x73, 0xE6, 0x15, 0x45, 0x72, 0xDD}}

	// WMI Scripting COM: WbemScripting.SWbemLocator
	guidCLSIDSWbemLocator = winCOMGUID{0x76A64158, 0xCB41, 0x11D1, [8]byte{0x8B, 0x02, 0x00, 0x60, 0x08, 0x06, 0xD9, 0xB6}}

	guidIIDNull = winCOMGUID{}
)

func winCOMRelease(obj *winCOMObject) {
	if obj != nil && obj.vtbl != nil {
		_, _, _ = syscall.SyscallN(obj.vtbl.slots[2], uintptr(unsafe.Pointer(obj)))
	}
}

func winCOMQueryInterface(obj *winCOMObject, iid *winCOMGUID) (*winCOMObject, error) {
	if obj == nil || obj.vtbl == nil {
		return nil, fmt.Errorf("QueryInterface: nil object")
	}
	var out *winCOMObject
	hr, _, _ := syscall.SyscallN(
		obj.vtbl.slots[0],
		uintptr(unsafe.Pointer(obj)),
		uintptr(unsafe.Pointer(iid)),
		uintptr(unsafe.Pointer(&out)),
	)
	if int32(hr) < 0 || out == nil {
		return nil, fmt.Errorf("QueryInterface: hr=0x%08x", uint32(hr))
	}
	return out, nil
}

func winCOMAllocBSTR(s string) (uintptr, error) {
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

func winCOMFreeBSTR(b uintptr) {
	if b != 0 {
		_, _, _ = procSysFreeString.Call(b)
	}
}

func winCOMVariantClear(v *winCOMVariant) {
	if v != nil && v.vt != winVTEmpty {
		_, _, _ = procVariantClear.Call(uintptr(unsafe.Pointer(v)))
	}
}

func winCOMGetDispID(disp *winCOMObject, name string) (int32, error) {
	if disp == nil || disp.vtbl == nil {
		return 0, fmt.Errorf("GetIDsOfNames(%s): nil object", name)
	}
	u16, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	var dispID int32
	hr, _, _ := syscall.SyscallN(
		disp.vtbl.slots[5], // IDispatch::GetIDsOfNames
		uintptr(unsafe.Pointer(disp)),
		uintptr(unsafe.Pointer(&guidIIDNull)),
		uintptr(unsafe.Pointer(&u16)),
		1,
		winLocaleUserDefault,
		uintptr(unsafe.Pointer(&dispID)),
	)
	if int32(hr) < 0 {
		return 0, fmt.Errorf("GetIDsOfNames(%s): hr=0x%08x", name, uint32(hr))
	}
	return dispID, nil
}

// winCOMInvoke calls IDispatch::Invoke on disp.
// Callers pass args in natural left-to-right order; this helper reverses them for COM.
func winCOMInvoke(disp *winCOMObject, name string, flags uint16, args ...winCOMVariant) (winCOMVariant, error) {
	var res winCOMVariant
	dispID, err := winCOMGetDispID(disp, name)
	if err != nil {
		return res, err
	}
	var params winCOMDispParams
	var reversed []winCOMVariant
	var namedArg int32
	if len(args) > 0 {
		reversed = make([]winCOMVariant, len(args))
		for i := range args {
			reversed[len(args)-1-i] = args[i]
		}
		params.rgvarg = &reversed[0]
		params.cArgs = uint32(len(reversed))
	}
	isPropPut := flags&(winDispatchPropertyPut|winDispatchPropertyPutRef) != 0
	if isPropPut {
		namedArg = winDispidPropertyPut
		params.rgdispidNamedArgs = &namedArg
		params.cNamedArgs = 1
	}
	var argErr uint32
	var excep winCOMExcepInfo
	var resPtr *winCOMVariant
	if !isPropPut {
		resPtr = &res
	}
	hr, _, _ := syscall.SyscallN(
		disp.vtbl.slots[6], // IDispatch::Invoke
		uintptr(unsafe.Pointer(disp)),
		uintptr(dispID),
		uintptr(unsafe.Pointer(&guidIIDNull)),
		winLocaleUserDefault,
		uintptr(flags),
		uintptr(unsafe.Pointer(&params)),
		uintptr(unsafe.Pointer(resPtr)),
		uintptr(unsafe.Pointer(&excep)),
		uintptr(unsafe.Pointer(&argErr)),
	)
	runtime.KeepAlive(reversed)
	runtime.KeepAlive(params)
	runtime.KeepAlive(namedArg)
	winCOMFreeBSTR(excep.bstrSource)
	winCOMFreeBSTR(excep.bstrDescription)
	winCOMFreeBSTR(excep.bstrHelpFile)
	if int32(hr) < 0 {
		winCOMVariantClear(&res)
		if uint32(hr) == winDispEException && (excep.scode != 0 || excep.wCode != 0) {
			return winCOMVariant{}, fmt.Errorf("Invoke(%s): hr=0x%08x scode=0x%08x wCode=%d argErr=%d", name, uint32(hr), uint32(excep.scode), excep.wCode, argErr)
		}
		return winCOMVariant{}, fmt.Errorf("Invoke(%s): hr=0x%08x argErr=%d", name, uint32(hr), argErr)
	}
	return res, nil
}

func winCOMVariantInt(v winCOMVariant) (int, bool) {
	switch v.vt {
	case winVTI4, winVTUI4:
		return int(int32(v.val1)), true
	case 2: // VT_I2
		return int(int16(v.val1)), true
	case 20, 21: // VT_I8, VT_UI8
		return int(v.val1), true
	default:
		return 0, false
	}
}

func withWindowsCOMApartment(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, winCOINITApartmentThreaded)
	coInitOK := int32(hr) >= 0
	if !coInitOK && uint32(hr) != winRPCEChangedMode {
		return fmt.Errorf("CoInitializeEx: hr=0x%08x", uint32(hr))
	}
	if coInitOK {
		defer procCoUninitialize.Call()
	}
	return fn()
}

// launchViaWindowsExplorerCOM asks the logged-in user's Session-1 Explorer shell
// (via IShellWindows -> Desktop IShellView -> IShellFolderViewDual.Application ->
// IShellDispatch2.ShellExecute) to launch file with args and workDir hidden (SW_HIDE=0).
//
// Because explorer.exe is an out-of-process COM server running outside any Task Scheduler
// Job Object, the spawned helper escapes the Job Object completely with zero Administrator
// privileges, zero WMI calls, zero temporary scheduled tasks, and zero PowerShell.
// In Session 0 (S4U / headless servers without Explorer), FindWindowSW fails fast (~2ms)
// so callers fall through immediately to WMI / One-Shot Task strategies.
func launchViaWindowsExplorerCOM(file, args, workDir string) error {
	file = strings.TrimSpace(file)
	if file == "" {
		return fmt.Errorf("explorer launch file is empty")
	}
	return withWindowsCOMApartment(func() error {
		var shellWindows *winCOMObject
		hr, _, _ := procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&guidCLSIDShellWindows)),
			0,
			winCLSCTXLocalServer,
			uintptr(unsafe.Pointer(&guidIIDIShellWindows)),
			uintptr(unsafe.Pointer(&shellWindows)),
		)
		if int32(hr) < 0 || shellWindows == nil {
			return fmt.Errorf("CoCreateInstance(ShellWindows): hr=0x%08x", uint32(hr))
		}
		defer winCOMRelease(shellWindows)

		var vEmpty1, vEmpty2 winCOMVariant
		var hwnd int32
		var deskDisp *winCOMObject
		// IShellWindows::FindWindowSW (vtable slot 15)
		hr, _, _ = syscall.SyscallN(
			shellWindows.vtbl.slots[15],
			uintptr(unsafe.Pointer(shellWindows)),
			uintptr(unsafe.Pointer(&vEmpty1)),
			uintptr(unsafe.Pointer(&vEmpty2)),
			winSWCDesktop,
			uintptr(unsafe.Pointer(&hwnd)),
			winSWFONeedDispatch,
			uintptr(unsafe.Pointer(&deskDisp)),
		)
		if int32(hr) < 0 || deskDisp == nil {
			return fmt.Errorf("FindWindowSW(SWC_DESKTOP): hr=0x%08x", uint32(hr))
		}
		defer winCOMRelease(deskDisp)

		sp, err := winCOMQueryInterface(deskDisp, &guidIIDIServiceProvider)
		if err != nil {
			return fmt.Errorf("QI IServiceProvider: %w", err)
		}
		defer winCOMRelease(sp)

		var sb *winCOMObject
		// IServiceProvider::QueryService (vtable slot 3)
		hr, _, _ = syscall.SyscallN(
			sp.vtbl.slots[3],
			uintptr(unsafe.Pointer(sp)),
			uintptr(unsafe.Pointer(&guidSIDSTopLevelBrowser)),
			uintptr(unsafe.Pointer(&guidIIDIShellBrowser)),
			uintptr(unsafe.Pointer(&sb)),
		)
		if int32(hr) < 0 || sb == nil {
			return fmt.Errorf("QueryService(IShellBrowser): hr=0x%08x", uint32(hr))
		}
		defer winCOMRelease(sb)

		var sv *winCOMObject
		// IShellBrowser::QueryActiveShellView (vtable slot 15)
		hr, _, _ = syscall.SyscallN(
			sb.vtbl.slots[15],
			uintptr(unsafe.Pointer(sb)),
			uintptr(unsafe.Pointer(&sv)),
		)
		if int32(hr) < 0 || sv == nil {
			return fmt.Errorf("QueryActiveShellView: hr=0x%08x", uint32(hr))
		}
		defer winCOMRelease(sv)

		var bgDisp *winCOMObject
		// IShellView::GetItemObject (vtable slot 15)
		hr, _, _ = syscall.SyscallN(
			sv.vtbl.slots[15],
			uintptr(unsafe.Pointer(sv)),
			winSVGIOBackground,
			uintptr(unsafe.Pointer(&guidIIDIDispatch)),
			uintptr(unsafe.Pointer(&bgDisp)),
		)
		if int32(hr) < 0 || bgDisp == nil {
			return fmt.Errorf("GetItemObject(SVGIO_BACKGROUND): hr=0x%08x", uint32(hr))
		}
		defer winCOMRelease(bgDisp)

		sfvd, err := winCOMQueryInterface(bgDisp, &guidIIDIShellFolderViewD)
		if err != nil {
			return fmt.Errorf("QI IShellFolderViewDual: %w", err)
		}
		defer winCOMRelease(sfvd)

		var appDisp *winCOMObject
		// IShellFolderViewDual::get_Application (vtable slot 7)
		hr, _, _ = syscall.SyscallN(
			sfvd.vtbl.slots[7],
			uintptr(unsafe.Pointer(sfvd)),
			uintptr(unsafe.Pointer(&appDisp)),
		)
		if int32(hr) < 0 || appDisp == nil {
			return fmt.Errorf("get_Application: hr=0x%08x", uint32(hr))
		}
		defer winCOMRelease(appDisp)

		bFile, err := winCOMAllocBSTR(file)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bFile)
		bArgs, err := winCOMAllocBSTR(args)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bArgs)
		bDir, err := winCOMAllocBSTR(workDir)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bDir)
		bOp, err := winCOMAllocBSTR("open")
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bOp)

		res, err := winCOMInvoke(
			appDisp,
			"ShellExecute",
			winDispatchMethod,
			winCOMVariant{vt: winVTBSTR, val1: bFile},
			winCOMVariant{vt: winVTBSTR, val1: bArgs},
			winCOMVariant{vt: winVTBSTR, val1: bDir},
			winCOMVariant{vt: winVTBSTR, val1: bOp},
			winCOMVariant{vt: winVTI4, val1: winSWHide},
		)
		winCOMVariantClear(&res)
		return err
	})
}

// launchViaWindowsWMICOM invokes WMI Win32_Process.Create via pure COM
// (WbemScripting.SWbemLocator -> SWbemServices -> ExecMethod_("Create", ...)),
// avoiding spawning any intermediate powershell.exe process.
func launchViaWindowsWMICOM(cmdLine, workDir string) (int, error) {
	cmdLine = strings.TrimSpace(cmdLine)
	if cmdLine == "" {
		return 0, fmt.Errorf("wmi command line is empty")
	}
	var spawnedPID int
	err := withWindowsCOMApartment(func() error {
		var locator *winCOMObject
		hr, _, _ := procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&guidCLSIDSWbemLocator)),
			0,
			winCLSCTXAll,
			uintptr(unsafe.Pointer(&guidIIDIDispatch)),
			uintptr(unsafe.Pointer(&locator)),
		)
		if int32(hr) < 0 || locator == nil {
			return fmt.Errorf("CoCreateInstance(SWbemLocator): hr=0x%08x", uint32(hr))
		}
		defer winCOMRelease(locator)

		bServer, err := winCOMAllocBSTR(".")
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bServer)
		bNS, err := winCOMAllocBSTR(`root\cimv2`)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bNS)

		svcVar, err := winCOMInvoke(
			locator,
			"ConnectServer",
			winDispatchMethod,
			winCOMVariant{vt: winVTBSTR, val1: bServer},
			winCOMVariant{vt: winVTBSTR, val1: bNS},
		)
		if err != nil {
			return fmt.Errorf("SWbemLocator.ConnectServer: %w", err)
		}
		defer winCOMVariantClear(&svcVar)
		svcDisp := svcVar.dispatchObj()
		if svcDisp == nil {
			return fmt.Errorf("SWbemLocator.ConnectServer returned vt=%d", svcVar.vt)
		}

		// Build Win32_ProcessStartup instance with ShowWindow = 0 (SW_HIDE)
		bStartupCls, err := winCOMAllocBSTR("Win32_ProcessStartup")
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bStartupCls)
		startupClsVar, err := winCOMInvoke(svcDisp, "Get", winDispatchMethod, winCOMVariant{vt: winVTBSTR, val1: bStartupCls})
		if err != nil {
			return fmt.Errorf("Get(Win32_ProcessStartup): %w", err)
		}
		defer winCOMVariantClear(&startupClsVar)
		startupCls := startupClsVar.dispatchObj()
		if startupCls == nil {
			return fmt.Errorf("Get(Win32_ProcessStartup) returned vt=%d", startupClsVar.vt)
		}
		startupInstVar, err := winCOMInvoke(startupCls, "SpawnInstance_", winDispatchMethod)
		if err != nil {
			return fmt.Errorf("Win32_ProcessStartup.SpawnInstance_: %w", err)
		}
		defer winCOMVariantClear(&startupInstVar)
		startupInst := startupInstVar.dispatchObj()
		if startupInst == nil {
			return fmt.Errorf("SpawnInstance_ returned vt=%d", startupInstVar.vt)
		}
		if _, err := winCOMInvoke(startupInst, "ShowWindow", winDispatchPropertyPut, winCOMVariant{vt: winVTI4, val1: winSWHide}); err != nil {
			return fmt.Errorf("set ShowWindow=0: %w", err)
		}

		// Get Win32_Process class and SpawnInstance_ of Create's InParameters
		bProcCls, err := winCOMAllocBSTR("Win32_Process")
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bProcCls)
		procClsVar, err := winCOMInvoke(svcDisp, "Get", winDispatchMethod, winCOMVariant{vt: winVTBSTR, val1: bProcCls})
		if err != nil {
			return fmt.Errorf("Get(Win32_Process): %w", err)
		}
		defer winCOMVariantClear(&procClsVar)
		procCls := procClsVar.dispatchObj()
		if procCls == nil {
			return fmt.Errorf("Get(Win32_Process) returned vt=%d", procClsVar.vt)
		}
		methodsVar, err := winCOMInvoke(procCls, "Methods_", winDispatchPropertyGet)
		if err != nil {
			return fmt.Errorf("Win32_Process.Methods_: %w", err)
		}
		defer winCOMVariantClear(&methodsVar)
		bCreate, err := winCOMAllocBSTR("Create")
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bCreate)
		createMethodVar, err := winCOMInvoke(methodsVar.dispatchObj(), "Item", winDispatchMethod, winCOMVariant{vt: winVTBSTR, val1: bCreate})
		if err != nil {
			return fmt.Errorf("Methods_.Item(Create): %w", err)
		}
		defer winCOMVariantClear(&createMethodVar)
		inParamsClsVar, err := winCOMInvoke(createMethodVar.dispatchObj(), "InParameters", winDispatchPropertyGet)
		if err != nil {
			return fmt.Errorf("Create.InParameters: %w", err)
		}
		defer winCOMVariantClear(&inParamsClsVar)
		inParamsVar, err := winCOMInvoke(inParamsClsVar.dispatchObj(), "SpawnInstance_", winDispatchMethod)
		if err != nil {
			return fmt.Errorf("InParameters.SpawnInstance_: %w", err)
		}
		defer winCOMVariantClear(&inParamsVar)
		inParams := inParamsVar.dispatchObj()
		if inParams == nil {
			return fmt.Errorf("InParameters.SpawnInstance_ returned vt=%d", inParamsVar.vt)
		}

		bCmdLine, err := winCOMAllocBSTR(cmdLine)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bCmdLine)
		if _, err := winCOMInvoke(inParams, "CommandLine", winDispatchPropertyPut, winCOMVariant{vt: winVTBSTR, val1: bCmdLine}); err != nil {
			return fmt.Errorf("set CommandLine: %w", err)
		}
		if wd := strings.TrimSpace(workDir); wd != "" {
			bWD, err := winCOMAllocBSTR(wd)
			if err != nil {
				return err
			}
			defer winCOMFreeBSTR(bWD)
			if _, err := winCOMInvoke(inParams, "CurrentDirectory", winDispatchPropertyPut, winCOMVariant{vt: winVTBSTR, val1: bWD}); err != nil {
				return fmt.Errorf("set CurrentDirectory: %w", err)
			}
		}
		if _, err := winCOMInvoke(inParams, "ProcessStartupInformation", winDispatchPropertyPut|winDispatchPropertyPutRef, startupInstVar); err != nil {
			return fmt.Errorf("set ProcessStartupInformation: %w", err)
		}

		outParamsVar, err := winCOMInvoke(
			procCls,
			"ExecMethod_",
			winDispatchMethod,
			winCOMVariant{vt: winVTBSTR, val1: bCreate},
			inParamsVar,
		)
		if err != nil {
			return fmt.Errorf("Win32_Process.ExecMethod_(Create): %w", err)
		}
		defer winCOMVariantClear(&outParamsVar)
		outParams := outParamsVar.dispatchObj()
		if outParams == nil {
			return fmt.Errorf("ExecMethod_(Create) returned vt=%d", outParamsVar.vt)
		}

		rvVar, err := winCOMInvoke(outParams, "ReturnValue", winDispatchPropertyGet)
		if err != nil {
			return fmt.Errorf("read ReturnValue: %w", err)
		}
		defer winCOMVariantClear(&rvVar)
		rv, ok := winCOMVariantInt(rvVar)
		if !ok {
			return fmt.Errorf("unexpected ReturnValue vt=%d", rvVar.vt)
		}

		pidVar, _ := winCOMInvoke(outParams, "ProcessId", winDispatchPropertyGet)
		defer winCOMVariantClear(&pidVar)
		pid, _ := winCOMVariantInt(pidVar)
		if rv != 0 || pid <= 0 {
			return fmt.Errorf("Win32_Process.Create returned code %d (pid=%d)", rv, pid)
		}
		spawnedPID = pid
		return nil
	})
	return spawnedPID, err
}

// withWindowsTaskFolderCOM opens the root Task Scheduler 2.0 COM folder (`\`) with zero PowerShell.
func withWindowsTaskFolderCOM(fn func(folderDisp *winCOMObject) error) error {
	return withWindowsCOMApartment(func() error {
		var svc *winCOMObject
		hr, _, _ := procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&guidCLSIDTaskScheduler)),
			0,
			winCLSCTXAll,
			uintptr(unsafe.Pointer(&guidIIDIDispatch)),
			uintptr(unsafe.Pointer(&svc)),
		)
		if int32(hr) < 0 || svc == nil {
			return fmt.Errorf("CoCreateInstance(Schedule.Service): hr=0x%08x", uint32(hr))
		}
		defer winCOMRelease(svc)

		res, err := winCOMInvoke(svc, "Connect", winDispatchMethod)
		winCOMVariantClear(&res)
		if err != nil {
			return fmt.Errorf("Schedule.Service.Connect: %w", err)
		}

		bRoot, err := winCOMAllocBSTR(`\`)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bRoot)
		folderVar, err := winCOMInvoke(svc, "GetFolder", winDispatchMethod, winCOMVariant{vt: winVTBSTR, val1: bRoot})
		if err != nil {
			return fmt.Errorf("Schedule.Service.GetFolder: %w", err)
		}
		defer winCOMVariantClear(&folderVar)
		folderDisp := folderVar.dispatchObj()
		if folderDisp == nil {
			return fmt.Errorf("GetFolder returned vt=%d", folderVar.vt)
		}
		return fn(folderDisp)
	})
}

func windowsTaskCOMGetState(taskName string) (int, error) {
	var state int
	err := withWindowsTaskFolderCOM(func(folderDisp *winCOMObject) error {
		bTask, err := winCOMAllocBSTR(taskName)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bTask)
		taskVar, err := winCOMInvoke(folderDisp, "GetTask", winDispatchMethod, winCOMVariant{vt: winVTBSTR, val1: bTask})
		if err != nil {
			return err
		}
		defer winCOMVariantClear(&taskVar)
		taskDisp := taskVar.dispatchObj()
		if taskDisp == nil {
			return fmt.Errorf("GetTask returned vt=%d", taskVar.vt)
		}
		stVar, err := winCOMInvoke(taskDisp, "State", winDispatchPropertyGet)
		if err != nil {
			return err
		}
		defer winCOMVariantClear(&stVar)
		v, ok := winCOMVariantInt(stVar)
		if !ok {
			return fmt.Errorf("unexpected task State vt=%d", stVar.vt)
		}
		state = v
		return nil
	})
	return state, err
}

func windowsTaskCOMStop(taskName string) error {
	return withWindowsTaskFolderCOM(func(folderDisp *winCOMObject) error {
		bTask, err := winCOMAllocBSTR(taskName)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bTask)
		taskVar, err := winCOMInvoke(folderDisp, "GetTask", winDispatchMethod, winCOMVariant{vt: winVTBSTR, val1: bTask})
		if err != nil {
			return err
		}
		defer winCOMVariantClear(&taskVar)
		taskDisp := taskVar.dispatchObj()
		if taskDisp == nil {
			return fmt.Errorf("GetTask returned vt=%d", taskVar.vt)
		}
		res, err := winCOMInvoke(taskDisp, "Stop", winDispatchMethod, winCOMVariant{vt: winVTI4, val1: 0})
		winCOMVariantClear(&res)
		return err
	})
}

func windowsTaskCOMRun(taskName string) error {
	return withWindowsTaskFolderCOM(func(folderDisp *winCOMObject) error {
		bTask, err := winCOMAllocBSTR(taskName)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bTask)
		taskVar, err := winCOMInvoke(folderDisp, "GetTask", winDispatchMethod, winCOMVariant{vt: winVTBSTR, val1: bTask})
		if err != nil {
			return err
		}
		defer winCOMVariantClear(&taskVar)
		taskDisp := taskVar.dispatchObj()
		if taskDisp == nil {
			return fmt.Errorf("GetTask returned vt=%d", taskVar.vt)
		}
		res, err := winCOMInvoke(taskDisp, "Run", winDispatchMethod, winCOMVariant{vt: winVTNull})
		defer winCOMVariantClear(&res)
		if err != nil {
			return err
		}
		if res.dispatchObj() == nil {
			return fmt.Errorf("task.Run returned empty RunningTask (vt=%d)", res.vt)
		}
		return nil
	})
}

func windowsTaskCOMDelete(taskName string) error {
	return withWindowsTaskFolderCOM(func(folderDisp *winCOMObject) error {
		bTask, err := winCOMAllocBSTR(taskName)
		if err != nil {
			return err
		}
		defer winCOMFreeBSTR(bTask)
		res, err := winCOMInvoke(
			folderDisp,
			"DeleteTask",
			winDispatchMethod,
			winCOMVariant{vt: winVTBSTR, val1: bTask},
			winCOMVariant{vt: winVTI4, val1: 0},
		)
		winCOMVariantClear(&res)
		return err
	})
}
