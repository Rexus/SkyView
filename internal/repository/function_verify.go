package repository

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Rexus/SkyView/internal/projects"
)

type FunctionContractFinding struct {
	Subject  string `json:"subject"`
	File     string `json:"file"`
	Endpoint string `json:"endpoint,omitempty"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
}

var (
	publishedFunctionEndpoint = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(?:_[A-Za-z0-9]+)*$`)
	functionModuleEncoding    = strings.NewReplacer("z", "zz", "-", "z0", "_", "z1")
)

// VerifyFunctionContracts compares the published function interfaces with the
// native contract. Compiled signatures require separate runtime verification.
func VerifyFunctionContracts(directory projects.Directory, contract Contract) ([]FunctionContractFinding, error) {
	services, err := generatedServices(contract)
	if err != nil {
		return nil, err
	}
	root, err := directory.Open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	directory.Root, directory.Child = root, "."
	subjects := make(map[[2]string]string)
	for _, mapping := range contract.Mappings {
		if mapping.Kind == realizationFamily+"Core::InterfaceBinding" &&
			mapping.Properties["protocol"].Value == realizationFamily+"Core::InterfaceProtocol::inProcess" {
			subjects[[2]string{mapping.Subject.Owner, mapping.Properties["endpoint"].Value}] = mapping.Subject.QualifiedName
		}
	}
	findings := []FunctionContractFinding{}
	for _, owner := range slices.Sorted(maps.Keys(services)) {
		service := services[owner]
		if len(service.functions) == 0 {
			continue
		}
		if !moduleName.MatchString(service.module) || !projects.Relative(service.module) {
			return nil, fmt.Errorf("%s needs a portable in-process module path", owner)
		}
		if !slices.Contains([]string{"c", "cpp", "rust"}, service.language) {
			return nil, fmt.Errorf("%s uses unsupported in-process language %q", owner, service.language)
		}
		expected, err := functionEndpoints(service.functions)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", owner, err)
		}
		file := path.Join(GeneratedDirectory, service.module, "functions.json")
		data, err := directory.ReadFile(file, 2<<20)
		if err != nil {
			findings = append(findings, FunctionContractFinding{
				Subject: owner, File: file, Rule: "function-file", Message: err.Error(),
			})
			continue
		}
		findings = append(findings, verifyFunctionDocument(owner, file, service, subjects, expected, data)...)
	}
	return findings, nil
}

func functionEndpoints(functions []FunctionContract) (map[string]string, error) {
	expected := make(map[string]string, len(functions))
	seen := make(map[string]bool, len(functions))
	for _, function := range functions {
		endpoint := function.Endpoint
		if len(endpoint) > 80 || !publishedFunctionEndpoint.MatchString(endpoint) {
			return nil, fmt.Errorf("invalid model endpoint %q", endpoint)
		}
		if !slices.Contains([]string{"Boolean", "Integer", "Real", "String"}, function.ResponseType) {
			return nil, fmt.Errorf("%s uses unsupported scalar %q", endpoint, function.ResponseType)
		}
		folded := strings.ToLower(endpoint)
		if seen[folded] {
			return nil, fmt.Errorf("duplicate model endpoint %q", endpoint)
		}
		seen[folded] = true
		expected[endpoint] = function.ResponseType
	}
	return expected, nil
}

func verifyFunctionDocument(owner, file string, service httpService, subjects map[[2]string]string, expected map[string]string, data []byte) []FunctionContractFinding {
	rows, err := publishedFunctions(data, service)
	if err != nil {
		return []FunctionContractFinding{{Subject: owner, File: file, Rule: "function-document", Message: err.Error()}}
	}
	var findings []FunctionContractFinding
	seen := make(map[string]bool, len(rows))
	found := make(map[string]bool, len(expected))
	report := func(endpoint, rule, message string) {
		subject := subjects[[2]string{owner, endpoint}]
		if subject == "" {
			subject = owner
		}
		findings = append(findings, FunctionContractFinding{
			Subject: subject, File: file, Endpoint: endpoint, Rule: rule, Message: message,
		})
	}
	for _, raw := range rows {
		entry, err := openAPIObject(raw, "endpoint", "symbol", "responseType")
		if err != nil {
			report("", "function-entry", err.Error())
			continue
		}
		endpoint := openAPIText(entry["endpoint"])
		if len(endpoint) > 80 || !publishedFunctionEndpoint.MatchString(endpoint) {
			report(endpoint, "function-endpoint-invalid", "Expected a portable in-process endpoint identifier.")
			continue
		}
		folded := strings.ToLower(endpoint)
		if seen[folded] {
			report(endpoint, "function-endpoint-duplicate", "Endpoint repeats an identifier in this document.")
			continue
		}
		seen[folded] = true
		scalar, exists := expected[endpoint]
		if !exists {
			report(endpoint, "function-endpoint-extra", "Endpoint is absent from the model contract.")
			continue
		}
		found[endpoint] = true
		if actual := openAPIText(entry["responseType"]); actual != scalar {
			report(endpoint, "function-response-type", fmt.Sprintf("Expected scalar %q, found %q.", scalar, actual))
		}
		// Encode the module independently according to the public symbol convention.
		symbol := "skyview_" + functionModuleEncoding.Replace(strings.ToLower(service.module)) + "_" + folded
		if actual := openAPIText(entry["symbol"]); actual != symbol {
			report(endpoint, "function-symbol", fmt.Sprintf("Expected symbol %q, found %q.", symbol, actual))
		}
	}
	for _, endpoint := range slices.Sorted(maps.Keys(expected)) {
		if !found[endpoint] {
			report(endpoint, "function-endpoint-missing", "Expected model endpoint is missing.")
		}
	}
	return findings
}

func publishedFunctions(data []byte, service httpService) ([]json.RawMessage, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("function contract must use UTF-8")
	}
	document, err := openAPIObject(data, "version", "protocol", "module", "language", "functions")
	if err != nil {
		return nil, err
	}
	var version int
	if err := json.Unmarshal(document["version"], &version); err != nil || version != 1 {
		return nil, fmt.Errorf("expected function contract version 1")
	}
	if openAPIText(document["protocol"]) != "inProcess" {
		return nil, fmt.Errorf("expected in-process protocol")
	}
	if openAPIText(document["module"]) != service.module || openAPIText(document["language"]) != service.language {
		return nil, fmt.Errorf("expected module %q in language %q", service.module, service.language)
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(document["functions"], &rows); err != nil || rows == nil {
		return nil, fmt.Errorf("expected an array of functions")
	}
	return rows, nil
}
