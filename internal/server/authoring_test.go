package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGraphicalAuthoringUsesNativeScopeAndRevision(t *testing.T) {
	root := t.TempDir()
	const file = "Authoring.sysml"
	const source = "// Keep this line.\npackage Plant {\n    part def myPartDef1 { part myPart1; }\n    alias myPart2 for myPartDef1;\n    part myPart3;\n    part subject : myPartDef1 {\n        part myPart3;\n    }\n}\n"
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	h := New(root).Handler()
	const url = "/api/files/" + file
	add := func(revision, request string, status int) FileResponse {
		t.Helper()
		r := httptest.NewRequest("POST", url+"/element", strings.NewReader(request))
		r.Header.Set("If-Match", revision)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("create: %d, want %d: %s", w.Code, status, w.Body)
		}
		var result FileResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	proposal := projectCall(t, h, "POST", url+"/element-name", map[string]any{
		"content": source, "kind": "part", "offset": strings.Index(source, "        part myPart3"),
	}, 200)
	if !strings.Contains(proposal.Body.String(), "myPart2") {
		t.Fatalf("snippet missing the first free name in subject: %s", proposal.Body)
	}
	const unfinished = "package Plant {\n    part myPart1;\n    "
	proposal = projectCall(t, h, "POST", url+"/element-name", map[string]any{
		"content": unfinished, "kind": "part", "offset": len(unfinished),
	}, 200)
	if !strings.Contains(proposal.Body.String(), "myPart2") {
		t.Fatalf("snippet lost the owner of the unfinished declaration: %s", proposal.Body)
	}
	created := add(revisionOf(source), `{"parent":"Plant","kind":"part","withDefinition":true}`, 200)
	if created.AddedElementID != "Plant::myPart1" || !strings.Contains(created.Content, "part myPart1 : myPartDef2;") ||
		!strings.Contains(created.Content, "alias myPart2 for myPartDef1;") || !strings.HasPrefix(created.Content, "// Keep this line.\n") {
		t.Fatalf("unexpected generated content: %q, %s", created.AddedElementID, created.Content)
	}
	add(revisionOf(source), `{"parent":"Plant","kind":"part"}`, 409)
	add(created.Revision, `{"parent":"Plant","kind":"part","name":"myPart2"}`, 422)
	add(created.Revision, `{"parent":"Plant","kind":"part","name":"myPart3","withDefinition":true}`, 422)
	add(created.Revision, `{"parent":"Plant","kind":"part","name":"first"}`, 422)
	add(created.Revision, `{"parent":"Plant","kind":"allocation"}`, 422)
	again := add(created.Revision, `{"parent":"Plant","kind":"part"}`, 200)
	if again.AddedElementID != "Plant::myPart4" || strings.Contains(again.Content, "part def myPartDef3") {
		t.Fatalf("plain creation should reuse only the first free usage name: %s", again.Content)
	}
	projectCall(t, h, "PUT", url, map[string]string{"content": created.Content}, 200)
	reused := add(created.Revision, `{"parent":"Plant","kind":"part"}`, 200)
	if reused.AddedElementID != again.AddedElementID {
		t.Fatalf("undo did not release the name: %s", reused.AddedElementID)
	}
	projectCall(t, h, "PATCH", url+"/element", map[string]string{"id": reused.AddedElementID, "name": "myPart2"}, 422)
	rename := projectCall(t, h, "PATCH", url+"/element", map[string]string{"id": reused.AddedElementID, "name": "controller"}, 200)
	var renamed FileResponse
	if err := json.Unmarshal(rename.Body.Bytes(), &renamed); err != nil {
		t.Fatal(err)
	}
	if reused := add(renamed.Revision, `{"parent":"Plant","kind":"part"}`, 200); reused.AddedElementID != again.AddedElementID {
		t.Fatalf("rename did not release the name: %s", reused.AddedElementID)
	}
}

func TestStructuralMutationRejectsInvalidEditsAndStaleRevisions(t *testing.T) {
	root := t.TempDir()
	const file = "Structural.sysml"
	const source = `package Plant {
    private import ScalarValues::*;
    part def 'Sénsor';
    port def Signal;
    part controller : Plant :: 'Sénsor';
    attribute samples : Integer ordered nonunique;
}`
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	server := New(root)
	handler := server.Handler()
	const url = "/api/files/" + file
	mutate := func(method, suffix, revision, request string, status int) FileResponse {
		t.Helper()
		r := httptest.NewRequest(method, url+suffix, strings.NewReader(request))
		if revision != "" {
			r.Header.Set("If-Match", revision)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d, want %d: %s", method, w.Code, status, w.Body)
		}
		var result FileResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	revision := revisionOf(source)
	mutate("POST", "/element", revision, `{"parent":"Plant::Signal","kind":"part","name":"wrongOwner"}`, 422)
	mutate("POST", "/element", revision, `{"parent":"Plant","kind":"part","name":"wrongType","type":"Signal"}`, 422)
	mutate("PATCH", "/element", revision, `{"id":"Plant::controller","type":"Signal","doc":"Must not be written."}`, 422)
	mutate("PATCH", "/element", revision, `{"id":"Plant::samples","multiplicity":"6..1"}`, 422)
	mutate("PATCH", "/element", revision, `{"id":"Plant::Sénsor","multiplicity":"2"}`, 422)
	unchanged := mutate("PATCH", "/element", revision, `{"id":"Plant::controller","type":"Plant :: 'Sénsor'"}`, 200)
	if unchanged.Revision != revision || unchanged.Content != source {
		t.Fatal("an unchanged type did not preserve the original source bytes")
	}
	if got, err := server.readFile(file); err != nil || got != source {
		t.Fatalf("an invalid change modified source: %s, %v", got, err)
	}
	if history, err := server.listHistory(file); err != nil || len(history) != 0 {
		t.Fatalf("an invalid change modified history: %v, %v", history, err)
	}
	patched := mutate("PATCH", "/element", revision, `{"id":"Plant::samples","multiplicity":"1..3","value":"3"}`, 200)
	if !strings.Contains(patched.Content, "samples : Integer [1..3] ordered nonunique = 3;") {
		t.Fatalf("combined change lost source notation: %s", patched.Content)
	}
	mutate("PATCH", "/element", revision, `{"id":"Plant::samples","multiplicity":""}`, 409)
	mutate("DELETE", "/element?id=Plant::samples", revision, "", 409)
	removed := mutate("DELETE", "/element?id=Plant::samples", patched.Revision, "", 200)
	if strings.Contains(removed.Content, "samples") {
		t.Fatalf("delete did not remove the usage: %s", removed.Content)
	}
	payload, err := json.Marshal(saveFileRequest{Content: patched.Content})
	if err != nil {
		t.Fatal(err)
	}
	undo := mutate("PUT", "", removed.Revision, string(payload), 200)
	if undo.Content != patched.Content {
		t.Fatalf("undo did not restore the authored source: %s", undo.Content)
	}
	cleared := mutate("PATCH", "/element", "", `{"id":"Plant::samples","multiplicity":""}`, 200)
	if !strings.Contains(cleared.Content, "samples : Integer ordered nonunique = 3;") {
		t.Fatalf("legacy client could not clear the bounds: %s", cleared.Content)
	}
}

func TestCreateElementAndSatisfactionAreOneSourceMutation(t *testing.T) {
	root := t.TempDir()
	const file = "Compound.sysml"
	const source = "package Compound { part device; port wrongRole; }\n"
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	handler := s.Handler()
	create := func(revision, payload string, status int) FileResponse {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/files/"+file+"/element", strings.NewReader(payload))
		r.Header.Set("If-Match", revision)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("create and link: got %d want %d: %s", w.Code, status, w.Body)
		}
		var result FileResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	initial := revisionOf(source)
	create("", `{"parent":"Compound","kind":"requirement","linkTo":"Compound::device"}`, 409)
	create(initial, `{"parent":"Compound","kind":"requirement","linkTo":"Compound::wrongRole"}`, 422)
	if got, err := s.readFile(file); err != nil || got != source {
		t.Fatalf("a refused compound edit changed its source: %q, %v", got, err)
	}
	if history, err := s.listHistory(file); err != nil || len(history) != 0 {
		t.Fatalf("a refused compound edit changed history: %v, %v", history, err)
	}
	requirement := create(initial, `{"parent":"Compound","kind":"requirement","linkTo":"Compound::device"}`, 200)
	if requirement.AddedElementID != "Compound::myRequirement1" ||
		!strings.Contains(requirement.Content, "satisfy myRequirement1 by device;") {
		t.Fatalf("creation did not include both declarations: %+v", requirement)
	}
	var found bool
	for _, relation := range requirement.Model.Elements {
		found = found || relation.ID == requirement.AddedRelationshipID && relation.Kind == "satisfy" &&
			relation.SourceID == "Compound::device" && relation.TargetID == requirement.AddedElementID
	}
	if !found {
		t.Fatal("returned satisfaction did not resolve from the selected part to the new requirement")
	}
	create(initial, `{"parent":"Compound","kind":"part","linkTo":"Compound::myRequirement1"}`, 409)
	part := create(requirement.Revision, `{"parent":"Compound","kind":"part","linkTo":"Compound::myRequirement1"}`, 200)
	if !strings.Contains(part.Content, "satisfy myRequirement1 by myPart1;") || part.AddedRelationshipID == "" {
		t.Fatal("creation from a selected requirement did not resolve the new satisfying part")
	}
	if history, err := s.listHistory(file); err != nil || len(history) != 2 {
		t.Fatalf("each compound operation must create one history entry: %v, %v", history, err)
	}
}

func TestCreateElementAndLinkAreOneSourceMutation(t *testing.T) {
	const file = "Compound.sysml"
	const source = `package Compound {
    action assemble;
    requirement originalGoal;
    verification check { objective { doc /* Verify the design. */ } }
    verification incomplete;
    package elsewhere { requirement otherGoal; }
}`
	for _, step := range []struct {
		link, kind, existing, wrong string
	}{
		{link: "allocation", kind: "part", existing: "assemble", wrong: "originalGoal"},
		{link: "derivation", kind: "requirement", existing: "originalGoal", wrong: "elsewhere::otherGoal"},
		{link: "verify", kind: "requirement", existing: "check", wrong: "incomplete"},
	} {
		t.Run(step.link, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			server := New(root)
			handler := server.Handler()
			create := func(revision, existing string, want int) FileResponse {
				t.Helper()
				payload, err := json.Marshal(map[string]string{
					"parent": "Compound", "kind": step.kind, "linkKind": step.link, "linkTo": existing,
				})
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest("POST", "/api/files/"+file+"/element", strings.NewReader(string(payload)))
				req.Header.Set("If-Match", revision)
				recorder := httptest.NewRecorder()
				handler.ServeHTTP(recorder, req)
				if recorder.Code != want {
					t.Fatalf("got %d want %d: %s", recorder.Code, want, recorder.Body)
				}
				var response FileResponse
				if want == 200 {
					if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
						t.Fatal(err)
					}
				}
				return response
			}
			revision := revisionOf(source)
			create(revision, "", 422)
			create("stale", "Compound::"+step.existing, 409)
			create(revision, "Compound::"+step.wrong, 422)
			if actual, err := server.readFile(file); err != nil || actual != source {
				t.Fatalf("a refused compound edit changed the source: %q, %v", actual, err)
			}
			if history, err := server.listHistory(file); err != nil || len(history) != 0 {
				t.Fatalf("a refused compound edit created history: %v, %v", history, err)
			}
			response := create(revision, "Compound::"+step.existing, 200)
			var found bool
			for _, element := range response.Model.Elements {
				if element.ID == response.AddedRelationshipID && element.Kind == step.link &&
					element.SourceID == "Compound::"+step.existing && element.TargetID == response.AddedElementID {
					found = true
				}
			}
			if !found || response.AddedElementID == "" {
				t.Fatalf("the response has no resolved %s or its authored target: %+v", step.link, response)
			}
			if history, err := server.listHistory(file); err != nil || len(history) != 1 {
				t.Fatalf("expected one source history entry for the compound edit: %v, %v", history, err)
			}
		})
	}
}
