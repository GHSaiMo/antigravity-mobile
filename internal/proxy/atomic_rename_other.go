//go:build !windows

package proxy

func renameFileAtomic(src, dst string) error {
	return osRenameFunc(src, dst)
}
