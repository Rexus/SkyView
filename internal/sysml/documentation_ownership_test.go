package sysml

import (
	"strings"
	"testing"
)

const documentationSiblingProbe = `package DocOwnershipProbe {
    part def First {
        attribute count : ScalarValues::Integer;
        doc /* FIRST owner only */
    }
    part def Second {
        attribute count : ScalarValues::Integer;
        doc /* SECOND owner only */
    }
    part def Third;
}`

func TestDocumentationStaysWithItsSiblingOwner(t *testing.T) {
	model := Parse(documentationSiblingProbe)
	for _, test := range []struct{ name, doc string }{
		{"First", "FIRST owner only"}, {"Second", "SECOND owner only"}, {"Third", ""},
	} {
		element := model.Element("DocOwnershipProbe::" + test.name)
		if element == nil {
			t.Fatalf("missing %s", test.name)
		}
		if element.Doc != test.doc || element.DocResolved != test.doc {
			t.Errorf("%s documentation %q (resolved %q), want %q", test.name, element.Doc, element.DocResolved, test.doc)
		}
	}
}

func TestDocumentationPreservesNestedOwnersAndAnnotationSpans(t *testing.T) {
	const primary = `private doc <'MAIN'> 'Primary notes' locale "en-US" /* Main — 📘 */`
	const secondary = `doc Guide locale "sv" /* Andra anteckningar. */`
	source := `package Outer {
    package Details {
        part Component {
            attribute count : ScalarValues::Integer;
            doc /* Component notes. */
        }
        ` + primary + `
        part Sibling;
        ` + secondary + `
    }
    part Other;
    doc /* Package notes. */
}`
	model := Parse(source)
	if len(model.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", model.Diagnostics)
	}
	owner := model.Element("Outer::Details")
	if owner == nil || owner.Doc != "Main — 📘" || owner.DocResolved != owner.Doc || len(owner.Documentation) != 2 {
		t.Fatalf("expected two annotations on the inner package, got %+v", owner)
	}
	main, other := owner.Documentation[0], owner.Documentation[1]
	if main.Name != "Primary notes" || main.ShortName != "MAIN" || main.Locale != "en-US" ||
		source[main.Declaration.Start:main.Declaration.End] != primary ||
		source[main.Comment.Start:main.Comment.End] != "/* Main — 📘 */" ||
		owner.Spans.Doc != main.Comment || owner.Spans.DocDecl != main.Declaration {
		t.Fatalf("incorrect primary annotation or spans: %+v", main)
	}
	if other.Name != "Guide" || other.Locale != "sv" || other.Text != "Andra anteckningar." ||
		source[other.Declaration.Start:other.Declaration.End] != secondary {
		t.Fatalf("incorrect secondary annotation or spans: %+v", other)
	}
	for _, test := range []struct{ id, doc string }{
		{"Outer", "Package notes."},
		{"Outer::Details::Component", "Component notes."},
		{"Outer::Details::Component::count", ""},
		{"Outer::Details::Sibling", ""},
		{"Outer::Other", ""},
	} {
		if e := model.Element(test.id); e == nil || e.Doc != test.doc {
			t.Errorf("unexpected documentation on %s: %+v", test.id, e)
		}
	}
	if model.Element("Outer::Details::Primary notes") != nil || model.Element("Outer::Details::Guide") != nil {
		t.Fatal("named annotations were projected as sibling cards")
	}
	updated, err := SetDoc(source, model, owner.ID, "Updated notes.")
	want := strings.Replace(source, "/* Main — 📘 */", "/* Updated notes. */", 1)
	if err != nil || updated != want {
		t.Fatalf("editing changed more than the chosen body: %v\n%s", err, updated)
	}
	updatedModel := Parse(updated)
	cleared, err := SetDoc(updated, updatedModel, owner.ID, "")
	want = strings.Replace(updated, "        "+strings.Replace(primary, "Main — 📘", "Updated notes.", 1)+"\n", "", 1)
	if err != nil || cleared != want {
		t.Fatalf("clearing changed more than the primary annotation: %v\n%s", err, cleared)
	}
	remaining := Parse(cleared).Element(owner.ID)
	if remaining == nil || remaining.Doc != other.Text || len(remaining.Documentation) != 1 {
		t.Fatalf("clearing the primary lost the remaining annotation: %+v", remaining)
	}
}

func TestDocumentationRecoversWithoutCapturingNextMember(t *testing.T) {
	source := `package Recovery {
    part Owner {
        doc Malformed locale en
        part Child;
    }
    part Peer { doc /* Peer only. */ }
}`
	model := Parse(source)
	if len(model.Diagnostics) == 0 || model.Diagnostics[0].Severity != SeverityError {
		t.Fatalf("expected malformed documentation to be diagnosed: %+v", model.Diagnostics)
	}
	owner := model.Element("Recovery::Owner")
	child := model.Element("Recovery::Owner::Child")
	peer := model.Element("Recovery::Peer")
	if owner == nil || child == nil || peer == nil || len(owner.Documentation) != 0 ||
		len(child.Documentation) != 0 || peer.Doc != "Peer only." {
		t.Fatalf("incorrect recovery: owner %+v, child %+v, peer %+v", owner, child, peer)
	}
}

func TestDocumentationUsesOwnedRequirementTextAndPreservesEmptyPrimary(t *testing.T) {
	model := Parse(`package Checks {
    requirement def Basic { doc /* Definition notes. */ }
    requirement owned : Basic { doc /* Usage notes. */ }
    requirement inherited : Basic;
    requirement empty : Basic { doc /* */ doc Other /* Additional notes. */ }
}`)
	for _, test := range []struct{ name, doc, resolved string }{
		{"owned", "Usage notes.", "Usage notes."},
		{"inherited", "", "Definition notes."},
		{"empty", "", ""},
	} {
		if e := model.Element("Checks::" + test.name); e == nil || e.Doc != test.doc || e.DocResolved != test.resolved {
			t.Errorf("incorrect documentation on %s: %+v", test.name, e)
		}
	}
	empty := model.Element("Checks::empty")
	if empty == nil || len(empty.Documentation) != 2 || empty.Spans.Doc != empty.Documentation[0].Comment {
		t.Fatalf("an empty first annotation must keep its edit span: %+v", empty)
	}
}

func TestDependencyDocumentationStaysOnTheRelationship(t *testing.T) {
	model := Parse(`package Relations {
    part Source;
    part Target;
    dependency Link from Source to Target { doc /* Relationship notes only. */ }
    part Sibling;
}`)
	link := model.Element("Relations::Link")
	sibling := model.Element("Relations::Sibling")
	if len(model.Diagnostics) != 0 || link == nil || sibling == nil || link.Doc != "Relationship notes only." || sibling.Doc != "" ||
		link.SourceID != "Relations::Source" || link.TargetID != "Relations::Target" {
		t.Fatalf("incorrect dependency projection: link %+v, sibling %+v, diagnostics %+v", link, sibling, model.Diagnostics)
	}
}
