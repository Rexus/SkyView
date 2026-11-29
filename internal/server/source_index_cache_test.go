package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Rexus/SkyView/internal/standards"
)

func TestEditorIndexCacheScopesAndVerifiesHits(t *testing.T) {
	project := newServer(t.TempDir(), standards.NewRunner(t.TempDir(), "java"))
	key := sourceIndexKey{project: project, runner: project.native, file: "Active.sysml",
		snapshot: sourceIndexSnapshot(map[string]string{"Active.sysml": "package Active;", "Types.sysml": "package Types;"})}
	var cache sourceIndexCache
	cache.remember(key, []byte("index"))
	for _, other := range []sourceIndexKey{
		{newServer(t.TempDir(), project.native), key.runner, key.file, key.snapshot},
		{project, standards.NewRunner(t.TempDir(), "java"), key.file, key.snapshot},
		{project, key.runner, "Types.sysml", key.snapshot},
		{project, key.runner, key.file, sourceIndexSnapshot(map[string]string{
			"Active.sysml": "package Active;", "Types.sysml": "package Renamed;",
		})},
	} {
		if cache.lookup(other) != nil {
			t.Fatal("index was reused with different inputs")
		}
	}
	if got := string(cache.lookup(key)); got != "index" {
		t.Fatalf("exact index lookup returned %q", got)
	}

	editorIndexes.remember(key, []byte(`{"symbols":[],"sites":[],"scopes":[]}`))
	response := httptest.NewRecorder()
	writeSourceIndex(response, t.Context(), key, true, func(context.Context) (standards.SourceIndex, error) {
		t.Fatal("a cached index should never run a second native process")
		return standards.SourceIndex{}, nil
	})
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("cached output bypassed native toolchain verification: %s", response.Body)
	}
}

func TestSavedIndexSurvivesNavigationAndSharesOneRun(t *testing.T) {
	var cache sourceIndexCache
	key := sourceIndexKey{file: "Active.sysml", snapshot: sourceIndexSnapshot(map[string]string{"Active.sysml": "package Active;"})}
	started := make(chan struct{})
	ready := make(chan struct{})
	load := func(ctx context.Context) ([]byte, error) {
		select {
		case <-started:
			return nil, errors.New("started a duplicate native run")
		default:
			close(started)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ready:
			return []byte("official index"), nil
		}
	}
	bounded, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	first, leave := context.WithCancel(bounded)
	defer leave()
	cancelled := make(chan error, 1)
	go func() { _, err := cache.buildSaved(first, key, load); cancelled <- err }()
	select {
	case <-started:
	case <-bounded.Done():
		t.Fatal("index did not start")
	}
	leave()
	if err := <-cancelled; !errors.Is(err, context.Canceled) {
		t.Fatalf("closing Code returned %v", err)
	}
	loadAgain := func(context.Context) ([]byte, error) {
		return nil, errors.New("started a duplicate native run")
	}
	close(ready)
	data, err := cache.buildSaved(bounded, key, loadAgain)
	if err != nil || string(data) != "official index" {
		t.Fatalf("reopening Code should get the first run: %q, %v", data, err)
	}
}
