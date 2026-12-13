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
	s.indexWatcher = watcher
	watcher.sync(s, []string{".", "model"})
	if !s.indexWatchActive.Load() || s.indexWatchCoverage.Load() == 0 {
		t.Fatal("the complete project directory was not watched")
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
	s.retireSourceIndexInventory()
	watcher.sync(s, nil)
	watcher.sync(s, []string{".", "model"})
	if s.indexWatchActive.Load() || s.indexWatchCoverage.Load() != 0 {
		t.Fatal("a removed project retained a directory watch")
	}
}

func TestSourceWatcherInvalidatesModelInventoryForSkippedDirectory(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	s.indexWake = make(chan struct{}, 1)
	watcher := newSourceIndexWatcher(t.Context())
	if watcher == nil {
		t.Skip("filesystem notifications are unavailable")
	}
	defer watcher.close()
	s.updateSourceIndexInventory(t.Context(), s.indexGeneration.Load(), watcher)
	if _, status := s.observedModelFiles(); status != "ready" {
		t.Fatal("the initial root did not qualify for an observed listing")
	}
	if err := os.Mkdir(filepath.Join(s.workspace, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.indexWake:
		if _, status := s.observedModelFiles(); status == "ready" || s.indexWatchChanges.Load() == 0 {
			t.Fatal("the new directory did not invalidate browsing metadata")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the new directory did not wake the indexer")
	}
}
