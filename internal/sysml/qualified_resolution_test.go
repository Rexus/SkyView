package sysml

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestQualifiedInheritedDependency(t *testing.T) {
	files := map[string]string{}
	for _, name := range []string{"Definitions.sysml", "Example.sysml"} {
		data, err := os.ReadFile("testdata/qualified-references/" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(data)
	}
	source := files["Example.sysml"]
	m := ParseProject("Example.sysml", source, files)
	relation := m.Element("Example::inheritedUse")
	if relation == nil || relation.SourceID != "Definitions::Base::leaf" ||
		relation.TargetID != "Definitions::Base::leaf" ||
		relation.SourceNodeID != "Example::left" || relation.TargetNodeID != "Example::right" {
		t.Fatalf("dependency lost its member declarations or usage contexts: %+v", relation)
	}
	if len(m.Diagnostics) != 0 {
		t.Fatalf("projection diagnostics: %+v", m.Diagnostics)
	}
	if m.Content != source || source[relation.SourceSpan.Start:relation.SourceSpan.End] != "left::leaf" ||
		source[relation.TargetSpan.Start:relation.TargetSpan.End] != "right::leaf" {
		t.Fatal("source and endpoint spans must preserve the contextual names")
	}
	var references []string
	for _, ref := range m.References {
		if ref.Span.Start >= relation.SourceSpan.Start {
			references = append(references, source[ref.Span.Start:ref.Span.End]+"="+ref.ElementID)
		}
	}
	want := []string{"left=Example::left", "leaf=Definitions::Base::leaf",
		"right=Example::right", "leaf=Definitions::Base::leaf"}
	if !reflect.DeepEqual(references, want) {
		t.Fatalf("references: got %v, want %v", references, want)
	}

	connectionSource := strings.Replace(source, "dependency inheritedUse from", "connection inheritedUse connect", 1)
	connectionModel := ParseProject("Example.sysml", connectionSource, files)
	connection := connectionModel.Element(relation.ID)
	if connection == nil || connection.SourceID != relation.SourceID || connection.TargetID != relation.TargetID ||
		connection.SourceNodeID != relation.SourceNodeID || connection.TargetNodeID != relation.TargetNodeID {
		t.Fatalf("qualified connection lost its port or usage contexts: %+v", connection)
	}
}

func TestQualifiedDependencyRejectsUnboundPaths(t *testing.T) {
	const source = `package Example {
		part def Base { part leaf; }
		part left : Base;
		package Outer { part leaf; }
		package Scope {
			part Outer;
			part def Ambiguous { part leaf; part leaf; }
			part ambiguous : Ambiguous;
			part def CycleA specializes CycleB;
			part def CycleB specializes CycleA;
			part cycle : CycleA;
			dependency hidden from Outer::leaf to left::leaf;
			dependency ambiguousMember from ambiguous::leaf to left::leaf;
			dependency cyclic from cycle::missing to left::leaf;
			dependency invalidSyntax from left.leaf to left::leaf;
		}
	}`
	m := Parse(source)
	for _, name := range []string{"hidden", "ambiguousMember", "cyclic", "invalidSyntax"} {
		relation := m.Element("Example::Scope::" + name)
		if relation == nil || relation.SourceID != "" || relation.TargetID != "Example::Base::leaf" {
			t.Fatalf("unexpected endpoints for %s: %+v", name, relation)
		}
		found := false
		for _, diagnostic := range m.Diagnostics {
			if diagnostic.ElementID == relation.ID && strings.Contains(diagnostic.Message, "dependency source") {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing source diagnostic for %s", name)
		}
	}
}

func TestQualifiedDependencyKeepsQuotedSegmentsAndRedefinedIdentity(t *testing.T) {
	const source = `package Example {
		part def Payload { part terminal; }
		part def Base { part 'gate::0' : Payload; }
		part def Derived specializes Base {
			part <'replacement'> :>> Base::'gate::0';
		}
		part 'side::a' : Derived;
		part side { part a; }
		part right : Derived;
		dependency redefinedMember from 'side::a'::'gate::0' to right::'gate::0';
		dependency chainedMember from 'side::a'::'gate::0'::terminal to right::'gate::0'::terminal;
	}`
	m := Parse(source)
	if len(m.Diagnostics) != 0 {
		t.Fatalf("projection diagnostics: %+v", m.Diagnostics)
	}
	replacement, err := m.Select("replacement")
	if err != nil || replacement.RedefinedID != "Example::Base::gate::0" {
		t.Fatalf("unresolved redefinition: %+v (%v)", replacement, err)
	}
	for name, member := range map[string]string{
		"redefinedMember": replacement.ID, "chainedMember": "Example::Payload::terminal",
	} {
		relation := m.Element("Example::" + name)
		if relation == nil || relation.SourceID != member || relation.TargetID != member ||
			relation.SourceNodeID != "Example::side::a" || relation.TargetNodeID != "Example::right" {
			t.Fatalf("incorrect resolution for %s: %+v", name, relation)
		}
	}
}
