//go:build !linux

package server

import "context"

func newSourceIndexWatcher(context.Context) sourceIndexWatcher { return nil }
