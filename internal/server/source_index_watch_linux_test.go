package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSourceWatcherQueuesAReplacementInANestedFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "model"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := newServer(root, nil)
	s.indexWake = make(chan struct{}, 1)
	watcher := newSourceIndexWatcher(t.Context())
	if watcher == nil {
		t.Skip("filesystem notifications are unavailable")
	}
	defer watcher.close()
	watcher.sync(s, []string{".", "model"})
	if !s.indexWatchActive.Load() {
		t.Fatal("the project directory was not watched")
	}
	temp := filepath.Join(root, "model", ".editor-write")
	if err := os.WriteFile(temp, []byte("package Example;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(temp, filepath.Join(root, "model", "Example.sysml")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.indexWake:
		if n := s.indexWatchEvents.Load(); n != 1 {
			t.Fatalf("expected one coalesced notification, got %d", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the atomic model replacement did not wake the indexer")
	}
	watcher.sync(s, nil)
	if s.indexWatchActive.Load() {
		t.Fatal("a removed project retained a directory watch")
	}
}
