package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteModelChecksSourceRevision(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Example.sysml")
	const original = "package Example { part before; }\n"
	const replacement = "package Example { part after; }\n"
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(original)
	handler := New(root).Handler()
	const url = "/api/files/Example.sysml"
	revision := httptest.NewRecorder()
	handler.ServeHTTP(revision, httptest.NewRequest(http.MethodHead, url, nil))
	previous := revision.Header().Get("SkyView-Source-Revision")
	if revision.Code != http.StatusOK || previous != revisionOf(original) {
		t.Fatalf("unexpected original model revision: %d %q", revision.Code, previous)
	}
	write(replacement)

	remove := func(expected string, status int) {
		t.Helper()
		request := httptest.NewRequest(http.MethodDelete, url, nil)
		if expected != "" {
			request.Header.Set("If-Match", expected)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("DELETE: %d, want %d: %s", response.Code, status, response.Body)
		}
	}
	remove(previous, http.StatusConflict)
	if got, err := os.ReadFile(path); err != nil || string(got) != replacement {
		t.Fatalf("stale confirmation changed the current model: %q, %v", got, err)
	}
	remove(revisionOf(replacement), http.StatusOK)
	remove(previous, http.StatusNotFound)
	write(original)
	remove("", http.StatusOK) // Existing API clients may still send an unconditional DELETE.
}
