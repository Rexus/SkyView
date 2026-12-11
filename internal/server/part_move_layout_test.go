package server

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestMovePartRebasesPortableAndPrivateLayouts(t *testing.T) {
	const file, dashboard = "Plant.sysml", "Dashboard.sysml"
	const origin, destination = "Plant::origin", "Plant::destination"
	const oldPart, newPart = origin + "::unit", destination + "::unit"
	const part = `        part unit { part board : BoardType; }
`
	const source = `package Plant {
    part def BoardType { part inherited; }
    part origin {
` + part + `        part keep;
    }
    part destination {
    }
    part monitor;
    dependency reads from origin::unit to monitor;
}
`
	const dashboardSource = "package Dashboard;\n"
	next := strings.Replace(source, part, "", 1)
	next = strings.Replace(next, "part destination {\n", "part destination {\n"+part, 1)
	next = strings.Replace(next, "from origin::unit", "from destination::unit", 1)
	files := map[string]string{file: source, dashboard: dashboardSource}
	candidate := map[string]string{file: next, dashboard: dashboardSource}
	anchors := map[int]int{}
	for _, declaration := range []string{"package Plant", "part def BoardType", "part inherited", "part origin", "part destination", "part unit", "part board", "part keep", "part monitor", "dependency reads"} {
		anchors[strings.Index(source, declaration)] = strings.Index(next, declaration)
	}
	offset := func(name string, position int) (int, bool) {
		if name != file {
			return position, true
		}
		mapped, found := anchors[position]
		return mapped, found
	}

	s := newServer(t.TempDir(), nil)
	for name, data := range files {
		if err := s.writeFile(name, data); err != nil {
			t.Fatal(err)
		}
	}
	before := sysml.ParseProject(file, source, files)
	after := sysml.ParseProject(file, next, candidate)
	occurrence := func(model *sysml.Model, owner string) string {
		t.Helper()
		board, err := model.Select(owner + "::board")
		if err != nil {
			t.Fatal(err)
		}
		for _, member := range model.ViewMembers(board) {
			if member.Name == "inherited" && member.DeclarationID == "Plant::BoardType::inherited" {
				return member.ID
			}
		}
		t.Fatalf("expected board occurrence under %s", owner)
		return ""
	}
	oldOccurrence, newOccurrence := occurrence(before, oldPart), occurrence(after, newPart)
	shared := []byte(`{
  "VERSION": 2,
  "Views": [{
    "id":"detail","title":"Part detail","owner":".","Subject":"` + oldPart + `",
    "presentation":true,"width":900,"height":540,
    "Nodes":[
      {"Element":"file:Plant.sysml#` + oldPart + `","x":20,"y":20,"width":480,"height":440,"detail":false},
      {"element":"` + oldPart + `::board","Parent":"frame","x":120,"y":245,"width":160,"height":100},
      {"element":"Plant::monitor","x":610,"y":60,"width":180,"height":100},
      {"element":"` + oldOccurrence + `","x":610,"y":220,"width":180,"height":100}
    ],
    "boundaries":[{"id":"frame","parent":"file:Plant.sysml#` + oldPart + `","label":"Board area","x":70,"y":170,"width":350,"height":230,"layout":{"locked":true}}],
    "Edges":[{"element":"Plant::reads","from":"file:Plant.sysml#` + oldPart + `","to":"Plant::monitor","points":[[500,105],[610,105]],"label":[545,92],"routeMoved":false}],
    "omittedEdges":[{"element":"Plant::staleRelationship","from":"` + oldPart + `::board","to":"Plant::monitor"}]
  }]
}
`)
	legacy := []byte(`{"version":1,"views":[{"id":"legacy","title":"Legacy selection","owner":".","subject":"` + oldPart + `","width":250,"height":200,"nodes":[{"element":"` + oldPart + `","x":20,"y":20,"width":150,"height":110}],"edges":[]}]}`)
	layout := []byte(`{
 "version":3,"unrelated":{"keep":true},
 "arrangements":{"` + oldPart + `":{"pattern":"grid"}},
 "scopes":{
   "` + origin + `":{"containment":{"` + oldPart + `":{"x":55,"y":70},"` + origin + `::keep":{"x":48,"y":80}}},
   "` + oldPart + `":{"interconnection":{"` + oldPart + `::board":{"x":85,"y":95}}}
 },
 "routes":{"` + origin + `":{"containment":{"contain-` + oldPart + `":[[0,0],[0,2]]}}},
 "connectorLabels":{"` + origin + `":{"containment":{"contain-` + oldPart + `":{"offset":[8,12]}}}},
 "notes":{"note":{"targetId":"` + oldPart + `","text":"Keep note","x":45,"y":21}}
}`)
	write := func(relative string, data []byte) {
		t.Helper()
		path, err := s.projectDirectory().Resolve(relative)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.writeWorkspaceFile(path, data); err != nil {
			t.Fatal(err)
		}
	}
	write(sharedViewFileName(dashboard), shared)
	write(legacyViewFileName(dashboard), legacy)
	if err := s.writeLayout(file, layout); err != nil {
		t.Fatal(err)
	}
	config, err := views.Parse(shared)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.Views[0].Validate(before); err != nil {
		t.Fatalf("shared fixture is invalid: %v", err)
	}
	prepare := func() (*projectEdit, error) {
		plan := &projectEdit{file: file, source: files, changes: renameFiles{
			before: standards.SnapshotHash(files), after: standards.SnapshotHash(candidate),
			oldElementID: oldPart, newElementID: newPart,
		}}
		return plan, s.prepareMovedPartLayouts(plan, candidate, offset)
	}
	invalidAfterMove := []byte(`{"version":2,"views":[{"id":"locked","title":"Locked source group","owner":".","subject":"` + origin + `","presentation":true,"width":700,"height":500,
	  "nodes":[{"element":"` + origin + `","x":20,"y":20,"width":580,"height":440,"layout":{"locked":true}},{"element":"` + oldPart + `","parent":"` + origin + `","x":75,"y":175,"width":300,"height":180}],"edges":[]}]}`)
	locked, err := views.Parse(invalidAfterMove)
	if err != nil {
		t.Fatal(err)
	}
	if err := locked.Views[0].Validate(before); err != nil {
		t.Fatalf("locked source group fixture is invalid: %v", err)
	}
	write(sharedViewFileName(dashboard), invalidAfterMove)
	if _, err := prepare(); err == nil || !strings.Contains(err.Error(), "Locked source group") || !strings.Contains(err.Error(), "not owned") {
		t.Fatalf("incompatible native group should block the move: %v", err)
	}
	write(sharedViewFileName(dashboard), shared)
	draftPath, err := s.viewDraftPath(dashboard)
	if err != nil {
		t.Fatal(err)
	}
	draft, _ := json.Marshal(viewDraft{Base: revisionOf(string(shared)), Config: shared})
	if err := s.writeWorkspaceFile(draftPath, draft); err != nil {
		t.Fatal(err)
	}
	if _, err := prepare(); err == nil || !strings.Contains(err.Error(), "diagram draft for Dashboard.sysml") {
		t.Fatalf("affected current draft should block the move: %v", err)
	}
	if err := s.removeWorkspacePath(draftPath, false); err != nil {
		t.Fatal(err)
	}
	plan, err := prepare()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.viewFiles, []string{dashboard, file}) {
		t.Fatalf("wrong affected views: %v", plan.viewFiles)
	}
	if err := s.replaceRenameFiles(plan.changes, false); err != nil {
		t.Fatal(err)
	}
	read := func(relative string) []byte {
		t.Helper()
		path, err := s.projectDirectory().Resolve(relative)
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.renameFileBytes(path, maxLayoutSize)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	updated, updatedLegacy := read(sharedViewFileName(dashboard)), read(legacyViewFileName(dashboard))
	updatedLayout, err := s.readLayout(file)
	if err != nil {
		t.Fatal(err)
	}
	config, err = views.Parse(updated)
	if err != nil {
		t.Fatal(err)
	}
	v := config.Views[0]
	if err := v.Validate(after); err != nil {
		t.Fatal(err)
	}
	if v.Subject != newPart || v.Nodes[0].Element != "file:Plant.sysml#"+newPart ||
		v.Nodes[1].Element != newPart+"::board" || v.Nodes[1].Parent != "frame" ||
		v.Nodes[3].Element != newOccurrence ||
		v.Boundaries[0].Parent != v.Nodes[0].Element || !v.Boundaries[0].Layout.Locked ||
		v.Edges[0].From != v.Nodes[0].Element || v.OmittedEdges[0].From != v.Nodes[1].Element ||
		v.OmittedEdges[0].Element != "Plant::staleRelationship" || v.Nodes[0].X != 20 {
		t.Fatalf("moved view lost its selections or geometry: %+v", v)
	}
	for _, field := range []string{`"VERSION": 2`, `"Views"`, `"Subject"`, `"Element"`, `"Parent"`, `"routeMoved": false`} {
		if !bytes.Contains(updated, []byte(field)) {
			t.Fatalf("the saved view lost %s:\n%s", field, updated)
		}
	}
	if !bytes.Contains(updatedLegacy, []byte(newPart)) || bytes.Contains(updatedLegacy, []byte(oldPart)) {
		t.Fatalf("legacy view did not follow the move: %s", updatedLegacy)
	}
	for _, setting := range []string{`"` + destination + `":{"containment":{"` + newPart + `":{"x":55,"y":70}}}`, `"contain-` + newPart + `":[[0,0],[0,2]]`, `"contain-` + newPart + `":{"offset":[8,12]}`, `"` + newPart + `::board"`, `"targetId":"` + newPart + `"`, `"unrelated":{"keep":true}`} {
		if !bytes.Contains(updatedLayout, []byte(setting)) {
			t.Fatalf("the Model layout lost %s:\n%s", setting, updatedLayout)
		}
	}
	if bytes.Contains(updatedLayout, []byte(oldPart)) {
		t.Fatalf("old Model layout identities remain: %s", updatedLayout)
	}
	assertRestore := func(shared, legacy, layout []byte) {
		t.Helper()
		gotLayout, err := s.readLayout(file)
		if err != nil || !bytes.Equal(gotLayout, layout) || !bytes.Equal(read(sharedViewFileName(dashboard)), shared) ||
			!bytes.Equal(read(legacyViewFileName(dashboard)), legacy) {
			t.Fatal("presentation replay did not restore exact bytes")
		}
	}
	if err := s.replaceRenameFiles(plan.changes, true); err != nil {
		t.Fatal(err)
	}
	assertRestore(shared, legacy, layout)
	if err := s.replaceRenameFiles(plan.changes, false); err != nil {
		t.Fatal(err)
	}
	assertRestore(updated, updatedLegacy, updatedLayout)
}
