package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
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
	event         uint64
}

func (p sourceIndexPreparation) current(project *Server) bool {
	return p.generation == project.indexGeneration.Load() && p.event == project.indexSourceEvents.Load()
}

// Priority hints share the ordinary worker and are coalesced per project.
// The worker observes the latest saved revision when it takes a hint.
type sourceIndexPriority struct {
	mu       sync.Mutex
	projects []*Server
}

func (q *sourceIndexPriority) add(project *Server) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !slices.Contains(q.projects, project) {
		q.projects = append(q.projects, project)
	}
}

func (q *sourceIndexPriority) pop() *Server {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.projects) == 0 {
		return nil
	}
	project := q.projects[0]
	q.projects[0] = nil
	q.projects = q.projects[1:]
	return project
}

func (q *sourceIndexPriority) pending() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.projects) > 0
}

func (q *sourceIndexPriority) next(preparations map[*Server]sourceIndexPreparation, seen map[*Server]bool) *Server {
	for project := q.pop(); project != nil; project = q.pop() {
		if project.indexInventoryRetired.Load() {
			continue
		}
		last := preparations[project]
		if last.current(project) && (seen[project] || last.ready || last.timedOut) {
			continue
		}
		return project
	}
	return nil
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
		s.queueSourceIndexPriority()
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
	watcher := newSourceIndexWatcher(ctx)
	priority := &sourceIndexPriority{}
	for _, app := range apps {
		app.indexContext, app.indexWatcher, app.indexWake = ctx, watcher, wake
		app.indexPriority = priority
	}
	go runSourceIndexing(ctx, wake, apps, watcher, priority, (*Server).prepareSourceIndex)
}

func (s *Server) wakeSourceIndex() {
	select {
	case s.indexWake <- struct{}{}:
	default:
	}
}

func (s *Server) queueSourceIndexPriority() {
	if s.indexPriority != nil && !s.indexInventoryRetired.Load() {
		s.indexPriority.add(s)
	}
}

func (s *Server) prioritizeColdSourceIndex() {
	if s.indexPriority == nil || !s.indexOpened.CompareAndSwap(false, true) {
		return
	}
	progress := s.indexProgress.Load()
	if progress == nil || progress.State == "queued" || progress.State == "stale" {
		s.queueSourceIndexPriority()
		s.wakeSourceIndex()
	}
}

func (s *Server) noticeWatchedSourceChange(semantic bool) {
	s.indexWatchEvents.Add(1)
	s.indexWatchChanges.Add(1)
	s.indexInventoryDirty.Store(true)
	defer s.wakeSourceIndex()
	defer s.scheduleSourceIndexInventory(false)
	if !semantic {
		return
	}
	s.indexJobsMu.Lock()
	event := s.indexSourceEvents.Add(1)
	generation := s.indexGeneration.Load()
	// Byte offsets from the old observation are unverified until we see
	// the new snapshot, even if normalization leaves the index valid.
	s.indexProjection.Store(nil)
	s.indexJobsMu.Unlock()
	ctx := s.indexContext
	if ctx == nil {
		ctx = context.Background()
	}
	_, _, _ = s.observeSourceSnapshot(ctx, generation, event, true)
}

// A committed edit supersedes any queued or running work for the old snapshot.
func (s *Server) invalidateSourceIndex() {
	s.indexJobsMu.Lock()
	defer s.indexJobsMu.Unlock()
	s.supersedeIndexJobs()
	s.indexProjection.Store(nil)
	if s.indexWake != nil {
		s.setIndexProgress("stale", 0, 0)
		s.indexSource.Store(nil)
		s.queueSourceIndexPriority()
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

func runSourceIndexing(ctx context.Context, wake <-chan struct{}, apps []*Server, watcher sourceIndexWatcher,
	priority *sourceIndexPriority, prepare func(*Server, context.Context, sourceIndexPreparation) (sourceIndexPreparation, bool)) {
	if watcher != nil {
		defer watcher.close()
	}
	preparations := make(map[*Server]sourceIndexPreparation)
	ticker := time.NewTicker(sourceIndexRescan)
	defer ticker.Stop()
	for ctx.Err() == nil {
		seen := make(map[*Server]bool)
		pending := false
		runProject := func(project *Server) {
			seen[project] = true
			last := preparations[project]
			if project.indexInventoryRetired.Load() || (last.ready && project.example != nil && last.current(project)) {
				return
			}
			project.scheduleSourceIndexInventory(false)
			next, more := prepare(project, ctx, last)
			preparations[project] = next
			pending = pending || more
		}
		for _, app := range apps {
			for _, id := range app.sourceIndexProjects() {
				if ctx.Err() != nil {
					return
				}
				// Give an opened or edited project a turn before the next
				// ordinary project. Always advance the ordinary sweep, even
				// when there are more priority hints to process.
				if urgent := priority.next(preparations, seen); urgent != nil {
					runProject(urgent)
				}
				project, _, err := app.project(id)
				if err != nil {
					continue
				}
				if seen[project] && preparations[project].current(project) {
					continue // The priority turn already prepared this revision.
				}
				runProject(project)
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
		if pending || priority.pending() {
			// Give interactive checks and edits a chance to use the native runner
			// between rounds.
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
	var openedExamples []string
	for id, project := range s.projectServers {
		if project.example != nil {
			openedExamples = append(openedExamples, id)
		}
	}
	s.catalogMu.Unlock()
	list, _ := projects.List(s.projectRoot())
	for _, project := range list {
		ids = append(ids, project.ID)
	}
	ids = append(ids, "workspace")
	// Unopened bundled examples do not compete with workspace projects for
	// the native checker. Opening an example queues it through project().
	slices.Sort(openedExamples)
	return append(ids, openedExamples...)
}

func (s *Server) storeObservedSourceRevision(generation, event uint64, revision *string, projection *projectionObservation, total int, watched bool) bool {
	s.indexJobsMu.Lock()
	defer s.indexJobsMu.Unlock()
	if generation != s.indexGeneration.Load() || event != s.indexSourceEvents.Load() {
		return false
	}
	previous := s.indexSource.Load()
	changed := previous != nil && (revision == nil || *previous != *revision)
	if watched && previous == nil && revision != nil {
		for key := range s.indexJobs {
			if *revision != hex.EncodeToString(key.snapshot[:]) {
				changed = true
				break
			}
		}
	}
	prioritize := watched && (changed || revision == nil)
	if prioritize {
		s.supersedeIndexJobs()
		if projection != nil {
			projection.generation = s.indexGeneration.Load()
		}
		s.setIndexProgress("stale", 0, total)
	} else if changed && revision != nil {
		s.setIndexProgressAt(generation, "stale", 0, total)
	}
	if previous == nil || changed {
		s.indexSource.Store(revision)
	}
	s.indexProjection.Store(projection)
	if prioritize {
		s.queueSourceIndexPriority()
	}
	return true
}

// sourceRevisionSnapshots normalizes the source for native indexing and keeps
// the exact byte identity needed by saved lexical projections.
func sourceRevisionSnapshots(files map[string]string) (normalized, exact [sha256.Size]byte) {
	for _, source := range files {
		if strings.Contains(source, "\r") {
			exact = sourceIndexSnapshot(files)
			normalizeEditorSources(files)
			return sourceIndexSnapshot(files), exact
		}
	}
	normalized = sourceIndexSnapshot(files)
	return normalized, normalized
}

// Serialize watcher and periodic observations through publication. File and
// diagram reads can proceed during the scan, but a multi-file edit (including
// rollback) must never be observed partway through.
func (s *Server) observeSourceSnapshot(ctx context.Context, generation, event uint64, watched bool) (map[string]string, [sha256.Size]byte, error) {
	s.indexObservationMu.Lock()
	defer s.indexObservationMu.Unlock()
	s.mu.RLock()
	defer s.mu.RUnlock()
	var snapshot [sha256.Size]byte
	if err := ctx.Err(); err != nil {
		return nil, snapshot, err
	}
	if generation != s.indexGeneration.Load() || event != s.indexSourceEvents.Load() {
		return nil, snapshot, errSourceIndexChanged
	}
	files, observation, err := s.readProjectionSnapshot(generation)
	if ctx.Err() != nil {
		return nil, snapshot, ctx.Err()
	}
	var revision *string
	var projection *projectionObservation
	if err == nil {
		normalized, exact := sourceRevisionSnapshots(files)
		snapshot = normalized
		nativeDigest := hex.EncodeToString(normalized[:])
		observation.revision = hex.EncodeToString(exact[:])
		revision, projection = &nativeDigest, &observation
	}
	if !s.storeObservedSourceRevision(generation, event, revision, projection, len(files), watched) {
		return nil, snapshot, errSourceIndexChanged
	}
	return files, snapshot, err
}

func (s *Server) prepareSourceIndex(ctx context.Context, last sourceIndexPreparation) (sourceIndexPreparation, bool) {
	generation := s.indexGeneration.Load()
	event := s.indexSourceEvents.Load()
	reconcile := last.event != event || last.generation != generation || time.Since(last.inventoriedAt) >= sourceIndexRescan
	if (last.ready || last.timedOut) && !reconcile {
		return last, false
	}
	if reconcile {
		last.event = event
		last.inventoriedAt = time.Now()
	}
	files, snapshot, err := s.observeSourceSnapshot(ctx, generation, event, false)
	if ctx.Err() != nil || generation != s.indexGeneration.Load() || errors.Is(err, errSourceIndexChanged) {
		return sourceIndexPreparation{}, false
	}
	if errors.Is(err, standards.ErrEmptySnapshot) {
		s.setIndexProgressAt(generation, "ready", 0, 0)
		return sourceIndexPreparation{key: sourceIndexKey{project: s}, generation: generation, event: event, inventoriedAt: last.inventoriedAt, ready: true}, false
	}
	if err != nil {
		s.setIndexProgressAt(generation, "unavailable", 0, 0)
		return sourceIndexPreparation{generation: generation, event: event, inventoriedAt: last.inventoriedAt}, false
	}
	total := len(files)
	runner, err := s.projectRunner()
	if err != nil {
		s.setIndexProgressAt(generation, "unavailable", 0, total)
		return sourceIndexPreparation{generation: generation, event: event, inventoriedAt: last.inventoriedAt}, false
	}
	key := sourceIndexKey{project: s, runner: runner, snapshot: snapshot}
	if key != last.key || last.generation != generation {
		if !s.cancelObsoleteSourceIndexes(key, generation) {
			return sourceIndexPreparation{}, false
		}
		last = sourceIndexPreparation{key: key, generation: generation, event: event, inventoriedAt: last.inventoriedAt}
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
		// A paged graph can keep working after the workspace sweep gives the
		// next project a turn. The native job uses the project lifetime.
		wait, cancel := context.WithTimeout(ctx, runner.Timeout)
		_, err := s.savedProjectGraph(wait, key, files, true)
		waitExpired := wait.Err() == context.DeadlineExceeded
		cancel()
		if waitExpired && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			return last, true
		}
		if !errors.Is(err, errSourceGraphBatches) {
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
