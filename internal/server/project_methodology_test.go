package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

func TestEngineeringTemplatePreviewMatchesCreatedProjectAndZIP(t *testing.T) {
	server := New(t.TempDir())
	api := server.Handler()
	legacy := projectCall(t, api, http.MethodPost, "/api/projects", map[string]string{"name": "Blank project"}, 201)
	var blank projects.Info
	if err := json.Unmarshal(legacy.Body.Bytes(), &blank); err != nil {
		t.Fatal(err)
	}
	blankRoot := filepath.Join(server.projectRoot(), blank.ID)
	if _, err := os.Stat(filepath.Join(blankRoot, "System.sysml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(blankRoot, projects.MethodologyFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy creation must keep the implicit default, got %v", err)
	}

	request := map[string]string{"template": "guided-mbse", "rootPackage": "PlantControl"}
	var preview struct {
		Files       []string              `json:"files"`
		Profile     string                `json:"profile"`
		DefaultView *projects.DefaultView `json:"defaultView"`
	}
	response := projectCall(t, api, http.MethodPost, "/api/project-templates/preview", request, 200)
	if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Profile != projects.MethodologyUnrestricted || preview.DefaultView == nil ||
		!slices.Contains(preview.Files, projects.MethodologyFile) {
		t.Fatalf("preview did not include the named template and metadata: %+v", preview)
	}
	catalog, err := projects.List(server.projectRoot())
	if err != nil || len(catalog) != 1 {
		t.Fatalf("preview mutated the catalog: %+v, %v", catalog, err)
	}
	request["name"] = "Plant project"
	response = projectCall(t, api, http.MethodPost, "/api/projects", request, 201)
	var info projects.Info
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.DefaultView == nil || *info.DefaultView != *preview.DefaultView {
		t.Fatalf("created view %v differs from the preview %v", info.DefaultView, preview.DefaultView)
	}
	for _, file := range preview.Files {
		if _, err := os.Stat(filepath.Join(server.projectRoot(), info.ID, filepath.FromSlash(file))); err != nil {
			t.Fatalf("previewed file %q was not created: %v", file, err)
		}
	}
	url := "/api/projects/" + info.ID
	response = projectCall(t, api, http.MethodGet, url+"/methodology", nil, 200)
	var current struct {
		Settings projects.MethodologySettings `json:"settings"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &current); err != nil {
		t.Fatal(err)
	}
	if current.Settings.RootPackage != "PlantControl" || current.Settings.Template != "guided-mbse" {
		t.Fatalf("project methodology did not carry selection: %+v", current.Settings)
	}
	archive := projectCall(t, api, http.MethodGet, url+"/export", nil, 200)
	imported := projectUpload(t, api, archive.Body.Bytes(), "Reopened plant", 201)
	original, err := os.ReadFile(filepath.Join(server.projectRoot(), info.ID, projects.MethodologyFile))
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := os.ReadFile(filepath.Join(server.projectRoot(), imported.ID, projects.MethodologyFile))
	if err != nil || !bytes.Equal(original, reopened) {
		t.Fatalf("ZIP did not preserve the portable methodology bytes: %v", err)
	}
	projectCall(t, api, http.MethodPost, "/api/projects", map[string]string{
		"name": "Conflicting start", "example": "starter", "template": "guided-mbse",
	}, 400)
	projectCall(t, api, http.MethodPost, "/api/project-templates/preview", map[string]string{
		"template": "guided-mbse", "rootPackage": "../OtherProject",
	}, 422)
}

func TestRepositoryTemplatePreviewMatchesProjectAndZIP(t *testing.T) {
	server := New(t.TempDir())
	api := server.Handler()
	request := map[string]any{"rootPackage": "Control", "repositoryTemplate": true}
	response := projectCall(t, api, http.MethodPost, "/api/project-templates/preview", request, 200)
	var preview struct {
		Files   []string `json:"files"`
		Profile string   `json:"profile"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Profile != projects.MethodologyUnrestricted || !slices.Contains(preview.Files, standards.ProjectPinFile) ||
		!slices.Contains(preview.Files, "contracts/README.md") || !slices.Contains(preview.Files, "models/Control.sysml") {
		t.Fatalf("preview lacked repository scaffold: %+v", preview)
	}
	request["name"] = "Control"
	response = projectCall(t, api, http.MethodPost, "/api/projects", request, 201)
	var info projects.Info
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	archive := projectCall(t, api, http.MethodGet, "/api/projects/"+info.ID+"/export", nil, 200)
	imported := projectUpload(t, api, archive.Body.Bytes(), "Reopened control", 201)
	for _, name := range preview.Files {
		before, err := projects.ReadFile(server.projectRoot(), info.ID+"/"+name, projects.MaxFile)
		if err != nil {
			t.Fatal(err)
		}
		after, err := projects.ReadFile(server.projectRoot(), imported.ID+"/"+name, projects.MaxFile)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("previewed file %q did not round-trip: %v", name, err)
		}
	}
	request["example"] = "starter"
	projectCall(t, api, http.MethodPost, "/api/projects", request, 400)
}

func TestBundledRealizationProjectsKeepTheirPinThroughZIP(t *testing.T) {
	api := New(t.TempDir()).Handler()
	for _, id := range []string{"architecture-storefront", "architecture-robot-arm"} {
		t.Run(id, func(t *testing.T) {
			url := "/api/projects/example-" + id
			before := projectCall(t, api, http.MethodGet, url+"/methodology", nil, 200)
			archive := projectCall(t, api, http.MethodGet, url+"/export", nil, 200)
			clone := projectUpload(t, api, archive.Body.Bytes(), "Reopened "+id, 201)
			after := projectCall(t, api, http.MethodGet, "/api/projects/"+clone.ID+"/methodology", nil, 200)
			if !bytes.Equal(before.Body.Bytes(), after.Body.Bytes()) {
				t.Fatal("ZIP did not preserve the library pin and its availability")
			}
			var state struct {
				Library struct {
					Status string `json:"status"`
					Path   string `json:"path"`
				} `json:"realizationLibrary"`
			}
			if err := json.Unmarshal(after.Body.Bytes(), &state); err != nil ||
				state.Library.Status != "available" || state.Library.Path != "models/libraries/SkyViewAaC.sysml" {
				t.Fatalf("reopened project library pin: %+v, %v", state.Library, err)
			}
		})
	}
}

func TestProjectMethodologyAdoptionHasRevisionGuardAndPreservesSource(t *testing.T) {
	server := New(t.TempDir())
	api := server.Handler()
	response := projectCall(t, api, http.MethodPost, "/api/projects", map[string]string{"name": "Existing project"}, 201)
	var info projects.Info
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	projectRoot := filepath.Join(server.projectRoot(), info.ID)
	original, err := os.ReadFile(filepath.Join(projectRoot, "System.sysml"))
	if err != nil {
		t.Fatal(err)
	}
	apply := func(id, revision string, settings projects.MethodologySettings, status int) {
		t.Helper()
		body, err := settings.Encode()
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPut, "/api/projects/"+id+"/methodology", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("If-Match", revision)
		recorder := httptest.NewRecorder()
		api.ServeHTTP(recorder, request)
		if recorder.Code != status {
			t.Fatalf("apply methodology: %d, want %d: %s", recorder.Code, status, recorder.Body)
		}
	}
	settings := projects.DefaultMethodology()
	settings.RootPackage = "System"
	apply(info.ID, "", settings, 409)
	apply("example-starter", "default", settings, 403)
	unavailable := settings
	unavailable.Profile = "sysmod-derived"
	apply(info.ID, "default", unavailable, 422)
	apply(info.ID, "default", settings, 200)
	apply(info.ID, "default", settings, 409)
	if latest, err := os.ReadFile(filepath.Join(projectRoot, "System.sysml")); err != nil || !bytes.Equal(latest, original) {
		t.Fatalf("applying settings changed the model: %v", err)
	}
	if !stageableGitModelFile(projects.MethodologyFile) {
		t.Fatal("shared methodology metadata must be included in the supported Git staging scope")
	}
}
