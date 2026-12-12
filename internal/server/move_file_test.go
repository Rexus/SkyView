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

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestNativeMoveFilePreservesReferencesAndSavedViews(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires the installed pinned SysML checker")
	}
	const origin, existing, review = "Origin.sysml", "Existing.sysml", "Review.sysml"
	const target = "components/Organized.sysml"
	const source = `package Origin {
    part def Sensor;
    part unit : Sensor {
        doc /* Original sensor 🛰. */
        part board;
    }
    part keep;
    dependency reads from unit to keep;
}
`
	const destination = "package Destination { part spare; }\n"
	const dashboard = "package Review { dependency externalRead from Origin::unit to Origin::keep; }\n"
	const saved = `{
  "version": 2,
  "views": [{
    "id":"move-detail","title":"Part detail","owner":".","subject":"file:Origin.sysml#Origin::unit",
    "presentation":true,"width":900,"height":540,
    "nodes":[
      {"element":"file:Origin.sysml#Origin::unit","x":20,"y":20,"width":480,"height":440,"detail":false},
      {"element":"Origin::unit::board","parent":"frame","x":120,"y":245,"width":160,"height":100},
      {"element":"Origin::keep","x":610,"y":60,"width":180,"height":100}
    ],
    "boundaries":[{"id":"frame","parent":"file:Origin.sysml#Origin::unit","label":"Board area","x":70,"y":170,"width":350,"height":230,"layout":{"locked":true}}],
    "edges":[{"element":"Origin::reads","from":"file:Origin.sysml#Origin::unit","to":"Origin::keep","points":[[500,105],[610,105]],"label":[545,92],"routeMoved":false}],
    "omittedEdges":[{"element":"Origin::retiredRelationship","from":"Origin::unit::board","to":"Origin::keep"}]
  }]
}
`
	const layout = `{
  "version":3,
  "arrangements":{"Origin::unit":{"pattern":"grid"}},
  "scopes":{
    "Origin":{"containment":{"Origin::unit":{"x":55,"y":70},"Origin::keep":{"x":48,"y":80}}},
    "Origin::unit":{"interconnection":{"Origin::unit::board":{"x":85,"y":95}}}
  },
  "routes":{"Origin":{"containment":{"contain-Origin::unit":[[0,0],[0,2]]}}},
  "connectorLabels":{"Origin":{"containment":{"contain-Origin::unit":{"offset":[8,12]}}}},
  "notes":{"board-note":{"id":"board-note","targetId":"Origin::unit::board","text":"Keep this placement","x":45,"y":21}}
}`
	const destinationLayout = `{"version":3,"scopes":{"Destination":{"containment":{"Destination::spare":{"x":465,"y":370}}}}}`
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "components"), 0700); err != nil {
		t.Fatal(err)
	}
	runner := standards.NewRunner(standards.DefaultHome(), "java")
	server := newServer(root, runner)
	server.recursive = true
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, contents := range map[string]string{
		origin: source, existing: destination, review: dashboard,
		sharedViewFileName(origin): saved, sharedViewFileName(review): saved,
	} {
		write(name, contents)
	}
	if err := server.writeLayout(origin, []byte(layout)); err != nil {
		t.Fatal(err)
	}
	if err := server.writeLayout(existing, []byte(destinationLayout)); err != nil {
		t.Fatal(err)
	}

	handler := server.Handler()
	request := func(method, name, suffix, revision string, body any, status int) []byte {
		t.Helper()
		var encoded []byte
		if body != nil {
			var err error
			encoded, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		urlPath := "/api/files/" + url.PathEscape(name) + suffix
		req := httptest.NewRequest(method, urlPath, bytes.NewReader(encoded))
		if revision != "" {
			req.Header.Set("If-Match", revision)
		}
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, req)
		if result.Code != status {
			t.Fatalf("%s %s got %d, want %d: %s", method, urlPath, result.Code, status, result.Body)
		}
		return result.Body.Bytes()
	}
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	decodeFile := func(raw []byte) FileResponse {
		t.Helper()
		var result FileResponse
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	preview := func(file, id string, destination map[string]any) string {
		t.Helper()
		body := map[string]any{"id": id, "destination": destination}
		raw := request(http.MethodPost, file, "/move-file-preview", revisionOf(string(read(file))), body, http.StatusOK)
		var result struct{ Token string }
		if err := json.Unmarshal(raw, &result); err != nil || result.Token == "" {
			t.Fatalf("move preview did not return a token: %s (%v)", raw, err)
		}
		return result.Token
	}
	apply := func(file, token string, status int) []byte {
		t.Helper()
		return request(http.MethodPost, file, "/move-file-apply", revisionOf(string(read(file))), map[string]string{"token": token}, status)
	}
	assertSaved := func(file, id string) {
		t.Helper()
		key := (&sysml.Element{File: file, QName: id}).ViewKey()
		for _, anchor := range []string{origin, review} {
			raw := request(http.MethodGet, anchor, "/views", "", nil, http.StatusOK)
			config, err := views.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			view, err := config.Find("move-detail")
			if err != nil {
				t.Fatalf("saved view disappeared from its anchor %s: %v", anchor, err)
			}
			if view.Subject != key || len(view.Nodes) != 3 || len(view.Boundaries) != 1 || len(view.Edges) != 1 || len(view.OmittedEdges) != 1 {
				t.Fatalf("saved view %s lost selections: %+v", anchor, view)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, raw); err != nil {
				t.Fatal(err)
			}
			if view.Nodes[0].Element != key || view.Nodes[0].Detail == nil || *view.Nodes[0].Detail || view.Nodes[0].X != 20 || view.Nodes[0].Height != 440 ||
				view.Nodes[1].Element != id+"::board" || view.Nodes[1].Parent != "frame" || view.Nodes[1].X != 120 ||
				view.Boundaries[0].Parent != key || view.Boundaries[0].Layout == nil || !view.Boundaries[0].Layout.Locked ||
				view.Edges[0].From != key || view.Edges[0].To != "Origin::keep" || !slices.Equal(view.Edges[0].Points, [][2]float64{{500, 105}, {610, 105}}) ||
				view.OmittedEdges[0].Element != "Origin::retiredRelationship" || view.OmittedEdges[0].From != id+"::board" || !bytes.Contains(compact.Bytes(), []byte(`"routeMoved":false`)) {
				t.Fatalf("saved view %s lost geometry or identity: %s", anchor, raw)
			}
			request(http.MethodGet, anchor, "/views/move-detail", "", nil, http.StatusOK)
		}
	}
	assertBindings := func(file, id string) {
		t.Helper()
		files := map[string]string{origin: string(read(origin)), existing: string(read(existing)), review: string(read(review))}
		if file == target {
			files[target] = string(read(target))
		}
		model := sysml.ParseProject(file, files[file], files)
		unit, err := model.Select(id)
		if err != nil || unit == nil || unit.File != file || unit.TypeID != "Origin::Sensor" {
			t.Fatalf("unit lost file or type identity: %+v (%v)", unit, err)
		}
		if board, err := model.Select(id + "::board"); err != nil || board == nil || board.ParentID != unit.ID || board.File != file {
			t.Fatalf("unit lost its owned board: %+v (%v)", board, err)
		}
		if !strings.Contains(files[file], "Original sensor 🛰.") {
			t.Fatal("moved documentation was lost")
		}
		for _, name := range []string{"Origin::reads", "Review::externalRead"} {
			relation, err := model.Select(name)
			if err != nil || relation == nil || relation.SourceID != unit.ID || relation.TargetID != "Origin::keep" {
				t.Fatalf("relation %s lost its resolved endpoints: %+v (%v)", name, relation, err)
			}
		}
		var count int
		for _, members := range [][]*sysml.Element{model.Elements, model.External} {
			for _, member := range members {
				if !member.Implicit && member.Kind == "part" && member.Name == "unit" {
					count++
				}
			}
		}
		if count != 1 {
			t.Fatalf("expected one moved part, got %d", count)
		}
	}
	assertLayout := func(file, scope, id string) {
		t.Helper()
		raw := request(http.MethodGet, file, "/layout", "", nil, http.StatusOK)
		type point struct{ X, Y int }
		var placement struct {
			Version         int
			Arrangements    map[string]struct{ Pattern string }
			Scopes          map[string]map[string]map[string]point
			Routes          map[string]map[string]map[string][][2]int
			ConnectorLabels map[string]map[string]map[string]struct{ Offset [2]int }
			Notes           map[string]struct {
				ID       string
				TargetID string
				Text     string
				X, Y     int
			}
		}
		if err := json.Unmarshal(raw, &placement); err != nil {
			t.Fatal(err)
		}
		containment := "contain-" + id
		note := placement.Notes["board-note"]
		if placement.Version != 3 || placement.Arrangements[id].Pattern != "grid" ||
			placement.Scopes[scope]["containment"][id] != (point{55, 70}) ||
			placement.Scopes[id]["interconnection"][id+"::board"] != (point{85, 95}) ||
			!slices.Equal(placement.Routes[scope]["containment"][containment], [][2]int{{0, 0}, {0, 2}}) ||
			placement.ConnectorLabels[scope]["containment"][containment].Offset != [2]int{8, 12} ||
			note.ID != "board-note" || note.TargetID != id+"::board" || note.Text != "Keep this placement" || note.X != 45 || note.Y != 21 {
			t.Fatalf("Model layout in %s lost placement, routing or settings: %s", file, raw)
		}
	}
	assertReceipt := func(result FileResponse, file, id string) {
		t.Helper()
		if result.Name != file || result.MovedElementID != id || result.ProjectEditToken == "" ||
			!slices.Contains(result.AffectedViewFiles, origin) || !slices.Contains(result.AffectedViewFiles, review) {
			t.Fatalf("invalid move or replay receipt: file=%q element=%q token=%q views=%v", result.Name, result.MovedElementID, result.ProjectEditToken, result.AffectedViewFiles)
		}
	}

	assertBindings(origin, "Origin::unit")
	assertSaved(origin, "Origin::unit")
	options := request(http.MethodGet, origin, "/move-file-options?id=Origin%3A%3Aunit", "", nil, http.StatusOK)
	if !bytes.Contains(options, []byte(existing)) || !bytes.Contains(options, []byte("Destination")) {
		t.Fatalf("existing destination missing in options: %s", options)
	}
	conflict := map[string]any{"id": "Origin::unit", "destination": map[string]any{"file": "existing.sysml", "newFile": true, "package": "Collision"}}
	request(http.MethodPost, origin, "/move-file-preview", revisionOf(source), conflict, http.StatusConflict)
	if string(read(origin)) != source || string(read(existing)) != destination || string(read(sharedViewFileName(review))) != saved {
		t.Fatal("refused filename collision changed project files")
	}
	selection := map[string]any{"file": existing, "ownerId": "Destination"}
	token := preview(origin, "Origin::unit", selection)
	if string(read(origin)) != source || string(read(existing)) != destination || string(read(sharedViewFileName(review))) != saved {
		t.Fatal("preview changed project files")
	}
	write(review, dashboard+"// Saved externally\n")
	apply(origin, token, http.StatusConflict)
	if string(read(review)) != dashboard+"// Saved externally\n" || string(read(origin)) != source || string(read(existing)) != destination {
		t.Fatal("stale preview overwrote source")
	}
	write(review, dashboard)
	token = preview(origin, "Origin::unit", selection)
	draftPath, err := server.viewDraftPath(review)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := json.Marshal(viewDraft{Base: revisionOf(saved), Config: []byte(strings.Replace(saved, `"x":120`, `"x":125`, 1))})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.writeWorkspaceFile(draftPath, draft); err != nil {
		t.Fatal(err)
	}
	apply(origin, token, http.StatusConflict)
	if current, err := server.readWorkspaceFile(draftPath, maxLayoutSize); err != nil || !bytes.Equal(current, draft) {
		t.Fatalf("guarded move overwrote the new diagram draft: %v", err)
	}
	if string(read(origin)) != source || string(read(existing)) != destination {
		t.Fatal("draft conflict partially applied the move")
	}
	if err := server.removeWorkspacePath(draftPath, false); err != nil {
		t.Fatal(err)
	}
	first := decodeFile(apply(origin, token, http.StatusOK))
	assertReceipt(first, existing, "Destination::unit")
	assertBindings(existing, "Destination::unit")
	assertSaved(existing, "Destination::unit")
	assertLayout(existing, "Destination", "Destination::unit")
	originLayout := request(http.MethodGet, origin, "/layout", "", nil, http.StatusOK)
	if bytes.Contains(originLayout, []byte("board-note")) || !bytes.Contains(originLayout, []byte("Origin::keep")) {
		t.Fatalf("original Model diagram kept the moved note or lost its own selection: %s", originLayout)
	}

	anchored := []string{origin, existing, review, sharedViewFileName(origin), sharedViewFileName(review)}
	firstImage := map[string][]byte{}
	for _, name := range anchored {
		firstImage[name] = read(name)
	}
	firstLayout := request(http.MethodGet, existing, "/layout", "", nil, http.StatusOK)
	if !bytes.Contains(firstLayout, []byte(`"Destination::spare":{"x":465,"y":370}`)) {
		t.Fatalf("existing destination lost its own Model placement: %s", firstLayout)
	}
	token = preview(existing, "Destination::unit", map[string]any{"file": target, "newFile": true, "package": "Fresh"})
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(target))); !os.IsNotExist(err) {
		t.Fatalf("preview created the new destination: %v", err)
	}
	second := decodeFile(apply(existing, token, http.StatusOK))
	assertReceipt(second, target, "Fresh::unit")
	assertBindings(target, "Fresh::unit")
	assertSaved(target, "Fresh::unit")
	assertLayout(target, "Fresh", "Fresh::unit")
	secondImage := map[string][]byte{target: read(target)}
	for _, name := range anchored {
		secondImage[name] = read(name)
	}
	secondLayout := request(http.MethodGet, target, "/layout", "", nil, http.StatusOK)
	replay := func(file, direction string) FileResponse {
		body := map[string]string{"token": second.ProjectEditToken, "direction": direction}
		return decodeFile(request(http.MethodPost, file, "/project-edit/replay", "", body, http.StatusOK))
	}
	assertReceipt(replay(target, "undo"), existing, "Destination::unit")
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(target))); !os.IsNotExist(err) {
		t.Fatalf("undo did not remove the new destination: %v", err)
	}
	for name, expected := range firstImage {
		if !bytes.Equal(read(name), expected) {
			t.Fatalf("undo changed original bytes in %s", name)
		}
	}
	if !bytes.Equal(request(http.MethodGet, existing, "/layout", "", nil, http.StatusOK), firstLayout) {
		t.Fatal("undo did not restore the previous Model placement")
	}
	assertReceipt(replay(existing, "redo"), target, "Fresh::unit")
	for name, expected := range secondImage {
		if !bytes.Equal(read(name), expected) {
			t.Fatalf("redo changed the saved bytes in %s", name)
		}
	}
	if !bytes.Equal(request(http.MethodGet, target, "/layout", "", nil, http.StatusOK), secondLayout) {
		t.Fatal("redo did not restore the moved Model placement")
	}
	reopened := newServer(root, runner)
	reopened.recursive = true
	handler = reopened.Handler()
	assertBindings(target, "Fresh::unit")
	assertSaved(target, "Fresh::unit")
}

func TestMoveFileRefusesReadOnlyExample(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	handler := s.Handler()
	for _, operation := range []string{"move-file-preview", "move-file-apply"} {
		path := "/api/projects/example-inverted-pendulum/files/System.sysml/" + operation
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, req)
		if result.Code != http.StatusForbidden {
			t.Fatalf("%s on bundled example got %d, want 403: %s", operation, result.Code, result.Body)
		}
	}
}
