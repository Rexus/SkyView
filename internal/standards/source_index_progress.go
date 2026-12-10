package standards

import (
	"context"
	"time"
)

type SourceIndexPhase string

const (
	SourceIndexInventory   SourceIndexPhase = "inventory"
	SourceIndexQueue       SourceIndexPhase = "queue"
	SourceIndexNative      SourceIndexPhase = "native"
	SourceIndexProcessing  SourceIndexPhase = "processing"
	SourceIndexPublication SourceIndexPhase = "publication"
)

type sourceIndexObserverKey struct{}

// ObserveSourceIndex records phase changes from the shared job's context.
// Non-index operations use the same runner without a progress observer.
func ObserveSourceIndex(ctx context.Context, observe func(SourceIndexPhase, time.Duration)) context.Context {
	return context.WithValue(ctx, sourceIndexObserverKey{}, observe)
}

func ReportSourceIndexPhase(ctx context.Context, phase SourceIndexPhase, budget time.Duration) {
	if observe, ok := ctx.Value(sourceIndexObserverKey{}).(func(SourceIndexPhase, time.Duration)); ok {
		observe(phase, budget)
	}
}
