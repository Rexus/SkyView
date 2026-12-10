package standards

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestNativeGraphicalRequirementDerivation(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	const source = `package DerivationProbe {
    requirement systemAltitude;
    requirement moduleAltitude;
    requirement def OnlyDefinition;
}`
	authored, _, _, err := sysml.AddRelationship(source, sysml.Parse(source), sysml.RelationshipDeclaration{
		Kind: "derivation", Parent: "DerivationProbe",
		SourceID: "DerivationProbe::systemAltitude", TargetID: "DerivationProbe::moduleAltitude",
	})
	if err != nil {
		t.Fatal(err)
	}
	runner := NewRunner(DefaultHome(), "java")
	const file = "Derivation.sysml"
	checked, index, err := runner.CheckSource(context.Background(), map[string]string{file: authored}, file)
	if err != nil || checked.Status != "passed" {
		t.Fatalf("native validation: %v, %+v\n%s", err, checked.Diagnostics, authored)
	}
	symbols := map[int]SourceSymbol{}
	var typed bool
	for _, symbol := range index.Symbols {
		symbols[symbol.ID] = symbol
		if symbol.QualifiedName == "DerivationProbe::myDerivation1" && symbol.Kind == "ConnectionUsage" &&
			slices.Contains(symbol.Types, "DerivationConnections::Derivation") {
			typed = true
		}
	}
	if !typed {
		t.Fatal("native source index did not resolve the connection to the official Derivation type")
	}
	for _, reference := range []string{"systemAltitude", "moduleAltitude"} {
		start := strings.Index(authored, "::> "+reference) + len("::> ")
		if !slices.ContainsFunc(index.Sites, func(site SourceSite) bool {
			symbol := symbols[site.Symbol]
			return site.File == file && !site.Declaration && site.From == start && site.To == start+len(reference) &&
				symbol.Kind == "RequirementUsage" && symbol.QualifiedName == "DerivationProbe::"+reference
		}) {
			t.Errorf("native index did not bind the reference subsetting for %s", reference)
		}
	}
	invalid := strings.Replace(authored, "::> moduleAltitude;", "::> OnlyDefinition;", 1)
	checked, err = runner.Check(context.Background(), map[string]string{file: invalid})
	if err != nil || checked.Status != "failed" {
		t.Fatalf("a definition was accepted as the derived requirement usage: %v, %+v", err, checked.Diagnostics)
	}
}
