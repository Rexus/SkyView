package server

import (
	"bytes"
	"testing"

	"github.com/Rexus/SkyView/internal/views"
)

func TestProjectEditAcceptsLegacyJSONFieldCasing(t *testing.T) {
	raw := []byte(`{"version":2,"Views":[{"id":"plan","title":"Plan","owner":".","subject":"System",
		"width":400,"height":300,"presentation":true,"nodes":[],"Edges":[],
		"OmittedEdges":[{"element":"System::old","from":"System::a","to":"System::b","points":[],"label":[0,0]}]}]}`)
	got, err := transformProjectEditViews(raw, "System.sysml", func(_ string, view views.View) (views.View, bool, error) {
		if len(view.OmittedEdges) != 1 {
			t.Fatalf("omitted entries: %+v", view.OmittedEdges)
		}
		view.OmittedEdges = nil
		return view, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	config, err := views.Parse(got)
	if err != nil || len(config.Views) != 1 || len(config.Views[0].OmittedEdges) != 0 {
		t.Fatalf("updated views: %s (%v)", got, err)
	}
	if !bytes.Contains(got, []byte(`"Edges": []`)) {
		t.Fatalf("unrelated edge field changed: %s", got)
	}
}
