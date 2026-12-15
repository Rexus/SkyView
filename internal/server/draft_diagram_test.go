package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/views"
)

func draftDiagramRequest(t *testing.T, handler http.Handler, method, path, base, sceneTag string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(data))
	request.Header.Set("If-Match", base)
	request.Header.Set(sceneRevisionHeader, sceneTag)
	request.Header.Set(previewPaletteHeader, `{"version":1,"colours":{"part":"#26ad60"}}`)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != status {
		t.Fatalf("%s %s: got %d instead of %d: %s", method, path, response.Code, status, response.Body)
	}
	return response
}

func writeDraftDiagramFixture(t *testing.T, s *Server, filename, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(s.workspace, filename), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDraftModelDiagramUsesDraftIdentitiesAndPalette(t *testing.T) {
	const file = "Model.sysml"
	const path = "/api/files/" + file + "/validate"
	const saved = "package Design { part original; }"
	const draft = "package Design { part added : Shared::Device; }"
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	writeDraftDiagramFixture(t, s, file, saved)
	writeDraftDiagramFixture(t, s, "Shared.sysml", "package Shared { part def Device; }")
	handler := s.Handler()
	request := func(content, base string, status int) *httptest.ResponseRecorder {
		return draftDiagramRequest(t, handler, http.MethodPost, path, base, "", map[string]any{
			"content": content, "includeModel": true, "includeDiagramNodes": true,
		}, status)
	}
	request(draft, "", http.StatusConflict)
	request(draft, "stale", http.StatusConflict)
	response := request(draft, revisionOf(saved), http.StatusOK)
	var result FileResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Header().Get("Cache-Control") != "no-store" || result.Revision != revisionOf(draft) ||
		result.ProjectionRevision != "" || result.DiagramNodes == nil || result.Model == nil {
		t.Fatalf("draft returned inconsistent identity or caching: %s", response.Body)
	}
	for _, element := range result.Model.Elements {
		if element.QName != "Design::added" {
			continue
		}
		glyph := (*result.DiagramNodes)[element.ID]
		if element.TypeID != "Shared::Device" || glyph.ElementID != element.ID || !strings.Contains(glyph.SVG, "#26ad60") {
			t.Fatalf("draft glyph does not match the linked draft or colour: %+v", glyph)
		}
	}
	if _, ok := (*result.DiagramNodes)["Design::added"]; !ok || (*result.DiagramNodes)["Design::original"].ElementID != "" {
		t.Fatal("draft and saved cards were mixed")
	}
	invalid := request("package Design { part x :", revisionOf(saved), http.StatusOK)
	if strings.Contains(invalid.Body.String(), `"diagramNodes"`) || !strings.Contains(invalid.Body.String(), `"severity":"error"`) {
		t.Fatalf("invalid draft returned drawable glyphs or lost diagnostics: %s", invalid.Body)
	}
	empty := request("", revisionOf(saved), http.StatusOK)
	if !strings.Contains(empty.Body.String(), `"diagramNodes":{}`) {
		t.Fatalf("valid empty draft did not return an empty diagram: %s", empty.Body)
	}
	stored := draftDiagramRequest(t, handler, http.MethodGet, "/api/files/"+file, "", "", nil, http.StatusOK)
	if !strings.Contains(stored.Body.String(), saved) || strings.Contains(stored.Body.String(), "Design::added") {
		t.Fatalf("draft changed the saved file or projection: %s", stored.Body)
	}
}

func TestDraftSavedViewPrunesOnlyRemovedSelections(t *testing.T) {
	const file = "Model.sysml"
	const path = "/api/files/" + file + "/views/preview?view=design&format=scene"
	const saved = "package Design { part keep : Shared::Device; part remove; dependency trace from keep to remove; }"
	const draft = "package Design { part keep : Shared::Device { doc /* Draft only. */ } part newPart; }"
	const config = `{"version":2,"views":[{"id":"design","title":"Design","owner":".","subject":"Design","presentation":true,"width":720,"height":390,"nodes":[{"element":"Design::keep","x":48,"y":72,"width":200,"height":120},{"element":"Design::remove","x":445,"y":72,"width":200,"height":120}],"edges":[{"element":"Design::trace","from":"Design::keep","to":"Design::remove","points":[[248,132],[445,132]],"label":[345,110]}]}]}`
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	writeDraftDiagramFixture(t, s, file, saved)
	writeDraftDiagramFixture(t, s, "Shared.sysml", "package Shared { part def Device; }")
	writeDraftDiagramFixture(t, s, sharedViewFileName(file), config)
	handler := s.Handler()
	base := revisionOf(saved)
	before := draftDiagramRequest(t, handler, http.MethodPost, path, base, "", json.RawMessage(config), http.StatusOK)
	tag := before.Header().Get(sceneRevisionHeader)
	if tag == "" {
		t.Fatal("saved preview failed to issue its cache tag")
	}
	input := map[string]any{"content": draft, "config": json.RawMessage(config)}
	draftDiagramRequest(t, handler, http.MethodPost, path+"&draft=1", "stale", tag, input, http.StatusConflict)
	response := draftDiagramRequest(t, handler, http.MethodPost, path+"&draft=1", base, tag, input, http.StatusOK)
	var scene views.Scene
	if err := json.Unmarshal(response.Body.Bytes(), &scene); err != nil {
		t.Fatal(err)
	}
	if response.Header().Get(sceneRevisionHeader) != "" || response.Header().Get("Cache-Control") != "no-store" ||
		len(scene.Nodes) != 1 || len(scene.Edges) != 0 {
		t.Fatalf("draft returned saved cache metadata or wrong selections: %s", response.Body)
	}
	kept := scene.Nodes[0]
	if kept.Key != "Design::keep" || kept.X != 48 || kept.Y != 72 || kept.Width != 200 || kept.Height != 120 ||
		!strings.Contains(kept.SVG, "Draft only.") {
		t.Fatalf("draft preview changed the surviving layout or omitted the source change: %+v", kept)
	}
	input["content"] = "package Design { part keep :"
	draftDiagramRequest(t, handler, http.MethodPost, path+"&draft=1", base, tag, input, http.StatusUnprocessableEntity)
	input["content"] = draft
	input["config"] = json.RawMessage(strings.Replace(config, `"element":"Design::remove"`, `"element":"Design::neverThere"`, 1))
	draftDiagramRequest(t, handler, http.MethodPost, path+"&draft=1", base, tag, input, http.StatusUnprocessableEntity)
	draftDiagramRequest(t, handler, http.MethodPost, path, base, tag, json.RawMessage(config), http.StatusNoContent)
	for name, original := range map[string]string{file: saved, sharedViewFileName(file): config} {
		if data, err := os.ReadFile(filepath.Join(s.workspace, name)); err != nil || string(data) != original {
			t.Fatalf("draft preview wrote %s: %v", name, err)
		}
	}
}

func TestDraftActionFlowBuildsAndRendersUnsavedSequence(t *testing.T) {
	const file = "Actions.sysml"
	const path = "/api/files/" + file + "/diagram/action-flow?scope=Steps::Work"
	const saved = "package Steps { action def Work { first start; then action inspect; then done; } }"
	draft := strings.Replace(saved, "then done", "then action archive; then done", 1)
	s := newServer(t.TempDir(), nil)
	writeDraftDiagramFixture(t, s, file, saved)
	base := revisionOf(saved)
	handler := s.Handler()
	request := func(content, revision string, status int) *httptest.ResponseRecorder {
		return draftDiagramRequest(t, handler, http.MethodPost, path, revision, "", map[string]string{"content": content}, status)
	}
	request(draft, "stale", http.StatusConflict)
	request("package Steps { action", base, http.StatusUnprocessableEntity)
	response := request(draft, base, http.StatusOK)
	var flow views.View
	if err := json.Unmarshal(response.Body.Bytes(), &flow); err != nil {
		t.Fatal(err)
	}
	if response.Header().Get("Cache-Control") != "no-store" || len(flow.Nodes) != 4 || len(flow.Edges) != 3 ||
		flow.Nodes[2].Element != "Steps::Work::archive" {
		t.Fatalf("draft Action flow omitted the new native step: %s", response.Body)
	}
	previewPath := "/api/files/" + file + "/views/preview?format=scene&draft=1&view=" + flow.ID
	preview := draftDiagramRequest(t, handler, http.MethodPost, previewPath, base, "", map[string]any{
		"content": draft, "config": views.Config{Version: 2, Views: []views.View{flow}},
	}, http.StatusOK)
	var scene views.Scene
	if err := json.Unmarshal(preview.Body.Bytes(), &scene); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(scene.Nodes, func(node views.SceneNode) bool { return node.Label == "archive" }) {
		t.Fatalf("draft Action flow scene omitted the unsaved action: %s", preview.Body)
	}
	stored := draftDiagramRequest(t, handler, http.MethodGet, path, base, "", nil, http.StatusOK)
	if strings.Contains(stored.Body.String(), "archive") {
		t.Fatalf("draft Action flow changed the saved projection: %s", stored.Body)
	}
	if actual, err := s.readFile(file); err != nil || actual != saved {
		t.Fatalf("draft Action flow changed the saved source: %v", err)
	}
}

func TestDraftDiagramsRefuseUnavailableSnapshotsWithoutEvictingSavedProjection(t *testing.T) {
	const file = "Model.sysml"
	const path = "/api/files/" + file
	const saved = "package Design { part device; }"
	const config = `{"version":2,"views":[{"id":"design","title":"Design","owner":".","subject":"Design","width":500,"height":320,"nodes":[{"element":"Design::device","x":35,"y":45,"width":170,"height":95}],"edges":[]}]}`
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	writeDraftDiagramFixture(t, s, file, saved)
	handler := s.Handler()
	base := revisionOf(saved)
	draftDiagramRequest(t, handler, http.MethodGet, path, "", "", nil, http.StatusOK)
	linked := s.projections.linked
	if linked == nil {
		t.Fatal("expected the saved read to cache the project projection")
	}
	s.mu.RLock()
	_, status, err := s.draftProjectProjection(file, "earlier source")
	s.mu.RUnlock()
	if status != http.StatusConflict || err == nil {
		t.Fatalf("a separately observed active file change did not invalidate the draft: %d / %v", status, err)
	}
	writeDraftDiagramFixture(t, s, "Broken.sysml", "\xff")
	for _, request := range []struct {
		suffix string
		body   map[string]any
	}{
		{"/validate", map[string]any{"content": saved, "includeModel": true, "includeDiagramNodes": true}},
		{"/views/preview?view=design&format=scene&draft=1", map[string]any{"content": saved, "config": json.RawMessage(config)}},
		{"/diagram/action-flow?scope=Design", map[string]any{"content": saved}},
	} {
		response := draftDiagramRequest(t, handler, http.MethodPost, path+request.suffix, base, "", request.body, http.StatusUnprocessableEntity)
		if response.Header().Get("Cache-Control") != "no-store" || !strings.Contains(response.Body.String(), "could not read the project for the draft preview") ||
			s.projections.linked != linked {
			t.Fatalf("%s published a partial draft or evicted the saved snapshot: %s", request.suffix, response.Body)
		}
	}
}
