package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Rexus/SkyView/internal/views"
)

func navigationRequest(t *testing.T, handler http.Handler, path, source string) func(string, string, int) *httptest.ResponseRecorder {
	return func(tag, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		method, target, header := "GET", path, "If-None-Match"
		if body != "" {
			method, target, header = "POST", path+"/views/preview?format=scene&view=main", sceneRevisionHeader
		}
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set(projectionRevisionHeader, "observed")
		r.Header.Set("If-Match", revisionOf(source))
		r.Header.Set(header, tag)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: got %d instead of %d: %s", method, w.Code, want, w.Body.String())
		}
		if want == http.StatusNotModified || want == http.StatusNoContent {
			if tag == "" || w.Body.Len() != 0 || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("reuse requires an explicit tag and no response body")
			}
		}
		return w
	}
}

func TestNavigationChecksFileSceneAndSiblingRevisions(t *testing.T) {
	const active = "Reader.sysml"
	const source = "package Reader { part reader : Shared::Reading; }"
	const sibling = "Shared.sysml"
	const payload = "package Shared { part def Reading; }"
	const path = "/api/files/" + active
	const layout = `{"version":2,"views":[{"id":"main","title":"Main","owner":".","subject":"Reader","width":600,"height":350,"presentation":true,"nodes":[{"element":"Reader::reader","x":40,"y":50,"width":200,"height":120}],"edges":[]}]}`
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(s.workspace, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(active, source)
	write(sibling, payload)
	s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	s.updateSourceIndexInventory(t.Context(), 0, nil)
	if files := s.observedProjectionFiles(s.indexProjection.Load().revision); len(files) != 2 || files[sibling] != payload {
		t.Fatal("first open cannot use the observed model paths")
	}
	request := navigationRequest(t, s.Handler(), path, source)
	file := request("", "", 200)
	fileTag := file.Header().Get("ETag")
	scene := request("", layout, 200)
	sceneTag := scene.Header().Get(sceneRevisionHeader)
	if request(fileTag, "", 304).Header().Get("ETag") != fileTag ||
		request(sceneTag, layout, 204).Header().Get(sceneRevisionHeader) != sceneTag {
		t.Fatal("unchanged navigation did not confirm both cached responses")
	}
	if s.indexRuns.Load() != 0 || s.indexFiles.Load() != 0 {
		t.Fatal("opening saved diagrams launched native indexing")
	}
	moved := strings.Replace(layout, `"x":40`, `"x":65`, 1)
	if request(sceneTag, moved, 200).Body.String() == scene.Body.String() {
		t.Fatal("changed geometry reused the old scene")
	}
	write(views.PaletteName, `{"version":1,"colours":{"part":"#6631aa"}}`)
	painted := request(sceneTag, layout, 200).Header().Get(sceneRevisionHeader)
	request(painted, layout, 204)
	// No size difference. A fresh observation must supersede both tags.
	write(sibling, strings.Replace(payload, "Reading", "Pending", 1))
	if s.observedProjectionFiles(s.indexProjection.Load().revision) != nil {
		t.Fatal("inventory accepted different source bytes")
	}
	s.noticeWatchedSourceChange(true)
	fresh := request(fileTag, "", 200)
	if !strings.Contains(fresh.Body.String(), "Shared::Pending") || fresh.Header().Get("ETag") == fileTag {
		t.Fatal("project change did not invalidate the document")
	}
	request(painted, layout, 200)
	write(active, source+"\n")
	request(fresh.Header().Get("ETag"), "", 200)
	request(painted, layout, 409)
	if err := os.Remove(filepath.Join(s.workspace, active)); err != nil {
		t.Fatal(err)
	}
	request(fileTag, "", 404)
	request(sceneTag, layout, 404)
}

func TestNavigationRechecksUnverifiedProjectSnapshot(t *testing.T) {
	const active = "Reader.sysml"
	const source = "package Reader { part reader : Shared::Reading; }"
	const sibling = "Shared.sysml"
	const original = "package Shared { part def Reading; }"
	const changed = "package Shared { part def Pending; }"
	const path = "/api/files/" + active
	const layout = `{"version":2,"views":[{"id":"main","title":"Main","owner":".","subject":"Reader","width":600,"height":350,"presentation":true,"nodes":[{"element":"Reader::reader","x":40,"y":50,"width":200,"height":120}],"edges":[]}]}`
	for _, condition := range []string{"pending source event", "replaced root", "expired observation"} {
		t.Run(condition, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "project")
			create := func() {
				t.Helper()
				if err := os.Mkdir(root, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, active), []byte(source), 0600); err != nil {
					t.Fatal(err)
				}
			}
			writeSibling := func(content string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, sibling), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			create()
			writeSibling(original)
			s := newServer(root, nil)
			s.recursive = true
			s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
			request := navigationRequest(t, s.Handler(), path, source)
			fileTag := request("", "", 200).Header().Get("ETag")
			sceneTag := request("", layout, 200).Header().Get(sceneRevisionHeader)
			request(fileTag, "", 304)
			request(sceneTag, layout, 204)
			switch condition {
			case "pending source event":
				// The watcher received the event, but its debounced native worker has not run.
				s.indexModelChanges.Add(1)
			case "replaced root":
				if err := os.Rename(root, root+"-old"); err != nil {
					t.Fatal(err)
				}
				create()
			case "expired observation":
				aged := time.Now().Add(-sourceInventoryMaxAge)
				s.projections.observation.observedAt = aged
				observation := *s.indexProjection.Load()
				observation.observedAt = aged
				s.indexProjection.Store(&observation)
			}
			writeSibling(changed)
			// Check the scene first: it must reject the old receipt on its own.
			newSceneTag := request(sceneTag, layout, 200).Header().Get(sceneRevisionHeader)
			fresh := request(fileTag, "", 200)
			if !strings.Contains(fresh.Body.String(), "Shared::Pending") || newSceneTag == sceneTag || fresh.Header().Get("ETag") == fileTag {
				t.Fatal("an unverified snapshot reused old source, model or scene identity")
			}
			request(fresh.Header().Get("ETag"), "", 304)
			request(newSceneTag, layout, 204)
		})
	}
}

func TestNavigationTreeUsesOnlyCompleteVisibleInventory(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	write := func(name string) {
		t.Helper()
		path := filepath.Join(s.workspace, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package Example;"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"models/A.sysml", "models/A.views.json", "models/B.kerml", "docs/note.md", ".hidden/info.md"} {
		write(file)
	}
	tree := func(query string) map[string]string {
		t.Helper()
		w := projectCall(t, s.Handler(), "GET", "/api/projects/workspace/tree"+query, nil, 200)
		var reply struct {
			Entries []struct {
				Name, Kind string
				SkyView    bool
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, item := range reply.Entries {
			out[item.Name] = item.Kind
			if item.SkyView {
				out[item.Name] = "metadata"
			}
		}
		return out
	}
	const observed = "?observed=1"
	s.updateSourceIndexInventory(t.Context(), 0, nil)
	write("docs/new.md")
	cached := tree(observed)
	if cached["docs"] != "directory" || cached["models/A.sysml"] != "model" || cached["models/A.views.json"] != "metadata" ||
		cached["models/B.kerml"] != "file" || cached["docs/note.md"] != "file" || cached["docs/new.md"] != "" || cached[".hidden/info.md"] != "" {
		t.Fatalf("unexpected observed tree: %v", cached)
	}
	if current := tree(""); current[".hidden/info.md"] != "file" || current["docs/new.md"] != "file" {
		t.Fatal("explicit full tree was incomplete")
	}
	s.indexWatchChanges.Add(1)
	if tree(observed)["docs/new.md"] != "file" {
		t.Fatal("watcher event did not supersede observed tree")
	}
	write("bin/extra.md")
	s.updateSourceIndexInventory(t.Context(), 0, nil)
	if tree(observed)["bin/extra.md"] != "file" {
		t.Fatal("incomplete inventory omitted a visible path")
	}
}
