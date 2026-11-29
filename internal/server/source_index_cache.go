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
	project  *Server
	runner   *standards.Runner
	file     string
	snapshot [sha256.Size]byte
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

func (c *sourceIndexCache) lookup(key sourceIndexKey) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lookupLocked(key)
}

func (c *sourceIndexCache) lookupLocked(key sourceIndexKey) []byte {
	for i, entry := range c.recent {
		if entry.key == key {
			copy(c.recent[i:], c.recent[i+1:])
			c.recent[len(c.recent)-1] = entry
			return entry.payload
		}
	}
	return nil
}

func (c *sourceIndexCache) buildSaved(ctx context.Context, key sourceIndexKey, load func(context.Context) ([]byte, error)) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	if payload := c.lookupLocked(key); payload != nil {
		c.mu.Unlock()
		return payload, nil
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
		go c.finishSaved(context.WithoutCancel(ctx), key, job, load)
	}
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-job.done:
		return job.payload, job.err
	}
}

func (c *sourceIndexCache) finishSaved(ctx context.Context, key sourceIndexKey, job *sourceIndexJob, load func(context.Context) ([]byte, error)) {
	job.payload, job.err = load(ctx)
	if job.err == nil {
		c.remember(key, job.payload)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.saved, key)
	close(job.done)
}

func (c *sourceIndexCache) remember(key sourceIndexKey, payload []byte) {
	if len(payload) > sourceIndexCacheBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, entry := range c.recent {
		if entry.key == key {
			return
		}
	}
	for len(c.recent) >= sourceIndexCacheEntries || c.bytes+len(payload) > sourceIndexCacheBytes {
		c.bytes -= len(c.recent[0].payload)
		c.recent[0] = cachedSourceIndex{}
		c.recent = c.recent[1:]
	}
	c.recent = append(c.recent, cachedSourceIndex{key, payload})
	c.bytes += len(payload)
}
