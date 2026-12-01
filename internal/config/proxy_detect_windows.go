//go:build windows

package config

import (
	"net/url"
	"syscall"
	"unsafe"
)

const internetSettingsSubKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// detectSystemProxy reads the current user's Windows Internet Settings registry
// (`ProxyEnable` and `ProxyServer`) without spawning any subprocesses.
func detectSystemProxy() *url.URL {
	subKeyPtr, err := syscall.UTF16PtrFromString(internetSettingsSubKey)
	if err != nil {
		return nil
	}
	var key syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subKeyPtr, 0, syscall.KEY_QUERY_VALUE, &key); err != nil {
		return nil
	}
	defer syscall.RegCloseKey(key)

	enabled, ok := queryRegDWORD(key, "ProxyEnable")
	if !ok || enabled == 0 {
		return nil
	}
	rawServer, ok := queryRegString(key, "ProxyServer")
	if !ok || rawServer == "" {
		return nil
	}
	return parseWindowsProxyServer(rawServer)
}

func queryRegDWORD(key syscall.Handle, valueName string) (uint32, bool) {
	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return 0, false
	}
	var valType uint32
	var val uint32
	size := uint32(unsafe.Sizeof(val))
	if err := syscall.RegQueryValueEx(key, namePtr, nil, &valType, (*byte)(unsafe.Pointer(&val)), &size); err != nil {
		return 0, false
	}
	if valType != syscall.REG_DWORD {
		return 0, false
	}
	return val, true
}

func queryRegString(key syscall.Handle, valueName string) (string, bool) {
	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return "", false
	}
	var valType uint32
	var size uint32
	if err := syscall.RegQueryValueEx(key, namePtr, nil, &valType, nil, &size); err != nil {
		return "", false
	}
	if (valType != syscall.REG_SZ && valType != syscall.REG_EXPAND_SZ) || size == 0 || size > 16*1024 {
		return "", false
	}
	buf := make([]uint16, (size+1)/2)
	bufLen := uint32(len(buf) * 2)
	if err := syscall.RegQueryValueEx(key, namePtr, nil, &valType, (*byte)(unsafe.Pointer(&buf[0])), &bufLen); err != nil {
		return "", false
	}
	if valType != syscall.REG_SZ && valType != syscall.REG_EXPAND_SZ {
		return "", false
	}
	return syscall.UTF16ToString(buf[:bufLen/2]), true
}
