package views

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestSavedViewSupportsAuthoredFoundationNodes(t *testing.T) {
	const root = "Catalogue"
	source := "package Catalogue { port attached; metadata def Marker; }"
	model := sysml.Parse(source)
	view := View{ID: "foundation", Title: "Foundation", Subject: root, Owner: ".", Presentation: true, Width: 980, Height: 680}
	for i, kind := range []string{"action", "state", "use case", "occurrence", "analysis", "verification",
		"calc", "enum", "view", "viewpoint", "concern", "interface", "comment", "metadata"} {
		var id string
		var err error
		request := sysml.ElementDeclaration{Kind: kind, IsDef: kind == "enum" || kind == "interface"}
		if kind == "comment" {
			request.CommentText = "Maintenance note"
		}
		if kind == "metadata" {
			request.Type = "Marker"
		}
		source, model, id, err = sysml.CreateElement(source, model, root, request)
		if err != nil {
			t.Fatalf("create %s: %v", kind, err)
		}
		view.Nodes = append(view.Nodes, Node{
			Element: id, X: float64(20 + i%4*240), Y: float64(20 + i/4*160), Width: 210, Height: 122,
		})
	}
	scene, err := BuildModelScene(source, view, model)
	if err != nil {
		t.Fatal(err)
	}
	if len(scene.Nodes) != len(view.Nodes) {
		t.Fatalf("lost a saved member: %d nodes, expected %d", len(scene.Nodes), len(view.Nodes))
	}
	for i, n := range scene.Nodes {
		declared := model.Element(view.Nodes[i].Element)
		if n.ElementID != declared.ID || !strings.Contains(n.SVG, declared.Name) {
			t.Errorf("saved member %s does not show its declaration: %+v", declared.ID, n)
		}
		if declared.Kind == "comment" && !strings.Contains(n.SVG, "Maintenance note") {
			t.Fatal("graphical comment does not show the native comment body")
		}
	}
	svg, err := RenderModel(source, view, model)
	if err != nil || !bytes.Equal(svg, []byte(scene.SVG)) {
		t.Fatalf("SVG export differs from the interactive scene: %v", err)
	}
	view.Nodes = append(view.Nodes, Node{Element: "Catalogue::attached", X: 500, Y: 510, Width: 210, Height: 122})
	if _, err := BuildModelScene(source, view, model); err == nil || !strings.Contains(err.Error(), "node kind") {
		t.Fatalf("a port compartment was accepted as an independent saved box: %v", err)
	}
}
