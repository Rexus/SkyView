package repository

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/libraries/skyview-aac"
)

const realizationFamily = "SkyViewAaC::"

// Contract preserves qualified model identities alongside explicit mapping
// choices. This is the generator input, before any adapter runs.
type Contract struct {
	Version        int                                       `json:"version"`
	SourceSHA256   string                                    `json:"sourceSHA256"`
	StandardsLock  string                                    `json:"standardsLockSHA256"`
	CheckerSHA256  string                                    `json:"checkerSHA256"`
	AdapterSHA256  string                                    `json:"adapterSHA256"`
	LibraryVersion string                                    `json:"libraryVersion"`
	LibrarySHA256  string                                    `json:"librarySHA256"`
	Mappings       []Mapping                                 `json:"mappings"`
	Relationships  []standards.NativeRealizationRelationship `json:"relationships"`
	Configuration  []ContractInput                           `json:"configuration,omitempty"`
}

type ContractInput struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256,omitempty"`
}

type Mapping struct {
	Kind       string                                `json:"kind"`
	Subject    standards.NativeRealizationElement    `json:"subject"`
	Annotation standards.RealizationLocation         `json:"annotation"`
	Definition standards.RealizationLocation         `json:"definition"`
	Properties map[string]standards.RealizationValue `json:"properties"`
}

var moduleName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,79}$`)

func NormalizeContract(snapshot standards.RealizationSnapshot) (Contract, error) {
	var contract Contract
	validation := snapshot.Validation
	if validation.Status != "passed" {
		for _, finding := range validation.Diagnostics {
			if finding.Severity == "error" {
				return contract, fmt.Errorf("native validation failed at %s:%d: %s", finding.File, finding.Line, finding.Message)
			}
		}
		return contract, fmt.Errorf("native validation did not pass (%s): %s", validation.Status, validation.Error)
	}
	if len(snapshot.Problems) != 0 {
		finding := snapshot.Problems[0]
		return contract, fmt.Errorf("realization extraction failed at %s:%d (%s): %s", finding.File, finding.Line, finding.Code, finding.Message)
	}
	if len(snapshot.RelationshipIssues) != 0 {
		finding := snapshot.RelationshipIssues[0]
		return contract, fmt.Errorf("relationship extraction failed at %s:%d (%s): %s", finding.File, finding.Line, finding.Code, finding.Message)
	}
	contract = Contract{
		Version: 1, SourceSHA256: validation.SourceSHA256, StandardsLock: validation.Identity.LockSHA256,
		CheckerSHA256: validation.Identity.RuntimeSHA256, AdapterSHA256: validation.Identity.AdapterSHA256,
		LibraryVersion: skyviewaac.Version, LibrarySHA256: skyviewaac.SHA256,
		Mappings:      make([]Mapping, 0, len(snapshot.Annotations)),
		Relationships: append([]standards.NativeRealizationRelationship{}, snapshot.Relationships...),
	}
	seen := make(map[[2]string]bool)
	owners := make(map[[2]string]string)
	for _, annotation := range snapshot.Annotations {
		if err := validMapping(annotation); err != nil {
			return Contract{}, fmt.Errorf("%s:%d: %s: %w", annotation.Metadata.File, annotation.Metadata.Line, annotation.Type, err)
		}
		id := annotation.Element.QualifiedName
		key := [2]string{annotation.Type, id}
		if seen[key] {
			return Contract{}, fmt.Errorf("duplicate %s mapping for %s", annotation.Type, id)
		}
		seen[key] = true
		var unique string
		switch annotation.Type {
		case realizationFamily + "Core::Implementation":
			unique = "module"
		case realizationFamily + "Core::Artifact":
			unique = "path"
		}
		if unique != "" {
			value := annotation.Properties[unique].Value
			key := [2]string{unique, strings.ToLower(value)}
			if owner, found := owners[key]; found {
				return Contract{}, fmt.Errorf("duplicate %s %q on %s and %s", unique, value, owner, id)
			}
			owners[key] = id
		}
		contract.Mappings = append(contract.Mappings, Mapping{
			Kind: annotation.Type, Subject: annotation.Element, Annotation: annotation.Metadata,
			Definition: annotation.Definition, Properties: annotation.Properties,
		})
	}
	slices.SortFunc(contract.Mappings, func(a, b Mapping) int {
		if order := strings.Compare(a.Subject.QualifiedName, b.Subject.QualifiedName); order != 0 {
			return order
		}
		return strings.Compare(a.Kind, b.Kind)
	})
	slices.SortStableFunc(contract.Relationships, func(a, b standards.NativeRealizationRelationship) int {
		if order := strings.Compare(a.File, b.File); order != 0 {
			return order
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return a.Column - b.Column
	})
	return contract, nil
}

func validMapping(annotation standards.RealizationAnnotation) error {
	element := annotation.Element
	if element.QualifiedName == "" || element.Name == "" || !projects.ModelPath(element.File) {
		return fmt.Errorf("a named native model element is required")
	}
	definition := slices.IndexFunc(realizationDefinitions, func(definition RealizationDefinition) bool {
		return definition.Kind == "metadata" && definition.QualifiedName == annotation.Type
	})
	if definition == -1 {
		return fmt.Errorf("unsupported realization metadata")
	}
	if !slices.Contains(realizationDefinitions[definition].AppliesTo, element.Kind) {
		return fmt.Errorf("cannot annotate native %s", element.Kind)
	}
	read := func(name string) string { return annotation.Properties[name].Value }
	require := func(names ...string) error {
		for _, name := range names {
			value := annotation.Properties[name]
			if value.Kind != "string" || strings.TrimSpace(value.Value) == "" {
				return fmt.Errorf("property %s needs a nonempty string literal", name)
			}
		}
		return nil
	}
	enum := func(property, name string, allowed ...string) error {
		value := annotation.Properties[property]
		choice, ok := strings.CutPrefix(value.Value, realizationFamily+"Core::"+name+"::")
		if value.Kind != "enumeration" || !ok || !slices.Contains(allowed, choice) {
			return fmt.Errorf("property %s needs a supported %s value", property, name)
		}
		return nil
	}
	switch annotation.Type {
	case realizationFamily + "Core::Implementation":
		if err := enum("language", "ImplementationLanguage", "go", "c", "cpp", "cSharp", "rust", "python"); err != nil {
			return err
		}
		if !moduleName.MatchString(read("module")) {
			return fmt.Errorf("module needs a portable identifier")
		}
		if source := read("sourcePath"); !projects.Relative(source) || !projects.Included(source) || !strings.HasPrefix(source, "src/") {
			return fmt.Errorf("sourcePath must be relative to the project's src/ directory")
		}
	case realizationFamily + "Core::InterfaceBinding":
		if err := enum("protocol", "InterfaceProtocol", "http", "inProcess", "ros2Topic", "ros2Service", "ros2Action"); err != nil {
			return err
		}
		if err := require("endpoint"); err != nil {
			return err
		}
		if file := read("contractPath"); file != "" && (!projects.Relative(file) || !projects.Included(file) ||
			!strings.HasPrefix(file, "contracts/") && !strings.HasPrefix(file, GeneratedDirectory+"/")) {
			return fmt.Errorf("contractPath must be inside contracts/ or %s/", GeneratedDirectory)
		}
	case realizationFamily + "Core::Deployment":
		if err := enum("runtime", "DeploymentRuntime", "local", "ros2"); err != nil {
			return err
		}
		if len(element.Endpoints) != 2 || element.Endpoints[0].QualifiedName == "" || element.Endpoints[1].QualifiedName == "" {
			return fmt.Errorf("deployment needs two resolved native allocation endpoints")
		}
		return require("target")
	case realizationFamily + "Core::Artifact":
		if err := enum("ownership", "ArtifactOwnership", "generated", "developer"); err != nil {
			return err
		}
		file := read("path")
		if !projects.Relative(file) || !projects.Included(file) {
			return fmt.Errorf("artifact path must be a portable project-relative file")
		}
		if generated := strings.HasSuffix(read("ownership"), "::generated"); generated != strings.HasPrefix(file, "generated/aac/") {
			return fmt.Errorf("generated artifacts must be inside generated/aac/, and developer artifacts must stay outside it")
		}
	case realizationFamily + "ROS2::ActionRoles":
		return require("goalMember", "resultMember", "feedbackMember")
	}
	return nil
}
