package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
)

func TestGuidedAuthoringHonorsSharedNamingAndPortablePaths(t *testing.T) {
	server := New(t.TempDir())
	api := server.Handler()
	created := projectCall(t, api, http.MethodPost, "/api/projects", map[string]string{"name": "Naming"}, 201)
	var info projects.Info
	if err := json.Unmarshal(created.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	base := "/api/projects/" + info.ID
	files := base + "/files"
	root := filepath.Join(server.projectRoot(), info.ID)
	directory := projects.Directory{Path: root}
	settings := projects.DefaultMethodology()
	settings.Naming = map[string]projects.NamingRule{
		projects.NamingFiles:       {Style: "snake-case", Enforcement: "enforced"},
		projects.NamingDirectories: {Style: "kebab-case", Enforcement: "enforced"},
		projects.NamingPackages:    {Style: "snake-case", Enforcement: "enforced"},
		projects.NamingDefinitions: {Style: "pascal-case", Enforcement: "enforced"},
		projects.NamingUsages:      {Style: "snake-case", Enforcement: "advisory"},
	}
	metadata, err := settings.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := directory.WriteFile(projects.MethodologyFile, metadata, 0600, 0700); err != nil {
		t.Fatal(err)
	}
	const sourceFile = "models/plant.sysml"
	const source = "package plant { part def HTTPStatus; part my_part1; }\n"
	projectCall(t, api, http.MethodPost, files, map[string]string{"name": sourceFile, "content": source}, 201)
	projectCall(t, api, http.MethodPost, files, map[string]string{"name": "models/http_status.sysml"}, 201)
	projectCall(t, api, http.MethodPost, files, map[string]string{"name": "Models/another.sysml"}, 409)
	projectCall(t, api, http.MethodPost, files, map[string]string{"name": "models/BadModel.sysml"}, 422)
	projectCall(t, api, http.MethodPost, files, map[string]string{"name": "models/BadFolder/some_model.sysml"}, 422)
	options := projectCall(t, api, http.MethodGet, files+"/new-options?file="+url.QueryEscape(sourceFile)+"&id=plant%3A%3AHTTPStatus", nil, 200)
	var suggestion map[string]string
	if err := json.Unmarshal(options.Body.Bytes(), &suggestion); err != nil {
		t.Fatal(err)
	}
	if suggestion["suggestedFile"] != "models/http_status2.sysml" || suggestion["suggestedPackage"] != "http_status2" {
		t.Fatalf("expected available selection-based suggestion: %v", suggestion)
	}
	newModel := projectCall(t, api, http.MethodPost, files, map[string]string{"name": suggestion["suggestedFile"]}, 201)
	var published FileResponse
	if err := json.Unmarshal(newModel.Body.Bytes(), &published); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(published.Content, "package "+suggestion["suggestedPackage"]+" {") {
		t.Fatalf("generated package differs from the preview: %s", published.Content)
	}
	move := projectCall(t, api, http.MethodGet, files+"/"+url.PathEscape(sourceFile)+"/move-file-options?id=plant%3A%3AHTTPStatus", nil, 200)
	var moveOptions struct {
		FileName         string `json:"fileName"`
		SuggestedFolder  string `json:"suggestedFolder"`
		SuggestedPackage string `json:"suggestedPackage"`
	}
	if err := json.Unmarshal(move.Body.Bytes(), &moveOptions); err != nil {
		t.Fatal(err)
	}
	if moveOptions.FileName != "http_status3.sysml" || moveOptions.SuggestedFolder != "models" || moveOptions.SuggestedPackage != "http_status3_model" {
		t.Fatalf("move suggestion differs from create path conventions: %+v", moveOptions)
	}
	elements := files + "/" + url.PathEscape(sourceFile) + "/element"
	projectCall(t, api, http.MethodPost, elements, map[string]any{"parent": "plant", "kind": "part", "isDef": true, "name": "badDefinition"}, 422)
	projectCall(t, api, http.MethodPost, elements, map[string]any{"parent": "plant", "kind": "part", "name": "advisoryOverride"}, 200)
	auto := projectCall(t, api, http.MethodPost, elements, map[string]any{"parent": "plant", "kind": "part"}, 200)
	if err := json.Unmarshal(auto.Body.Bytes(), &published); err != nil {
		t.Fatal(err)
	}
	if published.AddedElementID != "plant::my_part2" {
		t.Fatalf("expected the next convention-styled usage in this scope, got %s", published.AddedElementID)
	}
	// Raw source editing still owns native semantics and never rewrites names.
	raw := httptest.NewRequest(http.MethodPut, files+"/"+url.PathEscape(sourceFile), strings.NewReader(`{"content":"package plant { part def rawName; }\n"}`))
	raw.Header.Set("If-Match", published.Revision)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, raw)
	if w.Code != 200 {
		t.Fatalf("raw Code save refused: %d %s", w.Code, w.Body)
	}
	if got, err := directory.ReadFile(sourceFile, maxFileSize); err != nil || string(got) != "package plant { part def rawName; }\n" {
		t.Fatalf("raw native source changed: %q, %v", got, err)
	}
}
