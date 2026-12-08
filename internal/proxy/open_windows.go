//go:build windows

package proxy

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	winFileTypeDisk             = 0x0001
	winFileFlagOpenReparsePoint = 0x00200000
	winFileNameNormalized       = 0x00000000
)

var (
	kernel32DLL                  = syscall.NewLazyDLL("kernel32.dll")
	procGetFileType              = kernel32DLL.NewProc("GetFileType")
	procGetFinalPathNameByHandle = kernel32DLL.NewProc("GetFinalPathNameByHandleW")
)

func openRegularNoFollow(path string) (*os.File, error) {
	return openRegularNoFollowWithValidator(path, IsSafeReadableFilePath)
}

func openRegularNoFollowWithValidator(path string, validateFinalPath func(string) bool) (*os.File, error) {
	if hasUnsafeWindowsPathSyntax(path, "windows") {
		return nil, fmt.Errorf("%w: unsafe windows path syntax", os.ErrPermission)
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w: symlinks not allowed", os.ErrPermission)
	}

	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(
		pathPtr,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil,
		syscall.OPEN_EXISTING,
		winFileFlagOpenReparsePoint,
		0,
	)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(handle), path)
	if f == nil {
		_ = syscall.CloseHandle(handle)
		return nil, os.ErrInvalid
	}

	// Reject non-disk handles (pipes, consoles, DOS devices).
	fileType, _, _ := procGetFileType.Call(uintptr(handle))
	if uint32(fileType) != winFileTypeDisk {
		_ = f.Close()
		return nil, fmt.Errorf("%w: non-disk file handle", os.ErrPermission)
	}

	// Reject reparse points (symlinks/junctions) and directories on the opened handle.
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(handle, &info); err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		_ = f.Close()
		return nil, fmt.Errorf("%w: reparse point not allowed", os.ErrPermission)
	}
	if info.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 {
		_ = f.Close()
		return nil, fmt.Errorf("%w: directory not allowed", os.ErrPermission)
	}

	finalPath, err := getFinalPathNameByHandle(handle)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%w: failed to resolve final path: %v", os.ErrPermission, err)
	}
	finalPath = stripWindowsExtendedPathPrefix(finalPath)
	if finalPath == "" || (validateFinalPath != nil && !validateFinalPath(finalPath)) {
		_ = f.Close()
		return nil, fmt.Errorf("%w: resolved path is restricted", os.ErrPermission)
	}

	return f, nil
}

func getFinalPathNameByHandle(handle syscall.Handle) (string, error) {
	buf := make([]uint16, 512)
	for attempt := 0; attempt < 3; attempt++ {
		n, _, callErr := procGetFinalPathNameByHandle.Call(
			uintptr(handle),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
			uintptr(winFileNameNormalized),
		)
		if n == 0 {
			if callErr != nil && callErr != syscall.Errno(0) {
				return "", callErr
			}
			return "", fmt.Errorf("GetFinalPathNameByHandleW returned 0")
		}
		if int(n) < len(buf) {
			return syscall.UTF16ToString(buf[:n]), nil
		}
		buf = make([]uint16, n+1)
	}
	return "", fmt.Errorf("GetFinalPathNameByHandleW buffer grew repeatedly")
}
