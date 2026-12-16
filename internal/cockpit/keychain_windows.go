//go:build windows

package cockpit

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	winErrNotFound          = syscall.Errno(1168)
	maxWinCredBlobBytes     = 256 * 1024
)

type winCredentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

var (
	modAdvapi32     = syscall.NewLazyDLL("advapi32.dll")
	procCredReadW   = modAdvapi32.NewProc("CredReadW")
	procCredWriteW  = modAdvapi32.NewProc("CredWriteW")
	procCredDeleteW = modAdvapi32.NewProc("CredDeleteW")
	procCredFree    = modAdvapi32.NewProc("CredFree")
)

func readWindowsGenericCredential(target string) ([]byte, bool, error) {
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return nil, false, err
	}
	var cred *winCredentialW
	r1, _, e1 := procCredReadW.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
		uintptr(unsafe.Pointer(&cred)),
	)
	runtime.KeepAlive(targetPtr)
	if r1 == 0 {
		if e1 == winErrNotFound {
			return nil, false, nil
		}
		if e1 != nil && e1 != syscall.Errno(0) {
			return nil, false, fmt.Errorf("CredReadW failed: %w", e1)
		}
		return nil, false, fmt.Errorf("CredReadW returned 0")
	}
	if cred == nil {
		return nil, false, nil
	}
	defer func() {
		_, _, _ = procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	}()

	size := int(cred.CredentialBlobSize)
	if size <= 0 || cred.CredentialBlob == nil {
		return nil, true, nil
	}
	if size > maxWinCredBlobBytes {
		return nil, false, fmt.Errorf("credential blob too large: %d bytes", size)
	}
	src := unsafe.Slice(cred.CredentialBlob, size)
	out := make([]byte, size)
	copy(out, src)
	return out, true, nil
}

func writeWindowsGenericCredentialBytes(target, user string, blob []byte) error {
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	userPtr, err := syscall.UTF16PtrFromString(user)
	if err != nil {
		return err
	}
	var blobPtr *byte
	if len(blob) > 0 {
		blobPtr = &blob[0]
	}
	cred := winCredentialW{
		Type:               credTypeGeneric,
		TargetName:         targetPtr,
		CredentialBlobSize: uint32(len(blob)),
		CredentialBlob:     blobPtr,
		Persist:            credPersistLocalMachine,
		UserName:           userPtr,
	}
	r1, _, e1 := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	runtime.KeepAlive(targetPtr)
	runtime.KeepAlive(userPtr)
	runtime.KeepAlive(blob)
	if r1 == 0 {
		if e1 != nil && e1 != syscall.Errno(0) {
			return fmt.Errorf("CredWriteW failed: %w", e1)
		}
		return fmt.Errorf("CredWriteW returned 0")
	}
	return nil
}

func writeWindowsGenericCredential(target, user, secret string) error {
	return writeWindowsGenericCredentialBytes(target, user, []byte(secret))
}

func deleteWindowsGenericCredential(target string) error {
	targetPtr, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	r1, _, e1 := procCredDeleteW.Call(
		uintptr(unsafe.Pointer(targetPtr)),
		uintptr(credTypeGeneric),
		0,
	)
	runtime.KeepAlive(targetPtr)
	if r1 == 0 {
		if e1 == winErrNotFound {
			return nil
		}
		if e1 != nil && e1 != syscall.Errno(0) {
			return fmt.Errorf("CredDeleteW failed: %w", e1)
		}
		return fmt.Errorf("CredDeleteW returned 0")
	}
	return nil
}
