package server

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Rexus/SkyView/internal/standards"
)

func TestSourceIndexProgressSeparatesPhaseDurations(t *testing.T) {
	now := time.Unix(1, 0)
	p := projectIndexProgress{}
	p.enter(standards.SourceIndexQueue, now)
	p.enter(standards.SourceIndexQueue, now.Add(time.Second))
	p.enter(standards.SourceIndexNative, now.Add(2*time.Second))
	p.enter(standards.SourceIndexProcessing, now.Add(5*time.Second))
	p.enter(standards.SourceIndexPublication, now.Add(5500*time.Millisecond))
	p.addElapsed(now.Add(5750 * time.Millisecond))
	if p.QueueMS != 2000 || p.NativeMS != 3000 || p.ProcessingMS != 500 || p.PublicationMS != 250 {
		t.Fatalf("incorrect index phase timings: %+v", p)
	}
}

func TestSourceIndexProgressKeepsTimeoutAndIgnoresSupersededJob(t *testing.T) {
	s := &Server{}
	key := sourceIndexKey{project: s}
	job := &projectSourceIndexJob{}
	s.indexJobs = map[sourceIndexKey]*projectSourceIndexJob{key: job}
	s.setIndexProgress("preparing", 0, 31)
	ctx := s.observeIndexJob(context.Background(), key, job)
	standards.ReportSourceIndexPhase(ctx, standards.SourceIndexQueue, 0)
	if status := s.indexProgress.Load(); status.State != "queued" || status.NativeBudgetMS != 0 {
		t.Fatalf("waiting consumed a native budget: %+v", status)
	}
	standards.ReportSourceIndexPhase(ctx, standards.SourceIndexNative, 120*time.Second)
	job.err = fmt.Errorf("checker failed: %w", context.DeadlineExceeded)
	s.indexJobsMu.Lock()
	s.finishIndexJobProgress(key, job)
	s.indexJobsMu.Unlock()
	s.setIndexProgress("preparing", 0, 31)
	if status := s.indexProgress.Load(); status.State != "unavailable" || status.Phase != standards.SourceIndexNative ||
		status.NativeBudgetMS != 120000 || status.Failure == nil || status.Failure.Code != "timeout" {
		t.Fatalf("native timeout was hidden by a later scan: %+v", status)
	}
	s.indexGeneration.Add(1)
	s.setIndexProgress("queued", 0, 31)
	standards.ReportSourceIndexPhase(ctx, standards.SourceIndexPublication, 0)
	s.setIndexProgressAt(job.generation, "ready", 31, 31)
	if status := s.indexProgress.Load(); status.State != "queued" || status.Phase != standards.SourceIndexQueue ||
		status.NativeBudgetMS != 0 || status.Failure != nil {
		t.Fatalf("a superseded run overwrote the current attempt: %+v", status)
	}
}
