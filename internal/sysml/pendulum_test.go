package sysml

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvertedPendulumProjection(t *testing.T) {
	root := "../../examples/inverted-pendulum/models"
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".sysml") {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		files[filepath.ToSlash(relative)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for name, source := range files {
		m := ParseProject(name, source, files)
		requireClean(t, m)
		if name == "mechanics/PendulumDynamics.sysml" {
			input := m.Element("PendulumDynamics::PivotInertia::rodMass")
			if input == nil || input.Direction != "in" || input.TypeID != "builtin:Real" {
				t.Errorf("missing calculation input projection: %+v", input)
			}
		}
		for _, e := range m.Elements {
			counts[e.Kind]++
			if e.Kind == "connection" && (e.SourceID == "" || e.TargetID == "") {
				t.Errorf("unresolved connection %s", e.QName)
			}
			if e.Kind == "verify" && !strings.HasPrefix(e.RequirementID, "PendulumRequirements::") &&
				e.RequirementID != "PendulumControl::plantLinearization" &&
				e.RequirementID != "PendulumControl::sampledBalanceStability" {
				t.Errorf("unresolved verification %s", e.QName)
			}
		}
	}
	for kind, want := range map[string]int{"connection": 13, "requirement": 6, "verify": 7, "analysis": 1} {
		if counts[kind] != want {
			t.Errorf("%s = %d, want %d", kind, counts[kind], want)
		}
	}
	source := strings.Replace(files["PendulumParameters.sysml"], "SI::m/SI::s^2", "SI::m/SI::missing^2", 1)
	broken := ParseProject("PendulumParameters.sysml", source, files)
	if len(broken.Diagnostics) == 0 {
		t.Fatal("unknown compound unit was hidden")
	}
	const calculations = "mechanics/PendulumDynamics.sysml"
	broken = ParseProject(calculations, strings.Replace(files[calculations], "in rodMass : Real", "in rodMass : MissingType", 1), files)
	if len(broken.Diagnostics) == 0 {
		t.Fatal("unknown calculation input type was hidden")
	}
	crossFile := files["InvertedPendulum.sysml"]
	broken = Parse(crossFile)
	if broken.Element("InvertedPendulum::Experiment::control").TypeID != "" || len(broken.Diagnostics) == 0 {
		t.Fatal("a model outside the project supplied a missing type")
	}
}

func TestQuantityComparisons(t *testing.T) {
	requireClean(t, Parse(`package P { attribute mass : ISQ::MassValue = 1[SI::kg]; constraint c { mass > -2[SI::kg] } }`))
	m := Parse(`package P { attribute mass : ISQ::MassValue; constraint c { mass > 2[SI::s] } }`)
	if len(m.Diagnostics) == 0 {
		t.Fatal("mass/time mismatch was hidden")
	}
}

func TestGenericQuantityDoesNotHideBooleanMismatch(t *testing.T) {
	m := Parse(`package P { attribute damping : Quantities::ScalarQuantityValue; constraint c { damping > true } }`)
	found := false
	for _, d := range m.Diagnostics {
		if strings.Contains(d.Message, "Incompatible comparison") {
			found = true
		}
	}
	if !found {
		t.Fatal("generic quantity accepted a Boolean comparison")
	}
}
