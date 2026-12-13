package standards

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	skyviewaac "github.com/Rexus/SkyView/libraries/skyview-aac"
)

func TestRealizationDefinitionSource(t *testing.T) {
	canonical := strings.ReplaceAll(string(skyviewaac.Source()), "\r\n", "\n")
	files := map[string]string{
		"canonical.sysml": strings.ReplaceAll(canonical, "\n", "\r\n"),
		"modified.sysml":  canonical + "\n// Changed library source.\n",
	}
	snapshot := RealizationSnapshot{Annotations: []RealizationAnnotation{
		{Definition: RealizationLocation{File: "canonical.sysml"}},
		{Definition: RealizationLocation{File: "modified.sysml"}, Metadata: RealizationLocation{File: "subject.sysml", Line: 4}},
	}}
	snapshot.verifyDefinitions(files)
	if len(snapshot.Annotations) != 1 || snapshot.Annotations[0].Definition.File != "canonical.sysml" || len(snapshot.Problems) != 1 {
		t.Fatalf("expected the canonical source only and one provenance problem: %+v", snapshot)
	}
	if problem := snapshot.Problems[0]; problem.Code != "untrustedRealizationDefinition" || problem.File != "subject.sysml" || problem.Line != 4 {
		t.Fatalf("expected problem at the actual metadata location: %+v", problem)
	}
}

func TestNativeRealizationsResolvedAnnotations(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	files := map[string]string{skyviewaac.Filename: string(skyviewaac.Source())}
	for _, name := range []string{"CatalogService.sysml", "RobotArm.sysml", "TechnologyChoices.sysml"} {
		source, err := os.ReadFile(filepath.Join("..", "..", "libraries", "skyview-aac", "examples", name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(source)
	}
	files["AliasTarget.sysml"] = `package AliasTarget { part def Service; }`
	files["AliasControl.sysml"] = `package AliasControl {
        private import SkyViewAaC::Core::ImplementationLanguage;
        alias Realizes for SkyViewAaC::Core::Implementation;
        @Realizes about AliasTarget::Service {
            'language' = ImplementationLanguage::go;
            module = "aliased";
            sourcePath = "src/aliased";
        }
    }
    package Decoy {
        private import ScalarValues::String;
        metadata def Implementation { attribute value : String; }
        part def Ignored { @Implementation { value = "SkyViewAaC::Core::Implementation"; } }
    }`
	files["ContractRequirements.sysml"] = `package ContractRequirements {
        requirement serviceAvailable { subject service : ContractTrace::Producer; }
        requirement disconnected { subject service : ContractTrace::Consumer; }
    }`
	files["ContractTrace.sysml"] = `package ContractTrace {
        private import ScalarValues::Integer;
        private import SkyViewAaC::Core::*;

        port def API { out attribute count : Integer; }
        port def CollectionAPI { out attribute counts : Integer [0..*]; }
        part def Producer {
            @Implementation {
                'language' = ImplementationLanguage::go;
                module = "producer";
                sourcePath = "src/producer";
            }
            port api : API {
                @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/count"; }
            }
            port collection : CollectionAPI {
                @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/counts"; }
            }
        }
        part def Consumer { port api : ~API; }
        part deployment {
            part producer : Producer;
            part consumer : Consumer;
            connection wire connect producer.api to consumer.api;
        }
        satisfy ContractRequirements::serviceAvailable by deployment.producer;
        verification serviceTest {
            subject service : Producer;
            objective { verify ContractRequirements::serviceAvailable; }
        }
        verification unrelatedTest {
            subject service : Consumer;
            objective { verify ContractRequirements::disconnected; }
        }
    }`
	result, err := NewRunner(DefaultHome(), "java").Realizations(t.Context(), files)
	if err != nil || result.Validation.Status != "passed" || len(result.Problems) != 0 || len(result.RelationshipIssues) != 0 {
		t.Fatalf("native realization %s (%v): diagnostics=%+v metadata=%+v relationships=%+v",
			result.Validation.Status, err, result.Validation.Diagnostics, result.Problems, result.RelationshipIssues)
	}
	if result.Validation.SourceSHA256 != SnapshotHash(files) || result.Validation.Identity.State != "verified" {
		t.Fatalf("unexpected snapshot provenance: source=%s state=%s", result.Validation.SourceSHA256, result.Validation.Identity.State)
	}
	entries := make(map[string]RealizationAnnotation)
	for _, annotation := range result.Annotations {
		if annotation.Definition.File != skyviewaac.Filename || annotation.Definition.Line < 1 || annotation.Metadata.Line < 1 || annotation.Element.Line < 1 {
			t.Fatalf("source locations did not resolve: %+v", annotation)
		}
		if strings.HasPrefix(annotation.Element.QualifiedName, "Decoy::") {
			t.Fatalf("matched a same-named foreign classifier: %+v", annotation)
		}
		entries[annotation.Type+"#"+annotation.Element.QualifiedName] = annotation
	}
	implementation := entries["SkyViewAaC::Core::Implementation#AliasTarget::Service"]
	if implementation.Metadata.File != "AliasControl.sysml" || implementation.Element.File != "AliasTarget.sysml" ||
		implementation.Properties["language"] != (RealizationValue{Kind: "enumeration", Value: "SkyViewAaC::Core::ImplementationLanguage::go"}) ||
		implementation.Properties["sourcePath"] != (RealizationValue{Kind: "string", Value: "src/aliased"}) {
		t.Fatalf("alias and cross-file target were not resolved: %+v", implementation)
	}
	port := entries["SkyViewAaC::Core::InterfaceBinding#CatalogRealization::CatalogService::api"].Element
	if port.Kind != "PortUsage" || port.Owner != "CatalogRealization::CatalogService" || !slices.Contains(port.Types, "CatalogRealization::CatalogAPI") {
		t.Fatalf("port identity or type did not resolve: %+v", port)
	}
	if len(port.PayloadIssues) != 0 || len(port.Payload) != 2 || port.Payload[0].QualifiedName != "CatalogRealization::CatalogAPI::query" ||
		port.Payload[0].Type != "CatalogRealization::CatalogQuery" || port.Payload[0].Direction != "in" ||
		port.Payload[1].Type != "CatalogRealization::CatalogResult" || port.Payload[1].Direction != "out" {
		t.Fatalf("typed immediate payload did not resolve: %+v", port)
	}
	collection := entries["SkyViewAaC::Core::InterfaceBinding#ContractTrace::Producer::collection"].Element
	if len(collection.Payload) != 0 || len(collection.PayloadIssues) != 1 || !strings.Contains(collection.PayloadIssues[0], "counts") {
		t.Fatalf("collection payload should report an unsupported shape: %+v", collection)
	}
	scalar := entries["SkyViewAaC::Core::InterfaceBinding#ContractTrace::Producer::api"].Element
	if len(scalar.PayloadIssues) != 0 || len(scalar.Payload) != 1 || scalar.Payload[0].Type != "ScalarValues::Integer" ||
		scalar.Payload[0].TypeKind != "DataType" || scalar.Payload[0].Fields != nil {
		t.Fatalf("scalar payload must preserve its resolved type without synthetic record fields: %+v", scalar)
	}
	allocation := entries["SkyViewAaC::Core::Deployment#CatalogRealization::catalogDeployment"].Element
	want := []NativeRealizationEndpoint{
		{Role: "source", QualifiedName: "CatalogRealization::catalog", Chain: []string{"CatalogRealization::catalog"}, File: "CatalogService.sysml", Kind: "PartUsage", Owner: "CatalogRealization",
			Types: []string{"CatalogRealization::CatalogService"}},
		{Role: "target", QualifiedName: "CatalogRealization::localHost", Chain: []string{"CatalogRealization::localHost"}, File: "CatalogService.sysml", Kind: "PartUsage", Owner: "CatalogRealization",
			Types: []string{}},
	}
	if allocation.Kind != "AllocationUsage" || !reflect.DeepEqual(allocation.Endpoints, want) {
		t.Fatalf("allocation endpoints did not resolve: %+v", allocation)
	}
	operation := entries["SkyViewAaC::HTTP::OpenAPIOperation#CatalogRealization::CatalogService::api"]
	if operation.Properties["method"].Value != "SkyViewAaC::HTTP::Method::get" {
		t.Fatalf("HTTP supplement did not resolve: %+v", operation)
	}
	checkNativeContractTrace(t, result.Relationships)
}

func checkNativeContractTrace(t *testing.T, relationships []NativeRealizationRelationship) {
	t.Helper()
	byKind := make(map[string]NativeRealizationRelationship)
	for _, relation := range relationships {
		if relation.File == "ContractTrace.sysml" {
			if _, present := byKind[relation.Kind]; present {
				t.Fatalf("unrelated or duplicate relationship escaped the native scope: %+v", relation)
			}
			byKind[relation.Kind] = relation
		}
	}
	connection := byKind["ConnectionUsage"]
	if connection.QualifiedName != "ContractTrace::deployment::wire" || len(connection.Endpoints) != 2 ||
		!slices.Equal(connection.Endpoints[0].Chain, []string{"ContractTrace::deployment::producer", "ContractTrace::Producer::api"}) {
		t.Fatalf("connector usage context did not resolve: %+v", connection)
	}
	for _, test := range []struct{ kind, source, sourceRole, sourceKind, targetRole string }{
		{"SatisfyRequirementUsage", "ContractTrace::deployment::producer", "satisfyingFeature", "PartUsage", "satisfiedRequirement"},
		{"RequirementVerificationMembership", "ContractTrace::serviceTest", "verificationCase", "VerificationCaseUsage", "verifiedRequirement"},
	} {
		relation := byKind[test.kind]
		if relation.Line < 1 || relation.Column < 1 || len(relation.Endpoints) != 2 {
			t.Fatalf("missing native %s declaration location or endpoints: %+v", test.kind, relation)
		}
		source, target := relation.Endpoints[0], relation.Endpoints[1]
		if source.QualifiedName != test.source || source.Role != test.sourceRole || source.Kind != test.sourceKind || source.File != "ContractTrace.sysml" ||
			target.Role != test.targetRole || target.QualifiedName != "ContractRequirements::serviceAvailable" || target.Kind != "RequirementUsage" ||
			target.File != "ContractRequirements.sysml" {
			t.Fatalf("cross-file %s trace did not resolve: %+v", test.kind, relation)
		}
	}
}

func TestNativeRealizationsRecordFields(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	files := map[string]string{
		skyviewaac.Filename: string(skyviewaac.Source()),
		"RecordDefinitions.sysml": `package RecordDefinitions {
            private import ScalarValues::*;
            item def Entry {
                attribute orderId : String [1];
                attribute priority : Integer [0..1];
            }
            item def UnsafeEntry :> Entry {
                attribute formula : Integer [1] = 1 + 2;
                item detail : Entry [1];
                attribute quantities : Integer [0..*];
                attribute narrowValue : Natural [1];
            }
        }`,
		"RecordPorts.sysml": `package RecordPorts {
            private import SkyViewAaC::Core::*;
            private import RecordDefinitions::*;
            port def RecordAPI { out item sample : Entry [1]; }
            port def UnsafeRecordAPI { out item sample : UnsafeEntry [1]; }
            part def Service {
                port records : RecordAPI {
                    @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/record"; }
                }
                port unsafeRecords : UnsafeRecordAPI {
                    @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/unsafe-record"; }
                }
            }
        }`,
	}
	result, err := NewRunner(DefaultHome(), "java").Realizations(t.Context(), files)
	if err != nil || result.Validation.Status != "passed" || len(result.Problems) != 0 || len(result.Annotations) != 2 {
		t.Fatalf("native record fixtures %s (%v): diagnostics=%+v metadata=%+v",
			result.Validation.Status, err, result.Validation.Diagnostics, result.Problems)
	}
	ports := make(map[string]NativeRealizationElement)
	for _, entry := range result.Annotations {
		ports[entry.Element.Name] = entry.Element
	}
	good := ports["records"]
	if len(good.PayloadIssues) != 0 || len(good.Payload) != 1 || good.Payload[0].Type != "RecordDefinitions::Entry" ||
		good.Payload[0].TypeKind != "ItemDefinition" || len(good.Payload[0].Fields) != 2 {
		t.Fatalf("expected one resolved two-field item payload: %+v", good)
	}
	for index, expected := range []struct {
		name, typeName string
		required       bool
	}{
		{"orderId", "ScalarValues::String", true},
		{"priority", "ScalarValues::Integer", false},
	} {
		field := good.Payload[0].Fields[index]
		if field.Name != expected.name || field.QualifiedName != "RecordDefinitions::Entry::"+expected.name ||
			field.Kind != "AttributeUsage" || field.Type != expected.typeName || field.Required != expected.required ||
			field.File != "RecordDefinitions.sysml" || field.Line < 1 || field.Column < 1 {
			t.Fatalf("native field or multiplicity was lost: %+v", field)
		}
	}
	bad := ports["unsafeRecords"]
	if len(bad.Payload) != 1 || len(bad.Payload[0].Fields) != 0 || len(bad.PayloadIssues) != 5 ||
		!slices.Equal(bad.Payload[0].FieldIssues, bad.PayloadIssues) {
		t.Fatalf("unsupported record must preserve refusal reasons without a partial contract: %+v", bad)
	}
	issues := strings.Join(bad.PayloadIssues, "\n")
	for _, fragment := range []string{"inherited fields", "::formula has a computed", "::detail must be a named", "::quantities needs a directly declared literal multiplicity", "::narrowValue needs one directly resolved standard"} {
		if !strings.Contains(issues, fragment) {
			t.Errorf("record refusal needs %q, got %s", fragment, issues)
		}
	}
}

func TestNativeRealizationsRejectExpressions(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	files := map[string]string{
		skyviewaac.Filename: string(skyviewaac.Source()),
		"Expression.sysml": `package ExpressionControl {
            private import SkyViewAaC::Core::*;
            part def Service {
                @Implementation {
                    'language' = ImplementationLanguage::go;
                    module = if true? "service" else "backup";
                    sourcePath = "src/service";
                }
            }
        }`,
	}
	result, err := NewRunner(DefaultHome(), "java").Realizations(t.Context(), files)
	if err != nil || result.Validation.Status != "passed" || len(result.Annotations) != 0 || len(result.Problems) != 1 ||
		result.Problems[0].Code != "unsupportedRealizationValue" {
		t.Fatalf("expected native-valid expression refusal, got %s (%v): diagnostics=%+v annotations=%+v metadata=%+v",
			result.Validation.Status, err, result.Validation.Diagnostics, result.Annotations, result.Problems)
	}
}
