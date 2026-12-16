//go:build !windows

package cockpit

import "fmt"

func readWindowsGenericCredential(_ string) ([]byte, bool, error) {
	return nil, false, fmt.Errorf("windows credential manager unsupported on this platform")
}

func writeWindowsGenericCredentialBytes(_, _ string, _ []byte) error {
	return fmt.Errorf("windows credential manager unsupported on this platform")
}

func writeWindowsGenericCredential(_, _, _ string) error {
	return fmt.Errorf("windows credential manager unsupported on this platform")
}

func deleteWindowsGenericCredential(_ string) error {
	return fmt.Errorf("windows credential manager unsupported on this platform")
}
