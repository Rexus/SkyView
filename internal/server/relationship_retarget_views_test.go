package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestRelationshipEndpointEditProtectsSavedSelections(t *testing.T) {
	const file = "Plant.sysml"
	const source = `package Plant {
    part rig {
        part transmitter {
            port alternate;
            port signal;
        }
        part receiver { port signal; }
        part spare { port signal; }
        connection link connect transmitter.signal to receiver.signal;
    }
}`
	const relation = "Plant::rig::link"
	root := t.TempDir()
	s := New(root)
	before := sysml.Parse(source)
	differentPort := sysml.Parse(strings.Replace(source, "connect transmitter.signal", "connect transmitter.alternate", 1))
	differentBox := sysml.Parse(strings.Replace(source, "to receiver.signal;", "to spare.signal;", 1))
	view := views.View{
		ID: "review", Title: "Plant layout", Owner: ".", Subject: "Plant::rig",
		Presentation: true, Width: 900, Height: 500,
		Nodes: []views.Node{
			{Element: "Plant::rig::transmitter", X: 60, Y: 80, Width: 220, Height: 160},
			{Element: "Plant::rig::receiver", X: 370, Y: 80, Width: 220, Height: 160},
			{Element: "Plant::rig::spare", X: 640, Y: 80, Width: 220, Height: 160},
		},
		Edges: []views.Edge{{
			Element: relation, From: "Plant::rig::transmitter", To: "Plant::rig::receiver",
			Points: [][2]float64{{280, 160}, {370, 160}}, Label: [2]float64{320, 140},
		}},
	}
	if err := view.Validate(before); err != nil {
		t.Fatal(err)
	}
	encode := func(view views.View) []byte {
		t.Helper()
		data, err := json.Marshal(views.Config{Version: 2, Views: []views.View{view}})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	path := filepath.Join(root, sharedViewFileName(file))
	saved := encode(view)
	if err := os.WriteFile(path, saved, 0600); err != nil {
		t.Fatal(err)
	}
	// Both calls use the same lock boundary as the relationship handler.
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.relationshipRetargetViewBlocker(file, before, differentPort, relation); err != nil {
		t.Fatalf("same boxes should remain selected and acquire the new native port: %v", err)
	}
	if err := s.relationshipRetargetViewBlocker(file, before, differentBox, relation); err == nil || !strings.Contains(err.Error(), "saved view \"Plant layout\"") {
		t.Fatalf("expected the affected saved view, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(saved) {
		t.Fatalf("inspection modified view bytes: %v", err)
	}
	omitted := view
	omitted.OmittedEdges, omitted.Edges = omitted.Edges, nil
	omittedJSON := encode(omitted)
	if err := os.WriteFile(path, omittedJSON, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.relationshipRetargetViewBlocker(file, before, differentBox, relation); err != nil {
		t.Fatalf("omitted connector should be eligible for a new selection on re-inclusion: %v", err)
	}
	draft, err := json.Marshal(viewDraft{Base: revisionOf(string(omittedJSON)), Config: saved})
	if err != nil {
		t.Fatal(err)
	}
	draftPath, err := s.viewDraftPath(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.writeWorkspaceFile(draftPath, draft); err != nil {
		t.Fatal(err)
	}
	if err := s.relationshipRetargetViewBlocker(file, before, differentBox, relation); err == nil || !strings.Contains(err.Error(), "layout draft \"Plant layout\"") {
		t.Fatalf("expected the affected layout draft, got %v", err)
	}
}
