package standards

import (
	"context"
	"os"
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
    attribute sample : Real;
    part unit : Unit;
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
	symbols := map[int]SourceSymbol{}
	for _, symbol := range index.Symbols {
		symbols[symbol.ID] = symbol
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
	for _, name := range []string{"ScalarValues", "Parts", "Real", "Unit", "Missing"} {
		if !seen[name] {
			t.Errorf("missing precisely ranged symbol %s (saw %v)", name, seen)
		}
	}
	if _, err := runner.ReadLibrarySource("../ScalarValues.kerml"); err == nil {
		t.Fatal("library read accepted path traversal")
	}
}
