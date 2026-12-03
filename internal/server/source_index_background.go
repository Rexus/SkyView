package server

import (
	"context"
	"encoding/hex"
	"errors"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

const sourceIndexRescan = 15 * time.Second

type projectIndexProgress struct {
	State     string `json:"state"`
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
}

type sourceIndexPreparation struct {
	key       sourceIndexKey
	completed int
	ready     bool
}

func (s *Server) setIndexProgress(state string, completed, total int) {
	next := projectIndexProgress{state, completed, total}
	if previous := s.indexProgress.Load(); previous == nil || *previous != next {
		s.indexProgress.Store(&next)
	}
}

func (s *Server) handleRetrySourceIndex(w http.ResponseWriter, _ *http.Request) {
	if s.indexWake == nil {
		writeError(w, http.StatusServiceUnavailable, "Background indexing is unavailable.", nil)
		return
	}
	status := s.indexProgress.Load()
	if status != nil && status.State == "unavailable" {
		queued := projectIndexProgress{State: "queued", Total: status.Total}
		if s.indexProgress.CompareAndSwap(status, &queued) {
			s.wakeSourceIndex()
		}
	}
	w.WriteHeader(http.StatusAccepted)
}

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

// A committed edit supersedes any queued or running work for the old snapshot.
func (s *Server) invalidateSourceIndex() {
	s.indexJobsMu.Lock()
	s.indexGeneration.Add(1)
	for key, job := range s.indexJobs {
		job.cancel()
		delete(s.indexJobs, key)
	}
	s.indexJobsMu.Unlock()
	if s.indexWake != nil {
		s.indexSource.Store(nil)
		s.setIndexProgress("stale", 0, 0)
		s.wakeSourceIndex()
	}
}

func runSourceIndexing(ctx context.Context, wake <-chan struct{}, apps []*Server) {
	preparations := make(map[*Server]sourceIndexPreparation)
	ticker := time.NewTicker(sourceIndexRescan)
	defer ticker.Stop()
	for ctx.Err() == nil {
		seen := make(map[*Server]bool)
		pending := false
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
				last := preparations[project]
				if last.ready && project.example != nil {
					continue // Bundled sources cannot change while the server is running.
				}
				next, more := project.prepareSourceIndex(ctx, last)
				preparations[project] = next
				pending = pending || more
			}
		}
		maps.DeleteFunc(preparations, func(project *Server, _ sourceIndexPreparation) bool { return !seen[project] })
		var nextRound <-chan time.Time
		if pending {
			// Give interactive checks and edits a chance to use the native runner
			// between rounds. Each project gets at most one batch per round.
			nextRound = time.After(500 * time.Millisecond)
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-ticker.C:
		case <-nextRound:
		}
	}
}

func (s *Server) sourceIndexProjects() []string {
	s.catalogMu.Lock()
	ids := slices.Sorted(maps.Keys(s.localProjects))
	s.catalogMu.Unlock()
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

func (s *Server) prepareSourceIndex(ctx context.Context, last sourceIndexPreparation) (sourceIndexPreparation, bool) {
	generation := s.indexGeneration.Load()
	files, err := s.nativeSnapshot("", nil)
	if ctx.Err() != nil || generation != s.indexGeneration.Load() {
		return sourceIndexPreparation{}, false
	}
	if errors.Is(err, standards.ErrEmptySnapshot) {
		s.indexSource.Store(nil)
		s.setIndexProgress("ready", 0, 0)
		return sourceIndexPreparation{key: sourceIndexKey{project: s}, ready: true}, false
	}
	if err != nil {
		s.indexSource.Store(nil)
		s.setIndexProgress("unavailable", 0, 0)
		return sourceIndexPreparation{}, false
	}
	total := len(files)
	normalizeEditorSources(files)
	snapshot := sourceIndexSnapshot(files)
	revision := hex.EncodeToString(snapshot[:])
	if previous := s.indexSource.Load(); previous == nil || *previous != revision {
		s.indexSource.Store(&revision)
	}
	runner, err := s.projectRunner()
	if err != nil {
		s.setIndexProgress("unavailable", 0, total)
		return sourceIndexPreparation{}, false
	}
	key := sourceIndexKey{project: s, runner: runner, snapshot: snapshot}
	if key != last.key {
		s.cancelObsoleteSourceIndexes(key)
		last = sourceIndexPreparation{key: key}
	}
	if last.ready {
		s.setIndexProgress("ready", total, total)
		return last, false
	}
	names := slices.Sorted(maps.Keys(files))
	nextBatch := (last.completed/standards.SourceIndexBatchSize + 1) * standards.SourceIndexBatchSize
	end := min(nextBatch, total)
	for i := last.completed; i < end; i++ {
		if ctx.Err() != nil || generation != s.indexGeneration.Load() {
			return sourceIndexPreparation{}, false
		}
		s.setIndexProgress("preparing", i, total)
		fileKey := key
		fileKey.file = names[i]
		if _, err := s.savedProjectSource(ctx, fileKey, files, names, true); err != nil {
			if ctx.Err() != nil || generation != s.indexGeneration.Load() {
				return sourceIndexPreparation{}, false
			}
			state := "unavailable"
			if errors.Is(err, standards.ErrBusy) || errors.Is(err, context.Canceled) {
				state = "queued"
			}
			s.setIndexProgress(state, i, total)
			return last, state == "queued"
		}
		last.completed++
	}
	if generation != s.indexGeneration.Load() {
		return sourceIndexPreparation{}, false
	}
	last.ready = end == total
	if last.ready {
		s.setIndexProgress("ready", total, total)
	}
	return last, !last.ready
}
