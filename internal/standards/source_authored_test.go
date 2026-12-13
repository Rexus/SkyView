package standards

import (
	"os"
	"slices"
	"testing"
)

func TestNativeSourceIndexRecordsAuthoredDeclarations(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	const model = "Coverage.sysml"
	const broken = "Broken.sysml"
	files := map[string]string{
		model: `package Coverage {
    part left;
    part right;
    dependency from left to right;
    requirement checkEmergencyStop;
    use case planStop;
    verification verifyStop;
    attribute total : ScalarValues::Integer = 1 + 2;
}`,
		broken: "package Broken { part hanging {",
	}
	runner := NewRunner(DefaultHome(), "java")
	indexes, err := runner.IndexSources(t.Context(), files, []string{model, broken})
	if err != nil {
		t.Fatal(err)
	}
	authored := indexes[model].Authored
	if authored == nil || !slices.ContainsFunc(*authored, func(item SourceDeclaration) bool {
		return item.Kind == "PartUsage" && item.QualifiedName == "Coverage::left" && item.Line == 2
	}) || !slices.ContainsFunc(*authored, func(item SourceDeclaration) bool {
		return item.Kind == "Dependency" && item.Relationship && item.Line == 4 && item.Column == 5
	}) {
		t.Fatalf("named and anonymous declarations must preserve their authored identities: %+v", authored)
	}
	for _, expected := range []SourceDeclaration{
		{Name: "checkEmergencyStop", QualifiedName: "Coverage::checkEmergencyStop", Kind: "RequirementUsage", Line: 5, Column: 5},
		{Name: "planStop", QualifiedName: "Coverage::planStop", Kind: "UseCaseUsage", Line: 6, Column: 5},
		{Name: "verifyStop", QualifiedName: "Coverage::verifyStop", Kind: "VerificationCaseUsage", Line: 7, Column: 5},
	} {
		if !slices.Contains(*authored, expected) {
			t.Errorf("missing named native declaration %+v in %+v", expected, *authored)
		}
	}
	if _, ok := indexes[broken]; !ok || indexes[broken].Authored != nil {
		t.Fatalf("recovered or missing syntax must not claim a complete declaration inventory: %+v", indexes[broken])
	}
	if slices.ContainsFunc(*authored, func(item SourceDeclaration) bool {
		return item.Line < 1 || item.Column < 1 || item.Kind == "OwningMembership" ||
			item.Kind == "OperatorExpression" || item.Kind == "LiteralInteger"
	}) {
		t.Fatalf("synthetic nodes were added to authored inventory: %+v", *authored)
	}
	// Without previous summaries or an explicit change list, the adapter
	// discovers both input files and builds their first fragments.
	delta, err := runner.IndexSourceDelta(t.Context(), files, nil, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	fragment := delta.Files[model].Index.Authored
	if fragment == nil || !slices.Equal(*fragment, *authored) || delta.Files[broken].Index.Authored != nil {
		t.Fatalf("batched and incremental authored inventories differ: batch=%+v delta=%+v", authored, fragment)
	}
}
