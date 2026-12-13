package repository

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

const rosSimulationFile = "ros2-simulation.json"

type rosSimulationManifest struct {
	Version  int                   `json:"version"`
	Launches []rosSimulationLaunch `json:"launches"`
}

type rosSimulationLaunch struct {
	Package string                              `json:"package"`
	Runtime standards.NativeRealizationEndpoint `json:"runtime"`
	Nodes   []rosSimulationNode                 `json:"nodes"`
}

type rosSimulationNode struct {
	Package    string                                  `json:"package"`
	Name       string                                  `json:"name"`
	Executable string                                  `json:"executable"`
	Language   string                                  `json:"language"`
	Module     string                                  `json:"module"`
	Component  standards.NativeRealizationElement      `json:"component"`
	Allocation standards.NativeRealizationRelationship `json:"allocation"`
}

// GenerateROSSimulationArtifacts emits a separate, local skeleton workspace.
// The evidence retains the native interface bindings and typed connections.
// The mock executables start nodes without claiming to implement those contracts.
func GenerateROSSimulationArtifacts(contract Contract, generatorVersion string) (string, map[string][]byte, error) {
	files, err := rosInterfaceArtifacts(contract)
	if err != nil {
		return "", nil, err
	}
	simulation, err := selectROSSimulation(contract)
	if err != nil {
		return "", nil, err
	}
	addPackage := func(pkg string, contents map[string][]byte) error {
		base := path.Join("ros2", pkg)
		if _, present := files[path.Join(base, "package.xml")]; present {
			return fmt.Errorf("ROS 2 package %q is selected for more than one artifact", pkg)
		}
		for name, data := range contents {
			files[path.Join(base, name)] = data
		}
		return nil
	}
	for _, launch := range simulation.Launches {
		for _, node := range launch.Nodes {
			if err := addPackage(node.Package, renderROSNode(node)); err != nil {
				return "", nil, err
			}
		}
		if err := addPackage(launch.Package, renderROSSimulationLaunch(launch)); err != nil {
			return "", nil, err
		}
	}
	data, err := json.MarshalIndent(simulation, "", "  ")
	if err != nil {
		return "", nil, err
	}
	files[rosSimulationFile] = append(data, '\n')
	for _, mapping := range contract.Mappings {
		if mapping.Kind != realizationFamily+"Core::Artifact" ||
			mapping.Properties["ownership"].Value != realizationFamily+"Core::ArtifactOwnership::generated" {
			continue
		}
		requested := mapping.Properties["path"].Value
		relative, _ := strings.CutPrefix(requested, GeneratedDirectory+"/")
		if relative != rosSimulationFile && !strings.HasPrefix(relative, "ros2/") {
			continue
		}
		if _, generated := files[relative]; !generated {
			return "", nil, fmt.Errorf("%s requests unsupported ROS 2 artifact %q", mapping.Subject.QualifiedName, requested)
		}
	}
	return filesWithGenerationEvidence(contract, generatorVersion, "ros2Simulation", files)
}

func selectROSSimulation(contract Contract) (rosSimulationManifest, error) {
	manifest := rosSimulationManifest{Version: 1}
	const implementation = realizationFamily + "Core::Implementation"
	const nodeDefinition = realizationFamily + "ROS2::Node"
	const deployment = realizationFamily + "Core::Deployment"
	definitions := map[string]map[string]Mapping{implementation: {}, nodeDefinition: {}}
	for _, mapping := range contract.Mappings {
		if index := definitions[mapping.Kind]; index != nil {
			index[mapping.Subject.QualifiedName] = mapping
		}
	}
	allocations := make(map[string]standards.NativeRealizationRelationship)
	for _, relationship := range contract.Relationships {
		if relationship.Kind == "AllocationUsage" {
			if _, duplicate := allocations[relationship.QualifiedName]; duplicate {
				return manifest, fmt.Errorf("ambiguous native allocation %q", relationship.QualifiedName)
			}
			allocations[relationship.QualifiedName] = relationship
		}
	}
	launches := make(map[string]*rosSimulationLaunch)
	for _, mapping := range contract.Mappings {
		if mapping.Kind != deployment || mapping.Properties["runtime"].Value != realizationFamily+"Core::DeploymentRuntime::ros2" {
			continue
		}
		id := mapping.Subject.QualifiedName
		allocation := allocations[id]
		alias, source, target, err := rosAllocationEnds(mapping, allocation)
		if err != nil {
			return manifest, fmt.Errorf("ROS 2 deployment %s: %w", id, err)
		}
		delete(allocations, id)
		definition, direct := definitions[nodeDefinition][source.QualifiedName]
		if !direct && len(source.Types) == 1 {
			definition = definitions[nodeDefinition][source.Types[0]]
		}
		if (direct && (definition.Subject.Kind != "PartUsage" || definition.Subject.File != source.File)) ||
			(!direct && definition.Subject.Kind != "PartDefinition") {
			return manifest, fmt.Errorf("ROS 2 deployment %s needs Node metadata on its source usage or single resolved part definition", id)
		}
		node, err := rosNode(definition, definitions[implementation][definition.Subject.QualifiedName], allocation)
		if err != nil {
			return manifest, fmt.Errorf("ROS 2 deployment %s: %w", id, err)
		}
		launch, exists := launches[alias]
		if !exists {
			launch = &rosSimulationLaunch{Package: alias, Runtime: target}
			launches[alias] = launch
		}
		if !sameROSEndpoint(launch.Runtime, target) {
			return manifest, fmt.Errorf("ROS 2 launch %s must have one resolved runtime part", alias)
		}
		if slices.ContainsFunc(launch.Nodes, func(other rosSimulationNode) bool { return node.Name == other.Name }) {
			return manifest, fmt.Errorf("ROS 2 launch %s repeats node name %q", alias, node.Name)
		}
		launch.Nodes = append(launch.Nodes, node)
	}
	if len(launches) == 0 {
		return manifest, fmt.Errorf("no explicit ROS 2 deployments were declared")
	}
	for _, launch := range launches {
		slices.SortFunc(launch.Nodes, func(a, b rosSimulationNode) int { return strings.Compare(a.Package, b.Package) })
		manifest.Launches = append(manifest.Launches, *launch)
	}
	slices.SortFunc(manifest.Launches, func(a, b rosSimulationLaunch) int { return strings.Compare(a.Package, b.Package) })
	return manifest, nil
}

func rosAllocationEnds(mapping Mapping, allocation standards.NativeRealizationRelationship) (string, standards.NativeRealizationEndpoint, standards.NativeRealizationEndpoint, error) {
	var source, target standards.NativeRealizationEndpoint
	alias := mapping.Properties["target"]
	if alias.Kind != "string" || !rosSimulationIdentifier(alias.Value) || allocation.QualifiedName == "" ||
		allocation.Kind != "AllocationUsage" || allocation.Negated || allocation.RealizationLocation != mapping.Subject.RealizationLocation ||
		len(allocation.Endpoints) != 2 || len(mapping.Subject.Endpoints) != 2 {
		return "", source, target, fmt.Errorf("expected an explicit launch name and matching native allocation")
	}
	for _, end := range allocation.Endpoints {
		if end.Kind != "PartUsage" || end.QualifiedName == "" || !projects.ModelPath(end.File) || len(end.Chain) == 0 ||
			end.Chain[len(end.Chain)-1] != end.QualifiedName || !slices.ContainsFunc(mapping.Subject.Endpoints, func(candidate standards.NativeRealizationEndpoint) bool {
			return sameROSEndpoint(candidate, end)
		}) {
			return "", source, target, fmt.Errorf("expected matching resolved part endpoint identities")
		}
		switch end.Role {
		case "source":
			source = end
		case "target":
			target = end
		}
	}
	if source.QualifiedName == "" || target.QualifiedName == "" || slices.Equal(source.Chain, target.Chain) {
		return "", source, target, fmt.Errorf("expected distinct source and target part endpoints")
	}
	return alias.Value, source, target, nil
}

func sameROSEndpoint(a, b standards.NativeRealizationEndpoint) bool {
	return a.Role == b.Role && a.QualifiedName == b.QualifiedName && a.File == b.File && a.Kind == b.Kind &&
		a.Owner == b.Owner && slices.Equal(a.Chain, b.Chain) && slices.Equal(a.Types, b.Types)
}

func rosNode(definition, implementation Mapping, allocation standards.NativeRealizationRelationship) (rosSimulationNode, error) {
	var node rosSimulationNode
	if implementation.Subject.QualifiedName != definition.Subject.QualifiedName || implementation.Subject.Kind != definition.Subject.Kind ||
		implementation.Subject.RealizationLocation != definition.Subject.RealizationLocation {
		return node, fmt.Errorf("ROS 2 node needs Implementation metadata on the same native element")
	}
	pkg, name, executable := definition.Properties["packageName"], definition.Properties["nodeName"], implementation.Properties["buildTarget"]
	if pkg.Kind != "string" || name.Kind != "string" || executable.Kind != "string" ||
		!rosSimulationIdentifier(pkg.Value) || len(name.Value) > 80 || !rosIdentifier.MatchString(name.Value) || !rosSimulationIdentifier(executable.Value) {
		return node, fmt.Errorf("ROS 2 node needs explicit portable packageName, nodeName and buildTarget identifiers")
	}
	if _, explicit := definition.Properties["callbackGroup"]; explicit {
		return node, fmt.Errorf("ROS 2 simulation skeletons do not implement a custom callback group")
	}
	language, found := strings.CutPrefix(implementation.Properties["language"].Value, realizationFamily+"Core::ImplementationLanguage::")
	if !found || (language != "cpp" && language != "python") {
		return node, fmt.Errorf("ROS 2 simulation skeletons need an explicit C++ or Python implementation")
	}
	return rosSimulationNode{Package: pkg.Value, Name: name.Value, Executable: executable.Value, Language: language,
		Module: implementation.Properties["module"].Value, Component: definition.Subject, Allocation: allocation}, nil
}

var rosSimulationReservedNames = strings.Fields(`
	action_msgs all ament_cmake clean edit_cache help install launch launch_ros package package_source
	rclcpp rclpy rebuild_cache rosidl_default_generators rosidl_default_runtime service_msgs test
`)

func rosSimulationIdentifier(name string) bool {
	return len(name) <= 80 && rosIdentifier.MatchString(name) && projects.Relative(name) &&
		!slices.Contains(rosReservedIdentifiers, name) && !slices.Contains(rosSimulationReservedNames, name)
}
