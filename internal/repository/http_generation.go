package repository

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

type httpService struct {
	module    string
	language  string
	routes    []HTTPRoute
	functions []FunctionContract
}

func GenerateArtifacts(contract Contract, generatorVersion string) (string, map[string][]byte, error) {
	services, err := generatedServices(contract)
	if err != nil {
		return "", nil, err
	}
	files := make(map[string][]byte)
	for _, owner := range slices.Sorted(maps.Keys(services)) {
		service := services[owner]
		var source map[string][]byte
		var err error
		if len(service.routes) != 0 {
			source, err = GenerateHTTPService(service.module, service.language, service.routes)
		} else {
			source, err = GenerateFunctionLibrary(service.module, service.language, service.functions)
		}
		if err != nil {
			return "", nil, fmt.Errorf("generate %s (%s): %w", owner, service.module, err)
		}
		for name, data := range source {
			files[path.Join(service.module, name)] = data
		}
	}
	topology, err := HTTPTopology(contract)
	if err != nil {
		return "", nil, err
	}
	if len(topology.Connections) != 0 || len(topology.Deployments) != 0 {
		data, err := json.MarshalIndent(topology, "", "  ")
		if err != nil {
			return "", nil, err
		}
		files["http-topology.json"] = append(data, '\n')
	}
	for _, mapping := range contract.Mappings {
		if mapping.Kind != realizationFamily+"Core::Artifact" ||
			mapping.Properties["ownership"].Value != realizationFamily+"Core::ArtifactOwnership::generated" {
			continue
		}
		file := mapping.Properties["path"].Value
		if _, ok := files[strings.TrimPrefix(file, GeneratedDirectory+"/")]; !ok {
			return "", nil, fmt.Errorf("%s requests an unsupported generated artifact %q", mapping.Subject.QualifiedName, file)
		}
	}
	return filesWithGenerationEvidence(contract, generatorVersion, "scaffolds", files)
}

func filesWithGenerationEvidence(contract Contract, generatorVersion, scope string, files map[string][]byte) (string, map[string][]byte, error) {
	evidence := struct {
		Version          int      `json:"version"`
		GeneratorVersion string   `json:"generatorVersion"`
		Scope            string   `json:"scope"`
		Contract         Contract `json:"contract"`
	}{Version: 1, GeneratorVersion: generatorVersion, Scope: scope, Contract: contract}
	data, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		return "", nil, err
	}
	files[GeneratedEvidenceFile] = append(data, '\n')
	return fmt.Sprintf("%x", sha256.Sum256(files[GeneratedEvidenceFile])), files, nil
}

func httpServices(contract Contract) (map[string]httpService, error) {
	services, err := generatedServices(contract)
	if err != nil {
		return nil, err
	}
	maps.DeleteFunc(services, func(_ string, service httpService) bool { return len(service.routes) == 0 })
	return services, nil
}

func generatedServices(contract Contract) (map[string]httpService, error) {
	services := make(map[string]httpService)
	operations := make(map[string]Mapping)
	bindings := make(map[string]bool)
	for _, mapping := range contract.Mappings {
		id := mapping.Subject.QualifiedName
		property := func(name string) string { return mapping.Properties[name].Value }
		switch mapping.Kind {
		case realizationFamily + "Core::Implementation":
			if property("buildTarget") != "" {
				return nil, fmt.Errorf("%s specifies a custom build target outside the supported adapter subset", id)
			}
			services[id] = httpService{
				module:   property("module"),
				language: strings.TrimPrefix(property("language"), realizationFamily+"Core::ImplementationLanguage::"),
			}
		case realizationFamily + "HTTP::OpenAPIOperation":
			operations[id] = mapping
		case realizationFamily + "Core::InterfaceBinding":
			bindings[id] = true
		case realizationFamily + "Core::Artifact", realizationFamily + "Core::Deployment":
			// Artifact paths and topology are checked against the selected outputs.
		default:
			return nil, fmt.Errorf("%s on %s is outside the supported adapter subset", mapping.Kind, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(operations)) {
		if !bindings[id] {
			return nil, fmt.Errorf("%s needs an explicit InterfaceBinding for its HTTP operation", id)
		}
	}
	for _, binding := range contract.Mappings {
		if binding.Kind != realizationFamily+"Core::InterfaceBinding" {
			continue
		}
		subject := binding.Subject
		service, exists := services[subject.Owner]
		if !exists || subject.Kind != "PortUsage" {
			return nil, fmt.Errorf("%s needs a port usage on an implemented part", subject.QualifiedName)
		}
		if binding.Properties["contractPath"].Value != "" {
			return nil, fmt.Errorf("%s requests a custom contract path outside the supported adapter subset", subject.QualifiedName)
		}
		if len(subject.PayloadIssues) != 0 {
			return nil, fmt.Errorf("%s: %s", subject.QualifiedName, subject.PayloadIssues[0])
		}
		operation, hasOperation := operations[subject.QualifiedName]
		switch binding.Properties["protocol"].Value {
		case realizationFamily + "Core::InterfaceProtocol::http":
			if !hasOperation {
				return nil, fmt.Errorf("%s needs an explicit HTTP operation", subject.QualifiedName)
			}
			route, err := nativeHTTPRoute(binding, operation)
			if err != nil {
				return nil, err
			}
			service.routes = append(service.routes, route)
		case realizationFamily + "Core::InterfaceProtocol::inProcess":
			if hasOperation {
				return nil, fmt.Errorf("%s cannot declare an HTTP operation on an in-process port", subject.QualifiedName)
			}
			if len(subject.Payload) != 1 || subject.Payload[0].Direction != "out" {
				return nil, fmt.Errorf("%s needs one explicitly typed output payload", subject.QualifiedName)
			}
			response, ok := strings.CutPrefix(subject.Payload[0].Type, "ScalarValues::")
			if !ok {
				return nil, fmt.Errorf("%s payload %q is outside the scalar adapter subset", subject.QualifiedName, subject.Payload[0].Type)
			}
			service.functions = append(service.functions, FunctionContract{
				Endpoint: binding.Properties["endpoint"].Value, ResponseType: response,
			})
		default:
			return nil, fmt.Errorf("%s requests a protocol outside the supported adapter subset", subject.QualifiedName)
		}
		services[subject.Owner] = service
	}
	if len(services) == 0 {
		return nil, fmt.Errorf("no implemented component was declared")
	}
	for _, owner := range slices.Sorted(maps.Keys(services)) {
		service := services[owner]
		if len(service.routes) == 0 && len(service.functions) == 0 {
			return nil, fmt.Errorf("%s needs at least one supported port", owner)
		}
		if len(service.routes) != 0 && len(service.functions) != 0 {
			return nil, fmt.Errorf("%s mixes HTTP and in-process endpoints on one component", owner)
		}
	}
	return services, nil
}
