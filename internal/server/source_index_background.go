package server

import (
	"context"
	"encoding/hex"
	"maps"
	"slices"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
)

const sourceIndexRescan = 15 * time.Second

// StartSourceIndexing prepares saved indexes for this workspace until ctx ends.
// Call before the server starts accepting requests.
func (s *Server) StartSourceIndexing(ctx context.Context) {
	startSourceIndexing(ctx, []*Server{s})
}

func startSourceIndexing(ctx context.Context, apps []*Server) {
	wake := make(chan struct{}, 1)
	for _, app := range apps {
		app.indexContext, app.indexWake = ctx, wake
	}
	go runSourceIndexing(ctx, wake, apps)
}

func (s *Server) wakeSourceIndex() {
	select {
	case s.indexWake <- struct{}{}:
	default:
	}
}

func runSourceIndexing(ctx context.Context, wake <-chan struct{}, apps []*Server) {
	warmed := make(map[*Server]sourceIndexKey)
	ticker := time.NewTicker(sourceIndexRescan)
	defer ticker.Stop()
	for ctx.Err() == nil {
		seen := make(map[*Server]bool)
		for _, app := range apps {
			for _, id := range app.sourceIndexProjects() {
				if ctx.Err() != nil {
					return
				}
				project, _, err := app.project(id)
				if err != nil {
					continue
				}
				seen[project] = true
				last, prepared := warmed[project]
				if prepared && project.example != nil {
					continue // Bundled sources cannot change while the server is running.
				}
				key, changed := project.prepareSourceIndex(ctx, last)
				if changed {
					warmed[project] = key
				}
				if !prepared || changed {
					// Give interactive checks and edits a chance to use the native runner
					// before moving on to another project.
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Second):
					}
				}
			}
		}
		maps.DeleteFunc(warmed, func(project *Server, _ sourceIndexKey) bool { return !seen[project] })
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-ticker.C:
		}
	}
}

func (s *Server) sourceIndexProjects() []string {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	ids := slices.Sorted(maps.Keys(s.localProjects))
	list, _ := projects.List(s.projectRoot())
	for _, project := range list {
		ids = append(ids, project.ID)
	}
	ids = append(ids, "workspace")
	for _, project := range bundledProjects() {
		ids = append(ids, project.ID)
	}
	return ids
}

func (s *Server) prepareSourceIndex(ctx context.Context, last sourceIndexKey) (sourceIndexKey, bool) {
	files, err := s.nativeSnapshot("", nil)
	if err != nil || len(files) == 0 {
		s.indexSource.Store(nil)
		return sourceIndexKey{}, false
	}
	if ctx.Err() != nil {
		return sourceIndexKey{}, false
	}
	normalizeEditorSources(files)
	snapshot := sourceIndexSnapshot(files)
	revision := hex.EncodeToString(snapshot[:])
	if previous := s.indexSource.Load(); previous == nil || *previous != revision {
		s.indexSource.Store(&revision)
	}
	runner, err := s.projectRunner()
	if err != nil {
		return sourceIndexKey{}, false
	}
	key := sourceIndexKey{project: s, runner: runner, snapshot: snapshot}
	if key == last {
		return sourceIndexKey{}, false
	}
	names := slices.Sorted(maps.Keys(files))
	for _, name := range names[:min(len(names), sourceIndexDiskEntries)] {
		fileKey := key
		fileKey.file = name
		if _, err := s.savedProjectSource(ctx, fileKey, files, names); err != nil {
			return sourceIndexKey{}, false
		}
	}
	return key, true
}
