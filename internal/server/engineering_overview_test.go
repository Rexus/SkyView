package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

const overviewModel = "models/Survey.sysml"
const overviewSource = `package Survey {
    part def Station;
    part def Operator;
    use case planSurvey {
        subject station : Station;
        actor operator : Operator;
    }
    requirement mapSite;
    action survey;
}`

func TestEngineeringOverviewUsesCurrentNativeLinksAndSavedViews(t *testing.T) {
	root := t.TempDir()
	runner := standards.NewRunner(root, "unused")
	app := newServer(root, runner)
	const companion = "models/Checks.sysml"
	const companionSource = "package Checks {\n    verification inspect;\n}"
	files := map[string]string{overviewModel: overviewSource, companion: companionSource}
	const view = `{"version":2,"views":[{"id":"overall","title":"System overall","owner":".","subject":"Survey","width":640,"height":480,"nodes":[],"edges":[]}]}`
	settings := projects.DefaultMethodology()
	settings.Naming = map[string]projects.NamingRule{
		projects.NamingUsages: {Style: "camel-case", Enforcement: "advisory"},
	}
	metadata, err := settings.Encode()
	if err != nil {
		t.Fatal(err)
	}
	info, err := projects.Create(app.projectRoot(), projects.Manifest{Name: "Survey overview"}, map[string][]byte{
		overviewModel: []byte(overviewSource), companion: []byte(companionSource),
		sharedViewFileName(overviewModel): []byte(view), projects.MethodologyFile: metadata,
	})
	if err != nil {
		t.Fatal(err)
	}
	project, _, err := app.project(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { forgetSourceGraph(project) })
	snapshot := sourceIndexSnapshot(files)
	authored := []standards.SourceDeclaration{
		{Name: "Station", Kind: "PartDefinition", Line: 2, Column: 5},
		{Name: "planSurvey", Kind: "UseCaseUsage", Line: 4, Column: 5},
		{Name: "station", Kind: "ReferenceUsage", Line: 5, Column: 9},
		{Name: "operator", Kind: "PartUsage", Line: 6, Column: 9},
		{Name: "mapSite", QualifiedName: "Survey::mapSite", Kind: "RequirementUsage", Line: 8, Column: 5},
		{Name: "survey", Kind: "ActionUsage", Line: 9, Column: 5},
	}
	checks := []standards.SourceDeclaration{{Name: "inspect", Kind: "VerificationCaseUsage", Line: 2, Column: 5}}
	rememberSourceGraph(sourceIndexKey{project: project, runner: runner, snapshot: snapshot}, &projectSourceGraph{
		snapshot: snapshot,
		files: map[string]sourceGraphFile{
			overviewModel: {Fragment: standards.SourceFragment{Index: standards.SourceIndex{Authored: &authored}}},
			companion:     {Fragment: standards.SourceFragment{Index: standards.SourceIndex{Authored: &checks}}},
		},
	})
	api := app.Handler()
	endpoint := "/api/projects/" + info.ID + "/engineering-overview"
	read := func() engineeringOverview {
		t.Helper()
		response := projectCall(t, api, http.MethodGet, endpoint, nil, http.StatusOK)
		var got engineeringOverview
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	project.indexWake = make(chan struct{}, 1)
	project.setIndexProgress("preparing", 0, len(files))
	pending := read()
	if pending.State != "pending" || len(pending.Artifacts) != 1 || pending.Artifacts[0].View != "overall" {
		t.Fatalf("pending overview should expose recorded views while the worker verifies declarations: %+v", pending)
	}
	project.setIndexProgress("ready", len(files), len(files))
	got := read()
	if got.State != "ready" || !got.Profile.Available || got.Profile.ID != projects.MethodologyUnrestricted {
		t.Fatalf("unexpected default or native availability: %+v", got)
	}
	if got.Naming[projects.NamingUsages] != settings.Naming[projects.NamingUsages] {
		t.Fatalf("missing the shared naming rule: %+v", got.Naming)
	}
	want := map[string]overviewArtifact{
		"Station":        {Kind: "architecture", File: overviewModel, Line: 2},
		"planSurvey":     {Kind: "context", File: overviewModel, Line: 4},
		"station":        {Kind: "context", File: overviewModel, Line: 5},
		"operator":       {Kind: "stakeholder", File: overviewModel, Line: 6},
		"mapSite":        {Kind: "requirement", File: overviewModel, Line: 8, QualifiedName: "Survey::mapSite"},
		"survey":         {Kind: "function", File: overviewModel, Line: 9},
		"inspect":        {Kind: "verification", File: companion, Line: 2},
		"System overall": {Kind: "view", File: overviewModel, View: "overall"},
	}
	if len(got.Artifacts) != len(want) {
		t.Fatalf("expected %d links, got %+v", len(want), got.Artifacts)
	}
	for _, artifact := range got.Artifacts {
		expected, ok := want[artifact.Name]
		if !ok || artifact.ID == "" || artifact.Kind != expected.Kind ||
			artifact.File != expected.File || artifact.Line != expected.Line || artifact.View != expected.View ||
			artifact.QualifiedName != expected.QualifiedName {
			t.Errorf("unexpected overview link: %+v", artifact)
		}
	}
	if err := projects.WriteFile(project.workspace, overviewModel, []byte("package Replacement;\n"), 0o644, 0o755); err != nil {
		t.Fatal(err)
	}
	got = read()
	if got.State != "partial" || len(got.Artifacts) != 1 || got.Artifacts[0].View != "overall" {
		t.Fatalf("stale native declarations must not replace the live source with old links: %+v", got)
	}
	if project.indexRuns.Load() != 0 {
		t.Fatal("reading the overview ran native indexing")
	}
	projectCall(t, api, http.MethodGet, "/api/projects/missing/engineering-overview", nil, http.StatusNotFound)
}

func TestEngineeringOverviewBoundsArtifactKindsAndReportsUnavailableProfile(t *testing.T) {
	root := t.TempDir()
	runner := standards.NewRunner(root, "unused")
	app := newServer(root, runner)
	settings, err := (projects.MethodologySettings{Version: 1, Profile: "optional-unknown"}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	var source string
	var declarations []standards.SourceDeclaration
	for line := 1; line <= 36; line++ {
		name := fmt.Sprintf("requirement%d", line)
		source += fmt.Sprintf("requirement %s;\n", name)
		declarations = append(declarations, standards.SourceDeclaration{Name: name, Kind: "RequirementUsage", Line: line, Column: 1})
	}
	info, err := projects.Create(app.projectRoot(), projects.Manifest{Name: "Bounded overview"}, map[string][]byte{
		overviewModel: []byte(source), projects.MethodologyFile: settings,
	})
	if err != nil {
		t.Fatal(err)
	}
	project, _, err := app.project(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { forgetSourceGraph(project) })
	snapshot := sourceIndexSnapshot(map[string]string{overviewModel: source})
	rememberSourceGraph(sourceIndexKey{project: project, runner: runner, snapshot: snapshot}, &projectSourceGraph{
		snapshot: snapshot,
		files: map[string]sourceGraphFile{
			overviewModel: {Fragment: standards.SourceFragment{Index: standards.SourceIndex{Authored: &declarations}}},
		},
	})
	got := project.readEngineeringOverview()
	if got.State != "partial" || got.Profile.Available || got.Profile.ID != "optional-unknown" || len(got.Artifacts) != 32 {
		t.Fatalf("bounded overview must retain its profile and report partial results: %+v", got)
	}
	if saved, err := os.ReadFile(filepath.Join(project.workspace, projects.MethodologyFile)); err != nil || string(saved) != string(settings) {
		t.Fatalf("overview rewrote the project settings: %q, %v", saved, err)
	}
}
