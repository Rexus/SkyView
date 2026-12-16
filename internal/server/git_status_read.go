package server

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
)

const (
	gitStatusResponseWait = time.Second
	gitStatusRunTimeout   = 45 * time.Second
	gitStatusResultWindow = 5 * time.Second
)

var (
	gitStatusSlots      = make(chan struct{}, 2)
	errGitStatusPending = errors.New("Git status is being read")
	errGitStatusBusy    = errors.New("Git status is busy. Try again shortly.")
	errGitStatusChanged = errors.New("This checkout or its registration changed. Refresh Git status.")
)

type gitStatusTarget struct {
	checkout gitCheckout
	folders  [3]os.FileInfo
}

func identifyGitStatusTarget(checkout *gitCheckout) (gitStatusTarget, error) {
	target := gitStatusTarget{checkout: *checkout}
	for index, folder := range []projects.Directory{checkout.tree, checkout.metadata, checkout.common} {
		root, err := folder.Open()
		if err != nil {
			return gitStatusTarget{}, errGitStatusChanged
		}
		info, err := root.Stat(".")
		root.Close()
		if err != nil {
			return gitStatusTarget{}, errGitStatusChanged
		}
		target.folders[index] = info
	}
	return target, nil
}

func (target gitStatusTarget) matches(other gitStatusTarget) bool {
	if target.checkout != other.checkout {
		return false
	}
	for index, folder := range target.folders {
		if !os.SameFile(folder, other.folders[index]) {
			return false
		}
	}
	return true
}

// Keep at most one read for a registered checkout and no queued jobs. The
// project owns the scan even when a waiting browser leaves or has to poll.
type gitStatusReader struct {
	mu         sync.Mutex
	job        *gitStatusJob
	generation uint64
	retired    bool
}

type gitStatusJob struct {
	target     gitStatusTarget
	generation uint64
	cancel     context.CancelFunc
	done       chan struct{}
	detached   bool
	expires    time.Time
	state      gitProjectState
	err        error
}

type gitStatusScan func(context.Context) (gitProjectState, error)

func (reader *gitStatusReader) read(ctx, lifetime context.Context, target gitStatusTarget, refresh bool, scan gitStatusScan) (gitProjectState, error) {
	if err := ctx.Err(); err != nil {
		return gitProjectState{}, err
	}
	job, err := reader.start(lifetime, target, refresh, gitStatusRunTimeout, scan)
	if err != nil {
		return gitProjectState{}, err
	}
	return reader.wait(ctx, job, gitStatusResponseWait)
}

func (reader *gitStatusReader) start(lifetime context.Context, target gitStatusTarget, refresh bool, limit time.Duration, scan gitStatusScan) (*gitStatusJob, error) {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.retired {
		return nil, errGitStatusChanged
	}
	if job := reader.job; job != nil {
		switch {
		case !target.matches(job.target):
			reader.invalidateLocked()
		case job.expires.IsZero() || !refresh && time.Now().Before(job.expires):
			return job, nil
		default:
			reader.job = nil
		}
	}
	if lifetime == nil {
		lifetime = context.Background()
	}
	if err := lifetime.Err(); err != nil {
		return nil, err
	}
	select {
	case gitStatusSlots <- struct{}{}:
	default:
		return nil, errGitStatusBusy
	}
	ctx, cancel := context.WithTimeout(lifetime, limit)
	job := &gitStatusJob{target: target, generation: reader.generation, cancel: cancel, done: make(chan struct{})}
	reader.job = job
	go reader.run(ctx, job, scan)
	return job, nil
}

func (reader *gitStatusReader) run(ctx context.Context, job *gitStatusJob, scan gitStatusScan) {
	var state gitProjectState
	err := ctx.Err()
	if err == nil {
		state, err = scan(ctx)
	}
	if ctx.Err() != nil {
		state, err = gitProjectState{}, ctx.Err()
	}
	job.cancel()
	<-gitStatusSlots
	reader.mu.Lock()
	defer reader.mu.Unlock()
	job.state, job.err = state, err
	if reader.job == job {
		// A polling caller must be able to collect its result. Immediate reads
		// stay fresh for callers that just changed the checkout externally.
		if job.detached {
			job.expires = time.Now().Add(gitStatusResultWindow)
			time.AfterFunc(gitStatusResultWindow, func() {
				reader.mu.Lock()
				defer reader.mu.Unlock()
				if reader.job == job {
					reader.job = nil
				}
			})
		} else {
			reader.job = nil
		}
	}
	close(job.done)
}

func (reader *gitStatusReader) wait(ctx context.Context, job *gitStatusJob, duration time.Duration) (gitProjectState, error) {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	waitErr := errGitStatusPending
	select {
	case <-job.done:
	case <-ctx.Done():
		waitErr = ctx.Err()
	case <-timer.C:
	}
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if job.generation != reader.generation {
		return gitProjectState{}, errGitStatusChanged
	}
	select {
	case <-job.done:
		return job.state, job.err
	default:
		job.detached = true
		return gitProjectState{}, waitErr
	}
}

func (reader *gitStatusReader) invalidate() {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	reader.invalidateLocked()
}

func (reader *gitStatusReader) retire() {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	reader.retired = true
	reader.invalidateLocked()
}

func (reader *gitStatusReader) invalidateLocked() {
	reader.generation++
	if reader.job != nil {
		reader.job.cancel()
		reader.job = nil
	}
}
