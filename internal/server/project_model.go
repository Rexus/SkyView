package server

import (
	"encoding/hex"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/sysml"
)

const (
	maxSavedProjections      = 3
	maxProjectionWeight      = 24 << 20
	projectionRevisionHeader = "SkyView-Projection-Revision"
)

type projectProjection struct {
	name   string
	model  *sysml.Model
	weight int
}

type projectProjections struct {
	revision       string
	generation     uint64
	linked         *sysml.LinkedProject
	entries        []projectProjection
	linkedWeight   int
	documentWeight int
}

func (s *Server) projectModel(name, content string) *sysml.Model {
	model, _ := s.projectProjection(name, content)
	return model
}

// The caller holds the project lock. The exact source bytes establish the
// reusable projection. A draft can replace one file only in its own snapshot.
func (s *Server) projectProjection(name, content string) (*sysml.Model, string) {
	if !s.recursive {
		return sysml.Parse(content), ""
	}
	generation := s.indexGeneration.Load()
	files, err := s.nativeSnapshotLocked("", nil)
	if err != nil {
		s.projections = projectProjections{}
		model := sysml.Parse(content)
		model.Diagnostics = append(model.Diagnostics, sysml.Diagnostic{
			Severity: sysml.SeverityWarning, Line: 1, Column: 1,
			Message: "Could not load sibling project models: " + err.Error(),
		})
		return model, ""
	}
	saved, present := files[name]
	if !present || saved != content || !strings.HasSuffix(name, ".sysml") {
		return sysml.ParseProject(name, content, files), ""
	}
	sourceBytes := 0
	for _, source := range files {
		sourceBytes += len(source)
	}
	if sourceBytes > maxProjectionWeight {
		s.projections = projectProjections{}
		return sysml.ParseProject(name, content, files), ""
	}
	snapshot := sourceIndexSnapshot(files)
	revision := hex.EncodeToString(snapshot[:])
	if s.projections.revision != revision {
		linked := sysml.LinkProject(files)
		weight := linked.EstimatedWeight()
		if weight > maxProjectionWeight {
			s.projections = projectProjections{}
			return linked.Model(name), ""
		}
		s.projections = projectProjections{revision: revision, linked: linked, linkedWeight: weight}
	}
	s.projections.generation = generation
	return s.projections.model(name), revision
}

// A read-only scene may reuse the snapshot already returned to its caller.
// The handler has checked the current active source. A missing or superseded
// snapshot falls back to fresh collection, as do calls without a revision.
func (s *Server) projectModelAtRevision(name, content, revision string) *sysml.Model {
	model, _ := s.projectProjectionAtRevision(name, content, revision)
	return model
}

func (s *Server) projectProjectionAtRevision(name, content, revision string) (*sysml.Model, string) {
	cache := &s.projections
	observed := s.indexProjection.Load()
	if revision != "" && revision == cache.revision && cache.generation == s.indexGeneration.Load() &&
		(s.example != nil || observed != nil && *observed == revision) {
		if saved, ok := cache.linked.Source(name); ok && saved == content {
			return cache.model(name), revision
		}
	}
	return s.projectProjection(name, content)
}

func (cache *projectProjections) model(name string) *sysml.Model {
	for i, entry := range cache.entries {
		if entry.name == name {
			// The first entry is the most recently used.
			copy(cache.entries[1:i+1], cache.entries[:i])
			cache.entries[0] = entry
			return entry.model
		}
	}
	model := cache.linked.Model(name)
	weight := model.EstimatedProjectionWeight()
	if cache.linkedWeight+weight > maxProjectionWeight {
		return model
	}
	for len(cache.entries) == maxSavedProjections || cache.linkedWeight+cache.documentWeight+weight > maxProjectionWeight {
		last := len(cache.entries) - 1
		cache.documentWeight -= cache.entries[last].weight
		cache.entries = slices.Delete(cache.entries, last, last+1)
	}
	cache.entries = slices.Insert(cache.entries, 0, projectProjection{name, model, weight})
	cache.documentWeight += weight
	return model
}
