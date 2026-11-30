package server

import "github.com/Rexus/SkyView/internal/sysml"

type projectProjection struct {
	snapshot [32]byte
	name     string
	model    *sysml.Model
}

// The caller holds the project lock. Only the active source is replaced by a
// draft. The native checker remains the authority for the complete snapshot.
func (s *Server) projectModel(name, content string) *sysml.Model {
	if !s.recursive {
		return sysml.Parse(content)
	}
	files, err := s.nativeSnapshotLocked("", nil)
	if err != nil {
		model := sysml.Parse(content)
		model.Diagnostics = append(model.Diagnostics, sysml.Diagnostic{
			Severity: sysml.SeverityWarning, Line: 1, Column: 1,
			Message: "Could not load sibling project models: " + err.Error(),
		})
		return model
	}
	if files[name] != content {
		return sysml.ParseProject(name, content, files)
	}
	snapshot := sourceIndexSnapshot(files)
	if saved := s.projection; saved.name == name && saved.snapshot == snapshot && saved.model != nil {
		return saved.model
	}
	model := sysml.ParseProject(name, content, files)
	s.projection = projectProjection{snapshot: snapshot, name: name, model: model}
	return model
}
