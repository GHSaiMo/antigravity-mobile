//go:build windows

package securefile

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	seFileObject = 1

	daclSecurityInformation          = 0x00000004
	protectedDaclSecurityInformation = 0x80000000

	grantAccess   = 1
	noInheritance = 0x0
	trusteeIsSID  = 0
	trusteeIsUser = 1

	fileAllAccess = 0x001F01FF

	seDaclPresent   = 0x0004
	seDaclProtected = 0x1000

	aclSizeInformationClass = 2

	accessAllowedAceType = 0x00
	inheritedAceFlag     = 0x10

	fileGenericRead  = 0x00120089
	fileGenericWrite = 0x00120116
)

type trustee struct {
	multipleTrustee          *trustee
	multipleTrusteeOperation uint32
	trusteeForm              uint32
	trusteeType              uint32
	sid                      *syscall.SID
}

type explicitAccess struct {
	accessPermissions uint32
	accessMode        uint32
	inheritance       uint32
	trustee           trustee
}

type aclSizeInformation struct {
	aceCount      uint32
	aclBytesInUse uint32
	aclBytesFree  uint32
}

type aceHeader struct {
	aceType  byte
	aceFlags byte
	aceSize  uint16
}

type accessAllowedAce struct {
	header   aceHeader
	mask     uint32
	sidStart uint32
}

var (
	modAdvapi32                     = syscall.NewLazyDLL("advapi32.dll")
	procSetEntriesInAclW            = modAdvapi32.NewProc("SetEntriesInAclW")
	procSetNamedSecurityInfoW       = modAdvapi32.NewProc("SetNamedSecurityInfoW")
	procGetNamedSecurityInfoW       = modAdvapi32.NewProc("GetNamedSecurityInfoW")
	procGetSecurityDescriptorControl = modAdvapi32.NewProc("GetSecurityDescriptorControl")
	procGetAclInformation           = modAdvapi32.NewProc("GetAclInformation")
	procGetAce                      = modAdvapi32.NewProc("GetAce")
	procEqualSid                    = modAdvapi32.NewProc("EqualSid")
)

func currentUserToken() (*syscall.Tokenuser, error) {
	tok, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return nil, fmt.Errorf("OpenCurrentProcessToken: %w", err)
	}
	defer tok.Close()
	tu, err := tok.GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("GetTokenUser: %w", err)
	}
	if tu == nil || tu.User.Sid == nil {
		return nil, fmt.Errorf("GetTokenUser returned empty user SID")
	}
	return tu, nil
}

func restrictOpenTempFile(f *os.File, tmpPath string) error {
	if err := f.Chmod(0o600); err != nil {
		return err
	}
	return restrictPathDACL(tmpPath)
}

func restrictExistingFile(path string) error {
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	return restrictPathDACL(path)
}

func restrictPathDACL(path string) error {
	tu, err := currentUserToken()
	if err != nil {
		return err
	}
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}

	ea := explicitAccess{
		accessPermissions: fileAllAccess,
		accessMode:        grantAccess,
		inheritance:       noInheritance,
		trustee: trustee{
			trusteeForm: trusteeIsSID,
			trusteeType: trusteeIsUser,
			sid:         tu.User.Sid,
		},
	}

	var newDACL uintptr
	r1, _, _ := procSetEntriesInAclW.Call(
		1,
		uintptr(unsafe.Pointer(&ea)),
		0,
		uintptr(unsafe.Pointer(&newDACL)),
	)
	runtime.KeepAlive(tu)
	runtime.KeepAlive(&ea)
	if r1 != 0 {
		return fmt.Errorf("SetEntriesInAclW: %w", syscall.Errno(r1))
	}
	if newDACL == 0 {
		return fmt.Errorf("SetEntriesInAclW returned nil DACL")
	}
	defer syscall.LocalFree(syscall.Handle(newDACL))

	r2, _, _ := procSetNamedSecurityInfoW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		seFileObject,
		daclSecurityInformation|protectedDaclSecurityInformation,
		0,
		0,
		newDACL,
		0,
	)
	runtime.KeepAlive(pathPtr)
	if r2 != 0 {
		return fmt.Errorf("SetNamedSecurityInfoW(%s): %w", path, syscall.Errno(r2))
	}
	return nil
}

func verifyPrivateFilePlatform(path string, _ os.FileInfo) error {
	tu, err := currentUserToken()
	if err != nil {
		return err
	}
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}

	var dacl, sd uintptr
	r1, _, _ := procGetNamedSecurityInfoW.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		seFileObject,
		daclSecurityInformation,
		0,
		0,
		uintptr(unsafe.Pointer(&dacl)),
		0,
		uintptr(unsafe.Pointer(&sd)),
	)
	runtime.KeepAlive(pathPtr)
	if r1 != 0 {
		return fmt.Errorf("GetNamedSecurityInfoW(%s): %w", path, syscall.Errno(r1))
	}
	if sd != 0 {
		defer syscall.LocalFree(syscall.Handle(sd))
	}

	var control uint16
	var revision uint32
	ok, _, e1 := procGetSecurityDescriptorControl.Call(
		sd,
		uintptr(unsafe.Pointer(&control)),
		uintptr(unsafe.Pointer(&revision)),
	)
	if ok == 0 {
		return fmt.Errorf("GetSecurityDescriptorControl: %w", e1)
	}
	if control&seDaclPresent == 0 {
		return fmt.Errorf("security descriptor has no DACL")
	}
	if control&seDaclProtected == 0 {
		return fmt.Errorf("DACL inheritance is still enabled (control=0x%04x)", control)
	}
	if dacl == 0 {
		return fmt.Errorf("DACL is NULL (grants full access to Everyone)")
	}

	var sizeInfo aclSizeInformation
	ok, _, e1 = procGetAclInformation.Call(
		dacl,
		uintptr(unsafe.Pointer(&sizeInfo)),
		uintptr(unsafe.Sizeof(sizeInfo)),
		aclSizeInformationClass,
	)
	if ok == 0 {
		return fmt.Errorf("GetAclInformation: %w", e1)
	}
	if sizeInfo.aceCount == 0 {
		return fmt.Errorf("DACL has 0 ACEs")
	}

	grantedCurrentUser := false
	for i := uint32(0); i < sizeInfo.aceCount; i++ {
		var ace *accessAllowedAce
		ok, _, e1 = procGetAce.Call(dacl, uintptr(i), uintptr(unsafe.Pointer(&ace)))
		if ok == 0 || ace == nil {
			return fmt.Errorf("GetAce(%d): %w", i, e1)
		}
		if ace.header.aceFlags&inheritedAceFlag != 0 {
			return fmt.Errorf("ACE[%d] is inherited (flags=0x%02x)", i, ace.header.aceFlags)
		}
		if ace.header.aceType != accessAllowedAceType {
			return fmt.Errorf("ACE[%d] has unexpected type 0x%02x", i, ace.header.aceType)
		}
		eq, _, _ := procEqualSid.Call(
			uintptr(unsafe.Pointer(&ace.sidStart)),
			uintptr(unsafe.Pointer(tu.User.Sid)),
		)
		runtime.KeepAlive(tu)
		if eq == 0 {
			return fmt.Errorf("ACE[%d] grants access to a principal other than current user", i)
		}
		if ace.mask&(fileGenericRead|fileGenericWrite) == (fileGenericRead | fileGenericWrite) {
			grantedCurrentUser = true
		}
	}
	if !grantedCurrentUser {
		return fmt.Errorf("DACL does not grant read/write access to current user")
	}
	return nil
}
