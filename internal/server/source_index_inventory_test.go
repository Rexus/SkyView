package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type inventoryTestWatcher struct{ syncs int }

func (w *inventoryTestWatcher) sync(s *Server, directories []string) {
	w.syncs++
	s.indexWatchActive.Store(len(directories) > 0)
	s.indexWatchCoverage.CompareAndSwap(0, 1)
}

func (*inventoryTestWatcher) close() {}

type gatedInventoryTestWatcher struct {
	ctx     context.Context
	started chan *Server
	release chan struct{}
}

func (w gatedInventoryTestWatcher) sync(s *Server, _ []string) {
	select {
	case w.started <- s:
	case <-w.ctx.Done():
		return
	}
	select {
	case <-w.release:
	case <-w.ctx.Done():
	}
}

func (gatedInventoryTestWatcher) close() {}

func TestSourceInventoryQueuesBackgroundProjectsWithoutBlockingInteractive(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	watcher := gatedInventoryTestWatcher{ctx, make(chan *Server), make(chan struct{})}
	first, second, third, interactive := newServer(t.TempDir(), nil), newServer(t.TempDir(), nil), newServer(t.TempDir(), nil), newServer(t.TempDir(), nil)
	for _, project := range []*Server{first, second, third, interactive} {
		project.indexContext, project.indexWatcher = ctx, watcher
	}
	waitFor := func(project *Server) {
		t.Helper()
		select {
		case actual := <-watcher.started:
			if actual != project {
				t.Fatal("metadata worker ran a different project than expected")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("metadata worker did not run the queued project")
		}
	}
	first.scheduleSourceIndexInventory(false)
	waitFor(first)
	second.scheduleSourceIndexInventory(false)
	third.scheduleSourceIndexInventory(false)
	second.scheduleSourceIndexInventory(false)
	interactive.scheduleSourceIndexInventory(true)
	waitFor(interactive)
	// Unblock both active scans. The remaining projects have to run in order.
	watcher.release <- struct{}{}
	watcher.release <- struct{}{}
	waitFor(second)
	watcher.release <- struct{}{}
	waitFor(third)
	watcher.release <- struct{}{}
}

func TestObservedFileListingRequiresCurrentCompleteInventory(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	write := func(name string) {
		t.Helper()
		file := filepath.Join(s.workspace, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("package Example;"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(query, kind string, names ...string) []FileInfo {
		t.Helper()
		res := projectCall(t, s.Handler(), http.MethodGet, "/api/projects/workspace/files"+query, nil, http.StatusOK)
		var listing struct{ Files []FileInfo }
		if err := json.Unmarshal(res.Body.Bytes(), &listing); err != nil {
			t.Fatal(err)
		}
		timing := strings.Join(res.Header().Values("Server-Timing"), ", ")
		if !strings.Contains(timing, "catalog;dur=") || !strings.Contains(timing, `;desc="`+kind+`"`) {
			t.Fatalf("expected %s file discovery, got %q", kind, timing)
		}
		got := make([]string, len(listing.Files))
		for i, file := range listing.Files {
			got[i] = file.Name
		}
		if !slices.Equal(got, names) {
			t.Fatalf("expected %v, got %v", names, got)
		}
		return listing.Files
	}
	write("a/A.sysml")
	write("a-extra.sysml")
	write("library.kerml")
	write("node_modules/Skip.sysml")
	const observed = "?observed=1"
	read(observed, "fresh", "a-extra.sysml", "a/A.sysml")
	watcher := &inventoryTestWatcher{}
	s.updateSourceIndexInventory(t.Context(), s.indexGeneration.Load(), watcher)
	fresh := read("", "fresh", "a-extra.sysml", "a/A.sysml")
	if cached := read(observed, "observed", "a-extra.sysml", "a/A.sysml"); !slices.EqualFunc(fresh, cached, func(a, b FileInfo) bool {
		return a.Name == b.Name && a.Size == b.Size && a.Modified.Equal(b.Modified)
	}) {
		t.Fatal("observed files do not match exact file metadata")
	}
	s.indexWatchActive.Store(false)
	s.indexWatchCoverage.Store(0)
	s.indexInventoryBusy.Store(true)
	aged := *s.indexInventory.Load()
	aged.observedAt = time.Now().Add(-sourceInventoryRefreshAfter)
	s.indexInventory.Store(&aged)
	read(observed, "observed", "a-extra.sysml", "a/A.sysml")
	s.indexInventoryBusy.Store(false)
	s.indexWatchActive.Store(true)
	s.indexWatchCoverage.Store(1)
	write("Added.sysml")
	const added = "Added.sysml"
	read("", "fresh", added, "a-extra.sysml", "a/A.sysml")
	s.indexInventoryDirty.Store(true)
	read(observed, "fresh", added, "a-extra.sysml", "a/A.sysml")
	s.indexInventoryDirty.Store(false)
	s.indexWatchChanges.Add(1)
	read(observed, "fresh", added, "a-extra.sysml", "a/A.sysml")
	s.indexGeneration.Add(1)
	s.updateSourceIndexInventory(t.Context(), s.indexGeneration.Load(), watcher)
	if watcher.syncs != 1 {
		t.Fatal("a refreshed file list reattached a complete, unchanged set of directory watches")
	}
	read(observed, "observed", added, "a-extra.sysml", "a/A.sysml")
	aged = *s.indexInventory.Load()
	aged.observedAt = time.Now().Add(-sourceInventoryMaxAge)
	s.indexInventory.Store(&aged)
	read(observed, "fresh", added, "a-extra.sysml", "a/A.sysml")
	write("bin/Generated.sysml")
	s.updateSourceIndexInventory(t.Context(), s.indexGeneration.Load(), watcher)
	if inventory := s.indexInventory.Load(); inventory.State != "ready" || inventory.modelSetComplete {
		t.Fatal("inventory claimed to cover a folder included only by the exact listing")
	}
	read(observed, "fresh", added, "a-extra.sysml", "a/A.sysml", "bin/Generated.sysml")
}

func TestObservedFileListingRejectsReplacedProjectRoot(t *testing.T) {
	parent := t.TempDir()
	root, replacement := filepath.Join(parent, "project"), filepath.Join(parent, "replacement")
	for dir, name := range map[string]string{root: "Previous.sysml", replacement: "Current.sysml"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("package Example;"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := newServer(root, nil)
	s.updateSourceIndexInventory(t.Context(), s.indexGeneration.Load(), nil)
	if files, status := s.observedModelFiles(); status != "ready" || len(files) != 1 || files[0].Name != "Previous.sysml" {
		t.Fatalf("initial observed listing unavailable: %v (%s)", files, status)
	}
	if err := os.Rename(root, filepath.Join(parent, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, root); err != nil {
		t.Fatal(err)
	}
	if files, status := s.observedModelFiles(); status != "changed" || len(files) != 0 {
		t.Fatalf("replaced project root returned old metadata: %v (%s)", files, status)
	}
	s.updateSourceIndexInventory(t.Context(), s.indexGeneration.Load(), nil)
	if files, status := s.observedModelFiles(); status != "ready" || len(files) != 1 || files[0].Name != "Current.sysml" {
		t.Fatalf("replacement listing unavailable after recheck: %v (%s)", files, status)
	}
}
