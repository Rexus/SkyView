package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

const coveragePrimary = "models/Primary.sysml"
const coverageCompanion = "models/Other.sysml"
const coverageSource = `package Primary {
	part left {
		attribute gain;
	}
	dependency shown from left to Other::right;
	dependency omitted from left to Other::right;
	dependency unused from left to Other::right;
	part spare;
}`
const coverageOtherSource = "package Other { part right; }"

func coverageFixtureView(title string, hideAttributes bool) views.View {
	view := views.View{ID: "architecture", Title: title, Subject: "Primary", Owner: ".", Presentation: true, Width: 700, Height: 260,
		Nodes: []views.Node{
			{Element: "Primary::left", X: 20, Y: 40, Width: 210, Height: 120},
			{Element: "file:models%2FOther.sysml#Other::right", X: 450, Y: 40, Width: 210, Height: 120},
		}}
	left, right := view.Nodes[0].Element, view.Nodes[1].Element
	view.Edges = []views.Edge{{
		Element: "Primary::shown", From: left, To: right, Points: [][2]float64{{230, 80}, {450, 80}}, Label: [2]float64{345, 70},
	}}
	view.OmittedEdges = []views.Edge{{
		Element: "Primary::omitted", From: left, To: right, Points: [][2]float64{{230, 100}, {450, 100}}, Label: [2]float64{345, 90},
	}}
	if hideAttributes {
		view.Compartments = views.Compartments{"attributes": json.RawMessage(`"hide"`)}
	}
	return view
}

func encodeCoverageView(t *testing.T, view views.View) []byte {
	t.Helper()
	data, err := json.Marshal(views.Config{Version: 2, Views: []views.View{view}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func coverageEntryByName(t *testing.T, result viewCoverage, name string) coverageEntry {
	t.Helper()
	for _, entry := range result.Entries {
		if entry.Name == name {
			return entry
		}
	}
	t.Fatalf("%q not in coverage result %+v", name, result)
	return coverageEntry{}
}

func TestViewCoverageDistinguishesStoredSelectionsFromNativeInventory(t *testing.T) {
	model := sysml.LinkProject(map[string]string{coveragePrimary: coverageSource, coverageCompanion: coverageOtherSource}).Model(coveragePrimary)
	model.Unsupported = append(model.Unsupported, sysml.Unsupported{Keyword: "fallback construct", Line: 18, Column: 1})
	authored := []standards.SourceDeclaration{
		{Name: "Native only", Kind: "Dependency", Relationship: true, Line: 18, Column: 1},
	}
	sidecars := []coverageSidecar{
		{coverageCompanion, encodeCoverageView(t, coverageFixtureView("Hidden", true))},
		{coveragePrimary, encodeCoverageView(t, coverageFixtureView("Visible", false))},
	}
	result := buildViewCoverage(coveragePrimary, model, authored, "ready", sidecars, false)
	if result.State != "ready" {
		t.Fatalf("fixture is not fully covered by the analysis: %+v", result)
	}
	for name, status := range map[string]string{
		"Primary::left": "represented", "Primary::left::gain": "represented", "Primary::shown": "represented",
		"Primary::omitted": "omitted", "Primary::unused": "unrepresented", "Primary::spare": "unrepresented", "Native only": "unsupported",
	} {
		entry := coverageEntryByName(t, result, name)
		if entry.Status != status {
			t.Errorf("%s status is %q, want %q", name, entry.Status, status)
		}
	}
	nativeOnly := coverageEntryByName(t, result, "Native only")
	if nativeOnly.Kind != "relationship" {
		t.Fatalf("the native kind must take precedence at an unsupported projection span: %+v", nativeOnly)
	}
	for _, entry := range result.Entries {
		if entry.Name == "fallback construct" {
			t.Fatalf("a native declaration and its unsupported projection were counted twice: %+v", entry)
		}
	}
	attribute := coverageEntryByName(t, result, "Primary::left::gain")
	if len(attribute.Views) != 2 || attribute.Views[0].Status != "excluded" || attribute.Views[1].Status != "represented" {
		t.Fatalf("hidden and visible native attribute rows: %+v", attribute)
	}
	shown := coverageEntryByName(t, result, "Primary::shown")
	if shown.Kind != "relationship" || len(shown.Views) != 2 || shown.Views[0].File != coverageCompanion ||
		shown.Views[0].ID != shown.Views[1].ID || shown.Views[0].File == shown.Views[1].File {
		t.Fatalf("corresponding views lost their file-scoped identity: %+v", shown)
	}
	sidecars[1].data = []byte("{")
	partial := buildViewCoverage(coveragePrimary, model, authored, "ready", sidecars, false)
	if partial.State != "partial" || coverageEntryByName(t, partial, "Primary::unused").Status != "unknown" ||
		coverageEntryByName(t, partial, "Primary::left::gain").Status != "excluded" {
		t.Fatalf("a broken companion must preserve known coverage and disclose gaps: %+v", partial)
	}
}

func TestViewCoverageSeparatesReferenceAndDeclarationCompleteness(t *testing.T) {
	key := sourceIndexKey{project: newServer(t.TempDir(), nil), file: coveragePrimary}
	declarations := []standards.SourceDeclaration{{Name: "spare", Kind: "PartUsage", Line: 3, Column: 1}}
	index := standards.SourceIndex{Authored: &declarations, Truncated: true, ReferencesIncomplete: true}

	got, state := rememberCoverageNative(key, index)
	if state != "ready" || len(got) != 1 {
		t.Fatalf("editor reference limits must not hide verified declaration coverage: %s %+v", state, got)
	}

	index.AuthoredTruncated = true
	got, state = rememberCoverageNative(key, index)
	if state != "partial" || len(got) != 1 {
		t.Fatalf("a truncated native declaration inventory must disclose partial coverage: %s %+v", state, got)
	}

	index.Authored = nil
	if got, state = rememberCoverageNative(key, index); state != "partial" || got != nil {
		t.Fatalf("an unavailable declaration inventory cannot establish coverage: %s %+v", state, got)
	}
}

func TestViewCoverageReconcilesHiddenSidecarAndNeverWritesSource(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	stored := encodeCoverageView(t, coverageFixtureView("First", true))
	info, err := projects.Create(s.projectRoot(), projects.Manifest{Name: "Coverage fixture"}, map[string][]byte{
		coveragePrimary: []byte(coverageSource), coverageCompanion: []byte(coverageOtherSource),
		sharedViewFileName(coverageCompanion): stored,
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := s.Handler()
	primary := "/api/projects/" + info.ID + "/files/" + url.PathEscape(coveragePrimary)
	other := "/api/projects/" + info.ID + "/files/" + url.PathEscape(coverageCompanion)
	read := func() viewCoverage {
		t.Helper()
		w := projectCall(t, handler, "GET", primary+"/view-coverage", nil, http.StatusOK)
		var result viewCoverage
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Entries == nil {
			t.Fatalf("cannot decode coverage: %v: %s", err, w.Body)
		}
		return result
	}
	initial := read()
	firstViews := coverageEntryByName(t, initial, "Primary::shown").Views
	if initial.State != "partial" || len(firstViews) != 1 || firstViews[0].Name != "First" ||
		coverageEntryByName(t, initial, "Primary::unused").Status != "unknown" || read().Revision != initial.Revision {
		t.Fatalf("unexpected coverage with no configured native inventory: %+v", initial)
	}

	changed := encodeCoverageView(t, coverageFixtureView("Other", true))
	if len(changed) != len(stored) {
		t.Fatal("fixture update must keep the sidecar byte length")
	}
	request := httptest.NewRequest(http.MethodPut, other+"/views", bytes.NewReader(changed))
	request.Header.Set("If-Match", revisionOf(coverageOtherSource))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("could not save: %d %s", response.Code, response.Body)
	}
	after := read()
	otherViews := coverageEntryByName(t, after, "Primary::shown").Views
	if after.Revision == initial.Revision || len(otherViews) != 1 || otherViews[0].Name != "Other" {
		t.Fatalf("same-length save did not invalidate coverage: %+v", after)
	}

	sidecarPath := filepath.Join(s.projectRoot(), info.ID, filepath.FromSlash(sharedViewFileName(coverageCompanion)))
	if err := os.WriteFile(sidecarPath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Force the scheduled on-demand reconciliation without waiting for the clock.
	recentCoverageSidecars.Lock()
	recentCoverageSidecars.input.observedAt = time.Time{}
	recentCoverageSidecars.Unlock()
	current := read()
	if current.Revision == after.Revision || coverageEntryByName(t, current, "Primary::shown").Status != "unknown" {
		t.Fatalf("malformed external edit did not become unknown: %+v", current)
	}
	if data, err := os.ReadFile(sidecarPath); err != nil || string(data) != "{" {
		t.Fatalf("reading coverage changed stored geometry: %q, %v", data, err)
	}
	if source, err := os.ReadFile(filepath.Join(s.projectRoot(), info.ID, filepath.FromSlash(coveragePrimary))); err != nil || string(source) != coverageSource {
		t.Fatalf("reading coverage changed native source: %q, %v", source, err)
	}
	projectCall(t, handler, "GET", "/api/projects/unrelated/files/"+url.PathEscape(coveragePrimary)+"/view-coverage", nil, http.StatusNotFound)
}
