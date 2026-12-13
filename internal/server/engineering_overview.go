package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

type overviewArtifact struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	File          string `json:"file"`
	Line          int    `json:"line,omitempty"`
	View          string `json:"view,omitempty"`
	QualifiedName string `json:"qualifiedName,omitempty"`
}

type engineeringOverview struct {
	Profile struct {
		ID        string `json:"id"`
		Available bool   `json:"available"`
	} `json:"profile"`
	State     string                         `json:"state"`
	Artifacts []overviewArtifact             `json:"artifacts"`
	Naming    map[string]projects.NamingRule `json:"naming,omitempty"`
}

func (s *Server) handleEngineeringOverview(w http.ResponseWriter, r *http.Request) {
	project, _, err := s.project(r.PathValue("project"))
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	project.mu.Lock()
	result := project.readEngineeringOverview()
	project.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, result)
}

// The caller holds the project lock. Only the exact saved snapshot can supply
// model links; neither an old index nor a draft can stand in for that source.
func (s *Server) readEngineeringOverview() engineeringOverview {
	const artifactLimitPerKind = 32
	result := engineeringOverview{State: "ready", Artifacts: []overviewArtifact{}}
	settings, _, err := projects.ReadMethodology(s.readProjectFile)
	if err == nil {
		result.Profile.ID = settings.Profile
		result.Profile.Available = settings.Profile == projects.MethodologyUnrestricted
		result.Naming = settings.Naming
	}
	partial := err != nil
	counts := make(map[string]int)
	add := func(artifact overviewArtifact) {
		if counts[artifact.Kind] == artifactLimitPerKind {
			partial = true
			return
		}
		counts[artifact.Kind]++
		if len(artifact.Name) > 240 {
			for offset := range artifact.Name {
				if offset >= 240 {
					artifact.Name = artifact.Name[:offset] + "…"
					break
				}
			}
		}
		result.Artifacts = append(result.Artifacts, artifact)
	}

	generation, events, viewEvents := s.indexGeneration.Load(), s.indexWatchChanges.Load(), s.savedViewChanges.Load()
	sources, state := s.readOverviewDeclarations(add)
	result.State = state
	partial = partial || state == "partial"

	observation := s.observeCoverageSidecars(events, viewEvents, generation)
	partial = partial || observation.incomplete
	for _, sidecar := range observation.sidecars {
		if _, exists := sources[sidecar.file]; sources != nil && !exists {
			partial = true
			continue
		}
		config, err := views.Parse(sidecar.data)
		if err != nil {
			partial = true
			continue
		}
		for _, view := range config.Views {
			add(overviewArtifact{ID: sidecar.file + "#" + view.ID, Name: view.Title,
				Kind: "view", File: sidecar.file, View: view.ID})
		}
	}
	if generation != s.indexGeneration.Load() || events != s.indexWatchChanges.Load() || viewEvents != s.savedViewChanges.Load() {
		result.State, result.Artifacts = "pending", []overviewArtifact{}
	} else if partial {
		result.State = "partial"
	}
	return result
}

func (s *Server) readOverviewDeclarations(add func(overviewArtifact)) (map[string]string, string) {
	progress := s.indexProgress.Load()
	if s.indexWake != nil && (progress == nil || progress.State != "ready" && progress.State != "unavailable") {
		// The background worker observes the source. Pending dialog polls can
		// use that status until there are native artifacts to verify.
		return nil, "pending"
	}
	sources, err := s.nativeSnapshotLocked("", nil)
	if errors.Is(err, standards.ErrEmptySnapshot) {
		return sources, "ready"
	}
	if err != nil {
		return sources, "partial"
	}
	runner, err := s.projectRunner()
	if err != nil {
		return sources, "partial"
	}
	normalized, _ := sourceRevisionSnapshots(sources)
	key := sourceIndexKey{project: s, runner: runner, snapshot: normalized}
	names := slices.Sorted(maps.Keys(sources))
	graph := recentSourceGraph(key)
	if graph == nil || graph.snapshot != normalized {
		graph = key.readSourceGraph()
	}
	state := "ready"
	if graph != nil && graph.snapshot == normalized {
		for _, name := range names {
			file, ok := graph.files[name]
			if !ok || !addOverviewDeclarations(name, sources[name], file.Fragment.Index, add) {
				state = "partial"
			}
		}
	} else if progress != nil && progress.State == "ready" {
		// Oversized graphs retain batch indexes. Read at most one batch
		// for overview links and leave further files for the project tree.
		if len(names) > standards.SourceIndexBatchSize {
			state = "partial"
		}
		for _, name := range names[:min(len(names), standards.SourceIndexBatchSize)] {
			key.file = name
			var index standards.SourceIndex
			payload := key.cacheOwner().readSavedSourceIndex(key.persistedPath())
			if json.Unmarshal(payload, &index) != nil || !addOverviewDeclarations(name, sources[name], index, add) {
				state = "partial"
			}
		}
	} else {
		state = "partial"
	}
	return sources, state
}

func addOverviewDeclarations(file, source string, index standards.SourceIndex, add func(overviewArtifact)) bool {
	if index.Authored == nil {
		return false
	}
	lines := strings.Split(source, "\n")
	var units []uint16
	roleLine := 0
	complete := !index.AuthoredTruncated
	for _, decl := range *index.Authored {
		if decl.Name == "" {
			continue
		}
		if decl.Line < 1 || decl.Line > len(lines) || decl.Column < 1 {
			complete = false
			continue
		}
		kind := overviewDeclarationKind(decl.Kind)
		if decl.Kind == "PartUsage" || decl.Kind == "ReferenceUsage" {
			if roleLine != decl.Line {
				units, roleLine = utf16.Encode([]rune(lines[decl.Line-1])), decl.Line
			}
			if column := decl.Column - 1; column < len(units) {
				start := string(utf16.Decode(units[column:min(column+12, len(units))]))
				// Actor, stakeholder and subject syntax can own ordinary
				// part/reference usages in the native source inventory.
				first := sysml.Lex(start)[0]
				if first.Kind == sysml.TokIdent && !first.Quoted {
					switch first.Text {
					case "stakeholder", "actor":
						kind = "stakeholder"
					case "subject":
						kind = "context"
					}
				}
			}
		}
		if kind != "" {
			add(overviewArtifact{ID: fmt.Sprintf("%s:%d:%d", file, decl.Line, decl.Column),
				Name: decl.Name, Kind: kind, File: file, Line: decl.Line, QualifiedName: decl.QualifiedName})
		}
	}
	return complete
}

func overviewDeclarationKind(kind string) string {
	switch kind {
	case "StakeholderUsage", "ActorUsage":
		return "stakeholder"
	case "SubjectUsage", "UseCaseDefinition", "UseCaseUsage":
		return "context"
	case "RequirementDefinition", "RequirementUsage":
		return "requirement"
	case "ActionDefinition", "ActionUsage":
		return "function"
	case "PartDefinition", "PartUsage", "PortDefinition", "PortUsage", "InterfaceDefinition", "InterfaceUsage":
		return "architecture"
	case "VerificationCaseDefinition", "VerificationCaseUsage":
		return "verification"
	default:
		return ""
	}
}
