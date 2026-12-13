package sysml

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestLinkedProjectMaterializesIndependentDocuments(t *testing.T) {
	const first, second, kerml = "model/A.sysml", "model/B.sysml", "model/C.kerml"
	files := map[string]string{
		first: `package System {
			part def Local;
			part remote : Device::Component;
			part receiver : Local;
			part unknown : NotDeclared;
			allocate remote.service to receiver;
		}
		package Shared;`,
		second: "package Device {\r\n\tpart def Component { part service; }\r\n\tpart monitor : System::Local;\r\n}\r\npackage Shared;",
		kerml:  "package Ignored;",
	}
	project := LinkProject(files)
	a, b := project.Model(first), project.Model(second)
	assertProjection := func(file string, got *Model) {
		t.Helper()
		want := ParseProject(file, files[file], files)
		gotJSON, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		wantJSON, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotJSON, wantJSON) || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: the shared projection changed the document or its reference data", file)
		}
	}
	assertProjection(first, a)
	assertProjection(second, b)
	if a.Element("root") != a.Elements[0] || b.Element("root") != b.Elements[0] || a.Element("root") == b.Element("root") ||
		!slices.Equal(a.Element("root").Children, []string{"System", "Shared"}) ||
		!slices.Equal(b.Element("root").Children, []string{"Device", "Shared#2"}) ||
		!a.Owns("Shared") || a.Owns("Shared#2") || b.Owns("Shared") || !b.Owns("Shared#2") {
		t.Fatal("root, ownership or colliding identities changed between documents")
	}
	if got := a.Element("System::remote"); got.TypeID != "Device::Component" || a.Element(got.TypeID) != b.Element(got.TypeID) ||
		!slices.Equal(b.SiblingReferenceFiles(got.TypeID), []string{first}) ||
		!slices.Equal(a.SiblingReferenceFiles("System::Local"), []string{second}) {
		t.Fatal("the linked declaration or its sibling users changed")
	}
	if len(a.Occurrences) != 1 || len(b.Occurrences) != 1 {
		t.Fatal("document views must both include the inherited allocation occurrence")
	}
	for id, occurrence := range a.Occurrences {
		if occurrence.DeclarationID != "Device::Component::service" || b.Occurrences[id] != occurrence {
			t.Fatal("the linked occurrence lost its resolved identity")
		}
		delete(a.Occurrences, id)
	}
	if len(a.Diagnostics) == 0 || !strings.Contains(a.Diagnostics[0].Message, "NotDeclared") || a.Diagnostics[0].Range == nil {
		t.Fatal("the incomplete source lost its active diagnostic")
	}
	a.Diagnostics[0].Range.Start = -1
	a.Elements[0] = nil
	a.External[0] = nil
	a.ByID["root"] = nil
	a.SiblingReferenceFiles("System::Local")[0] = "changed"
	assertProjection(first, project.Model(first))
	assertProjection(second, b)
	if project.Model(kerml) != nil || project.Model("missing.sysml") != nil {
		t.Fatal("an absent or non-SysML document got a linked projection")
	}
	if got, ok := project.Source(second); !ok || got != files[second] || project.EstimatedWeight() < len(files[first])+len(files[second]) {
		t.Fatal("the snapshot lost its exact source or its cache weight")
	}
	delete(files, second)
	if saved, ok := project.Source(second); !ok || !strings.Contains(saved, "\r\n") || project.Model(second).Element("Device") == nil {
		t.Fatal("changing the map supplied to LinkProject changed the published snapshot")
	}
}

func TestParseProjectKeepsDraftAndMissingDocumentSemantics(t *testing.T) {
	const active, sibling = "draft.sysml", "definitions.sysml"
	const saved = "package Draft { part existing; }"
	const draft = "package Draft { part proposed : Definitions::Component; }"
	files := map[string]string{active: saved, sibling: "package Definitions { part def Component; }"}
	linked := LinkProject(files)
	for _, name := range []string{active, "new.sysml"} {
		model := ParseProject(name, draft, files)
		e := model.Element("Draft::proposed")
		if model.Content != draft || model.files[active] != saved || e == nil || e.File != name ||
			e.TypeID != "Definitions::Component" || !model.Owns(e.ID) || model.Element("root") != model.Elements[0] {
			t.Fatalf("%s: the draft overlaid the wrong source or lost its saved siblings", name)
		}
	}
	if source, ok := linked.Source(active); !ok || source != saved || linked.Model(active).Element("Draft::proposed") != nil {
		t.Fatal("parsing a draft changed the linked snapshot")
	}
	if got := ParseProject("reference.kerml", draft, files); !reflect.DeepEqual(got, Parse(draft)) {
		t.Fatal("non-SysML input should follow the single-document parser")
	}
}
