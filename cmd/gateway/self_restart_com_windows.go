//go:build windows

package main

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"antigravity-mobile/internal/wincom"
)

const (
	winSWCDesktop       = 8
	winSWFONeedDispatch = 1
	winSVGIOBackground  = 0
	winSWHide           = 0
)

var (
	// Explorer ShellWindows -> Desktop ShellView -> IShellDispatch2.ShellExecute
	guidCLSIDShellWindows    = wincom.GUID{Data1: 0x9BA05972, Data2: 0xF6A8, Data3: 0x11CF, Data4: [8]byte{0xA4, 0x42, 0x00, 0xA0, 0xC9, 0x0A, 0x8F, 0x39}}
	guidIIDIShellWindows     = wincom.GUID{Data1: 0x85CB6900, Data2: 0x4D95, Data3: 0x11CF, Data4: [8]byte{0x96, 0x0C, 0x00, 0x80, 0xC7, 0xF4, 0xEE, 0x85}}
	guidIIDIServiceProvider  = wincom.GUID{Data1: 0x6D5140C1, Data2: 0x7436, Data3: 0x11CE, Data4: [8]byte{0x80, 0x34, 0x00, 0xAA, 0x00, 0x60, 0x09, 0xFA}}
	guidSIDSTopLevelBrowser  = wincom.GUID{Data1: 0x4C96BE40, Data2: 0x915C, Data3: 0x11CF, Data4: [8]byte{0x99, 0xD3, 0x00, 0xAA, 0x00, 0x4A, 0xE8, 0x37}}
	guidIIDIShellBrowser     = wincom.GUID{Data1: 0x000214E2, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	guidIIDIShellFolderViewD = wincom.GUID{Data1: 0xE7A1AF80, Data2: 0x4D96, Data3: 0x11CF, Data4: [8]byte{0x96, 0x0C, 0x00, 0x80, 0xC7, 0xF4, 0xEE, 0x85}}

	// WMI Scripting COM: WbemScripting.SWbemLocator
	guidCLSIDSWbemLocator = wincom.GUID{Data1: 0x76A64158, Data2: 0xCB41, Data3: 0x11D1, Data4: [8]byte{0x8B, 0x02, 0x00, 0x60, 0x08, 0x06, 0xD9, 0xB6}}
)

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
	return wincom.WithApartment(func() error {
		shellWindows, hr := wincom.CoCreateInstance(&guidCLSIDShellWindows, wincom.CLSCTXLocalServer, &guidIIDIShellWindows)
		if shellWindows == nil {
			return fmt.Errorf("CoCreateInstance(ShellWindows): hr=0x%08x", hr)
		}
		defer wincom.Release(shellWindows)

		var vEmpty1, vEmpty2 wincom.Variant
		var hwnd int32
		var deskDisp *wincom.Object
		// IShellWindows::FindWindowSW (vtable slot 15)
		rawHR, _, _ := syscall.SyscallN(
			shellWindows.Vtbl.Slots[15],
			uintptr(unsafe.Pointer(shellWindows)),
			uintptr(unsafe.Pointer(&vEmpty1)),
			uintptr(unsafe.Pointer(&vEmpty2)),
			winSWCDesktop,
			uintptr(unsafe.Pointer(&hwnd)),
			winSWFONeedDispatch,
			uintptr(unsafe.Pointer(&deskDisp)),
		)
		if int32(rawHR) < 0 || deskDisp == nil {
			return fmt.Errorf("FindWindowSW(SWC_DESKTOP): hr=0x%08x", uint32(rawHR))
		}
		defer wincom.Release(deskDisp)

		sp, err := wincom.QueryInterface(deskDisp, &guidIIDIServiceProvider)
		if err != nil {
			return fmt.Errorf("QI IServiceProvider: %w", err)
		}
		defer wincom.Release(sp)

		var sb *wincom.Object
		// IServiceProvider::QueryService (vtable slot 3)
		rawHR, _, _ = syscall.SyscallN(
			sp.Vtbl.Slots[3],
			uintptr(unsafe.Pointer(sp)),
			uintptr(unsafe.Pointer(&guidSIDSTopLevelBrowser)),
			uintptr(unsafe.Pointer(&guidIIDIShellBrowser)),
			uintptr(unsafe.Pointer(&sb)),
		)
		if int32(rawHR) < 0 || sb == nil {
			return fmt.Errorf("QueryService(IShellBrowser): hr=0x%08x", uint32(rawHR))
		}
		defer wincom.Release(sb)

		var sv *wincom.Object
		// IShellBrowser::QueryActiveShellView (vtable slot 15)
		rawHR, _, _ = syscall.SyscallN(
			sb.Vtbl.Slots[15],
			uintptr(unsafe.Pointer(sb)),
			uintptr(unsafe.Pointer(&sv)),
		)
		if int32(rawHR) < 0 || sv == nil {
			return fmt.Errorf("QueryActiveShellView: hr=0x%08x", uint32(rawHR))
		}
		defer wincom.Release(sv)

		var bgDisp *wincom.Object
		// IShellView::GetItemObject (vtable slot 15)
		rawHR, _, _ = syscall.SyscallN(
			sv.Vtbl.Slots[15],
			uintptr(unsafe.Pointer(sv)),
			winSVGIOBackground,
			uintptr(unsafe.Pointer(&wincom.IIDIDispatch)),
			uintptr(unsafe.Pointer(&bgDisp)),
		)
		if int32(rawHR) < 0 || bgDisp == nil {
			return fmt.Errorf("GetItemObject(SVGIO_BACKGROUND): hr=0x%08x", uint32(rawHR))
		}
		defer wincom.Release(bgDisp)

		sfvd, err := wincom.QueryInterface(bgDisp, &guidIIDIShellFolderViewD)
		if err != nil {
			return fmt.Errorf("QI IShellFolderViewDual: %w", err)
		}
		defer wincom.Release(sfvd)

		var appDisp *wincom.Object
		// IShellFolderViewDual::get_Application (vtable slot 7)
		rawHR, _, _ = syscall.SyscallN(
			sfvd.Vtbl.Slots[7],
			uintptr(unsafe.Pointer(sfvd)),
			uintptr(unsafe.Pointer(&appDisp)),
		)
		if int32(rawHR) < 0 || appDisp == nil {
			return fmt.Errorf("get_Application: hr=0x%08x", uint32(rawHR))
		}
		defer wincom.Release(appDisp)

		bFile, err := wincom.AllocBSTR(file)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bFile)
		bArgs, err := wincom.AllocBSTR(args)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bArgs)
		bDir, err := wincom.AllocBSTR(workDir)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bDir)
		bOp, err := wincom.AllocBSTR("open")
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bOp)

		res, err := wincom.Invoke(
			appDisp,
			"ShellExecute",
			wincom.DispatchMethod,
			wincom.Variant{VT: wincom.VTBSTR, Val1: bFile},
			wincom.Variant{VT: wincom.VTBSTR, Val1: bArgs},
			wincom.Variant{VT: wincom.VTBSTR, Val1: bDir},
			wincom.Variant{VT: wincom.VTBSTR, Val1: bOp},
			wincom.Variant{VT: wincom.VTI4, Val1: winSWHide},
		)
		res.Clear()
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
	err := wincom.WithApartment(func() error {
		locator, hr := wincom.CoCreateInstance(&guidCLSIDSWbemLocator, wincom.CLSCTXAll, &wincom.IIDIDispatch)
		if locator == nil {
			return fmt.Errorf("CoCreateInstance(SWbemLocator): hr=0x%08x", hr)
		}
		defer wincom.Release(locator)

		bServer, err := wincom.AllocBSTR(".")
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bServer)
		bNS, err := wincom.AllocBSTR(`root\cimv2`)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bNS)

		svcVar, err := wincom.Invoke(
			locator,
			"ConnectServer",
			wincom.DispatchMethod,
			wincom.Variant{VT: wincom.VTBSTR, Val1: bServer},
			wincom.Variant{VT: wincom.VTBSTR, Val1: bNS},
		)
		if err != nil {
			return fmt.Errorf("SWbemLocator.ConnectServer: %w", err)
		}
		defer svcVar.Clear()
		svcDisp := svcVar.DispatchObj()
		if svcDisp == nil {
			return fmt.Errorf("SWbemLocator.ConnectServer returned vt=%d", svcVar.VT)
		}

		// Build Win32_ProcessStartup instance with ShowWindow = 0 (SW_HIDE)
		bStartupCls, err := wincom.AllocBSTR("Win32_ProcessStartup")
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bStartupCls)
		startupClsVar, err := wincom.Invoke(svcDisp, "Get", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTBSTR, Val1: bStartupCls})
		if err != nil {
			return fmt.Errorf("Get(Win32_ProcessStartup): %w", err)
		}
		defer startupClsVar.Clear()
		startupCls := startupClsVar.DispatchObj()
		if startupCls == nil {
			return fmt.Errorf("Get(Win32_ProcessStartup) returned vt=%d", startupClsVar.VT)
		}
		startupInstVar, err := wincom.Invoke(startupCls, "SpawnInstance_", wincom.DispatchMethod)
		if err != nil {
			return fmt.Errorf("Win32_ProcessStartup.SpawnInstance_: %w", err)
		}
		defer startupInstVar.Clear()
		startupInst := startupInstVar.DispatchObj()
		if startupInst == nil {
			return fmt.Errorf("SpawnInstance_ returned vt=%d", startupInstVar.VT)
		}
		if _, err := wincom.Invoke(startupInst, "ShowWindow", wincom.DispatchPropertyPut, wincom.Variant{VT: wincom.VTI4, Val1: winSWHide}); err != nil {
			return fmt.Errorf("set ShowWindow=0: %w", err)
		}

		// Get Win32_Process class and SpawnInstance_ of Create's InParameters
		bProcCls, err := wincom.AllocBSTR("Win32_Process")
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bProcCls)
		procClsVar, err := wincom.Invoke(svcDisp, "Get", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTBSTR, Val1: bProcCls})
		if err != nil {
			return fmt.Errorf("Get(Win32_Process): %w", err)
		}
		defer procClsVar.Clear()
		procCls := procClsVar.DispatchObj()
		if procCls == nil {
			return fmt.Errorf("Get(Win32_Process) returned vt=%d", procClsVar.VT)
		}
		methodsVar, err := wincom.Invoke(procCls, "Methods_", wincom.DispatchPropertyGet)
		if err != nil {
			return fmt.Errorf("Win32_Process.Methods_: %w", err)
		}
		defer methodsVar.Clear()
		bCreate, err := wincom.AllocBSTR("Create")
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bCreate)
		createMethodVar, err := wincom.Invoke(methodsVar.DispatchObj(), "Item", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTBSTR, Val1: bCreate})
		if err != nil {
			return fmt.Errorf("Methods_.Item(Create): %w", err)
		}
		defer createMethodVar.Clear()
		inParamsClsVar, err := wincom.Invoke(createMethodVar.DispatchObj(), "InParameters", wincom.DispatchPropertyGet)
		if err != nil {
			return fmt.Errorf("Create.InParameters: %w", err)
		}
		defer inParamsClsVar.Clear()
		inParamsVar, err := wincom.Invoke(inParamsClsVar.DispatchObj(), "SpawnInstance_", wincom.DispatchMethod)
		if err != nil {
			return fmt.Errorf("InParameters.SpawnInstance_: %w", err)
		}
		defer inParamsVar.Clear()
		inParams := inParamsVar.DispatchObj()
		if inParams == nil {
			return fmt.Errorf("InParameters.SpawnInstance_ returned vt=%d", inParamsVar.VT)
		}

		bCmdLine, err := wincom.AllocBSTR(cmdLine)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bCmdLine)
		if _, err := wincom.Invoke(inParams, "CommandLine", wincom.DispatchPropertyPut, wincom.Variant{VT: wincom.VTBSTR, Val1: bCmdLine}); err != nil {
			return fmt.Errorf("set CommandLine: %w", err)
		}
		if wd := strings.TrimSpace(workDir); wd != "" {
			bWD, err := wincom.AllocBSTR(wd)
			if err != nil {
				return err
			}
			defer wincom.FreeBSTR(bWD)
			if _, err := wincom.Invoke(inParams, "CurrentDirectory", wincom.DispatchPropertyPut, wincom.Variant{VT: wincom.VTBSTR, Val1: bWD}); err != nil {
				return fmt.Errorf("set CurrentDirectory: %w", err)
			}
		}
		if _, err := wincom.Invoke(inParams, "ProcessStartupInformation", wincom.DispatchPropertyPut|wincom.DispatchPropertyPutRef, startupInstVar); err != nil {
			return fmt.Errorf("set ProcessStartupInformation: %w", err)
		}

		outParamsVar, err := wincom.Invoke(
			procCls,
			"ExecMethod_",
			wincom.DispatchMethod,
			wincom.Variant{VT: wincom.VTBSTR, Val1: bCreate},
			inParamsVar,
		)
		if err != nil {
			return fmt.Errorf("Win32_Process.ExecMethod_(Create): %w", err)
		}
		defer outParamsVar.Clear()
		outParams := outParamsVar.DispatchObj()
		if outParams == nil {
			return fmt.Errorf("ExecMethod_(Create) returned vt=%d", outParamsVar.VT)
		}

		rvVar, err := wincom.Invoke(outParams, "ReturnValue", wincom.DispatchPropertyGet)
		if err != nil {
			return fmt.Errorf("read ReturnValue: %w", err)
		}
		defer rvVar.Clear()
		rv, ok := rvVar.Int()
		if !ok {
			return fmt.Errorf("unexpected ReturnValue vt=%d", rvVar.VT)
		}

		pidVar, _ := wincom.Invoke(outParams, "ProcessId", wincom.DispatchPropertyGet)
		defer pidVar.Clear()
		pid, _ := pidVar.Int()
		if rv != 0 || pid <= 0 {
			return fmt.Errorf("Win32_Process.Create returned code %d (pid=%d)", rv, pid)
		}
		spawnedPID = pid
		return nil
	})
	return spawnedPID, err
}
