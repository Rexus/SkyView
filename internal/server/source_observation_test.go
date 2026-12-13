package server

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// Hold the project walk on a sibling while the user reopens the active file.
type pausedSourceFS struct {
	fs.FS
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *pausedSourceFS) Open(name string) (fs.File, error) {
	if name == "Shared.sysml" {
		p.once.Do(func() {
			close(p.started)
			<-p.release
		})
	}
	return p.FS.Open(name)
}

func TestSourceObservationAllowsNavigationAndRejectsSupersededScan(t *testing.T) {
	const file, source = "Reader.sysml", "package Reader { part reader : Shared::Reading; }"
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	s.example = fstest.MapFS{
		file:           {Data: []byte(source)},
		"Shared.sysml": {Data: []byte("package Shared { part def Reading; }")},
	}
	s.mu.Lock()
	_, revision := s.projectProjection(file, source)
	s.mu.Unlock()
	if revision == "" {
		t.Fatal("no saved projection to reopen")
	}
	pause := &pausedSourceFS{FS: s.example, started: make(chan struct{}), release: make(chan struct{})}
	s.example = pause
	resume := sync.OnceFunc(func() { close(pause.release) })
	defer resume()
	ctx := t.Context()
	done := make(chan error, 1)
	go func() {
		_, _, err := s.observeSourceSnapshot(ctx, 0, 0, false)
		done <- err
	}()
	select {
	case <-pause.started:
	case <-time.After(5 * time.Second):
		t.Fatal("background observation did not reach the sibling")
	}
	if s.mu.TryLock() {
		s.mu.Unlock()
		t.Fatal("a project write could overlap source collection")
	}
	if s.indexObservationMu.TryLock() {
		s.indexObservationMu.Unlock()
		t.Fatal("a second observation could overtake the first")
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/files/"+file, nil)
	request.SetPathValue("name", file)
	request.Header.Set(projectionRevisionHeader, revision)
	opened := make(chan struct{})
	go func() {
		s.handleGetFile(response, request)
		close(opened)
	}()
	select {
	case <-opened:
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), revision) {
			t.Fatalf("could not reopen the saved projection: %d %s", response.Code, response.Body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("navigation waited for the background observation")
	}

	// A notification received mid-scan supersedes the collected bytes.
	s.indexSourceEvents.Add(1)
	s.indexProjection.Store(nil)
	previous := s.indexSource.Load()
	resume()
	if err := <-done; !errors.Is(err, errSourceIndexChanged) || s.indexProjection.Load() != nil || s.indexSource.Load() != previous {
		t.Fatalf("superseded observation published a revision: %v", err)
	}
	if _, _, err := s.observeSourceSnapshot(ctx, 0, 1, true); err != nil {
		t.Fatal(err)
	}
	if current := s.indexProjection.Load(); current == nil || current.revision != revision {
		t.Fatal("the next observation did not publish the exact source revision")
	}
}
