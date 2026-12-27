//go:build windows

package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"antigravity-mobile/internal/wincom"
)

// Task Scheduler 2.0 COM: Schedule.Service (CLSID_TaskScheduler)
var guidCLSIDTaskScheduler = wincom.GUID{
	Data1: 0x0F87369F,
	Data2: 0xA4E5,
	Data3: 0x4CFC,
	Data4: [8]byte{0xBD, 0x3E, 0x73, 0xE6, 0x15, 0x45, 0x72, 0xDD},
}

func runWindowsCOMWithContext[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	var zero T
	if ctx == nil {
		return fn()
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	type result struct {
		val T
		err error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := fn()
		ch <- result{val: v, err: err}
	}()
	select {
	case res := <-ch:
		return res.val, res.err
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// withWindowsTaskFolderCOM opens the root Task Scheduler 2.0 COM folder (`\`) in-process
// with zero PowerShell subprocesses.
func withWindowsTaskFolderCOM(fn func(folderDisp *wincom.Object) error) error {
	return wincom.WithApartment(func() error {
		svc, hr := wincom.CoCreateInstance(&guidCLSIDTaskScheduler, wincom.CLSCTXAll, &wincom.IIDIDispatch)
		if svc == nil {
			return fmt.Errorf("CoCreateInstance(Schedule.Service): hr=0x%08x", hr)
		}
		defer wincom.Release(svc)

		res, err := wincom.Invoke(svc, "Connect", wincom.DispatchMethod)
		res.Clear()
		if err != nil {
			return fmt.Errorf("Schedule.Service.Connect: %w", err)
		}

		bRoot, err := wincom.AllocBSTR(`\`)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bRoot)
		folderVar, err := wincom.Invoke(svc, "GetFolder", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTBSTR, Val1: bRoot})
		if err != nil {
			return fmt.Errorf("Schedule.Service.GetFolder: %w", err)
		}
		defer folderVar.Clear()
		folderDisp := folderVar.DispatchObj()
		if folderDisp == nil {
			return fmt.Errorf("GetFolder returned vt=%d", folderVar.VT)
		}
		return fn(folderDisp)
	})
}

func classifyWindowsTaskCOMError(err error) windowsTaskErrorKind {
	if err == nil {
		return windowsTaskErrNone
	}
	var invErr *wincom.InvokeError
	if errors.As(err, &invErr) {
		if kind := classifyWindowsTaskHRESULT(invErr.HR, invErr.SCode); kind != windowsTaskErrNone {
			return kind
		}
	}
	msg := err.Error()
	if IsWindowsTaskAccessDenied(msg) {
		return windowsTaskErrAccessDenied
	}
	if IsWindowsTaskNotFound(msg) {
		return windowsTaskErrNotFound
	}
	return windowsTaskErrOther
}

// WindowsTaskCOMGetState queries the Task Scheduler 2.0 COM TASK_STATE integer (0..4)
// for taskName in-process (~40ms, zero PowerShell).
func WindowsTaskCOMGetState(taskName string) (int, error) {
	name := strings.TrimSpace(taskName)
	if name == "" {
		return 0, errWindowsTaskNotFound
	}
	var state int
	err := withWindowsTaskFolderCOM(func(folderDisp *wincom.Object) error {
		bTask, err := wincom.AllocBSTR(name)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bTask)
		taskVar, err := wincom.Invoke(folderDisp, "GetTask", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTBSTR, Val1: bTask})
		if err != nil {
			return err
		}
		defer taskVar.Clear()
		taskDisp := taskVar.DispatchObj()
		if taskDisp == nil {
			return fmt.Errorf("GetTask returned vt=%d", taskVar.VT)
		}
		stVar, err := wincom.Invoke(taskDisp, "State", wincom.DispatchPropertyGet)
		if err != nil {
			return err
		}
		defer stVar.Clear()
		v, ok := stVar.Int()
		if !ok {
			return fmt.Errorf("unexpected task State vt=%d", stVar.VT)
		}
		state = v
		return nil
	})
	return state, err
}

// WindowsTaskCOMGetStateContext wraps WindowsTaskCOMGetState with context cancellation/deadline enforcement.
func WindowsTaskCOMGetStateContext(ctx context.Context, taskName string) (int, error) {
	return runWindowsCOMWithContext(ctx, func() (int, error) {
		return WindowsTaskCOMGetState(taskName)
	})
}

// WindowsTaskCOMGetXML reads IRegisteredTask.Xml directly via Schedule.Service COM in-process.
func WindowsTaskCOMGetXML(taskName string) ([]byte, error) {
	name := strings.TrimSpace(taskName)
	if name == "" {
		return nil, errWindowsTaskNotFound
	}
	var xmlBytes []byte
	err := withWindowsTaskFolderCOM(func(folderDisp *wincom.Object) error {
		bTask, err := wincom.AllocBSTR(name)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bTask)
		taskVar, err := wincom.Invoke(folderDisp, "GetTask", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTBSTR, Val1: bTask})
		if err != nil {
			return err
		}
		defer taskVar.Clear()
		taskDisp := taskVar.DispatchObj()
		if taskDisp == nil {
			return fmt.Errorf("GetTask returned vt=%d", taskVar.VT)
		}
		xmlVar, err := wincom.Invoke(taskDisp, "Xml", wincom.DispatchPropertyGet)
		if err != nil {
			return err
		}
		defer xmlVar.Clear()
		xmlStr, ok := xmlVar.BSTR()
		if !ok {
			return fmt.Errorf("unexpected task Xml vt=%d", xmlVar.VT)
		}
		xmlBytes = []byte(xmlStr)
		return nil
	})
	return xmlBytes, err
}

// WindowsTaskCOMGetXMLContext wraps WindowsTaskCOMGetXML with context cancellation/deadline enforcement.
func WindowsTaskCOMGetXMLContext(ctx context.Context, taskName string) ([]byte, error) {
	return runWindowsCOMWithContext(ctx, func() ([]byte, error) {
		return WindowsTaskCOMGetXML(taskName)
	})
}

// WindowsTaskCOMStop stops the named Windows scheduled task via Schedule.Service COM.
func WindowsTaskCOMStop(taskName string) error {
	name := strings.TrimSpace(taskName)
	if name == "" {
		return errWindowsTaskNotFound
	}
	return withWindowsTaskFolderCOM(func(folderDisp *wincom.Object) error {
		bTask, err := wincom.AllocBSTR(name)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bTask)
		taskVar, err := wincom.Invoke(folderDisp, "GetTask", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTBSTR, Val1: bTask})
		if err != nil {
			return err
		}
		defer taskVar.Clear()
		taskDisp := taskVar.DispatchObj()
		if taskDisp == nil {
			return fmt.Errorf("GetTask returned vt=%d", taskVar.VT)
		}
		res, err := wincom.Invoke(taskDisp, "Stop", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTI4, Val1: 0})
		res.Clear()
		return err
	})
}

// WindowsTaskCOMStopContext wraps WindowsTaskCOMStop with context cancellation/deadline enforcement.
func WindowsTaskCOMStopContext(ctx context.Context, taskName string) error {
	_, err := runWindowsCOMWithContext(ctx, func() (struct{}, error) {
		return struct{}{}, WindowsTaskCOMStop(taskName)
	})
	return err
}

// WindowsTaskCOMRun triggers the named Windows scheduled task via Schedule.Service COM.
func WindowsTaskCOMRun(taskName string) error {
	name := strings.TrimSpace(taskName)
	if name == "" {
		return errWindowsTaskNotFound
	}
	return withWindowsTaskFolderCOM(func(folderDisp *wincom.Object) error {
		bTask, err := wincom.AllocBSTR(name)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bTask)
		taskVar, err := wincom.Invoke(folderDisp, "GetTask", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTBSTR, Val1: bTask})
		if err != nil {
			return err
		}
		defer taskVar.Clear()
		taskDisp := taskVar.DispatchObj()
		if taskDisp == nil {
			return fmt.Errorf("GetTask returned vt=%d", taskVar.VT)
		}
		res, err := wincom.Invoke(taskDisp, "Run", wincom.DispatchMethod, wincom.Variant{VT: wincom.VTNull})
		defer res.Clear()
		if err != nil {
			return err
		}
		if res.DispatchObj() == nil {
			return fmt.Errorf("task.Run returned empty RunningTask (vt=%d)", res.VT)
		}
		return nil
	})
}

// WindowsTaskCOMRunContext wraps WindowsTaskCOMRun with context cancellation/deadline enforcement.
func WindowsTaskCOMRunContext(ctx context.Context, taskName string) error {
	_, err := runWindowsCOMWithContext(ctx, func() (struct{}, error) {
		return struct{}{}, WindowsTaskCOMRun(taskName)
	})
	return err
}

// WindowsTaskCOMDelete deletes the named Windows scheduled task via Schedule.Service COM.
func WindowsTaskCOMDelete(taskName string) error {
	name := strings.TrimSpace(taskName)
	if name == "" {
		return errWindowsTaskNotFound
	}
	return withWindowsTaskFolderCOM(func(folderDisp *wincom.Object) error {
		bTask, err := wincom.AllocBSTR(name)
		if err != nil {
			return err
		}
		defer wincom.FreeBSTR(bTask)
		res, err := wincom.Invoke(
			folderDisp,
			"DeleteTask",
			wincom.DispatchMethod,
			wincom.Variant{VT: wincom.VTBSTR, Val1: bTask},
			wincom.Variant{VT: wincom.VTI4, Val1: 0},
		)
		res.Clear()
		return err
	})
}

// WindowsTaskCOMDeleteContext wraps WindowsTaskCOMDelete with context cancellation/deadline enforcement.
func WindowsTaskCOMDeleteContext(ctx context.Context, taskName string) error {
	_, err := runWindowsCOMWithContext(ctx, func() (struct{}, error) {
		return struct{}{}, WindowsTaskCOMDelete(taskName)
	})
	return err
}
