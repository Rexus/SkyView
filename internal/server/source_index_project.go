package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
)

type projectSourceIndexJob struct {
	done       chan struct{}
	cancel     context.CancelFunc
	generation uint64
	payloads   map[string][]byte
	graph      *projectSourceGraph
	err        error
}

var editorLineEndings = strings.NewReplacer("\r\n", "\n", "\r", "\n")
var errSourceIndexChanged = errors.New("the project source changed during indexing")

func (s *Server) cancelObsoleteSourceIndexes(current sourceIndexKey, generation uint64) bool {
	s.indexJobsMu.Lock()
	defer s.indexJobsMu.Unlock()
	if generation != s.indexGeneration.Load() {
		return false
	}
	for key, job := range s.indexJobs {
		if key.snapshot != current.snapshot || key.runner != current.runner {
			job.cancel()
			delete(s.indexJobs, key)
		}
	}
	return true
}

func normalizeEditorSources(files map[string]string) {
	for name, source := range files {
		files[name] = editorLineEndings.Replace(source)
	}
}

func (s *Server) checkSourceIndexSnapshot(ctx context.Context, expected [32]byte, normalize bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	files, err := s.nativeSnapshot("", nil)
	if err != nil {
		return errSourceIndexChanged
	}
	if normalize {
		normalizeEditorSources(files)
	}
	if sourceIndexSnapshot(files) != expected {
		return errSourceIndexChanged
	}
	return nil
}

func (c *sourceIndexCache) savedPayload(key sourceIndexKey) []byte {
	c.mu.Lock()
	entry := c.lookupLocked(key)
	c.mu.Unlock()
	if entry.saved {
		return entry.payload
	}
	if path := key.persistedPath(); path != "" {
		if payload := key.cacheOwner().readSavedSourceIndex(path); payload != nil {
			c.remember(key, payload, true)
			return payload
		}
	}
	if entry.payload != nil {
		// Only an exact saved snapshot can promote a transient draft result.
		return c.publishSaved(key, entry.payload)
	}
	return nil
}

func (c *sourceIndexCache) publishSaved(key sourceIndexKey, payload []byte) []byte {
	if path := key.persistedPath(); path != "" {
		key.cacheOwner().storeSavedSourceIndex(path, payload)
	}
	c.remember(key, payload, true)
	return payload
}

// Interactive and background callers share work for each snapshot and batch.
// The job lifetime follows the server because switching files cancels the HTTP request.
func (s *Server) savedProjectSource(ctx context.Context, key sourceIndexKey, files map[string]string, names []string, background bool) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if payload := editorIndexes.savedPayload(key); payload != nil {
		return payload, nil
	}
	graph, err := s.savedProjectGraph(ctx, key, files, background)
	if err == nil {
		payload, err := graph.editorPayload(key.file)
		if err == nil {
			editorIndexes.remember(key, payload, true)
		}
		return payload, err
	}
	if !errors.Is(err, errSourceGraphBatches) {
		return nil, err
	}
	return s.savedProjectBatch(ctx, key, files, names, background)
}

func (s *Server) savedProjectBatch(ctx context.Context, key sourceIndexKey, files map[string]string, names []string, background bool) ([]byte, error) {
	if payload := editorIndexes.savedPayload(key); payload != nil {
		return payload, nil
	}
	if names == nil {
		names = slices.Sorted(maps.Keys(files))
	}
	index, found := slices.BinarySearch(names, key.file)
	if !found {
		return nil, fmt.Errorf("source file is outside the indexed snapshot")
	}
	start := index / standards.SourceIndexBatchSize * standards.SourceIndexBatchSize
	batch := names[start:min(start+standards.SourceIndexBatchSize, len(names))]
	// Retain the file's attempt if its batch or single-file fallback times out.
	// A later request joins it before trying the batch again.
	single := key
	single.singleFile = true
	job, err := s.runSourceIndexJob(ctx, single, func(ctx context.Context, job *projectSourceIndexJob) {
		s.finishSourceIndexFile(ctx, key, job, files, batch, background)
	})
	if err != nil {
		return nil, err
	}
	return job.payloads[key.file], nil
}

func (s *Server) finishSourceIndexFile(ctx context.Context, key sourceIndexKey, job *projectSourceIndexJob, files map[string]string, batch []string, background bool) {
	if job.err = ctx.Err(); job.err != nil {
		return
	}
	if payload := editorIndexes.savedPayload(key); payload != nil {
		job.payloads = map[string][]byte{key.file: payload}
		return
	}
	batchKey := key
	batchKey.file = batch[0]
	completed, err := s.sourceIndexBatch(ctx, batchKey, files, batch, background)
	if err != nil {
		job.err = err
		return
	}
	if payload := completed.payloads[key.file]; payload != nil {
		job.payloads = map[string][]byte{key.file: payload}
		return
	}
	// An oversized batch can omit a file. Keep the existing single-file limit.
	load := key.runner.IndexSource
	if background {
		load = key.runner.IndexSourceInBackground
	}
	index, err := load(ctx, files, key.file)
	if !errors.Is(err, standards.ErrBusy) {
		s.indexRuns.Add(1)
	}
	if err != nil {
		job.err = err
		return
	}
	s.indexFiles.Add(1)
	if job.err = s.checkSourceIndexSnapshot(ctx, key.snapshot, true); job.err != nil {
		return
	}
	payload, err := json.Marshal(index)
	if err != nil {
		job.err = err
		return
	}
	if job.err = ctx.Err(); job.err != nil {
		return
	}
	standards.ReportSourceIndexPhase(ctx, standards.SourceIndexPublication, 0)
	job.payloads = map[string][]byte{key.file: editorIndexes.publishSaved(key, payload)}
}

func (s *Server) sourceIndexBatch(ctx context.Context, key sourceIndexKey, files map[string]string, names []string, background bool) (*projectSourceIndexJob, error) {
	return s.runSourceIndexJob(ctx, key, func(ctx context.Context, job *projectSourceIndexJob) {
		s.finishSourceIndexBatch(ctx, key, job, files, names, background)
	})
}

func (s *Server) runSourceIndexJob(ctx context.Context, key sourceIndexKey, build func(context.Context, *projectSourceIndexJob)) (*projectSourceIndexJob, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.indexJobsMu.Lock()
	job := s.indexJobs[key]
	if job != nil {
		s.indexJobsMu.Unlock()
	} else {
		if s.indexJobs == nil {
			s.indexJobs = make(map[sourceIndexKey]*projectSourceIndexJob)
		}
		lifetime := s.indexContext
		if lifetime == nil {
			lifetime = context.WithoutCancel(ctx)
		}
		lifetime, cancel := context.WithCancel(lifetime)
		job = &projectSourceIndexJob{done: make(chan struct{}), cancel: cancel, generation: s.indexGeneration.Load()}
		s.indexJobs[key] = job
		s.indexJobsMu.Unlock()
		go s.finishProjectIndexJob(lifetime, key, job, build)
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-job.done:
		return job, job.err
	}
}

func (s *Server) finishProjectIndexJob(ctx context.Context, key sourceIndexKey, job *projectSourceIndexJob, build func(context.Context, *projectSourceIndexJob)) {
	build(s.observeIndexJob(ctx, key, job), job)
	job.cancel()
	s.indexJobsMu.Lock()
	defer s.indexJobsMu.Unlock()
	s.finishIndexJobProgress(key, job)
	// Retain the graph's batch decision and terminal native deadlines for
	// this snapshot. Polling and navigation share them with the worker.
	if errors.Is(job.err, errSourceGraphBatches) || errors.Is(job.err, context.DeadlineExceeded) {
		job.payloads, job.graph = nil, nil
	} else if s.indexJobs[key] == job {
		delete(s.indexJobs, key)
	}
	close(job.done)
}

// The caller holds indexJobsMu. Other completed jobs leave the map on finish.
func (s *Server) hasTimedOutSourceIndexJob() bool {
	for _, job := range s.indexJobs {
		select {
		case <-job.done:
			if errors.Is(job.err, context.DeadlineExceeded) {
				return true
			}
		default:
		}
	}
	return false
}

func (s *Server) finishSourceIndexBatch(ctx context.Context, batchKey sourceIndexKey, job *projectSourceIndexJob, files map[string]string, names []string, background bool) {
	job.payloads = make(map[string][]byte, len(names))
	key := batchKey
	var missing []string
	for _, name := range names {
		key.file = name
		if payload := editorIndexes.savedPayload(key); payload != nil {
			job.payloads[name] = payload
		} else {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 || ctx.Err() != nil {
		job.err = ctx.Err()
		return
	}
	load := key.runner.IndexSources
	if background {
		load = key.runner.IndexSourcesInBackground
	}
	indexes, err := load(ctx, files, missing)
	if !errors.Is(err, standards.ErrBusy) {
		s.indexRuns.Add(1)
	}
	if err != nil {
		job.err = err
		return
	}
	s.indexFiles.Add(uint64(len(indexes)))
	if err := s.checkSourceIndexSnapshot(ctx, batchKey.snapshot, true); err != nil {
		job.err = err
		return
	}
	standards.ReportSourceIndexPhase(ctx, standards.SourceIndexPublication, 0)
	for _, name := range missing {
		index, ok := indexes[name]
		if !ok || ctx.Err() != nil {
			continue
		}
		payload, err := json.Marshal(index)
		if err != nil {
			job.err = err
			return
		}
		key.file = name
		job.payloads[name] = editorIndexes.publishSaved(key, payload)
	}
	job.err = ctx.Err()
}
