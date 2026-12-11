package sysml

import (
	"strings"
	"testing"
)

func TestPartMoveRelocatesExactDeclarationAndLiftsIt(t *testing.T) {
	const sourceLF = `package Kit {
    part def Sensor;
    part rig {
        // The nearby comment belongs to this part of the editor.
        part <probe> 'Sénsor 🚀' : Kit::Sensor {
            doc /* Keep this text
                     and its original indentation. */
            part lens : Kit::Sensor;
        }
        part shell;
        part spare : Kit::Sensor;
    }
}
`
	source := strings.ReplaceAll(sourceLF, "\n", "\r\n")
	before := Parse(source)
	part := before.Element("Kit::rig::Sénsor 🚀")
	if part == nil {
		t.Fatal("named part is missing from source fixture")
	}
	plan, err := PlanPartMove(source, before, part.ID, "Kit::rig::shell")
	if err != nil {
		t.Fatal(err)
	}
	nested, err := ApplyEdits(source, plan.Edits)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ReplaceAll(nested, "\r\n", ""), "\n") {
		t.Fatalf("part move introduced a different line ending: %q", nested)
	}
	if !strings.Contains(nested, "// The nearby comment belongs to this part of the editor.\r\n        part shell {") {
		t.Fatal("part move consumed neighboring source")
	}
	if plan.Declaration != part.Spans.Decl || source[plan.Declaration.Start:plan.Declaration.End] != nested[plan.NewDeclaration.Start:plan.NewDeclaration.End] {
		t.Fatal("the native declaration, including its body, must move byte-for-byte")
	}
	after := Parse(nested)
	moved := after.Element("Kit::rig::shell::Sénsor 🚀")
	if moved == nil || moved.Spans.Decl != plan.NewDeclaration || after.Element(part.ID) != nil {
		t.Fatalf("expected the new part ownership and mapped declaration, got %+v", moved)
	}
	childBefore := before.Element(part.ID + "::lens")
	childAfter := after.Element(moved.ID + "::lens")
	if childBefore == nil || childAfter == nil || len(part.Documentation) != 1 || len(moved.Documentation) != 1 ||
		moved.Documentation[0].Text != part.Documentation[0].Text {
		t.Fatal("the native child and documentation must move with the part")
	}
	spareBefore := before.Element("Kit::rig::spare")
	spareAfter := after.Element("Kit::rig::spare")
	for _, anchors := range [][2]Span{
		{part.Spans.Name, moved.Spans.Name}, {part.Spans.ShortName, moved.Spans.ShortName},
		{childBefore.Spans.Type, childAfter.Spans.Type}, {spareBefore.Spans.Type, spareAfter.Spans.Type},
	} {
		if got, ok := plan.Translate(anchors[0]); !ok || got != anchors[1] {
			t.Errorf("Translate(%+v) = %+v, %v, want %+v", anchors[0], got, ok, anchors[1])
		}
		if got, ok := plan.Offset(anchors[0].Start); !ok || got != anchors[1].Start {
			t.Errorf("Offset(%d) = %d, %v, want %d", anchors[0].Start, got, ok, anchors[1].Start)
		}
	}
	if _, ok := plan.Translate(before.Element("Kit::rig").Spans.Decl); ok {
		t.Fatal("the old owner's range crosses a relocation and is not one unchanged slice")
	}

	lift, err := PlanPartMove(nested, after, moved.ID, "Kit::rig")
	if err != nil {
		t.Fatal(err)
	}
	lifted, err := ApplyEdits(nested, lift.Edits)
	if err != nil {
		t.Fatal(err)
	}
	back := Parse(lifted).Element(part.ID)
	if back == nil || back.Spans.Decl != lift.NewDeclaration ||
		source[part.Spans.Decl.Start:part.Spans.Decl.End] != lifted[back.Spans.Decl.Start:back.Spans.Decl.End] {
		t.Fatal("lifting must preserve the same declaration under its newly enclosing owner")
	}
}

func TestPartMovePreservesInlineSiblingsAndEarlierDestination(t *testing.T) {
	const src = "package P { part holder { part shell {} part probe; /* keep here */ part spare; } }"
	before := Parse(src)
	plan, err := PlanPartMove(src, before, "P::holder::probe", "P::holder::shell")
	if err != nil {
		t.Fatal(err)
	}
	next, err := ApplyEdits(src, plan.Edits)
	if err != nil {
		t.Fatal(err)
	}
	if got := next[plan.NewDeclaration.Start:plan.NewDeclaration.End]; got != "part probe;" {
		t.Fatalf("moved range selected %q", got)
	}
	if !strings.Contains(next, "}  /* keep here */ part spare;") {
		t.Fatalf("adjacent comment or declaration changed: %q", next)
	}
	after := Parse(next)
	if after.Element("P::holder::shell::probe") == nil || after.Element("P::holder::spare") == nil {
		t.Fatalf("unexpected part ownership after relocation: %q", next)
	}
}

func TestPartMoveLiftsIntoTheEnclosingPackage(t *testing.T) {
	const source = "package P {\n  part frame {\n    part probe;\n  }\n  part another;\n}\n"
	before := Parse(source)
	plan, err := PlanPartMove(source, before, "P::frame::probe", "P")
	if err != nil {
		t.Fatal(err)
	}
	next, err := ApplyEdits(source, plan.Edits)
	if err != nil {
		t.Fatal(err)
	}
	const want = "package P {\n  part frame {\n  }\n  part another;\n  part probe;\n}\n"
	if next != want || Parse(next).Element("P::probe") == nil {
		t.Fatalf("unexpected package ownership or neighboring source change: %q", next)
	}
}

func TestPartMoveSupportsFileRoot(t *testing.T) {
	const source = "part probe;\r\npart shell;"
	before := Parse(source)
	nest, err := PlanPartMove(source, before, "probe", "shell")
	if err != nil {
		t.Fatal(err)
	}
	nested, err := ApplyEdits(source, nest.Edits)
	if err != nil {
		t.Fatal(err)
	}
	const wantNested = "part shell {\r\n    part probe;\r\n}"
	if nested != wantNested {
		t.Fatalf("expected the sibling to gain a body, got %q", nested)
	}
	after := Parse(nested)
	lift, err := PlanPartMove(nested, after, "shell::probe", after.RootID)
	if err != nil {
		t.Fatal(err)
	}
	lifted, err := ApplyEdits(nested, lift.Edits)
	if err != nil {
		t.Fatal(err)
	}
	const wantLifted = "part shell {\r\n}\r\npart probe;\r\n"
	if lifted != wantLifted || Parse(lifted).Element("probe") == nil {
		t.Fatalf("expected a clean lift to file root, got %q", lifted)
	}
}

func TestPartMoveRefusesUnsupportedOwnership(t *testing.T) {
	const source = `package P {
    part def Base { part child; }
    part frame {
        part probe { part child; part shell; }
        part sibling : Base;
        part occupied { part probe; }
        part abbreviated { part <sensor> occupant; }
        part <sensor> namedShort;
        ref part refpart;
        part namedSubset subsets sibling;
        part replacement redefines sibling;
        part : Base;
        item itemOwner { part inside; }
    }
    part remote { part nested; }
}`
	const other = "package Other { part remote; }"
	const file = "model/one.sysml"
	model := ParseProject(file, source, map[string]string{file: source, "model/two.sysml": other})
	const scope = "P::frame::"
	for _, test := range []struct{ name, part, owner string }{
		{"same owner", scope + "probe", "P::frame"},
		{"cycle", scope + "probe", scope + "probe::shell"},
		{"self", scope + "probe", scope + "probe"},
		{"another scope", scope + "probe", "P::remote::nested"},
		{"external", scope + "probe", "Other::remote"},
		{"non part", scope + "itemOwner::inside", "P::frame"},
		{"part definition", "P::Base", "P::frame"},
		{"reference source", scope + "refpart", scope + "occupied"},
		{"reference destination", scope + "probe", scope + "refpart"},
		{"subsetting", scope + "namedSubset", scope + "occupied"},
		{"redefinition", scope + "replacement", scope + "occupied"},
		{"direct collision", scope + "probe", scope + "occupied"},
		{"short-name collision", scope + "namedShort", scope + "abbreviated"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := PlanPartMove(source, model, test.part, test.owner); err == nil {
				t.Fatalf("allowed moving %s into %s", test.part, test.owner)
			}
		})
	}
	const inheritance = "package P { part def Base { part probe; } part frame { part probe; part target : Base; } }"
	if _, err := PlanPartMove(inheritance, Parse(inheritance), scope+"probe", scope+"target"); err == nil {
		t.Fatal("moved a part over an effective inherited member")
	}
	if _, err := PlanPartMove(source+"\n", model, scope+"probe", scope+"sibling"); err == nil {
		t.Fatal("accepted stale projected offsets for new source bytes")
	}
}
