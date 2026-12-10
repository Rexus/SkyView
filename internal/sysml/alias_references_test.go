package sysml

import "testing"

func TestAliasReferenceBindings(t *testing.T) {
	const file = "Reader.sysml"
	const source = `package Reader {
    private import PL::*;
    alias <R> reading for 'read value';
    alias <Q> for $::PL::/* target */ 'read value';
    alias unqualified for untracked;
    package Local {
        part spare;
        alias 'read value' for spare;
        alias shadowed for 'read value';
        alias 'for' for Reader::Local::spare;
    }
    package Other {
        private import Ambiguous::*;
        alias unresolved for 'read value';
    }
}
`
	files := map[string]string{
		file:          source,
		"Plant.sysml": `package <PL> Plant { part 'read value'; }`,
		"Other.sysml": `package Ambiguous { part spare; alias 'read value' for spare; }`,
	}
	m := ParseProject(file, source, files)
	want := map[int]string{
		3:  "Plant::read value",
		4:  "Plant::read value",
		8:  "Reader::Local::spare",
		10: "Reader::Local::spare",
	}
	for _, token := range Lex(source) {
		if token.Kind != TokIdent || token.Text != "read value" && token.Text != "spare" {
			continue
		}
		if token.Line != 3 && token.Line != 4 && token.Line != 8 && token.Line != 9 && token.Line != 10 && token.Line != 14 {
			continue
		}
		span := Span{token.Start, token.End}
		for _, ref := range m.References {
			if ref.Span != span {
				continue
			}
			if expect := want[token.Line]; expect != ref.ElementID {
				t.Fatalf("line %d %q resolved to %q, want %q", token.Line, token.Text, ref.ElementID, expect)
			}
			delete(want, token.Line)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing alias target references: %v", want)
	}
	for _, alias := range []string{"Reader::reading", "Reader::Local::read value", "Reader::Local::for"} {
		if m.Element(alias) != nil {
			t.Fatalf("unexpected projected alias: %s", alias)
		}
	}
}
