//go:build !linux

package server

import "os"

func localFolderReadOnly(_ *os.Root) bool { return false }
