package repository

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/standards"
)

func TestHTTPTopologyPreservesNativeConnectionsAndLocalDeployments(t *testing.T) {
	contract := httpTopologyFixture()
	result, err := HTTPTopology(contract)
	if err != nil {
		t.Fatal(err)
	}
	if result.Version != 1 || len(result.Connections) != 2 || len(result.Deployments) != 2 {
		t.Fatalf("unexpected topology: %+v", result)
	}
	internal, public := result.Connections[0], result.Connections[1]
	if internal.Relationship.QualifiedName != "Shop::System::lookup" ||
		internal.Relationship.File != "models/System.sysml" || internal.Relationship.Line != 40 ||
		internal.SourceModule != "gateway" || internal.Provider != (HTTPProvider{
		Module: "catalog", OperationID: "findProduct", Method: "GET", Path: "/catalog",
	}) || !slices.Equal(internal.Relationship.Endpoints[1].Chain,
		[]string{"Shop::System::catalog", "Shop::Catalog::query"}) {
		t.Fatalf("native internal call was not preserved: %+v", internal)
	}
	if public.Relationship.QualifiedName != "Shop::System::shop" || public.SourceModule != "" ||
		public.Provider.Module != "gateway" || public.Relationship.Endpoints[0].QualifiedName != "Shop::Customer::browse" {
		t.Fatalf("external caller needs no implementation: %+v", public)
	}
	catalog := result.Deployments[0]
	if catalog.Relationship.QualifiedName != "Shop::catalogAllocation" || catalog.Component != "Shop::Catalog" ||
		catalog.Module != "catalog" || catalog.Runtime != "local" || catalog.TargetAlias != "inventory-worker" ||
		!slices.Equal(catalog.Relationship.Endpoints[0].Chain, []string{"Shop::shop", "Shop::System::catalog"}) ||
		catalog.Relationship.Endpoints[1].QualifiedName != "Shop::Runtime::catalogContainer" {
		t.Fatalf("allocation used a name or alias in place of its native type: %+v", catalog)
	}

	slices.Reverse(contract.Mappings)
	slices.Reverse(contract.Relationships)
	for _, relation := range contract.Relationships {
		slices.Reverse(relation.Endpoints)
	}
	shuffled, err := HTTPTopology(contract)
	if err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(shuffled)
	if err != nil || string(before) != string(after) {
		t.Fatalf("topology should be deterministic across discovery order:\n%s\n%s\n%v", before, after, err)
	}
}

func TestHTTPTopologyAcceptsAnImplementationOnTheExactPartUsage(t *testing.T) {
	contract := httpTopologyFixture()
	for i := range contract.Mappings {
		if contract.Mappings[i].Subject.QualifiedName == "Shop::Catalog" {
			contract.Mappings[i].Subject.Kind = "PartUsage"
			contract.Mappings[i].Subject.QualifiedName = "Shop::System::catalog"
			contract.Mappings[i].Subject.File = "models/System.sysml"
		}
	}
	// Remove only the connector into the definition's now-unimplemented port.
	contract.Relationships = contract.Relationships[1:]
	contract.Relationships[1].Endpoints[0].Types = nil
	contract.Mappings[6].Subject.Endpoints[0].Types = nil
	result, err := HTTPTopology(contract)
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Deployments[0].Component; got != "Shop::System::catalog" {
		t.Fatalf("resolved implementation = %q", got)
	}
}

func TestHTTPTopologyRefusesUnresolvedOrAmbiguousMappings(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Contract)
		want string
	}{
		{"missing receiver", func(c *Contract) {
			c.Relationships[0].Endpoints[1].QualifiedName = "Shop::Catalog::other"
			c.Relationships[0].Endpoints[1].Chain[1] = "Shop::Catalog::other"
		}, "explicitly bound HTTP port"},
		{"receiver in wrong file", func(c *Contract) {
			c.Relationships[0].Endpoints[1].File = "models/Other.sysml"
		}, "explicitly bound HTTP port"},
		{"unresolved chain", func(c *Contract) {
			c.Relationships[0].Endpoints[0].Chain[1] = "Shop::Gateway::wrong"
		}, "resolved native endpoint chains"},
		{"non HTTP source", func(c *Contract) {
			binding := c.Mappings[2]
			binding.Subject.QualifiedName = c.Relationships[0].Endpoints[0].QualifiedName
			binding.Properties = map[string]standards.RealizationValue{
				"protocol": {Kind: "enumeration", Value: realizationFamily + "Core::InterfaceProtocol::ros2Topic"},
			}
			c.Mappings = append(c.Mappings, binding)
		}, "explicitly non-HTTP source"},
		{"unsupported method", func(c *Contract) {
			c.Mappings[3].Properties["method"] = standards.RealizationValue{
				Kind: "enumeration", Value: realizationFamily + "HTTP::Method::delete",
			}
		}, "unsupported method"},
		{"missing allocation source type", func(c *Contract) {
			c.Relationships[2].Endpoints[0].Types = nil
			c.Mappings[6].Subject.Endpoints[0].Types = nil
		}, "single resolved type"},
		{"ambiguous allocation source type", func(c *Contract) {
			types := []string{"Shop::Catalog", "Shop::Other"}
			c.Relationships[2].Endpoints[0].Types = types
			c.Mappings[6].Subject.Endpoints[0].Types = types
		}, "single resolved type"},
		{"metadata points to another allocation", func(c *Contract) {
			c.Mappings[6].Subject.Line++
		}, "explicit local Deployment metadata"},
		{"repeated deployment alias", func(c *Contract) {
			c.Mappings[7].Properties["target"] = standards.RealizationValue{Kind: "string", Value: "INVENTORY-WORKER"}
		}, "repeats a deployment source, target or alias"},
		{"repeated native deployment target", func(c *Contract) {
			target := c.Relationships[2].Endpoints[1]
			c.Relationships[3].Endpoints[1], c.Mappings[7].Subject.Endpoints[1] = target, target
		}, "repeats a deployment source, target or alias"},
		{"nonlocal deployment", func(c *Contract) {
			c.Mappings[7].Properties["runtime"] = standards.RealizationValue{
				Kind: "enumeration", Value: realizationFamily + "Core::DeploymentRuntime::ros2",
			}
		}, "explicit local Deployment metadata"},
		{"unresolved allocation", func(c *Contract) {
			c.Relationships = c.Relationships[:3]
		}, "has no resolved native allocation"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			contract := httpTopologyFixture()
			tt.edit(&contract)
			if _, err := HTTPTopology(contract); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected %q refusal, got %v", tt.want, err)
			}
		})
	}
}

func httpTopologyFixture() Contract {
	system := standards.RealizationLocation{File: "models/System.sysml", Line: 40, Column: 5}
	service := standards.RealizationLocation{File: "models/Services.sysml", Line: 10, Column: 5}
	location := func(name string) standards.RealizationLocation {
		if strings.HasPrefix(name, "Shop::System::") || strings.HasPrefix(name, "Shop::Runtime::") {
			return system
		}
		return service
	}
	subject := func(id, owner, kind string) standards.NativeRealizationElement {
		return standards.NativeRealizationElement{RealizationLocation: location(id), QualifiedName: id, Owner: owner, Kind: kind}
	}
	endpoint := func(role, id, owner, kind string, chain ...string) standards.NativeRealizationEndpoint {
		return standards.NativeRealizationEndpoint{
			Role: role, QualifiedName: id, Owner: owner, Kind: kind, File: location(id).File, Chain: append(chain, id),
		}
	}
	stringValue := func(value string) standards.RealizationValue {
		return standards.RealizationValue{Kind: "string", Value: value}
	}
	enumValue := func(value string) standards.RealizationValue {
		return standards.RealizationValue{Kind: "enumeration", Value: realizationFamily + value}
	}
	implementation := func(id, module string) Mapping {
		return Mapping{
			Kind: realizationFamily + "Core::Implementation", Subject: subject(id, "Shop", "PartDefinition"),
			Properties: map[string]standards.RealizationValue{"module": stringValue(module)},
		}
	}
	provider := func(id, owner, operationID, path string) (Mapping, Mapping) {
		port := subject(id, owner, "PortUsage")
		port.Payload = []standards.NativeRealizationMember{{Direction: "out", Type: "ScalarValues::String"}}
		return Mapping{
			Kind: realizationFamily + "Core::InterfaceBinding", Subject: port,
			Properties: map[string]standards.RealizationValue{
				"protocol": enumValue("Core::InterfaceProtocol::http"),
				"endpoint": stringValue(path),
			},
		}, Mapping{
			Kind: realizationFamily + "HTTP::OpenAPIOperation", Subject: port,
			Properties: map[string]standards.RealizationValue{
				"method": enumValue("HTTP::Method::get"), "operationId": stringValue(operationID),
			},
		}
	}
	connection := func(id string, ends ...standards.NativeRealizationEndpoint) standards.NativeRealizationRelationship {
		return standards.NativeRealizationRelationship{
			RealizationLocation: system, QualifiedName: id, Kind: "ConnectionUsage", Owner: "Shop::System", Endpoints: ends,
		}
	}
	allocation := func(id, alias, component, name string) (standards.NativeRealizationRelationship, Mapping) {
		from := endpoint("source", "Shop::System::"+name, "Shop::System", "PartUsage", "Shop::shop")
		from.Types = []string{component}
		to := endpoint("target", "Shop::Runtime::"+name+"Container", "Shop::Runtime", "PartUsage", "Shop::local")
		relation := connection("Shop::"+id, from, to)
		relation.Kind = "AllocationUsage"
		allocation := subject(relation.QualifiedName, "Shop", relation.Kind)
		allocation.RealizationLocation, allocation.Endpoints = relation.RealizationLocation, slices.Clone(relation.Endpoints)
		return relation, Mapping{
			Kind: realizationFamily + "Core::Deployment", Subject: allocation,
			Properties: map[string]standards.RealizationValue{
				"runtime": enumValue("Core::DeploymentRuntime::local"), "target": stringValue(alias),
			},
		}
	}
	catalogBinding, catalogOperation := provider("Shop::Catalog::query", "Shop::Catalog", "findProduct", "/catalog")
	gatewayBinding, gatewayOperation := provider("Shop::Gateway::catalog", "Shop::Gateway", "browseProduct", "/catalog")
	catalogPlacement, catalogDeployment := allocation("catalogAllocation", "inventory-worker", "Shop::Catalog", "catalog")
	gatewayPlacement, gatewayDeployment := allocation("gatewayAllocation", "edge-worker", "Shop::Gateway", "gateway")
	return Contract{
		Mappings: []Mapping{
			implementation("Shop::Catalog", "catalog"), implementation("Shop::Gateway", "gateway"),
			catalogBinding, catalogOperation, gatewayBinding, gatewayOperation, catalogDeployment, gatewayDeployment,
		},
		Relationships: []standards.NativeRealizationRelationship{
			connection("Shop::System::lookup",
				endpoint("source", "Shop::Gateway::catalogClient", "Shop::Gateway", "PortUsage", "Shop::System::gateway"),
				endpoint("target", "Shop::Catalog::query", "Shop::Catalog", "PortUsage", "Shop::System::catalog")),
			connection("Shop::System::shop",
				endpoint("source", "Shop::Customer::browse", "Shop::Customer", "PortUsage", "Shop::System::customer"),
				endpoint("target", "Shop::Gateway::catalog", "Shop::Gateway", "PortUsage", "Shop::System::gateway")),
			catalogPlacement, gatewayPlacement,
		},
	}
}
