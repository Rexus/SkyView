package server

import (
	"context"
	"encoding/hex"
	"errors"
	"time"

	"github.com/Rexus/SkyView/internal/standards"
)

type projectIndexProgress struct {
	State          string                     `json:"state"`
	Completed      int                        `json:"completed"`
	Total          int                        `json:"total"`
	Phase          standards.SourceIndexPhase `json:"phase,omitempty"`
	Failure        *sourceIndexFailure        `json:"failure,omitempty"`
	QueueMS        int64                      `json:"queueMs,omitempty"`
	NativeMS       int64                      `json:"nativeMs,omitempty"`
	ProcessingMS   int64                      `json:"processingMs,omitempty"`
	PublicationMS  int64                      `json:"publicationMs,omitempty"`
	NativeBudgetMS int64                      `json:"nativeBudgetMs,omitempty"`
	NativeRuns     uint64                     `json:"nativeRuns"`
	IndexedFiles   uint64                     `json:"indexedFiles"`
	WatchEvents    uint64                     `json:"watchEvents"`
	Watching       bool                       `json:"watching"`
	InventoryCount int                        `json:"inventoryCount"`
	InventoryState string                     `json:"inventoryState,omitempty"`

	generation   uint64
	phaseStarted time.Time
}

type sourceIndexFailure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (p *projectIndexProgress) addElapsed(now time.Time) {
	if p.phaseStarted.IsZero() {
		return
	}
	elapsed := now.Sub(p.phaseStarted).Milliseconds()
	switch p.Phase {
	case standards.SourceIndexQueue:
		p.QueueMS += elapsed
	case standards.SourceIndexNative:
		p.NativeMS += elapsed
	case standards.SourceIndexProcessing:
		p.ProcessingMS += elapsed
	case standards.SourceIndexPublication:
		p.PublicationMS += elapsed
	}
	p.phaseStarted = time.Time{}
}

func (p *projectIndexProgress) enter(phase standards.SourceIndexPhase, now time.Time) {
	if p.Phase == phase && !p.phaseStarted.IsZero() {
		return
	}
	p.addElapsed(now)
	p.Phase, p.phaseStarted = phase, now
}

func (s *Server) updateIndexProgress(generation uint64, update func(*projectIndexProgress)) {
	for generation == s.indexGeneration.Load() {
		previous := s.indexProgress.Load()
		next := projectIndexProgress{generation: generation}
		if previous != nil && previous.generation == generation {
			next = *previous
		}
		update(&next)
		if (previous != nil && *previous == next) || s.indexProgress.CompareAndSwap(previous, &next) {
			return
		}
	}
}

func (s *Server) setIndexProgress(state string, completed, total int) {
	s.setIndexProgressAt(s.indexGeneration.Load(), state, completed, total)
}

func (s *Server) setIndexProgressAt(generation uint64, state string, completed, total int) {
	now := time.Now()
	s.updateIndexProgress(generation, func(p *projectIndexProgress) {
		previous := p.State
		p.State, p.Completed, p.Total = state, completed, total
		switch state {
		case "stale":
			*p = projectIndexProgress{State: state, Total: total, generation: generation, Phase: standards.SourceIndexInventory}
		case "queued":
			p.enter(standards.SourceIndexQueue, now)
		case "preparing":
			if previous == "queued" || p.Failure != nil && p.Failure.Code == "timeout" {
				p.State = previous
			} else if p.Phase == "" {
				p.enter(standards.SourceIndexInventory, now)
			}
		case "ready":
			p.addElapsed(now)
			p.Phase, p.Failure = "", nil
		case "unavailable":
			p.addElapsed(now)
			if p.Phase == "" {
				p.Phase = standards.SourceIndexInventory
			}
			if p.Failure == nil {
				p.Failure = indexFailure(p.Phase, nil)
			}
		}
	})
}

// Observer updates belong to the same saved job and are discarded on edits or Retry.
func (s *Server) observeIndexJob(ctx context.Context, key sourceIndexKey, job *projectSourceIndexJob) context.Context {
	return standards.ObserveSourceIndex(ctx, func(phase standards.SourceIndexPhase, budget time.Duration) {
		s.indexJobsMu.Lock()
		defer s.indexJobsMu.Unlock()
		if !s.currentIndexJob(key, job) {
			return
		}
		s.updateIndexProgress(job.generation, func(p *projectIndexProgress) {
			p.State = "preparing"
			if phase == standards.SourceIndexQueue {
				p.State = "queued"
			}
			p.enter(phase, time.Now())
			p.Failure = nil
			if budget > 0 {
				p.NativeBudgetMS = budget.Milliseconds()
			}
		})
	})
}

// Called with indexJobsMu held, before the job result is released to readers.
func (s *Server) finishIndexJobProgress(key sourceIndexKey, job *projectSourceIndexJob) {
	if !s.currentIndexJob(key, job) {
		return
	}
	if job.err == nil && job.graph != nil {
		total := len(job.graph.files)
		s.setIndexProgressAt(job.generation, "ready", total, total)
		return
	}
	if job.err == nil {
		s.updateIndexProgress(job.generation, func(p *projectIndexProgress) { p.addElapsed(time.Now()) })
		return
	}
	if errors.Is(job.err, errSourceGraphBatches) {
		s.updateIndexProgress(job.generation, func(p *projectIndexProgress) {
			p.State = "queued"
			p.enter(standards.SourceIndexQueue, time.Now())
		})
		return
	}
	if errors.Is(job.err, standards.ErrBusy) || errors.Is(job.err, context.Canceled) ||
		errors.Is(job.err, errSourceIndexChanged) || errors.Is(job.err, standards.ErrSourceDeltaLimit) {
		return
	}
	s.updateIndexProgress(job.generation, func(p *projectIndexProgress) {
		p.State = "unavailable"
		p.addElapsed(time.Now())
		p.Failure = indexFailure(p.Phase, job.err)
	})
}

func (s *Server) currentIndexJob(key sourceIndexKey, job *projectSourceIndexJob) bool {
	if s.indexJobs[key] != job || job.generation != s.indexGeneration.Load() {
		return false
	}
	revision := s.indexSource.Load()
	return revision == nil || *revision == hex.EncodeToString(key.snapshot[:])
}

func indexFailure(phase standards.SourceIndexPhase, err error) *sourceIndexFailure {
	if errors.Is(err, context.DeadlineExceeded) && phase == standards.SourceIndexNative {
		return &sourceIndexFailure{Code: "timeout", Message: "The native checker reached its indexing time limit. Retry the reference index."}
	}
	message := "SkyView could not prepare the saved sources for indexing. Check that the project files and its standards bundle are available, then retry."
	switch phase {
	case standards.SourceIndexNative:
		message = "The native checker could not build the reference index. Check the project's standards bundle, then retry."
	case standards.SourceIndexProcessing:
		message = "SkyView could not process the reference data returned by the native checker. Retry the reference index."
	case standards.SourceIndexPublication:
		message = "SkyView could not publish the reference index. Check that the workspace cache can be written, then retry."
	}
	return &sourceIndexFailure{Code: "unavailable", Message: message}
}
