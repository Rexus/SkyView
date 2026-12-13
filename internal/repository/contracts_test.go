package repository

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/standards"
)

func TestNormalizeContractPreservesNativeIdentityAndOrder(t *testing.T) {
	first := implementation("Catalog", "catalog", "src/catalog")
	second := implementation("Ordering", "orders", "src/orders")
	snapshot := standards.RealizationSnapshot{
		Validation:  standards.Result{Status: "passed", SourceSHA256: "model-fingerprint"},
		Annotations: []standards.RealizationAnnotation{second, first},
	}
	output, err := NormalizeContract(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Mappings) != 2 || output.Mappings[0].Subject.QualifiedName != "Store::Catalog" ||
		output.Mappings[0].Definition.File != first.Definition.File || output.SourceSHA256 != "model-fingerprint" {
		t.Fatalf("contract lost native facts: %+v", output)
	}
	slices.Reverse(snapshot.Annotations)
	again, err := NormalizeContract(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	a, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(again)
	if err != nil || string(a) != string(b) {
		t.Fatalf("contract depends on discovery order: %v", err)
	}
}

func TestNormalizeContractRejectsInvalidMapping(t *testing.T) {
	good := implementation("Catalog", "catalog", "src/catalog")
	for _, tt := range []struct {
		name        string
		status      string
		annotations []standards.RealizationAnnotation
		message     string
	}{
		{"failed native snapshot", "failed", nil, "native validation did not pass"},
		{"external source path", "passed", []standards.RealizationAnnotation{
			implementation("Ordering", "orders", "src/../other"),
		}, "sourcePath"},
		{"same annotation twice", "passed", []standards.RealizationAnnotation{good, good}, "duplicate"},
		{"colliding module", "passed", []standards.RealizationAnnotation{
			good, implementation("Ordering", "Catalog", "src/orders"),
		}, "duplicate module"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NormalizeContract(standards.RealizationSnapshot{
				Validation: standards.Result{Status: tt.status}, Annotations: tt.annotations,
			})
			if err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Fatalf("expected %q refusal, got %v", tt.message, err)
			}
		})
	}
}

func implementation(name, module, source string) standards.RealizationAnnotation {
	return standards.RealizationAnnotation{
		Type:       realizationFamily + "Core::Implementation",
		Definition: standards.RealizationLocation{File: "models/libraries/SkyViewAaC.sysml", Line: 35},
		Metadata:   standards.RealizationLocation{File: "models/Store.sysml", Line: 3},
		Element: standards.NativeRealizationElement{
			RealizationLocation: standards.RealizationLocation{File: "models/Store.sysml", Line: 2},
			Name:                name, QualifiedName: "Store::" + name, Kind: "PartDefinition",
		},
		Properties: map[string]standards.RealizationValue{
			"language":   {Kind: "enumeration", Value: realizationFamily + "Core::ImplementationLanguage::go"},
			"module":     {Kind: "string", Value: module},
			"sourcePath": {Kind: "string", Value: source},
		},
	}
}
