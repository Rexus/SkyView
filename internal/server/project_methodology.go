package server

import (
	"maps"
	"net/http"
	"slices"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/repository"
)

func planEngineeringProject(template, rootPackage string, repositoryTemplate bool) (map[string][]byte, *projects.DefaultView, error) {
	if repositoryTemplate {
		if template == "" {
			template = "blank"
		}
		return repository.NewProject(template, rootPackage)
	}
	return projects.PlanEngineeringProject(template, rootPackage)
}

func (s *Server) handleEngineeringTemplatePreview(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Template           string `json:"template"`
		RootPackage        string `json:"rootPackage"`
		RepositoryTemplate bool   `json:"repositoryTemplate"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	files, defaultView, err := planEngineeringProject(request.Template, request.RootPackage, request.RepositoryTemplate)
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{
		"files": slices.Sorted(maps.Keys(files)), "defaultView": defaultView,
		"profile": projects.DefaultMethodology().Profile,
	})
}

func (s *Server) writeProjectMethodology(w http.ResponseWriter, settings projects.MethodologySettings, revision string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{
		"settings": settings, "revision": revision,
		"profileAvailable":   settings.Profile == projects.DefaultMethodology().Profile,
		"realizationLibrary": repository.InspectRealizationLibrary(settings, s.readProjectFile),
	})
}

func (s *Server) handleProjectMethodology(w http.ResponseWriter, r *http.Request) {
	project, info, err := s.project(r.PathValue("project"))
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	if r.Method == http.MethodGet {
		project.mu.Lock()
		settings, data, err := projects.ReadMethodology(project.readProjectFile)
		project.mu.Unlock()
		if err != nil {
			writeError(w, 422, err.Error(), nil)
			return
		}
		project.writeProjectMethodology(w, settings, methodologyRevision(data))
		return
	}
	if info.ReadOnly || project.example != nil {
		writeError(w, 403, "This project is read-only.", nil)
		return
	}
	body, err := readLimited(r.Body, projects.MethodologySize)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	settings, err := projects.ParseMethodology(body)
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	if settings.Profile != projects.DefaultMethodology().Profile {
		writeError(w, 422, "This methodology profile is not available on this SkyView installation.", nil)
		return
	}
	content, err := settings.Encode()
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	project.mu.Lock()
	defer project.mu.Unlock()
	_, current, err := projects.ReadMethodology(project.readProjectFile)
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	if methodologyRevision(current) != r.Header.Get("If-Match") {
		writeError(w, 409, "Project methodology changed. Reload before saving.", nil)
		return
	}
	if err := project.projectDirectory().WriteFile(projects.MethodologyFile, content, 0o644, 0o755); err != nil {
		writeError(w, 500, err.Error(), nil)
		return
	}
	project.writeProjectMethodology(w, settings, methodologyRevision(content))
}

func methodologyRevision(data []byte) string {
	if data == nil {
		return "default"
	}
	return revisionOf(string(data))
}
