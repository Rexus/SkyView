package repository

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

type HTTPTopologyManifest struct {
	Version     int              `json:"version"`
	Connections []HTTPConnection `json:"connections"`
	Deployments []HTTPDeployment `json:"deployments"`
}

type HTTPConnection struct {
	Relationship standards.NativeRealizationRelationship `json:"relationship"`
	SourceModule string                                  `json:"sourceModule,omitempty"`
	Provider     HTTPProvider                            `json:"provider"`
}

type HTTPProvider struct {
	Module      string `json:"module"`
	OperationID string `json:"operationId"`
	Method      string `json:"method"`
	Path        string `json:"path"`
}

type HTTPDeployment struct {
	Relationship standards.NativeRealizationRelationship `json:"relationship"`
	Component    string                                  `json:"component"`
	Module       string                                  `json:"module"`
	Runtime      string                                  `json:"runtime"`
	TargetAlias  string                                  `json:"targetAlias"`
}

func VerifyHTTPTopology(directory projects.Directory, contract Contract) (string, error) {
	expected, err := HTTPTopology(contract)
	if err != nil {
		return "", err
	}
	file := GeneratedDirectory + "/http-topology.json"
	data, err := directory.ReadFile(file, 512<<10)
	if len(expected.Connections) == 0 && len(expected.Deployments) == 0 {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "Unexpected published HTTP topology at " + file, nil
	}
	if err != nil {
		return "Cannot read the published HTTP topology at " + file, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var observed HTTPTopologyManifest
	if err := decoder.Decode(&observed); err != nil {
		return "Cannot decode the published HTTP topology at " + file, nil
	}
	_, trailing := decoder.Token()
	want, err := json.Marshal(expected)
	if err != nil {
		return "", err
	}
	actual, err := json.Marshal(observed)
	if err != nil {
		return "", err
	}
	if trailing != io.EOF || !bytes.Equal(want, actual) {
		return "Published HTTP connections or allocations differ from resolved native topology at " + file, nil
	}
	return "", nil
}

// HTTPTopology maps authored connector roles and local allocations to declared
// realizations. It does not choose hosts, ports, network policy or behavior.
func HTTPTopology(contract Contract) (HTTPTopologyManifest, error) {
	const implementation = realizationFamily + "Core::Implementation"
	const interfaceBinding = realizationFamily + "Core::InterfaceBinding"
	const openAPIOperation = realizationFamily + "HTTP::OpenAPIOperation"
	const deployment = realizationFamily + "Core::Deployment"
	mappings := map[string]map[string]Mapping{
		implementation:   {},
		interfaceBinding: {},
		openAPIOperation: {},
		deployment:       {},
	}
	for _, mapping := range contract.Mappings {
		index, tracked := mappings[mapping.Kind]
		if !tracked {
			continue
		}
		id := mapping.Subject.QualifiedName
		if _, exists := index[id]; id == "" || exists {
			return HTTPTopologyManifest{}, fmt.Errorf("missing or duplicate %s mapping for %q", mapping.Kind, id)
		}
		index[id] = mapping
	}
	topology := HTTPTopologyManifest{Version: 1, Connections: []HTTPConnection{}, Deployments: []HTTPDeployment{}}
	relationships := make(map[string]bool)
	sources, targets, aliases := make(map[string]bool), make(map[string]bool), make(map[string]bool)
	for _, relationship := range contract.Relationships {
		switch relationship.Kind {
		case "SatisfyRequirementUsage", "RequirementVerificationMembership":
			continue
		case "ConnectionUsage", "InterfaceUsage", "AllocationUsage":
		default:
			return HTTPTopologyManifest{}, fmt.Errorf("%s:%d: %s has no HTTP topology mapping",
				relationship.File, relationship.Line, relationship.Kind)
		}
		id := relationship.QualifiedName
		if id == "" || !projects.ModelPath(relationship.File) || relationship.Line < 1 || relationship.Column < 1 || relationships[id] {
			return HTTPTopologyManifest{}, fmt.Errorf("%s:%d: %s needs a unique authored identity",
				relationship.File, relationship.Line, relationship.Kind)
		}
		relationships[id] = true
		source, target, err := httpTopologyEnds(relationship.Endpoints)
		if err != nil {
			return HTTPTopologyManifest{}, fmt.Errorf("%s:%d: %s: %w", relationship.File, relationship.Line, id, err)
		}
		relationship.Endpoints = []standards.NativeRealizationEndpoint{source, target}
		if relationship.Kind == "AllocationUsage" {
			allocation, err := localHTTPDeployment(relationship, mappings[deployment][id], mappings[implementation])
			if err != nil {
				return HTTPTopologyManifest{}, fmt.Errorf("%s:%d: %s: %w", relationship.File, relationship.Line, id, err)
			}
			from, to, alias := strings.Join(source.Chain, "\x00"), strings.Join(target.Chain, "\x00"), strings.ToLower(allocation.TargetAlias)
			if sources[from] || targets[to] || aliases[alias] {
				return HTTPTopologyManifest{}, fmt.Errorf("%s:%d: %s repeats a deployment source, target or alias",
					relationship.File, relationship.Line, id)
			}
			sources[from], targets[to], aliases[alias] = true, true, true
			topology.Deployments = append(topology.Deployments, allocation)
			delete(mappings[deployment], id)
			continue
		}
		if source.Kind != "PortUsage" {
			return HTTPTopologyManifest{}, fmt.Errorf("%s:%d: %s: HTTP source must be a native port usage",
				relationship.File, relationship.Line, id)
		}
		if binding, declared := mappings[interfaceBinding][source.QualifiedName]; declared &&
			binding.Properties["protocol"].Value != realizationFamily+"Core::InterfaceProtocol::http" {
			return HTTPTopologyManifest{}, fmt.Errorf("%s:%d: %s connects an explicitly non-HTTP source",
				relationship.File, relationship.Line, id)
		}
		provider, err := httpTopologyProvider(target, mappings[interfaceBinding][target.QualifiedName],
			mappings[openAPIOperation][target.QualifiedName], mappings[implementation][target.Owner])
		if err != nil {
			return HTTPTopologyManifest{}, fmt.Errorf("%s:%d: %s: %w", relationship.File, relationship.Line, id, err)
		}
		topology.Connections = append(topology.Connections, HTTPConnection{
			Relationship: relationship, SourceModule: mappings[implementation][source.Owner].Properties["module"].Value,
			Provider: provider,
		})
	}
	if unmatched := slices.Sorted(maps.Keys(mappings[deployment])); len(unmatched) != 0 {
		return HTTPTopologyManifest{}, fmt.Errorf("Deployment mapping for %s has no resolved native allocation", unmatched[0])
	}
	slices.SortFunc(topology.Connections, func(a, b HTTPConnection) int {
		return strings.Compare(a.Relationship.QualifiedName, b.Relationship.QualifiedName)
	})
	slices.SortFunc(topology.Deployments, func(a, b HTTPDeployment) int {
		return strings.Compare(a.Relationship.QualifiedName, b.Relationship.QualifiedName)
	})
	return topology, nil
}

func httpTopologyEnds(ends []standards.NativeRealizationEndpoint) (source, target standards.NativeRealizationEndpoint, err error) {
	if len(ends) == 2 {
		for _, end := range ends {
			if end.QualifiedName == "" || !projects.ModelPath(end.File) || len(end.Chain) == 0 ||
				end.Chain[len(end.Chain)-1] != end.QualifiedName || slices.ContainsFunc(end.Chain, func(qname string) bool {
				return qname == "" || strings.ContainsRune(qname, 0)
			}) {
				break
			}
			switch end.Role {
			case "source":
				source = end
			case "target":
				target = end
			}
		}
		if source.QualifiedName != "" && target.QualifiedName != "" {
			return source, target, nil
		}
	}
	return source, target, fmt.Errorf("expected two resolved native endpoint chains with source and target roles")
}

func httpTopologyProvider(end standards.NativeRealizationEndpoint, binding, operation, implementation Mapping) (HTTPProvider, error) {
	module := implementation.Properties["module"].Value
	if end.Kind != "PortUsage" || end.Owner == "" || !moduleName.MatchString(module) ||
		binding.Subject.Kind != end.Kind || operation.Subject.Kind != end.Kind ||
		binding.Subject.File != end.File || operation.Subject.File != end.File ||
		binding.Subject.Owner != end.Owner || operation.Subject.Owner != end.Owner ||
		binding.Properties["protocol"].Value != realizationFamily+"Core::InterfaceProtocol::http" {
		return HTTPProvider{}, fmt.Errorf("target %s needs an explicitly bound HTTP port and operation on an implemented owner", end.QualifiedName)
	}
	route, err := nativeHTTPRoute(binding, operation)
	if err != nil {
		return HTTPProvider{}, err
	}
	routes, err := normalizeHTTPRoutes([]HTTPRoute{route})
	if err != nil {
		return HTTPProvider{}, err
	}
	route = routes[0]
	return HTTPProvider{Module: module, OperationID: route.OperationID, Method: route.Method, Path: route.Path}, nil
}

func localHTTPDeployment(relationship standards.NativeRealizationRelationship, mapping Mapping, implementations map[string]Mapping) (HTTPDeployment, error) {
	alias := mapping.Properties["target"].Value
	if mapping.Subject.RealizationLocation != relationship.RealizationLocation ||
		mapping.Properties["runtime"].Value != realizationFamily+"Core::DeploymentRuntime::local" ||
		!moduleName.MatchString(alias) {
		return HTTPDeployment{}, fmt.Errorf("allocation needs explicit local Deployment metadata and a portable target alias")
	}
	source, target := relationship.Endpoints[0], relationship.Endpoints[1]
	from, to, err := httpTopologyEnds(mapping.Subject.Endpoints)
	equal := func(a, b standards.NativeRealizationEndpoint) bool {
		return a.Role == b.Role && a.QualifiedName == b.QualifiedName && a.File == b.File &&
			a.Kind == b.Kind && a.Owner == b.Owner && slices.Equal(a.Chain, b.Chain) && slices.Equal(a.Types, b.Types)
	}
	if err != nil || source.Kind != "PartUsage" || target.Kind != "PartUsage" || !equal(source, from) || !equal(target, to) {
		return HTTPDeployment{}, fmt.Errorf("deployment needs the same resolved native part endpoints as its allocation")
	}
	component, direct := implementations[source.QualifiedName]
	if direct && (component.Subject.Kind != "PartUsage" || component.Subject.File != source.File) {
		return HTTPDeployment{}, fmt.Errorf("implementation on %s does not match the native allocation source", source.QualifiedName)
	}
	if !direct && len(source.Types) == 1 && implementations[source.Types[0]].Subject.Kind == "PartDefinition" {
		component = implementations[source.Types[0]]
	}
	module := component.Properties["module"].Value
	if !moduleName.MatchString(module) {
		return HTTPDeployment{}, fmt.Errorf("source %s needs an implementation on the exact part usage or its single resolved type", source.QualifiedName)
	}
	return HTTPDeployment{
		Relationship: relationship, Component: component.Subject.QualifiedName, Module: module, Runtime: "local", TargetAlias: alias,
	}, nil
}
