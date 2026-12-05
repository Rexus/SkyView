package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/architecture"
	"github.com/Rexus/SkyView/examples"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

const architectureModel = "models/SkyView.sysml"
const bundledArchitecture = "/api/projects/example-" + architecture.ExampleID

func TestArchitectureExampleRoundTrip(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SKYVIEW_SYSML_HOME", filepath.Join(root, "uninstalled-toolchain"))
	api := New(root).Handler()
	listing := projectCall(t, api, "GET", "/api/projects", nil, 200)
	if !strings.Contains(listing.Body.String(), "SkyView architecture") {
		t.Fatal("architecture project is missing from the offline catalog")
	}
	model := bundledArchitecture + "/files/" + url.PathEscape(architectureModel)
	source := projectCall(t, api, "GET", model, nil, 200)
	var file FileResponse
	if err := json.Unmarshal(source.Body.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	browser := slices.IndexFunc(file.Model.Elements, func(element *sysml.Element) bool {
		return element.ID == "SkyViewArchitecture::browser" && element.TypeID == "ProjectWorkspaces::Browser"
	})
	if browser < 0 {
		t.Fatal("the overview lost its link to the browser subsystem")
	}
	layout := projectCall(t, api, "GET", model+"/views", nil, 200)
	projectCall(t, api, "PUT", model, map[string]string{"content": "package Blocked;"}, 403)
	projectCall(t, api, "PUT", model+"/views", map[string]int{"version": 2}, 403)
	projectCall(t, api, "GET", bundledArchitecture+"/artifact?path=README.md", nil, 200)

	var copy projects.Info
	created := projectCall(t, api, "POST", "/api/projects", map[string]string{
		"name": "Architecture practice", "example": architecture.ExampleID,
	}, 201)
	if err := json.Unmarshal(created.Body.Bytes(), &copy); err != nil {
		t.Fatal(err)
	}
	if copy.ReadOnly || copy.DefaultView == nil || copy.DefaultView.File != architectureModel ||
		copy.DefaultView.ID != "system-overall" || copy.Origin.Directory != "architecture" {
		t.Fatalf("copy lost its project identity, provenance or opening view: %s", created.Body)
	}
	copyURL := "/api/projects/" + copy.ID
	copyModel := copyURL + "/files/" + url.PathEscape(architectureModel)
	edited := strings.Replace(file.Content, "A local operator", "A standalone modeler", 1)
	putArchitectureEdit(t, api, copyModel, map[string]string{"content": edited}, file.Revision, "")
	doc := projectCall(t, api, "GET", copyModel, nil, 200)
	if err := json.Unmarshal(doc.Body.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	config, err := views.Parse(layout.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	config.Views[0].Nodes[0].X += 4
	config.Views[0].Edges[0].Points[0][0] += 4
	putArchitectureEdit(t, api, copyModel+"/views", config, file.Revision, layout.Header().Get("ETag"))
	savedLayout := projectCall(t, api, "GET", copyModel+"/views", nil, 200).Body.Bytes()
	available := map[string]string{"system-overall": "openWorkbench", "project-boundaries": "confinedFiles"}
	savedImages := make(map[string][]byte, len(available))
	for id, relation := range available {
		svg := projectCall(t, api, "GET", copyModel+"/views/"+id, nil, 200).Body.Bytes()
		if !bytes.Contains(svg, []byte(`data-relation="SkyViewArchitecture::`+relation+`"`)) {
			t.Fatalf("%s lost its selected relationship", id)
		}
		if bytes.Contains(svg, []byte(`data-unrouted="true"`)) {
			t.Fatalf("%s contains an unrouted relationship", id)
		}
		savedImages[id] = svg
	}
	export := projectCall(t, api, "GET", copyURL+"/export", nil, 200)
	reopened := projectUpload(t, api, export.Body.Bytes(), "Reopened architecture", 201)
	if reopened.ID == copy.ID || reopened.DefaultView == nil || *reopened.DefaultView != *copy.DefaultView ||
		reopened.Origin != copy.Origin {
		t.Fatalf("export lost the opening view or provenance: %+v", reopened)
	}
	reopenedModel := "/api/projects/" + reopened.ID + "/files/" + url.PathEscape(architectureModel)
	if projectCall(t, api, "GET", reopenedModel+"/download", nil, 200).Body.String() != edited ||
		!bytes.Equal(projectCall(t, api, "GET", reopenedModel+"/views", nil, 200).Body.Bytes(), savedLayout) {
		t.Fatal("export and reopen changed the edited source or saved layout")
	}
	for id, want := range savedImages {
		if got := projectCall(t, api, "GET", reopenedModel+"/views/"+id, nil, 200).Body.Bytes(); !bytes.Equal(got, want) {
			t.Fatalf("export and reopen changed the %s SVG", id)
		}
	}
	if !bytes.Equal(projectCall(t, api, "GET", model, nil, 200).Body.Bytes(), source.Body.Bytes()) ||
		!bytes.Equal(projectCall(t, api, "GET", model+"/views", nil, 200).Body.Bytes(), layout.Body.Bytes()) {
		t.Fatal("editing the copy changed the bundled snapshot")
	}
}

func TestSelfModelServesCanonicalCheckout(t *testing.T) {
	workspace := t.TempDir()
	checkout := t.TempDir()
	directory := filepath.Join(checkout, "architecture")
	files, err := examples.Files(architecture.ExampleID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := projects.WriteFile(directory, name, content, 0o644, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sibling := filepath.Join(checkout, "Outside.sysml")
	if err := os.WriteFile(sibling, []byte("package Outside;"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A symlink in the model directory cannot expose a neighboring repository file.
	linkCreated := os.Symlink(sibling, filepath.Join(directory, "models", "Outside.sysml")) == nil
	app := New(workspace)
	projectURL := "/api/projects/" + architecture.CheckoutProjectID
	projectCall(t, app.Handler(), "GET", projectURL+"/files", nil, 404)
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	if err := app.ConfigureSelfModel(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.localStateRoot.Close() })
	api, err := WithBasePath(app.Handler(), "/workbench")
	if err != nil {
		t.Fatal(err)
	}
	home := projectCall(t, api, "GET", "http://localhost/workbench/", nil, http.StatusTemporaryRedirect)
	if got := home.Header().Get("Location"); got != "?project="+architecture.CheckoutProjectID {
		t.Fatalf("unexpected self-model entry at a base path: %q", got)
	}
	projectCall(t, api, "GET", "http://localhost/workbench/?workspace=examples", nil, 200)
	projectCall(t, api, "GET", "/workbench"+projectURL+"/files", nil, 403)
	projectCall(t, api, "DELETE", "http://localhost/workbench"+projectURL, nil, 400)
	projectCall(t, api, "GET", "http://localhost/workbench"+projectURL+"/files/"+url.PathEscape("../Outside.sysml"), nil, 404)
	if linkCreated {
		projectCall(t, api, "GET", "http://localhost/workbench"+projectURL+"/files/"+url.PathEscape("models/Outside.sysml"), nil, 404)
	}

	modelURL := "http://localhost/workbench" + projectURL + "/files/" + url.PathEscape(architectureModel)
	source := projectCall(t, api, "GET", modelURL, nil, 200)
	layout := projectCall(t, api, "GET", modelURL+"/views", nil, 200)
	var doc FileResponse
	if err := json.Unmarshal(source.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(doc.Content, "A local operator", "A checkout maintainer", 1)
	putArchitectureEdit(t, api, modelURL, map[string]string{"content": edited}, doc.Revision, "")
	config, err := views.Parse(layout.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	config.Views[0].Nodes[0].X += 8
	config.Views[0].Edges[0].Points[0][0] += 8
	putArchitectureEdit(t, api, modelURL+"/views", config, revisionOf(edited), layout.Header().Get("ETag"))
	saved := projectCall(t, api, "GET", modelURL+"/views", nil, 200).Body.Bytes()
	gotSource, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(architectureModel)))
	if err != nil || string(gotSource) != edited {
		t.Fatal("source edit was not saved in the checkout")
	}
	gotLayout, err := os.ReadFile(filepath.Join(directory, filepath.FromSlash(sharedViewFileName(architectureModel))))
	if err != nil || !bytes.Equal(gotLayout, saved) || bytes.Equal(gotLayout, layout.Body.Bytes()) {
		t.Fatal("view placement was not saved in the checkout")
	}
	gotSibling, err := os.ReadFile(sibling)
	if err != nil || string(gotSibling) != "package Outside;" {
		t.Fatal("self-model changed a neighboring repository file")
	}
	if _, err := os.Stat(filepath.Join(directory, ".skyview", "history")); !os.IsNotExist(err) {
		t.Fatal("transient history was written into the canonical checkout")
	}
}

func putArchitectureEdit(t *testing.T, api http.Handler, endpoint string, body any, revision, viewRevision string) {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("PUT", endpoint, bytes.NewReader(payload))
	request.RemoteAddr = "127.0.0.1:1234"
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", revision)
	if viewRevision != "" {
		request.Header.Set("If-View-Match", viewRevision)
	}
	response := httptest.NewRecorder()
	api.ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatalf("PUT %s returned %d: %s", endpoint, response.Code, response.Body)
	}
}
