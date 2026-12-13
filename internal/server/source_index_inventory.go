package server

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
)

type sourceIndexFile struct {
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type sourceIndexInventory struct {
	State            string            `json:"state"`
	Files            []sourceIndexFile `json:"files"`
	directories      []string
	modelFiles       []FileInfo
	modelSetComplete bool
	treeIncomplete   bool
	observedAt       time.Time
	generation       uint64
	watchChanges     uint64
	scope            projects.Directory
	rootInfo         fs.FileInfo
}

type sourceInventoryWatch struct {
	directories []string
	scope       projects.Directory
	rootInfo    fs.FileInfo
	coverage    uint64
}

const (
	sourceInventoryRefreshAfter = 10 * time.Second
	sourceInventoryMaxAge       = 45 * time.Second
)

var errSourceInventoryLimit = errors.New("project inventory limit reached")
var sourceInventoryInteractive = make(chan struct{}, 1)
var sourceInventoryQueue struct {
	sync.Mutex
	projects []*Server
	running  bool
}

func (s *Server) scanSourceIndexInventory(ctx context.Context, filesystem fs.FS) sourceIndexInventory {
	inventory := sourceIndexInventory{
		State: "ready", Files: []sourceIndexFile{}, directories: []string{"."},
		modelFiles: []FileInfo{}, modelSetComplete: true,
	}
	visited := 0
	err := fs.WalkDir(filesystem, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		visited++
		if visited > 4*projects.MaxEntries {
			return errSourceInventoryLimit
		}
		if !visibleProjectPath(name) || strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if !s.recursive {
				return fs.SkipDir
			}
			switch strings.ToLower(entry.Name()) {
			case "node_modules", "bin", "__pycache__":
				inventory.treeIncomplete = true
				// The exact model listing skips only the literal node_modules.
				if entry.Name() != "node_modules" {
					inventory.modelSetComplete = false
				}
				return fs.SkipDir
			}
			inventory.directories = append(inventory.directories, name)
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		kind := "supporting"
		switch path.Ext(name) {
		case ".sysml", ".kerml":
			kind = "model"
		case ".pem", ".key", ".pfx", ".p12", ".kdbx":
			inventory.treeIncomplete = true
			return nil
		}
		if len(inventory.Files) >= projects.MaxEntries {
			return errSourceInventoryLimit
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		inventory.Files = append(inventory.Files, sourceIndexFile{name, kind, info.Size(), info.ModTime()})
		if projects.ModelPath(name) {
			if info.Mode().IsRegular() {
				inventory.modelFiles = append(inventory.modelFiles, FileInfo{Name: name, Size: info.Size(), Modified: info.ModTime()})
			} else {
				inventory.modelSetComplete = false
			}
		}
		return nil
	})
	switch {
	case errors.Is(err, errSourceInventoryLimit):
		inventory.State = "limited"
	case err != nil:
		inventory = sourceIndexInventory{State: "unavailable", Files: []sourceIndexFile{}}
	}
	slices.SortFunc(inventory.modelFiles, func(a, b FileInfo) int { return strings.Compare(a.Name, b.Name) })
	return inventory
}

func (s *Server) sourceInventoryRefreshNeeded() bool {
	if s.indexInventoryRetired.Load() || s.indexContext == nil || s.indexContext.Err() != nil {
		return false
	}
	inventory := s.indexInventory.Load()
	return inventory == nil || !s.sourceInventoryIsCurrent(inventory) ||
		s.example == nil && time.Since(inventory.observedAt) >= sourceInventoryRefreshAfter
}

func (s *Server) scheduleSourceIndexInventory(interactive bool) {
	if s.indexInventoryBusy.Load() || !s.sourceInventoryRefreshNeeded() {
		return
	}
	if !interactive {
		s.queueSourceIndexInventory()
		return
	}
	if !s.indexInventoryBusy.CompareAndSwap(false, true) {
		return
	}
	select {
	case sourceInventoryInteractive <- struct{}{}:
	default:
		s.indexInventoryBusy.Store(false)
		return
	}
	go func() {
		defer s.indexInventoryBusy.Store(false)
		defer func() { <-sourceInventoryInteractive }()
		s.refreshSourceIndexInventory()
	}()
}

func (s *Server) queueSourceIndexInventory() {
	if !s.indexInventoryQueued.CompareAndSwap(false, true) {
		return
	}
	sourceInventoryQueue.Lock()
	defer sourceInventoryQueue.Unlock()
	sourceInventoryQueue.projects = append(sourceInventoryQueue.projects, s)
	if !sourceInventoryQueue.running {
		sourceInventoryQueue.running = true
		go drainSourceInventoryQueue()
	}
}

func drainSourceInventoryQueue() {
	for {
		sourceInventoryQueue.Lock()
		if len(sourceInventoryQueue.projects) == 0 {
			sourceInventoryQueue.projects = nil
			sourceInventoryQueue.running = false
			sourceInventoryQueue.Unlock()
			return
		}
		project := sourceInventoryQueue.projects[0]
		sourceInventoryQueue.projects[0] = nil
		sourceInventoryQueue.projects = sourceInventoryQueue.projects[1:]
		sourceInventoryQueue.Unlock()
		claimed := project.indexInventoryBusy.CompareAndSwap(false, true)
		project.indexInventoryQueued.Store(false)
		if claimed {
			project.refreshSourceIndexInventory()
			project.indexInventoryBusy.Store(false)
		}
	}
}

func (s *Server) refreshSourceIndexInventory() {
	if s.sourceInventoryRefreshNeeded() {
		s.updateSourceIndexInventory(s.indexContext, s.indexGeneration.Load(), s.indexWatcher)
	}
}

func (s *Server) retireSourceIndexInventory() {
	s.indexInventoryRetired.Store(true)
	s.invalidateSourceIndex()
	if watcher := s.indexWatcher; watcher != nil {
		go watcher.sync(s, nil)
	}
}

func (s *Server) updateSourceIndexInventory(ctx context.Context, generation uint64, watcher sourceIndexWatcher) {
	if s.indexInventoryRetired.Load() {
		return
	}
	changes := s.indexWatchChanges.Load()
	directory := s.projectDirectory()
	inventory := s.readSourceIndexInventory(ctx, directory)
	if s.indexInventoryRetired.Load() || ctx.Err() != nil || generation != s.indexGeneration.Load() || changes != s.indexWatchChanges.Load() || directory != s.projectDirectory() {
		return
	}
	inventory.observedAt, inventory.generation, inventory.watchChanges = time.Now(), generation, changes
	s.indexInventoryDirty.Store(false)
	s.indexInventory.Store(&inventory)
	s.syncSourceInventoryWatcher(watcher, &inventory)
}

func (s *Server) readSourceIndexInventory(ctx context.Context, directory projects.Directory) sourceIndexInventory {
	if s.example != nil {
		return s.scanSourceIndexInventory(ctx, s.example)
	}
	unavailable := sourceIndexInventory{State: "unavailable", Files: []sourceIndexFile{}}
	root, err := directory.Open()
	if err != nil {
		return unavailable
	}
	defer root.Close()
	original, err := root.Stat(".")
	if err != nil {
		return unavailable
	}
	inventory := s.scanSourceIndexInventory(ctx, root.FS())
	// Verify the observed directory still occupies this project scope.
	info, err := inventoryRootInfo(directory)
	if err != nil || !os.SameFile(original, info) {
		return unavailable
	}
	inventory.scope, inventory.rootInfo = directory, info
	return inventory
}

func inventoryRootInfo(directory projects.Directory) (fs.FileInfo, error) {
	root, err := directory.Open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Stat(".")
}

// Only the coalesced metadata worker changes this watch binding.
func (s *Server) syncSourceInventoryWatcher(watcher sourceIndexWatcher, inventory *sourceIndexInventory) {
	if watcher == nil || s.example != nil || s.indexInventoryRetired.Load() || inventory.generation != s.indexGeneration.Load() {
		return
	}
	previous := s.indexInventoryWatch
	coverage := s.indexWatchCoverage.Load()
	if previous != nil && inventory.rootInfo != nil && previous.rootInfo != nil && coverage != 0 && coverage == previous.coverage &&
		inventory.scope == previous.scope && os.SameFile(inventory.rootInfo, previous.rootInfo) &&
		slices.Equal(inventory.directories, previous.directories) {
		return
	}
	watcher.sync(s, inventory.directories)
	s.indexInventoryWatch = &sourceInventoryWatch{
		directories: inventory.directories, scope: inventory.scope, rootInfo: inventory.rootInfo,
		coverage: s.indexWatchCoverage.Load(),
	}
}

func (s *Server) sourceInventoryIsCurrent(inventory *sourceIndexInventory) bool {
	return !s.indexInventoryRetired.Load() && !s.indexInventoryDirty.Load() &&
		inventory.generation == s.indexGeneration.Load() && inventory.watchChanges == s.indexWatchChanges.Load()
}

func (s *Server) observedModelFiles() ([]FileInfo, string) {
	inventory, status := s.observedInventory()
	if inventory == nil {
		return nil, status
	}
	return inventory.modelFiles, status
}

func (s *Server) observedInventory() (*sourceIndexInventory, string) {
	inventory := s.indexInventory.Load()
	switch {
	case inventory == nil:
		return nil, "missing"
	case inventory.State != "ready":
		return nil, inventory.State
	case !inventory.modelSetComplete:
		return nil, "incomplete"
	case !s.sourceInventoryIsCurrent(inventory):
		return nil, "changed"
	case s.example == nil && time.Since(inventory.observedAt) >= sourceInventoryMaxAge:
		return nil, "expired"
	}
	if s.example == nil {
		directory := s.projectDirectory()
		info, err := inventoryRootInfo(directory)
		if err != nil || directory != inventory.scope || !os.SameFile(inventory.rootInfo, info) {
			s.indexInventoryDirty.Store(true)
			return nil, "changed"
		}
	}
	if !s.sourceInventoryIsCurrent(inventory) {
		return nil, "changed"
	}
	return inventory, "ready"
}

func (s *Server) handleSourceIndexInventory(w http.ResponseWriter, _ *http.Request) {
	s.scheduleSourceIndexInventory(true)
	w.Header().Set("Cache-Control", "no-store")
	if inventory := s.indexInventory.Load(); inventory != nil {
		writeJSON(w, http.StatusOK, inventory)
		return
	}
	writeJSON(w, http.StatusOK, sourceIndexInventory{State: "queued", Files: []sourceIndexFile{}})
}
