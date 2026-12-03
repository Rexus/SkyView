package server

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
)

type projectSourceIndexJob struct {
	done     chan struct{}
	cancel   context.CancelFunc
	payloads map[string][]byte
	err      error
}

var editorLineEndings = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func (s *Server) cancelObsoleteSourceIndexes(current sourceIndexKey) {
	s.indexJobsMu.Lock()
	defer s.indexJobsMu.Unlock()
	for key, job := range s.indexJobs {
		if key.snapshot != current.snapshot || key.runner != current.runner {
			job.cancel()
			delete(s.indexJobs, key)
		}
	}
}

func normalizeEditorSources(files map[string]string) {
	for name, source := range files {
		files[name] = editorLineEndings.Replace(source)
	}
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
	if names == nil {
		names = slices.Sorted(maps.Keys(files))
	}
	index, found := slices.BinarySearch(names, key.file)
	if !found {
		return nil, fmt.Errorf("source file is outside the indexed snapshot")
	}
	start := index / standards.SourceIndexBatchSize * standards.SourceIndexBatchSize
	batch := names[start:min(start+standards.SourceIndexBatchSize, len(names))]
	batchKey := key
	batchKey.file = batch[0]
	job, err := s.sourceIndexBatch(ctx, batchKey, files, batch, background)
	if err != nil {
		return nil, err
	}
	if payload := job.payloads[key.file]; payload != nil {
		return payload, nil
	}
	// An oversized batch can omit a file. Keep the existing single-file limit.
	return editorIndexes.buildSaved(ctx, key, func(ctx context.Context) ([]byte, error) {
		load := key.runner.IndexSource
		if background {
			load = key.runner.IndexSourceInBackground
		}
		index, err := load(ctx, files, key.file)
		if err != nil {
			return nil, err
		}
		return json.Marshal(index)
	})
}

func (s *Server) sourceIndexBatch(ctx context.Context, key sourceIndexKey, files map[string]string, names []string, background bool) (*projectSourceIndexJob, error) {
	s.indexJobsMu.Lock()
	job := s.indexJobs[key]
	if job == nil {
		if s.indexJobs == nil {
			s.indexJobs = make(map[sourceIndexKey]*projectSourceIndexJob)
		}
		lifetime := s.indexContext
		if lifetime == nil {
			lifetime = context.WithoutCancel(ctx)
		}
		lifetime, cancel := context.WithCancel(lifetime)
		job = &projectSourceIndexJob{done: make(chan struct{}), cancel: cancel}
		s.indexJobs[key] = job
		go s.finishSourceIndexBatch(lifetime, key, job, files, names, background)
	}
	s.indexJobsMu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-job.done:
		return job, job.err
	}
}

func (s *Server) finishSourceIndexBatch(ctx context.Context, batchKey sourceIndexKey, job *projectSourceIndexJob, files map[string]string, names []string, background bool) {
	defer func() {
		job.cancel()
		s.indexJobsMu.Lock()
		defer s.indexJobsMu.Unlock()
		if s.indexJobs[batchKey] == job {
			delete(s.indexJobs, batchKey)
		}
		close(job.done)
	}()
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
	if err != nil {
		job.err = err
		return
	}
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
