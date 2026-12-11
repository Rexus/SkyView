//go:build linux

package server

import (
	"os"
	"syscall"
)

func localFolderReadOnly(root *os.Root) bool {
	directory, err := root.Open(".")
	if err != nil {
		return false
	}
	defer directory.Close()
	// Linux statfs flag ST_RDONLY is trustworthy for the selected mount.
	// Absence does not imply the current account has write permission.
	const readOnly = 1
	var info syscall.Statfs_t
	return syscall.Fstatfs(int(directory.Fd()), &info) == nil && info.Flags&readOnly != 0
}
