package server

import (
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/sysml"
)

const (
	maxSavedProjections = 3
	maxProjectionSource = 4 << 20
	maxProjectionWeight = 24 << 20
)

type projectProjection struct {
	name   string
	model  *sysml.Model
	weight int
}

type projectProjections struct {
	snapshot [32]byte
	entries  []projectProjection
	weight   int
}

// The caller holds the project lock. Only the active source is replaced by a
// draft. The native checker remains the authority for the complete snapshot.
func (s *Server) projectModel(name, content string) *sysml.Model {
	if !s.recursive {
		return sysml.Parse(content)
	}
	files, err := s.nativeSnapshotLocked("", nil)
	if err != nil {
		s.projections = projectProjections{}
		model := sysml.Parse(content)
		model.Diagnostics = append(model.Diagnostics, sysml.Diagnostic{
			Severity: sysml.SeverityWarning, Line: 1, Column: 1,
			Message: "Could not load sibling project models: " + err.Error(),
		})
		return model
	}
	saved, present := files[name]
	if !present || saved != content || !strings.HasSuffix(name, ".sysml") {
		return sysml.ParseProject(name, content, files)
	}
	sourceBytes := 0
	for _, source := range files {
		sourceBytes += len(source)
	}
	if sourceBytes > maxProjectionSource {
		s.projections = projectProjections{}
		return sysml.ParseProject(name, content, files)
	}
	snapshot := sourceIndexSnapshot(files)
	if s.projections.snapshot != snapshot {
		s.projections = projectProjections{snapshot: snapshot}
	}
	cache := &s.projections
	for i, entry := range cache.entries {
		if entry.name == name {
			// The first entry is the most recently used.
			copy(cache.entries[1:i+1], cache.entries[:i])
			cache.entries[0] = entry
			return entry.model
		}
	}
	model := sysml.ParseProject(name, content, files)
	// Each model owns a linked set of declarations. Charge the source buffers
	// and an estimate for the projection to keep this cache bounded on dense
	// models as well as on projects with large source files.
	weight := sourceBytes + 1024*(len(model.Elements)+len(model.External)+len(model.Occurrences)) +
		64*len(model.References) + 256*(len(model.Diagnostics)+len(model.Unsupported))
	if weight > maxProjectionWeight {
		return model
	}
	for len(cache.entries) == maxSavedProjections || cache.weight+weight > maxProjectionWeight {
		last := len(cache.entries) - 1
		cache.weight -= cache.entries[last].weight
		cache.entries = slices.Delete(cache.entries, last, last+1)
	}
	cache.entries = slices.Insert(cache.entries, 0, projectProjection{name, model, weight})
	cache.weight += weight
	return model
}
