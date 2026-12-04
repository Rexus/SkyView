package standards

import (
	"maps"
	"os"
	"slices"
	"testing"
)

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
