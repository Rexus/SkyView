package views

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestSavedDerivationSceneAndSVGUseNativeRoles(t *testing.T) {
	const owner = "Design"
	const original, derived, relation = owner + "::systemGoal", owner + "::moduleGoal", owner + "::step"
	const source = `package Design {
    requirement systemGoal;
    requirement moduleGoal;
    #RequirementDerivation::DerivationMetadata connection step {
        end #RequirementDerivation::OriginalRequirementMetadata ::> systemGoal;
        end #RequirementDerivation::DerivedRequirementMetadata ::> moduleGoal;
    }
}`
	model := sysml.Parse(source)
	view := View{ID: "requirements", Title: "Requirements", Owner: ".", Subject: owner, Presentation: true, Width: 620, Height: 260,
		Nodes: []Node{
			{Element: original, X: 40, Y: 80, Width: 200, Height: 100},
			{Element: derived, X: 380, Y: 80, Width: 200, Height: 100},
		},
		Edges: []Edge{{Element: relation, From: original, To: derived, Points: [][2]float64{{240, 130}, {380, 130}},
			Label: [2]float64{310, 120}}},
	}
	scene, err := BuildModelScene(source, view, model)
	if err != nil || len(scene.Edges) != 1 {
		t.Fatalf("saved derivation scene: %v", err)
	}
	edge := scene.Edges[0]
	if edge.ElementID != relation || edge.From != original || edge.To != derived ||
		edge.Label != "«derivation» step" || !strings.Contains(edge.SVG, `data-kind="derivation"`) {
		t.Fatalf("saved derivation lost its native roles: %+v", edge)
	}
	exported, err := RenderModel(source, view, model)
	if err != nil || !bytes.Equal(exported, []byte(scene.SVG)) {
		t.Fatalf("SVG export differs from the saved scene: %v", err)
	}
	view.Edges[0].From, view.Edges[0].To = derived, original
	if _, err := BuildModelScene(source, view, model); err == nil || !strings.Contains(err.Error(), "endpoints differ") {
		t.Fatalf("saved view accepted reversed roles: %v", err)
	}
}
