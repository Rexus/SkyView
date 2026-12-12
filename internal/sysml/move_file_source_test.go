package sysml

import (
	"strings"
	"testing"
)

func TestFileMoveCarriesDeclarationAndRetainsAdjacentText(t *testing.T) {
	const from = "package Origin {\n    part payload { part board; } // stays in Origin\n    part keep;\n}\n"
	const to = "package Destination;\npackage Unchanged;\n"
	files := map[string]string{"Origin.sysml": from, "Destination.sysml": to}
	source := ParseProject("Origin.sysml", from, files)
	destination := ParseProject("Destination.sysml", to, files)
	part := source.Element("Origin::payload")
	move, err := PlanFileMove("Origin.sysml", "Destination.sysml", source, destination, part.ID, "Destination", "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(move.Source, "part payload") || !strings.Contains(move.Source, "// stays in Origin") || !strings.Contains(move.Source, "part keep;") {
		t.Fatalf("source removal consumed adjacent text: %q", move.Source)
	}
	if move.Destination[move.NewDeclaration.Start:move.NewDeclaration.End] != "part payload { part board; }" {
		t.Fatalf("the exact declaration did not reach the existing package: %q", move.Destination)
	}
	for _, item := range []struct {
		word, oldFile, newFile string
		oldText, newText       string
	}{
		{"board", move.From, move.To, from, move.Destination},
		{"keep", move.From, move.From, from, move.Source},
		{"Unchanged", move.To, move.To, to, move.Destination},
	} {
		start := strings.Index(item.oldText, item.word)
		name, span, ok := move.Translate(item.oldFile, Span{Start: start, End: start + len(item.word)})
		if !ok || name != item.newFile || item.newText[span.Start:span.End] != item.word {
			t.Fatalf("bad mapped range for %s: %s %+v %v", item.word, name, span, ok)
		}
	}
}

func TestFileMoveRootAndNewPackageSupport(t *testing.T) {
	const from = "part def Sensor { part board; }\n"
	files := map[string]string{"Origin.sysml": from, "Existing.sysml": "package Context;\n"}
	source := ParseProject("Origin.sysml", from, files)
	to := ParseProject("Existing.sysml", files["Existing.sysml"], files)
	move, err := PlanFileMove("Origin.sysml", "Existing.sysml", source, to, "Sensor", to.RootID, "")
	if err != nil || !strings.Contains(move.Destination, "part def Sensor") {
		t.Fatalf("root-to-root relocation should preserve the original name: %+v, %v", move, err)
	}
	move, err = PlanFileMove("Origin.sysml", "models/Fresh.sysml", source, nil, "Sensor", "", "'Fresh package'")
	if err != nil || !strings.HasPrefix(move.Destination, "package 'Fresh package' {") ||
		move.Destination[move.NewDeclaration.Start:move.NewDeclaration.End] != strings.TrimSpace(from) {
		t.Fatalf("new package did not preserve the source declaration: %+v, %v", move, err)
	}
	if _, err := PlanFileMove("Origin.sysml", "models/Fresh.sysml", source, nil, "Sensor", "", "Existing::Nested"); err == nil {
		t.Fatal("an existing package qualified name cannot be declared in a new file")
	}
	if FileMoveEligible(source, "Sensor::board") {
		t.Fatal("moving a nested part would change its owner's composition")
	}
}
