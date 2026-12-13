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

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
)

func TestEngineeringPackagesPreviewAndApply(t *testing.T) {
	const file = "models/Fleet.sysml"
	const source = "// Existing model\npackage Fleet {\n    package Operational;\n    part def Functional;\n}\npackage Secondary;\n"
	const sibling = "package Devices { part def Sensor; }\n"
	var runner *standards.Runner
	if os.Getenv("SKYVIEW_NATIVE_TESTS") == "1" {
		runner = standards.NewRunner(standards.DefaultHome(), "java")
	}
	s := newServer(t.TempDir(), runner)
	info, err := projects.Create(s.projectRoot(), projects.Manifest{Name: "Fleet"}, map[string][]byte{
		file: []byte(source), "models/Devices.sysml": []byte(sibling), "README.md": []byte("# Existing notes\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(s.projectRoot(), info.ID)
	api := s.Handler()
	path := "/api/projects/" + info.ID + "/files/models%2FFleet.sysml"
	call := func(method, url, revision string, request engineeringPackageRequest, status int, result any) {
		t.Helper()
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, url, bytes.NewReader(body))
		req.Header.Set("If-Match", revision)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d instead of %d: %s", method, url, w.Code, status, w.Body)
		}
		if result != nil {
			if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	assertFile := func(path, expected string) {
		t.Helper()
		contents, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || string(contents) != expected {
			t.Fatalf("%s: got %q with error %v, want %q", path, contents, err, expected)
		}
	}
	var options struct {
		Revision string                     `json:"revision"`
		Owners   []engineeringPackageOwner  `json:"owners"`
		Packages []engineeringPackageOption `json:"packages"`
	}
	url := path + "/engineering-packages"
	call(http.MethodGet, url, "", engineeringPackageRequest{}, 200, &options)
	if len(options.Owners) != 2 || options.Owners[0].QualifiedName != "Fleet" || len(options.Packages) != 10 {
		t.Fatalf("options do not describe the selected model: %+v", options)
	}
	owner := options.Owners[0]
	if len(owner.Packages) != 1 || owner.Packages[0] != "Operational" || len(owner.Members) != 2 {
		t.Fatalf("options did not separate existing package names from other members: %+v", owner)
	}
	selection := engineeringPackageRequest{Owner: owner.ID, Packages: []engineeringPackageSelection{
		{Concern: "Functional", Name: "Behaviors"}, {Concern: "Verification", Name: "Verification"},
	}}
	var preview struct {
		Revision  string                        `json:"previewRevision"`
		Additions []engineeringPackageInsertion `json:"additions"`
	}
	for _, scenario := range []struct {
		name, owner, concern, packageName string
	}{
		{"part owner", "Fleet::Functional", "Analysis", "Analysis"},
		{"non-local owner", "Devices", "Analysis", "Analysis"},
		{"unknown concern", owner.ID, "Unknown", "Unknown"},
		{"existing package", owner.ID, "Operational", "Operational"},
		{"existing non-package member", owner.ID, "Functional", "Functional"},
		{"invalid identifier", owner.ID, "Analysis", "bad name"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			call(http.MethodPost, url, options.Revision, engineeringPackageRequest{Owner: scenario.owner,
				Packages: []engineeringPackageSelection{{Concern: scenario.concern, Name: scenario.packageName}}}, 422, nil)
			assertFile(file, source)
		})
	}
	call(http.MethodPost, url, "stale", selection, 409, nil)
	ambiguous := filepath.Join(root, "models", "Duplicate.sysml")
	if err := os.WriteFile(ambiguous, []byte("package Fleet;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	call(http.MethodPost, url, options.Revision, selection, 422, nil)
	if err := os.Remove(ambiguous); err != nil {
		t.Fatal(err)
	}
	call(http.MethodPost, url, options.Revision, selection, 200, &preview)
	if len(preview.Additions) != 2 || preview.Additions[0].QualifiedName != "Fleet::Behaviors" ||
		!strings.HasPrefix(preview.Additions[0].Source, "package Behaviors {") || preview.Revision == "" {
		t.Fatalf("preview does not match the requested additions: %+v", preview)
	}
	assertFile(file, source)
	call(http.MethodPut, url, options.Revision, selection, 409, nil)
	selection.PreviewRevision = preview.Revision
	settings := projects.DefaultMethodology()
	settings.Process = "agile-mbse"
	settings.Naming = map[string]projects.NamingRule{
		projects.NamingPackages: {Style: "pascal-case", Enforcement: "enforced"},
	}
	metadata, err := settings.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, projects.MethodologyFile), metadata, 0600); err != nil {
		t.Fatal(err)
	}
	call(http.MethodPut, url, options.Revision, selection, 409, nil)
	call(http.MethodPost, url, options.Revision, engineeringPackageRequest{Owner: owner.ID,
		Packages: []engineeringPackageSelection{{Concern: "Functional", Name: "myBehaviors"}}}, 422, nil)
	assertFile(file, source)
	call(http.MethodPost, url, options.Revision, selection, 200, &preview)
	selection.PreviewRevision = preview.Revision
	var saved FileResponse
	call(http.MethodPut, url, options.Revision, selection, 200, &saved)
	hasPackage := func(qname string) bool {
		return saved.Model != nil && slices.ContainsFunc(saved.Model.Elements, func(element *sysml.Element) bool {
			return element.QName == qname && element.Kind == "package"
		})
	}
	if saved.Name != file || saved.Revision == options.Revision || !hasPackage("Fleet::Behaviors") ||
		!hasPackage("Fleet::Verification") {
		t.Fatalf("apply did not return the saved native model: %+v", saved)
	}
	contents := strings.ReplaceAll(saved.Content, "\n    "+preview.Additions[0].Source, "")
	contents = strings.ReplaceAll(contents, "\n    "+preview.Additions[1].Source, "")
	if contents != source {
		t.Fatalf("unrelated source bytes changed: %q", contents)
	}
	assertFile(file, saved.Content)
	assertFile("models/Devices.sysml", sibling)
	assertFile("README.md", "# Existing notes\n")
	assertFile(projects.MethodologyFile, string(metadata))
	call(http.MethodPut, url, options.Revision, selection, 409, nil)
	call(http.MethodPut, "/api/projects/example-starter/files/Starter.sysml/engineering-packages", options.Revision, selection, 403, nil)
	if runner != nil {
		result := projectCall(t, api, http.MethodPost, path+"/validate-native", nil, 200)
		var native standards.Result
		if err := json.Unmarshal(result.Body.Bytes(), &native); err != nil || native.Status != "passed" || native.FilesChecked != 2 {
			t.Fatalf("pinned native checker did not pass the saved model: %s", result.Body)
		}
	}
}
