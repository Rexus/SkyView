package repository

import (
	"bytes"
	"errors"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/libraries/skyview-aac"
)

// RealizationLibrary reports the installed status of the declared source and
// presents the reusable definitions when that source matches the pin.
type RealizationLibrary struct {
	Path        string                  `json:"path"`
	Status      string                  `json:"status"`
	Definitions []RealizationDefinition `json:"definitions,omitempty"`
}

// RealizationDefinition identifies a reusable type in the pinned source.
type RealizationDefinition struct {
	Name          string   `json:"name"`
	QualifiedName string   `json:"qualifiedName"`
	Kind          string   `json:"kind"`
	Support       string   `json:"support"`
	AppliesTo     []string `json:"appliesTo"`
	Line          int      `json:"line"`
	Column        int      `json:"column"`
}

var (
	partMappingKinds      = []string{"PartDefinition", "PartUsage"}
	interfaceMappingKinds = []string{"PortDefinition", "PortUsage", "InterfaceDefinition", "InterfaceUsage"}
	attributeTypeKinds    = []string{"AttributeDefinition", "AttributeUsage"}
)

const modellingOnly = "Modelling only"

// The coordinates are tied to the exact embedded source version and checked
// against its declarations in the catalogue test.
var realizationDefinitions = []RealizationDefinition{
	libraryDefinition("Core::ImplementationLanguage", "enumeration", 9, attributeTypeKinds,
		"Selects an implementation for supported HTTP and in-process adapters"),
	libraryDefinition("Core::InterfaceProtocol", "enumeration", 18, attributeTypeKinds,
		"Selects a supported HTTP, in-process or ROS 2 interface adapter"),
	libraryDefinition("Core::DeploymentRuntime", "enumeration", 26, attributeTypeKinds,
		"Local HTTP topology verification and ROS 2 simulation launch generation"),
	libraryDefinition("Core::ArtifactOwnership", "enumeration", 31, attributeTypeKinds,
		"Distinguishes generated and developer-owned files in supported mappings"),
	libraryDefinition("Core::Implementation", "metadata", 36, partMappingKinds,
		"HTTP and in-process generation and verification for supported language and interface combinations"),
	libraryDefinition("Core::InterfaceBinding", "metadata", 45, interfaceMappingKinds,
		"HTTP, in-process and ROS 2 interface generation and verification for supported payloads"),
	libraryDefinition("Core::Deployment", "metadata", 52, []string{"AllocationUsage"},
		"Local HTTP topology verification and ROS 2 simulation launch generation for explicit allocations"),
	libraryDefinition("Core::Artifact", "metadata", 59,
		[]string{"ItemDefinition", "ItemUsage", "PartDefinition", "PartUsage"},
		"Ownership checks for supported generated artifacts"),
	libraryDefinition("Go::Module", "metadata", 70, partMappingKinds, modellingOnly),
	libraryDefinition("C::Target", "metadata", 80, partMappingKinds, modellingOnly),
	libraryDefinition("Cpp::Target", "metadata", 90, partMappingKinds, modellingOnly),
	libraryDefinition("CSharp::Project", "metadata", 100, partMappingKinds, modellingOnly),
	libraryDefinition("Rust::Crate", "metadata", 110, partMappingKinds, modellingOnly),
	libraryDefinition("Python::Distribution", "metadata", 120, partMappingKinds, modellingOnly),
	libraryDefinition("HTTP::Method", "enumeration", 130, attributeTypeKinds,
		"HTTP GET and POST generation and verification. Other methods are modelling only"),
	libraryDefinition("HTTP::RequestBinding", "enumeration", 140, attributeTypeKinds,
		"Generation and verification of typed HTTP query and JSON requests"),
	libraryDefinition("HTTP::SuccessStatus", "enumeration", 145, attributeTypeKinds,
		"Generation and verification of supported HTTP success responses"),
	libraryDefinition("HTTP::OpenAPIOperation", "metadata", 151, interfaceMappingKinds,
		"Generation and verification of supported GET and POST operations with an HTTP binding"),
	libraryDefinition("ROS2::Node", "metadata", 163, partMappingKinds,
		"C++ and Python simulation skeletons for explicitly allocated nodes"),
	libraryDefinition("ROS2::ActionRoles", "metadata", 170, []string{"PortDefinition", "PortUsage"},
		"ROS 2 action interface generation and verification for supported action ports"),
}

func libraryDefinition(localName, kind string, line int, appliesTo []string, support string) RealizationDefinition {
	_, name, _ := strings.Cut(localName, "::")
	return RealizationDefinition{
		Name: name, QualifiedName: realizationFamily + localName, Kind: kind,
		Support: support, AppliesTo: appliesTo, Line: line, Column: 9,
	}
}

// InspectRealizationLibrary uses the shared methodology declaration and never
// acquires source. Unrelated projects do not read or require the library.
func InspectRealizationLibrary(settings projects.MethodologySettings, read func(string, int64) ([]byte, error)) *RealizationLibrary {
	for _, dependency := range settings.Dependencies {
		if dependency.ID != skyviewaac.ID {
			continue
		}
		state := &RealizationLibrary{Path: path.Join("models/libraries", skyviewaac.Filename)}
		if dependency.Version != skyviewaac.Version || dependency.SHA256 != skyviewaac.SHA256 {
			state.Status = "unsupported-pin"
			return state
		}
		expected := skyviewaac.Source()
		source, err := read(state.Path, int64(2*len(expected)))
		switch {
		case errors.Is(err, os.ErrNotExist):
			state.Status = "missing"
		case err != nil:
			state.Status = "unreadable"
		case !bytes.Equal(bytes.ReplaceAll(source, []byte("\r\n"), []byte("\n")), expected):
			state.Status = "source-mismatch"
		default:
			state.Status = "available"
			state.Definitions = slices.Clone(realizationDefinitions)
			for i := range state.Definitions {
				state.Definitions[i].AppliesTo = slices.Clone(state.Definitions[i].AppliesTo)
			}
		}
		return state
	}
	return nil
}
