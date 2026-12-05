package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

const (
	sysmlCrossFile = "cross-file reference and SI library"
	sysmlAnonymous = "anonymous definitions accepted"
	sysmlBroken    = "unclosed definition rejected"
	sysmlTypeError = "unresolved type rejected with Unicode and CRLF"
	isolationCheck = "no declarations leaked between projects"
	kermlValid     = "KerML classification and feature typing"
	kermlBroken    = "KerML unclosed classifier rejected"
	editExchange   = "graphical edit, source and saved view round trip through project ZIP"
)

type standardsCoverage struct {
	ID        string   `json:"id"`
	Reference string   `json:"reference"`
	Verdict   string   `json:"verdict"`
	Checks    []string `json:"checks,omitempty"`
	Scope     string   `json:"scope"`
}

func coverageFor(checks []gateCheck, official []string) []standardsCoverage {
	rows := []standardsCoverage{
		{ID: "SY-TEXT", Reference: "SysML 2.0 §8.2.2", Checks: []string{sysmlAnonymous, sysmlBroken},
			Scope: "Representative definitions and rejected incomplete declarations. Textual notation coverage is partial."},
		{ID: "KE-TEXT", Reference: "KerML 1.0 §8.2", Checks: []string{kermlValid, kermlBroken},
			Scope: "Classifier and feature syntax, specialization and a malformed classifier."},
		{ID: "STATIC-MODEL", Reference: "SysML 2.0 §8.3; KerML 1.0 §8.3",
			Checks: []string{sysmlCrossFile, sysmlTypeError, isolationCheck, kermlValid},
			Scope:  "Native name resolution, typing, library imports and project isolation. Full metamodel constraints and CRUD coverage remain untested."},
		{ID: "PILOT-CORPUS", Reference: "SysML 2.0 Annex A and pinned pilot examples", Checks: official,
			Scope: "Checksum-pinned upstream examples checked with their matching reference implementation. Known upstream findings are matched explicitly."},
		{ID: "EDIT-EXCHANGE", Reference: "SysML 2.0 §8.2.2.6 and §8.2.2.11", Checks: []string{editExchange},
			Scope: "Author a typed part with the graphical editor's declaration engine, keep its owning source and view intact through SkyView ZIP, and reopen and validate it."},
		{ID: "KPAR", Reference: "SysML 2.0 Clause 2; KerML 1.0 Clause 10", Verdict: "unsupported",
			Scope: "Normative KerML project archives, including their required metadata and model formats."},
		{ID: "GRAPHICAL", Reference: "SysML 2.0 §8.2.3", Verdict: "not-evaluated",
			Scope: "Full graphical notation, viewpoints, and native view definitions. The round trip exercises a selected SkyView projection."},
		{ID: "EXECUTION", Reference: "SysML 2.0 §8.4 and Clause 9; KerML 1.0 §8.4 and Clause 9", Verdict: "not-evaluated",
			Scope: "General model execution and semantic conformance. The native gate checks selected static rules."},
		{ID: "SYSTEMS-API", Reference: "OMG Systems Modeling API and Services 1.0", Verdict: "unsupported",
			Scope: "Conformance to the separate OMG service API. SkyView's HTTP API serves its own workbench."},
	}
	results := make(map[string]bool, len(checks))
	for _, check := range checks {
		results[check.Name] = check.Passed
	}
	for i := range rows {
		if rows[i].Verdict == "" {
			rows[i].Verdict = verdictFor(rows[i].Checks, results)
		}
	}
	return rows
}

func verdictFor(names []string, results map[string]bool) string {
	if len(names) == 0 {
		return "not-run"
	}
	verdict := "tested"
	for _, name := range names {
		passed, present := results[name]
		if present && !passed {
			return "failed"
		}
		if !present {
			verdict = "not-run"
		}
	}
	return verdict
}

func javaRuntimeVersion(java string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, java, "-version").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("read Java runtime version: %w", err)
	}
	version, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
	if version == "" {
		return "", fmt.Errorf("Java returned no runtime version")
	}
	return strings.TrimSpace(version), nil
}

func roundTripEvidence() (map[string]string, error) {
	const file = "models/design/Design.sysml"
	const definitions = "models/types/Definitions.sysml"
	const sidecar = "models/design/.Design.views.json"
	const source = "// Keep this author comment.\npackage Design {\n    private import Definitions::*;\n    part def Assembly;\n}\n"
	const types = "package Definitions { part def Device; }\n"
	files := map[string]string{file: source, definitions: types}
	model := sysml.ParseProject(file, source, files)
	edited, _, id, err := sysml.CreateElement(source, model, "Design::Assembly",
		sysml.ElementDeclaration{Kind: "part", Name: "device", Type: "Definitions::Device"})
	if err != nil {
		return nil, err
	}
	view := views.View{ID: "design", Title: "Assembly", Owner: ".", Subject: "Design::Assembly",
		Width: 350, Height: 220, Presentation: true,
		Nodes: []views.Node{{Element: id, X: 24, Y: 40, Width: 230, Height: 105}}}
	layout, err := json.Marshal(views.Config{Version: 2, Views: []views.View{view}})
	if err != nil {
		return nil, err
	}
	manifest, err := json.Marshal(projects.Manifest{Version: 1, Name: "Authoring evidence", Origin: projects.Origin{Kind: "new"}})
	if err != nil {
		return nil, err
	}
	input := map[string][]byte{file: []byte(edited), definitions: []byte(types), sidecar: layout, projects.ManifestName: manifest}
	archive, err := projects.Pack(input)
	if err != nil {
		return nil, err
	}
	reopened, err := projects.Unpack(archive, ".")
	if err != nil {
		return nil, err
	}
	for name, content := range input {
		if string(reopened[name]) != string(content) {
			return nil, fmt.Errorf("project ZIP changed %s", name)
		}
	}
	if !strings.HasPrefix(edited, "// Keep this author comment.\n") {
		return nil, fmt.Errorf("graphical authoring discarded unrelated source")
	}
	files[file] = string(reopened[file])
	files[definitions] = string(reopened[definitions])
	model = sysml.ParseProject(file, files[file], files)
	element := model.Element(id)
	if element == nil || element.ParentID != "Design::Assembly" || element.TypeID != "Definitions::Device" {
		return nil, fmt.Errorf("reopened declaration lost its owner or imported type")
	}
	config, err := views.Parse(reopened[sidecar])
	if err != nil {
		return nil, err
	}
	view, err = config.Find("design")
	if err != nil {
		return nil, err
	}
	scene, err := views.BuildModelScene(files[file], view, model)
	if err != nil {
		return nil, err
	}
	if len(scene.Nodes) != 1 || scene.Nodes[0].ElementID != id {
		return nil, fmt.Errorf("the reopened view lost its native element binding")
	}
	return files, nil
}
