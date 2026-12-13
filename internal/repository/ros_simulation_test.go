package repository

import (
	"bytes"
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

func TestGenerateROSSimulationArtifacts(t *testing.T) {
	contract := rosSimulationContract()
	digest, files, err := GenerateROSSimulationArtifacts(contract, "test")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"ros2/test_interfaces/msg/JointState.msg":         "int64 position_mrad",
		"ros2/arm_controller/CMakeLists.txt":              "add_executable(controller src/node.cpp)",
		"ros2/arm_console/CMakeLists.txt":                 "RENAME console",
		"ros2/arm_controller/src/node.cpp":                `std::make_shared<rclcpp::Node>("controller")`,
		"ros2/arm_console/src/node.py":                    `Node("console")`,
		"ros2/isolated_arm/launch/isolated_arm.launch.py": `Node(package="arm_controller", executable="controller", name="controller"`,
		GeneratedEvidenceFile:                             `"scope": "ros2Simulation"`,
	} {
		if !strings.Contains(string(files[name]), text) {
			t.Errorf("%s is missing %q", name, text)
		}
	}
	if !strings.Contains(string(files[GeneratedEvidenceFile]), "/arm/joint_state") ||
		!strings.Contains(string(files[GeneratedEvidenceFile]), "ScalarValues::Integer") {
		t.Fatal("simulation evidence lost the explicit endpoint or its native payload type")
	}
	var manifest rosSimulationManifest
	if err := json.Unmarshal(files[rosSimulationFile], &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Launches) != 1 || len(manifest.Launches[0].Nodes) != 2 || manifest.Launches[0].Runtime.QualifiedName != "Arm::Experiment::runtime" ||
		manifest.Launches[0].Nodes[0].Component.QualifiedName != "Arm::Console" ||
		manifest.Launches[0].Nodes[1].Allocation.QualifiedName != "Arm::Experiment::deployController" {
		t.Fatalf("simulation lost its native identities: %+v", manifest)
	}
	_, interfaces, err := GenerateROSArtifacts(contract, "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, expanded := interfaces[rosSimulationFile]; expanded ||
		string(interfaces["ros2/test_interfaces/msg/JointState.msg"]) != string(files["ros2/test_interfaces/msg/JointState.msg"]) {
		t.Fatal("the interface-only mode unexpectedly changed")
	}
	repeatDigest, repeat, err := GenerateROSSimulationArtifacts(contract, "test")
	if err != nil || digest != repeatDigest || !maps.EqualFunc(files, repeat, bytes.Equal) {
		t.Fatalf("identical simulation inputs produced different outputs: %v", err)
	}
}

func TestROSSimulationRefusesUnsupportedSelections(t *testing.T) {
	for _, tt := range []struct {
		name, reason string
		change       func(*Contract)
	}{
		{"missing binary", "buildTarget", func(c *Contract) { delete(c.Mappings[4].Properties, "buildTarget") }},
		{"unsafe package", "portable", func(c *Contract) {
			c.Mappings[5].Properties["packageName"] = rosLiteral("../../escape")
		}},
		{"interface package collision", "more than one artifact", func(c *Contract) {
			c.Mappings[5].Properties["packageName"] = rosLiteral("test_interfaces")
		}},
		{"changed allocation identity", "matching resolved part endpoint", func(c *Contract) {
			c.Relationships[0].Endpoints[1].Chain = []string{"Arm::Elsewhere", "Arm::Experiment::runtime"}
		}},
		{"reversed allocation", "needs Node metadata on its source", func(c *Contract) {
			c.Relationships[0].Endpoints[0].Role = "target"
			c.Relationships[0].Endpoints[1].Role = "source"
			c.Mappings[6].Subject.Endpoints = slices.Clone(c.Relationships[0].Endpoints)
		}},
		{"duplicate node name", "repeats node name", func(c *Contract) {
			c.Mappings[8].Properties["nodeName"] = rosLiteral("controller")
		}},
		{"language outside subset", "explicit C++ or Python", func(c *Contract) {
			c.Mappings[4].Properties["language"] = rosEnum("ImplementationLanguage", "rust")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			contract := rosSimulationContract()
			tt.change(&contract)
			if _, files, err := GenerateROSSimulationArtifacts(contract, "test"); err == nil || !strings.Contains(err.Error(), tt.reason) || files != nil {
				t.Fatalf("expected refusal containing %q, got %v", tt.reason, err)
			}
		})
	}
}

func TestVerifyROSSimulationContractsReadsPublishedStructure(t *testing.T) {
	const controllerPackage = "ros2/arm_controller/package.xml"
	for _, tt := range []struct{ file, from, to, rule string }{
		{},
		{controllerPackage, "<depend>rclcpp</depend>", "<depend>rclpy</depend>", "ros-node-package"},
		{rosSimulationFile, `"executable": "controller"`, `"executable": "different"`, "ros-simulation-manifest"},
	} {
		t.Run(tt.file, func(t *testing.T) {
			contract := rosSimulationContract()
			_, files, err := GenerateROSSimulationArtifacts(contract, "test")
			if err != nil {
				t.Fatal(err)
			}
			directory := projects.Directory{Path: t.TempDir()}
			for name, data := range files {
				if name == tt.file {
					if !strings.Contains(string(data), tt.from) {
						t.Fatalf("drift control no longer matches %s", name)
					}
					data = []byte(strings.Replace(string(data), tt.from, tt.to, 1))
				}
				if err := directory.CreateFile(path.Join(GeneratedDirectory, name), data, 0o644, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			findings, err := VerifyROSSimulationContracts(directory, contract)
			if err != nil {
				t.Fatal(err)
			}
			if tt.rule == "" {
				if len(findings) != 0 {
					t.Fatalf("matching generated outputs have findings: %+v", findings)
				}
				return
			}
			if len(findings) != 1 || findings[0].Rule != tt.rule || findings[0].File != path.Join(GeneratedDirectory, tt.file) {
				t.Fatalf("expected a %q finding for %s, got %+v", tt.rule, tt.file, findings)
			}
		})
	}
}

func rosSimulationContract() Contract {
	contract := rosVerificationContract()
	for i, endpoint := range []string{"/arm/joint_state", "/arm/status", "/arm/move"} {
		contract.Mappings[i].Properties["endpoint"] = rosLiteral(endpoint)
	}
	location := standards.RealizationLocation{File: "models/Arm.sysml", Line: 2, Column: 5}
	runtime := standards.NativeRealizationEndpoint{Role: "target", QualifiedName: "Arm::Experiment::runtime", Kind: "PartUsage", File: location.File,
		Chain: []string{"Arm::Experiment::runtime"}, Types: []string{"Arm::Runtime"}}
	for _, c := range []struct{ definition, local, language string }{{"Controller", "controller", "cpp"}, {"Console", "console", "python"}} {
		component := standards.NativeRealizationElement{RealizationLocation: location, Name: c.definition,
			QualifiedName: "Arm::" + c.definition, Kind: "PartDefinition"}
		from := "Arm::Experiment::" + c.local
		allocation := standards.NativeRealizationRelationship{RealizationLocation: location, Kind: "AllocationUsage",
			QualifiedName: "Arm::Experiment::deploy" + c.definition, Endpoints: []standards.NativeRealizationEndpoint{
				{Role: "source", QualifiedName: from, Chain: []string{from}, Types: []string{component.QualifiedName}, File: location.File, Kind: "PartUsage"}, runtime,
			}}
		contract.Relationships = append(contract.Relationships, allocation)
		contract.Mappings = append(contract.Mappings,
			Mapping{Kind: realizationFamily + "Core::Implementation", Subject: component,
				Properties: map[string]standards.RealizationValue{
					"language": rosEnum("ImplementationLanguage", c.language), "buildTarget": rosLiteral(c.local),
					"module": rosLiteral("arm_" + c.local), "sourcePath": rosLiteral("src/arm_" + c.local),
				}},
			Mapping{Kind: realizationFamily + "ROS2::Node", Subject: component,
				Properties: map[string]standards.RealizationValue{"nodeName": rosLiteral(c.local), "packageName": rosLiteral("arm_" + c.local)}},
			Mapping{Kind: realizationFamily + "Core::Deployment",
				Subject: standards.NativeRealizationElement{RealizationLocation: location, Kind: allocation.Kind, QualifiedName: allocation.QualifiedName,
					Endpoints: slices.Clone(allocation.Endpoints)},
				Properties: map[string]standards.RealizationValue{"runtime": rosEnum("DeploymentRuntime", "ros2"), "target": rosLiteral("isolated_arm")}})
	}
	return contract
}

func rosLiteral(value string) standards.RealizationValue {
	return standards.RealizationValue{Kind: "string", Value: value}
}

func rosEnum(kind, value string) standards.RealizationValue {
	return standards.RealizationValue{Kind: "enumeration", Value: realizationFamily + "Core::" + kind + "::" + value}
}
