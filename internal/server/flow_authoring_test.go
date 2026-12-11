package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestTypedFlowEndpointAPIRejectsStaleAndIncompatibleRequests(t *testing.T) {
	root := t.TempDir()
	const file = "Flows.sysml"
	const source = `package Flows {
    item def Reading;
    part rig {
        action publish { out item sample : Reading; }
        action receive { in item sample : Reading; }
        action replay { in item sample : Reading; }
    }
}`
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	h := s.Handler()
	request := func(method, path, revision string, body any, status int, result any) {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, "/api/files/"+file+path, bytes.NewReader(data))
		r.Header.Set("If-Match", revision)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, w.Code, status, w.Body)
		}
		if result != nil {
			if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	const options = "/flow-endpoints?parent=Flows::rig"
	var candidates struct{ Endpoints []sysml.FlowEndpoint }
	revision := revisionOf(source)
	request("GET", options, "stale", nil, 409, nil)
	request("GET", options, revision, nil, 200, &candidates)
	ids := map[string]string{}
	for _, endpoint := range candidates.Endpoints {
		ids[endpoint.Path] = endpoint.ID
	}
	var created FileResponse
	change := sysml.RelationshipDeclaration{Kind: "flow", Parent: "Flows::rig", SourceID: ids["publish.sample"],
		TargetID: ids["receive.sample"], PayloadID: "Flows::Reading"}
	request("POST", "/relationship", "stale", change, 409, nil)
	reversed := change
	reversed.SourceID, reversed.TargetID = change.TargetID, change.SourceID
	request("POST", "/relationship", revision, reversed, 422, nil)
	if got, err := s.readFile(file); err != nil || got != source {
		t.Fatalf("rejected requests modified the source: %q, %v", got, err)
	}
	if history, err := s.listHistory(file); err != nil || len(history) != 0 {
		t.Fatalf("rejected requests modified history: %v, %v", history, err)
	}
	request("POST", "/relationship", revision, change, 200, &created)
	if created.AddedElementID == "" || !strings.Contains(created.Content, "of Flows::Reading from publish.sample to receive.sample;") {
		t.Fatalf("typed flow was not created: %+v", created)
	}
	var edit struct {
		SourceID, TargetID, PayloadID string
	}
	request("GET", options+"&relationship="+created.AddedElementID, created.Revision, nil, 200, &edit)
	if edit.SourceID != change.SourceID || edit.TargetID != change.TargetID || edit.PayloadID != change.PayloadID {
		t.Fatalf("wrong edit prefill: %+v", edit)
	}
	request("POST", "/relationship", created.Revision, change, 422, nil)
	update := map[string]string{"id": created.AddedElementID, "sourceId": change.SourceID, "targetId": ids["replay.sample"]}
	request("PATCH", "/relationship", revision, update, 409, nil)
	var changed FileResponse
	request("PATCH", "/relationship", created.Revision, update, 200, &changed)
	want := strings.Replace(created.Content, "to receive.sample;", "to replay.sample;", 1)
	if changed.Content != want || sysml.Parse(changed.Content).Element(created.AddedElementID) == nil {
		t.Fatalf("retarget changed text or identity apart from the target: %s", changed.Content)
	}
}
