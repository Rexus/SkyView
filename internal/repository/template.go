// Package repository owns the optional, repository-local engineering scaffold.
package repository

import (
	"encoding/json"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

// NewProject adds the repository layout to a normal engineering starting point.
func NewProject(template, rootPackage string) (map[string][]byte, *projects.DefaultView, error) {
	files, view, err := projects.PlanEngineeringProject(template, rootPackage)
	if err != nil {
		return nil, nil, err
	}
	for name, data := range guides() {
		if _, present := files[name]; !present {
			files[name] = data
		}
	}
	identity := standards.BuildIdentity()
	pin, err := json.MarshalIndent(standards.ProjectPin{Release: identity.Release.Version, Lock: identity.LockSHA256}, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	files[standards.ProjectPinFile] = append(pin, '\n')
	return files, view, nil
}

func guides() map[string][]byte {
	return map[string][]byte{
		"contracts/README.md":  []byte("# Contracts\n\nKeep reviewed contracts here. Link each contract to the relevant native model declaration.\n"),
		"generated/README.md":  []byte("# Generated artifacts\n\nKeep reproducible outputs separate from developer-owned source. Update outputs through their generator.\n"),
		"generated/.gitignore": []byte(".skyview-aac-lock\n.skyview-aac-*/\n"),
		"scripts/skyview-repo": []byte("#!/bin/sh\nset -eu\nexec \"${SKYVIEW_BIN:-skyview}\" repo \"$@\"\n"),
		"src/README.md":        []byte("# Implementation\n\nKeep developer-owned implementation and integrations here.\n"),
		"deployment/README.md": []byte("# Deployment\n\nKeep reviewed deployment definitions and operating instructions here.\n"),
		"tests/README.md":      []byte("# Verification\n\nKeep implementation tests and evidence definitions here. Link them to model requirements or verification cases.\n"),
	}
}
