package standards

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"
)

func TestSourceDeltaPageRejectsLostOrRepeatedFiles(t *testing.T) {
	completed := map[string]SourceFragment{"Done.sysml": {}}
	pending := []string{"A.sysml", "B.sysml"}
	valid := SourceDelta{Files: map[string]SourceFragment{"A.sysml": {}}, Remaining: []string{"B.sysml"}}
	if err := checkSourceDeltaPage(completed, pending, nil, valid); err != nil {
		t.Fatal(err)
	}
	for _, page := range []SourceDelta{
		{Files: valid.Files, Remaining: []string{"C.sysml"}},
		{Files: valid.Files, Remaining: []string{"A.sysml"}},
		{Files: valid.Files, Remaining: []string{"B.sysml", "Done.sysml"}},
		{Files: valid.Files},
		{Remaining: pending},
	} {
		if err := checkSourceDeltaPage(completed, pending, nil, page); err == nil {
			t.Fatalf("accepted an incomplete or repeated page: %+v", page)
		}
	}
	if err := checkSourceDeltaPage(nil, nil, []string{"A.sysml", "Missing.sysml"}, valid); err == nil {
		t.Fatal("accepted an initial page that omitted a changed file")
	}
}

func TestNativeSourceDeltaPagesKeepExactCrossFileBindings(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	files := map[string]string{
		"Consumer.sysml": "package Consumer { part user : Types::Contract; }",
		"Types.sysml":    "package Types { part def Contract; }",
	}
	for i := 0; i < SourceIndexBatchSize/2; i++ {
		files[fmt.Sprintf("Filler%02d.sysml", i)] = fmt.Sprintf("package Filler%d { part marker; }", i)
	}
	runner := NewRunner(DefaultHome(), "java")
	runs := 0
	delta, err := runner.IndexSourceDeltaPages(t.Context(), files, nil, slices.Sorted(maps.Keys(files)), true, false, func() { runs++ })
	if err != nil {
		t.Fatal(err)
	}
	if runs != 2 || len(delta.Files) != len(files) || delta.Library == nil {
		t.Fatalf("prepared %d of %d files in %d native runs", len(delta.Files), len(files), runs)
	}
	consumer := delta.Files["Consumer.sysml"]
	for _, symbol := range consumer.Index.Symbols {
		if symbol.QualifiedName == "Types::Contract" && symbol.Location != nil && symbol.Location.File == "Types.sysml" {
			if !slices.Contains(consumer.Summary.Dependencies, "Types.sysml") {
				t.Fatal("target resolved without its native dependency")
			}
			return
		}
	}
	t.Fatal("first-page reference did not resolve to the declaration in the next page")
}

func TestNativeSourceDeltaTracksReadersAndUnresolvedLookups(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	runner := NewRunner(DefaultHome(), "java")
	files := map[string]string{
		"Types.sysml":       "package Types { part def Contract; }",
		"Service.sysml":     "package Service { private import Types::*; part def Implementation :> Contract; }",
		"Design.sysml":      "package Design { private import Service::*; part useService : Implementation; }",
		"Unrelated.sysml":   "package Unrelated { part def Noise; }",
		"NeedsImport.sysml": "package NeedsImport { private import NewFamily::*; part needs : ModelType; }",
	}
	previous := map[string]SourceDependencies{}
	rebuild := func(changed, expected []string) SourceDelta {
		t.Helper()
		delta, err := runner.IndexSourceDelta(t.Context(), files, previous, changed, len(previous) == 0, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Sorted(maps.Keys(delta.Files)); !slices.Equal(got, expected) {
			t.Fatalf("changing %v reindexed %v, want %v", changed, got, expected)
		}
		for name, file := range delta.Files {
			previous[name] = file.Summary
		}
		return delta
	}
	all := slices.Sorted(maps.Keys(files))
	initial := rebuild(all, all)
	if !slices.Contains(initial.Files["Service.sysml"].Summary.Dependencies, "Types.sysml") {
		t.Fatal("native type reference did not record its resource")
	}
	files["Types.sysml"] = "package Types { part def Contract { doc /* updated contract */ } }"
	rebuild([]string{"Types.sysml"}, []string{"Design.sysml", "Service.sysml", "Types.sysml"})
	files["NewFamily.sysml"] = "package NewFamily { part def ModelType; }"
	added := rebuild([]string{"NewFamily.sysml"}, []string{"NeedsImport.sysml", "NewFamily.sysml"})
	resolved := false
	for _, symbol := range added.Files["NeedsImport.sysml"].Index.Symbols {
		if symbol.QualifiedName == "NewFamily::ModelType" && symbol.Location != nil && symbol.Location.File == "NewFamily.sysml" {
			resolved = true
			break
		}
	}
	if !resolved {
		t.Fatal("a previously unresolved import did not link to the new definition")
	}

	files["Types.sysml"] = "package Types { part def Contract {"
	all = slices.Sorted(maps.Keys(files))
	invalid := rebuild([]string{"Types.sysml"}, all)
	if !invalid.Files["Types.sysml"].Summary.Uncertain {
		t.Fatal("syntax errors did not mark dependency information as uncertain")
	}
	files["Types.sysml"] = "package Types { part def Contract; }"
	rebuild([]string{"Types.sysml"}, all)

	delete(files, "Types.sysml")
	deleted := rebuild([]string{"Types.sysml"}, []string{"Design.sysml", "Service.sysml"})
	for _, symbol := range deleted.Files["Service.sysml"].Index.Symbols {
		if symbol.Location != nil && symbol.Location.File == "Types.sysml" {
			t.Fatal("a reader still points to a declaration in the removed file")
		}
	}
}
