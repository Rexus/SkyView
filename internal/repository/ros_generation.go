package repository

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
)

func GenerateROSArtifacts(contract Contract, generatorVersion string) (string, map[string][]byte, error) {
	files, err := rosInterfaceArtifacts(contract)
	if err != nil {
		return "", nil, err
	}
	return filesWithGenerationEvidence(contract, generatorVersion, "ros2Interfaces", files)
}

func rosInterfaceArtifacts(contract Contract) (map[string][]byte, error) {
	groups, err := rosInterfaceGroups(contract)
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte)
	for _, pkg := range slices.Sorted(maps.Keys(groups)) {
		output, err := GenerateROSInterfaces(pkg, groups[pkg])
		if err != nil {
			return nil, fmt.Errorf("generate ROS 2 interface package %s: %w", pkg, err)
		}
		for name, data := range output {
			files[path.Join("ros2", pkg, name)] = data
		}
	}
	return files, nil
}

func rosInterfaceGroups(contract Contract) (map[string][]ROSInterface, error) {
	groups := make(map[string][]ROSInterface)
	actionRoles := make(map[string]Mapping)
	for _, mapping := range contract.Mappings {
		if mapping.Kind == realizationFamily+"ROS2::ActionRoles" {
			actionRoles[mapping.Subject.QualifiedName] = mapping
		}
	}
	for _, binding := range contract.Mappings {
		if binding.Kind != realizationFamily+"Core::InterfaceBinding" {
			continue
		}
		protocol := strings.TrimPrefix(binding.Properties["protocol"].Value, realizationFamily+"Core::InterfaceProtocol::")
		directory := map[string]string{"ros2Topic": "msg", "ros2Service": "srv", "ros2Action": "action"}[protocol]
		if directory == "" {
			continue
		}
		subject := binding.Subject
		if subject.Kind != "PortUsage" || len(subject.PayloadIssues) != 0 {
			return nil, fmt.Errorf("%s needs supported native ROS 2 payloads on a port usage: %s", subject.QualifiedName, strings.Join(subject.PayloadIssues, ", "))
		}
		location := binding.Properties["contractPath"].Value
		relative, found := strings.CutPrefix(location, GeneratedDirectory+"/ros2/")
		parts := strings.Split(relative, "/")
		if !found || len(parts) != 3 || parts[1] != directory || path.Ext(parts[2]) != "."+directory {
			return nil, fmt.Errorf("%s needs an explicit %s/ros2/<package>/%s/<Type>.%s contractPath", subject.QualifiedName, GeneratedDirectory, directory, directory)
		}
		name := strings.TrimSuffix(parts[2], "."+directory)
		item, err := rosInterface(name, protocol, subject.Payload, actionRoles[subject.QualifiedName])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", subject.QualifiedName, err)
		}
		groups[parts[0]] = append(groups[parts[0]], item)
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("no ROS 2 interfaces with explicit generated contract paths were declared")
	}
	return groups, nil
}

func rosInterface(name, protocol string, payload []standards.NativeRealizationMember, roles Mapping) (ROSInterface, error) {
	entry := ROSInterface{Name: name}
	var selected map[string][]ROSField
	fieldsOf := func(member standards.NativeRealizationMember) ([]ROSField, error) {
		fields := make([]ROSField, len(member.Fields))
		if len(fields) == 0 {
			return nil, fmt.Errorf("port member %s needs a native record type", member.QualifiedName)
		}
		for i, field := range member.Fields {
			scalar, ok := strings.CutPrefix(field.Type, "ScalarValues::")
			if !field.Required || !ok {
				return nil, fmt.Errorf("field %s must have one required scalar value", field.QualifiedName)
			}
			fields[i] = ROSField{Name: field.Name, ScalarType: scalar}
		}
		return fields, nil
	}
	switch protocol {
	case "ros2Topic":
		if len(payload) != 1 || payload[0].Direction != "out" {
			return entry, fmt.Errorf("a ROS topic needs one output record on its publishing port")
		}
		entry.Kind = "message"
		fields, err := fieldsOf(payload[0])
		entry.Message = fields
		return entry, err
	case "ros2Service":
		entry.Kind = "service"
		selected = make(map[string][]ROSField, 2)
		for _, member := range payload {
			if (member.Direction != "in" && member.Direction != "out") || selected[member.Direction] != nil {
				return entry, fmt.Errorf("a ROS service needs exactly one request and one response record")
			}
			fields, err := fieldsOf(member)
			if err != nil {
				return entry, err
			}
			selected[member.Direction] = fields
		}
		entry.Request, entry.Response = selected["in"], selected["out"]
		if entry.Request == nil || entry.Response == nil {
			return entry, fmt.Errorf("a ROS service needs exactly one request and one response record")
		}
	case "ros2Action":
		entry.Kind = "action"
		goal, result, feedback := roles.Properties["goalMember"].Value, roles.Properties["resultMember"].Value, roles.Properties["feedbackMember"].Value
		if len(payload) != 3 || goal == "" || result == "" || feedback == "" || goal == result || goal == feedback || result == feedback {
			return entry, fmt.Errorf("a ROS action needs explicit, distinct goal, result and feedback members")
		}
		for _, member := range payload {
			fields, err := fieldsOf(member)
			if err != nil {
				return entry, err
			}
			switch {
			case member.Name == goal && member.Direction == "in":
				entry.Goal = fields
			case member.Name == result && member.Direction == "out":
				entry.Result = fields
			case member.Name == feedback && member.Direction == "out":
				entry.Feedback = fields
			default:
				return entry, fmt.Errorf("ROS action member %s has an unsupported role or direction", member.QualifiedName)
			}
		}
	}
	return entry, nil
}
