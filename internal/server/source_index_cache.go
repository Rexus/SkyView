package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/Rexus/SkyView/internal/standards"
)

type sourceIndexKey struct {
	project    *Server
	runner     *standards.Runner
	file       string
	snapshot   [sha256.Size]byte
	singleFile bool // Distinguishes a saved-file job from the batch anchored at the same file.
	renameFull bool // Exact native sites over the original bytes, without editor recovery.
	nativeEdit bool // Native bindings and diagnostics for a destructive edit preflight.
}

func sourceIndexSnapshot(files map[string]string) [sha256.Size]byte {
	hash := sha256.New()
	for _, file := range slices.Sorted(maps.Keys(files)) {
		source := files[file]
		// Lengths distinguish file boundaries even in an incomplete draft.
		fmt.Fprintf(hash, "%d:%s%d:%s", len(file), file, len(source), source)
	}
	return [sha256.Size]byte(hash.Sum(nil))
}

type cachedSourceIndex struct {
	key     sourceIndexKey
	payload []byte
	saved   bool
}

type sourceIndexJob struct {
	done    chan struct{}
	payload []byte
	err     error
}

// The budget is process-wide. A native project index can only be reused for
// the same project, runner and complete source snapshot.
var editorIndexes sourceIndexCache

type sourceIndexCache struct {
	mu     sync.Mutex
	recent []cachedSourceIndex
	bytes  int
	saved  map[sourceIndexKey]*sourceIndexJob
}

const sourceIndexCacheBytes = 8 << 20
const sourceIndexCacheEntries = 8

func (c *sourceIndexCache) forgetProject(project *Server) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recent = slices.DeleteFunc(c.recent, func(entry cachedSourceIndex) bool {
		if entry.key.project != project {
			return false
		}
		c.bytes -= len(entry.payload)
		return true
	})
}

func (c *sourceIndexCache) lookup(key sourceIndexKey) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lookupLocked(key).payload
}

func (c *sourceIndexCache) lookupLocked(key sourceIndexKey) cachedSourceIndex {
	for i, entry := range c.recent {
		if entry.key == key {
			copy(c.recent[i:], c.recent[i+1:])
			c.recent[len(c.recent)-1] = entry
			return entry
		}
	}
	return cachedSourceIndex{}
}

func (c *sourceIndexCache) buildSaved(ctx context.Context, key sourceIndexKey, load func(context.Context) ([]byte, error)) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	cached := c.lookupLocked(key)
	if cached.saved {
		c.mu.Unlock()
		return cached.payload, nil
	}
	job := c.saved[key]
	if job == nil {
		if c.saved == nil {
			c.saved = make(map[sourceIndexKey]*sourceIndexJob)
		}
		job = &sourceIndexJob{done: make(chan struct{})}
		c.saved[key] = job
		// The runner still limits concurrent jobs and applies its native deadline.
		// A caller can leave Code without discarding work for this saved snapshot.
		go c.finishSaved(context.WithoutCancel(ctx), key, job, cached.payload, load)
	}
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-job.done:
		return job.payload, job.err
	}
}

func (c *sourceIndexCache) finishSaved(ctx context.Context, key sourceIndexKey, job *sourceIndexJob, draft []byte, load func(context.Context) ([]byte, error)) {
	path := key.persistedPath()
	if path != "" {
		job.payload = key.cacheOwner().readSavedSourceIndex(path)
	}
	if job.payload == nil {
		// Once the exact draft is saved, promote its existing index without rerunning Java.
		job.payload = draft
		if job.payload == nil {
			job.payload, job.err = load(ctx)
		}
		if job.err == nil && path != "" {
			key.cacheOwner().storeSavedSourceIndex(path, job.payload)
		}
	}
	if job.err == nil {
		c.remember(key, job.payload, true)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.saved, key)
	close(job.done)
}

func (c *sourceIndexCache) remember(key sourceIndexKey, payload []byte, saved bool) {
	if len(payload) > sourceIndexCacheBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, entry := range c.recent {
		if entry.key == key {
			c.recent[i].saved = entry.saved || saved
			return
		}
	}
	for len(c.recent) >= sourceIndexCacheEntries || c.bytes+len(payload) > sourceIndexCacheBytes {
		c.bytes -= len(c.recent[0].payload)
		c.recent[0] = cachedSourceIndex{}
		c.recent = c.recent[1:]
	}
	c.recent = append(c.recent, cachedSourceIndex{key, payload, saved})
	c.bytes += len(payload)
}
