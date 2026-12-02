package standards

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestNativeSourceIndex(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}

	const main = "models/Main.sysml"
	const parts = "models/Parts.sysml"
	source := `package Main {
    private import ScalarValues::*;
    private import Parts::*;
    private import Local::*;
    package Local {
        part def LocalUnit;
    }
    attribute sample : Real;
    part unit : Unit;
    part localUnit : LocalUnit;
}`
	files := map[string]string{main: source, parts: "package Parts { part def Unit; }"}
	ctx := context.Background()
	runner := NewRunner(DefaultHome(), "java")
	checked, err := runner.Check(ctx, files)
	if err != nil || checked.Status != "passed" {
		t.Fatalf("valid imports failed validation: %+v (%v)", checked.Diagnostics, err)
	}

	files[main] = strings.Replace(source, "    part unit", "    private import Missing::*;\n    part unit", 1)
	index, err := runner.IndexSource(ctx, files, main)
	if err != nil {
		t.Fatal(err)
	}
	if index.Truncated {
		t.Fatal("small control was truncated")
	}
	batch, err := runner.IndexSources(ctx, files, []string{parts, main})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(batch[main], index) {
		t.Fatal("batching changed the active file's source index")
	}
	// Each result carries the whole project's references and only its own scopes.
	other := batch[parts]
	if len(other.Scopes) == 0 || len(other.Sites) != len(index.Sites) {
		t.Fatal("the companion file needs local scopes and project references")
	}
	for _, scope := range other.Scopes {
		if scope.To > len(files[parts]) {
			t.Fatal("the companion file contains scopes from another document")
		}
	}
	symbols := map[int]SourceSymbol{}
	for _, symbol := range index.Symbols {
		symbols[symbol.ID] = symbol
	}
	insideLocal := strings.Index(files[main], "LocalUnit;")
	var enclosing []string
	for _, scope := range index.Scopes {
		if scope.From <= insideLocal && insideLocal < scope.To && scope.Owner != 0 {
			enclosing = append(enclosing, symbols[scope.Owner].QualifiedName)
		}
	}
	if got := strings.Join(enclosing, " / "); got != "Main / Main::Local / Main::Local::LocalUnit" {
		t.Fatalf("expected authored scopes at the nested declaration, got %q", got)
	}
	seen := map[string]bool{}
	for _, site := range index.Sites {
		if site.File != main || site.Declaration {
			continue
		}
		name := files[main][site.From:site.To]
		symbol := symbols[site.Symbol]
		switch name {
		case "ScalarValues":
			if !site.Import || symbol.Location == nil || !symbol.Location.Library ||
				!strings.HasSuffix(symbol.Location.File, "/ScalarValues.kerml") {
				t.Fatalf("standard import location is wrong: %+v %+v", site, symbol)
			}
			content, err := runner.ReadLibrarySource(symbol.Location.File)
			if err != nil || !strings.Contains(content, "package ScalarValues") {
				t.Fatalf("cannot open the resolved pinned library source: %v", err)
			}
		case "Parts":
			if !site.Import || symbol.Location == nil || symbol.Location.Library || symbol.Location.File != parts {
				t.Fatalf("project import location is wrong: %+v %+v", site, symbol)
			}
		case "Local":
			if !site.Import || symbol.QualifiedName != "Main::Local" || symbol.Location == nil ||
				symbol.Location.Library || symbol.Location.File != main || symbol.Location.Line != 5 {
				t.Fatalf("private import did not resolve to the nested package: %+v %+v", site, symbol)
			}
		case "LocalUnit":
			if site.Import || symbol.QualifiedName != "Main::Local::LocalUnit" {
				t.Fatalf("type was not resolved through the nested package import: %+v", symbol)
			}
		case "Real":
			if site.Import || symbol.QualifiedName != "ScalarValues::Real" {
				t.Fatalf("type was not resolved through the wildcard import: %+v", symbol)
			}
		case "Unit":
			if site.Import || symbol.QualifiedName != "Parts::Unit" || symbol.Location == nil || symbol.Location.File != parts {
				t.Fatalf("cross-file type was not resolved through the wildcard import: %+v", symbol)
			}
		case "Missing":
			if !site.Import || site.Symbol != 0 {
				t.Fatalf("missing import appeared resolved: %+v", site)
			}
		}
		seen[name] = true
	}
	for _, name := range []string{"ScalarValues", "Parts", "Local", "LocalUnit", "Real", "Unit", "Missing"} {
		if !seen[name] {
			t.Errorf("missing precisely ranged symbol %s (saw %v)", name, seen)
		}
	}
	if _, err := runner.ReadLibrarySource("../ScalarValues.kerml"); err == nil {
		t.Fatal("library read accepted path traversal")
	}
	listed, err := runner.LibraryFiles()
	if err != nil {
		t.Fatal(err)
	}
	var partsFile, metadata string
	for _, name := range listed {
		if name == "Systems Library/Parts.sysml" {
			partsFile = name
		}
		if name == "Domain Libraries/Metadata/.meta.json" {
			metadata = name
		}
		if !libraryEntry(name) {
			t.Fatalf("catalog contains an unrelated file: %s", name)
		}
	}
	if partsFile == "" || metadata == "" {
		t.Fatal("catalog is missing Systems source or Domain Metadata files")
	}
	if content, err := runner.ReadLibrarySource(metadata); err != nil || len(content) == 0 {
		t.Fatalf("cannot read official metadata: %v", err)
	}
	if _, err := runner.ReadLibrarySource(".settings/org.eclipse.core.resources.prefs"); err == nil {
		t.Fatal("library read exposed a tool settings file")
	}
	linked, err := runner.IndexLibrarySource(ctx, partsFile)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int]SourceSymbol{}
	for _, symbol := range linked.Symbols {
		byID[symbol.ID] = symbol
	}
	for _, site := range linked.Sites {
		location := byID[site.Symbol].Location
		if site.File == partsFile && site.Import && location != nil && location.Library && location.File != partsFile {
			if _, err := runner.ReadLibrarySource(location.File); err != nil {
				t.Fatalf("linked import cannot be read: %v", err)
			}
			return
		}
	}
	t.Fatal("no library import resolved to another released source file")
}
