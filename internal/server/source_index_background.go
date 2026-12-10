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

type sourceIndexPreparation struct {
	key           sourceIndexKey
	generation    uint64
	inventoriedAt time.Time
	completed     int
	ready         bool
	timedOut      bool
	watcher       sourceIndexWatcher
}

func (s *Server) handleRetrySourceIndex(w http.ResponseWriter, _ *http.Request) {
	if s.indexWake == nil {
		writeError(w, http.StatusServiceUnavailable, "Background indexing is unavailable.", nil)
		return
	}
	s.indexJobsMu.Lock()
	status := s.indexProgress.Load()
	if status == nil || (status.State != "queued" && status.State != "preparing") || s.hasTimedOutSourceIndexJob() {
		total := 0
		if status != nil {
			total = status.Total
		}
		s.supersedeIndexJobs()
		editorIndexes.forgetProject(s)
		forgetSourceGraph(s)
		s.setIndexProgress("queued", 0, total)
		s.wakeSourceIndex()
	}
	s.indexJobsMu.Unlock()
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

func (s *Server) noticeWatchedSourceChange(semantic bool) {
	s.indexWatchEvents.Add(1)
	s.indexInventoryDirty.Store(true)
	if semantic {
		if revision := s.indexSource.Load(); revision != nil {
			files, err := s.nativeSnapshot("", nil)
			if err != nil {
				s.invalidateSourceIndex()
				return
			}
			normalizeEditorSources(files)
			snapshot := sourceIndexSnapshot(files)
			if hex.EncodeToString(snapshot[:]) != *revision && revision == s.indexSource.Load() {
				s.invalidateSourceIndex()
				return
			}
		}
	}
	s.wakeSourceIndex()
}

// A committed edit supersedes any queued or running work for the old snapshot.
func (s *Server) invalidateSourceIndex() {
	s.indexJobsMu.Lock()
	defer s.indexJobsMu.Unlock()
	s.supersedeIndexJobs()
	if s.indexWake != nil {
		s.setIndexProgress("stale", 0, 0)
		s.indexSource.Store(nil)
		s.wakeSourceIndex()
	}
}

func (s *Server) supersedeIndexJobs() {
	s.indexGeneration.Add(1)
	for key, job := range s.indexJobs {
		job.cancel()
		delete(s.indexJobs, key)
	}
}

func runSourceIndexing(ctx context.Context, wake <-chan struct{}, apps []*Server) {
	watcher := newSourceIndexWatcher(ctx)
	if watcher != nil {
		defer watcher.close()
	}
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
				last.watcher = watcher
				if last.ready && project.example != nil && last.generation == project.indexGeneration.Load() {
					continue // Bundled sources cannot change while the server is running.
				}
				next, more := project.prepareSourceIndex(ctx, last)
				preparations[project] = next
				pending = pending || more
			}
		}
		maps.DeleteFunc(preparations, func(project *Server, _ sourceIndexPreparation) bool {
			if seen[project] {
				return false
			}
			if watcher != nil {
				watcher.sync(project, nil)
			}
			return true
		})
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
			for project, last := range preparations {
				last.inventoriedAt = time.Time{}
				preparations[project] = last
			}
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

func (s *Server) storePreparedSourceRevision(generation uint64, revision *string, total int) bool {
	s.indexJobsMu.Lock()
	defer s.indexJobsMu.Unlock()
	if generation != s.indexGeneration.Load() {
		return false
	}
	if previous := s.indexSource.Load(); previous != nil && revision != nil {
		if *previous == *revision {
			return true
		}
		s.setIndexProgressAt(generation, "stale", 0, total)
	}
	s.indexSource.Store(revision)
	return true
}

func (s *Server) prepareSourceIndex(ctx context.Context, last sourceIndexPreparation) (sourceIndexPreparation, bool) {
	generation := s.indexGeneration.Load()
	reconcile := s.indexInventoryDirty.Swap(false) || last.generation != generation || time.Since(last.inventoriedAt) >= sourceIndexRescan
	if (last.ready || last.timedOut) && !reconcile {
		return last, false
	}
	if reconcile {
		inventory := s.scanSourceIndexInventory(ctx)
		if ctx.Err() == nil && generation == s.indexGeneration.Load() {
			s.indexInventory.Store(&inventory)
			if last.watcher != nil && s.example == nil {
				last.watcher.sync(s, inventory.directories)
			}
		}
		last.inventoriedAt = time.Now()
	}
	files, err := s.nativeSnapshot("", nil)
	if ctx.Err() != nil || generation != s.indexGeneration.Load() {
		return sourceIndexPreparation{}, false
	}
	if errors.Is(err, standards.ErrEmptySnapshot) {
		if !s.storePreparedSourceRevision(generation, nil, 0) {
			return sourceIndexPreparation{}, false
		}
		s.setIndexProgressAt(generation, "ready", 0, 0)
		return sourceIndexPreparation{key: sourceIndexKey{project: s}, generation: generation, inventoriedAt: last.inventoriedAt, ready: true}, false
	}
	if err != nil {
		if !s.storePreparedSourceRevision(generation, nil, 0) {
			return sourceIndexPreparation{}, false
		}
		s.setIndexProgressAt(generation, "unavailable", 0, 0)
		return sourceIndexPreparation{generation: generation, inventoriedAt: last.inventoriedAt}, false
	}
	total := len(files)
	normalizeEditorSources(files)
	snapshot := sourceIndexSnapshot(files)
	revision := hex.EncodeToString(snapshot[:])
	if !s.storePreparedSourceRevision(generation, &revision, total) {
		return sourceIndexPreparation{}, false
	}
	runner, err := s.projectRunner()
	if err != nil {
		s.setIndexProgressAt(generation, "unavailable", 0, total)
		return sourceIndexPreparation{generation: generation, inventoriedAt: last.inventoriedAt}, false
	}
	key := sourceIndexKey{project: s, runner: runner, snapshot: snapshot}
	if key != last.key || last.generation != generation {
		if !s.cancelObsoleteSourceIndexes(key, generation) {
			return sourceIndexPreparation{}, false
		}
		last = sourceIndexPreparation{key: key, generation: generation, inventoriedAt: last.inventoriedAt, watcher: last.watcher}
	}
	if last.ready {
		s.setIndexProgressAt(generation, "ready", total, total)
		return last, false
	}
	if last.timedOut {
		return last, false
	}
	if last.completed == 0 {
		s.setIndexProgressAt(generation, "preparing", 0, total)
		if _, err := s.savedProjectGraph(ctx, key, files, true); !errors.Is(err, standards.ErrSourceDeltaLimit) {
			if ctx.Err() != nil || generation != s.indexGeneration.Load() {
				return sourceIndexPreparation{}, false
			}
			if err != nil {
				last.timedOut = errors.Is(err, context.DeadlineExceeded)
				queued := errors.Is(err, standards.ErrBusy) || errors.Is(err, context.Canceled) || errors.Is(err, errSourceIndexChanged)
				if queued {
					s.setIndexProgressAt(generation, "queued", 0, total)
				} else {
					s.setIndexProgressAt(generation, "unavailable", 0, total)
				}
				return last, queued
			}
			last.ready, last.completed = true, total
			s.setIndexProgressAt(generation, "ready", total, total)
			return last, false
		}
	}
	names := slices.Sorted(maps.Keys(files))
	nextBatch := (last.completed/standards.SourceIndexBatchSize + 1) * standards.SourceIndexBatchSize
	end := min(nextBatch, total)
	for i := last.completed; i < end; i++ {
		if ctx.Err() != nil || generation != s.indexGeneration.Load() {
			return sourceIndexPreparation{}, false
		}
		s.setIndexProgressAt(generation, "preparing", i, total)
		fileKey := key
		fileKey.file = names[i]
		if _, err := s.savedProjectBatch(ctx, fileKey, files, names, true); err != nil {
			if ctx.Err() != nil || generation != s.indexGeneration.Load() {
				return sourceIndexPreparation{}, false
			}
			last.timedOut = errors.Is(err, context.DeadlineExceeded)
			state := "unavailable"
			if errors.Is(err, standards.ErrBusy) || errors.Is(err, context.Canceled) || errors.Is(err, errSourceIndexChanged) {
				state = "queued"
			}
			s.setIndexProgressAt(generation, state, i, total)
			return last, state == "queued"
		}
		last.completed++
	}
	if generation != s.indexGeneration.Load() {
		return sourceIndexPreparation{}, false
	}
	last.ready = end == total
	if last.ready {
		s.setIndexProgressAt(generation, "ready", total, total)
	}
	return last, !last.ready
}
