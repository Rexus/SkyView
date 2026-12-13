package repository

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"path"
	"slices"

	"github.com/Rexus/SkyView/internal/projects"
)

// VerifyROSSimulationContracts reads the published interface, launch inventory
// and package declarations. The reference's colcon run checks built executables.
func VerifyROSSimulationContracts(directory projects.Directory, contract Contract) ([]ROSContractFinding, error) {
	expected, err := selectROSSimulation(contract)
	if err != nil {
		return nil, err
	}
	root, err := directory.Open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	directory.Root, directory.Child = root, "."
	findings, err := VerifyROSContracts(directory, contract)
	if err != nil {
		return nil, err
	}
	appendFinding := func(file, modelElement, rule, message string) {
		if message != "" {
			findings = append(findings, ROSContractFinding{File: file, ModelElement: modelElement, Rule: rule, Message: message})
		}
	}
	manifestFile := path.Join(GeneratedDirectory, rosSimulationFile)
	appendFinding(manifestFile, "", "ros-simulation-manifest", verifyROSSimulationManifest(directory, manifestFile, expected))
	for _, launch := range expected.Launches {
		runtime := []string{"launch", "launch_ros"}
		for _, node := range launch.Nodes {
			var libraries, executable []string
			if node.Language == "cpp" {
				libraries = []string{"rclcpp"}
			} else {
				executable = []string{"rclpy"}
			}
			file := path.Join(GeneratedDirectory, "ros2", node.Package, "package.xml")
			appendFinding(file, node.Component.QualifiedName, "ros-node-package",
				verifyROSSimulationPackage(directory, file, node.Package, libraries, executable))
			runtime = append(runtime, node.Package)
		}
		file := path.Join(GeneratedDirectory, "ros2", launch.Package, "package.xml")
		appendFinding(file, launch.Runtime.QualifiedName, "ros-launch-package",
			verifyROSSimulationPackage(directory, file, launch.Package, nil, runtime))
	}
	return findings, nil
}

func verifyROSSimulationManifest(directory projects.Directory, file string, expected rosSimulationManifest) string {
	data, err := directory.ReadFile(file, 2<<20)
	if err != nil {
		return err.Error()
	}
	var observed rosSimulationManifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&observed); err != nil {
		return err.Error()
	}
	_, trailing := decoder.Token()
	want, _ := json.Marshal(expected)
	got, _ := json.Marshal(observed)
	if trailing != io.EOF || !bytes.Equal(want, got) {
		return "Published simulation nodes or allocations differ from the resolved native model."
	}
	return ""
}

func verifyROSSimulationPackage(directory projects.Directory, file, name string, libraries, runtime []string) string {
	data, err := directory.ReadFile(file, 64<<10)
	if err != nil {
		return err.Error()
	}
	var observed struct {
		XMLName   xml.Name `xml:"package"`
		Name      string   `xml:"name"`
		BuildType string   `xml:"export>build_type"`
		Build     []string `xml:"buildtool_depend"`
		Depends   []string `xml:"depend"`
		Runtime   []string `xml:"exec_depend"`
	}
	if err := xml.Unmarshal(data, &observed); err != nil {
		return err.Error()
	}
	slices.Sort(observed.Depends)
	slices.Sort(observed.Runtime)
	slices.Sort(libraries)
	slices.Sort(runtime)
	if observed.Name != name || observed.BuildType != "ament_cmake" || !slices.Equal(observed.Build, []string{"ament_cmake"}) ||
		!slices.Equal(observed.Depends, libraries) || !slices.Equal(observed.Runtime, runtime) {
		return "Published ROS package name, build type or dependencies differ from the selected simulation."
	}
	return ""
}
