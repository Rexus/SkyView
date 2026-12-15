package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestCaseMemberAuthoringAPI(t *testing.T) {
	const file = "Cases.sysml"
	const route = "/api/files/" + file
	const source = `package Example {
    part def RoomVentilation;
    part def Occupant;
    part roomVentilation : RoomVentilation;
    requirement airflowTarget;
    use case requestFreshAir { doc /* Keep. */ }
    verification checkAirflow;
}
`
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	h := s.Handler()
	revision := revisionOf(source)
	update := func(endpoint, payload, expected string, status int) FileResponse {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(payload))
		if expected != "" {
			request.Header.Set("If-Match", expected)
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s: %d, want %d: %s", endpoint, response.Code, status, response.Body)
		}
		var result FileResponse
		if status == http.StatusOK {
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	element := func(model *sysml.Model, id string) *sysml.Element {
		t.Helper()
		for _, member := range model.Elements {
			if member.ID == id {
				return member
			}
		}
		t.Fatalf("missing projected case member %q", id)
		return nil
	}
	const actor = `{"kind":"actor","parent":"Example::requestFreshAir","name":"occupant","targetId":"Example::Occupant"}`
	update(route+"/element", actor, "", http.StatusConflict)
	update(route+"/element", actor, "stale", http.StatusConflict)
	update(route+"/element", strings.Replace(actor, "Example::Occupant", "Unrelated::Unknown", 1), revision, http.StatusUnprocessableEntity)
	update(route+"/element", strings.TrimSuffix(actor, "}")+`,"linkTo":"Example::airflowTarget"}`, revision, http.StatusUnprocessableEntity)
	update("/api/projects/example-inverted-pendulum/files/System.sysml/element", actor, revision, http.StatusForbidden)
	if current := projectCall(t, h, http.MethodGet, route+"/download", nil, 200).Body.String(); current != source {
		t.Fatal("an invalid case member request changed the source")
	}
	withActor := update(route+"/element", actor, revision, http.StatusOK)
	role := element(withActor.Model, withActor.AddedElementID)
	if role.Kind != "actor" || role.ParentID != "Example::requestFreshAir" || role.TypeID != "Example::Occupant" {
		t.Fatalf("unexpected actor projection: %+v", role)
	}
	const subject = `{"kind":"subject","parent":"Example::requestFreshAir","name":"installation","targetId":"Example::roomVentilation"}`
	withSubject := update(route+"/element", subject, withActor.Revision, http.StatusOK)
	role = element(withSubject.Model, withSubject.AddedElementID)
	if role.Kind != "subject" || role.ParentID != "Example::requestFreshAir" || role.TypeID != "Example::RoomVentilation" || role.ValueID != "Example::roomVentilation" {
		t.Fatalf("unexpected subject projection: %+v", role)
	}
	const objective = `{"kind":"objective","parent":"Example::checkAirflow","targetId":"Example::airflowTarget"}`
	complete := update(route+"/element", objective, withSubject.Revision, http.StatusOK)
	role = element(complete.Model, complete.AddedElementID)
	link := element(complete.Model, complete.AddedRelationshipID)
	if role.Kind != "objective" || role.ParentID != "Example::checkAirflow" || link.Kind != "verify" || link.ParentID != role.ID ||
		link.SourceID != "Example::checkAirflow" || link.RequirementID != "Example::airflowTarget" || link.TargetID != link.RequirementID {
		t.Fatalf("unexpected objective or verification link: %+v, %+v", role, link)
	}
	update(route+"/element", objective, complete.Revision, http.StatusUnprocessableEntity)
	if current := projectCall(t, h, http.MethodGet, route+"/download", nil, 200).Body.String(); current != complete.Content {
		t.Fatal("duplicate objective request changed the source")
	}
}
