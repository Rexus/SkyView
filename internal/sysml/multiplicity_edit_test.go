package sysml

import (
	"strings"
	"testing"
)

func TestSetGraphicalMultiplicityPreservesFeatureSyntax(t *testing.T) {
	const source = `package Plant {
    private import ScalarValues::*;
    part def Sensor;
    port def Signal;
    part rig {
        part sensor : Sensor;
        item packet [0];
        attribute samples : Integer [  1 .. 4  ] ordered nonunique;
        port input : Signal [*] { doc /* Preserve this. */ }
    }
}`
	model := Parse(source)
	for _, test := range []struct {
		name, input, before, after string
	}{
		{"sensor", "0..*", "sensor : Sensor;", "sensor : Sensor [0..*];"},
		{"packet", " 12 ", "packet [0];", "packet [12];"},
		{"samples", "2..8", "[  1 .. 4  ]", "[  2..8  ]"},
		{"samples", "", " [  1 .. 4  ] ordered", " ordered"},
		{"input", "", " : Signal [*] {", " : Signal {"},
	} {
		t.Run(test.name+"/"+test.input, func(t *testing.T) {
			id := "Plant::rig::" + test.name
			got, err := SetMultiplicity(source, model, id, test.input)
			if want := strings.Replace(source, test.before, test.after, 1); err != nil || got != want {
				t.Fatalf("multiplicity edit changed the declaration unexpectedly: %v\n%s", err, got)
			}
			parsed, err := ValidateEdit(model, got)
			if err != nil || parsed.Element(id).Multiplicity != strings.TrimSpace(test.input) {
				t.Fatalf("multiplicity did not round trip: %v", err)
			}
		})
	}
	out, err := SetValue(source, model, "Plant::rig::samples", "3")
	if err != nil || !strings.Contains(out, "Integer [  1 .. 4  ] ordered nonunique = 3;") {
		t.Fatalf("value insertion damaged the bounds or modifiers: %v\n%s", err, out)
	}
}

func TestSetGraphicalMultiplicityRejectsUnsupportedBoundsAndElements(t *testing.T) {
	const source = `package Plant {
    part def Sensor;
    part named : Sensor [1];
    part symbolic : Sensor [capacity];
    part commented : Sensor [1 /* explanation */];
}`
	model := Parse(source)
	for _, value := range []string{"-1", "3..1", "1.5", "1..", "*..4", "1]; part extra; [1", "1\n..4"} {
		if _, err := SetMultiplicity(source, model, "Plant::named", value); err == nil {
			t.Errorf("accepted invalid bounds %q", value)
		}
	}
	for _, id := range []string{"Plant::Sensor", "Plant::symbolic", "Plant::commented", "Plant"} {
		if _, err := SetMultiplicity(source, model, id, "2"); err == nil {
			t.Errorf("changed an unsupported multiplicity on %s", id)
		}
	}
}
