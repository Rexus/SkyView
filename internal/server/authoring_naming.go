package server

import (
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/sysml"
)

func (s *Server) authoringNaming() (projects.MethodologySettings, error) {
	settings, _, err := projects.ReadMethodology(s.readProjectFile)
	if err != nil {
		return settings, fmt.Errorf("could not read project naming settings: %w", err)
	}
	return settings, nil
}

func (s *Server) checkAuthoringName(category, name string) error {
	settings, err := s.authoringNaming()
	if err != nil {
		return err
	}
	return settings.CheckGuidedName(category, name)
}

func declarationNamingCategory(kind string, isDef bool) string {
	if strings.TrimSpace(kind) == "package" {
		return projects.NamingPackages
	}
	if isDef {
		return projects.NamingDefinitions
	}
	return projects.NamingUsages
}

func declarationNameStyle(settings projects.MethodologySettings) func(string, bool, string) string {
	return func(kind string, isDef bool, name string) string {
		style := settings.NamingStyle(declarationNamingCategory(kind, isDef), "preserve")
		return projects.FormatNaming(name, style)
	}
}

func starterPackage(file string, settings projects.MethodologySettings) string {
	stem := strings.TrimSuffix(path.Base(file), ".sysml")
	style := settings.NamingStyle(projects.NamingPackages, "pascal-case")
	if style == "preserve" && !sysml.ValidBasicName(stem) {
		// A portable filename can contain punctuation that guided SysML names cannot.
		style = "pascal-case"
	}
	name := projects.FormatNaming(stem, style)
	if !sysml.ValidBasicName(name) {
		name = projects.FormatNaming("Model "+stem, style)
	}
	if !sysml.ValidBasicName(name) {
		name = projects.FormatNaming("Model", style)
	}
	return name
}

func (s *Server) handleNewFileOptions(w http.ResponseWriter, r *http.Request) {
	if s.example != nil {
		writeError(w, 403, "This example is read-only. Duplicate it to make changes.", nil)
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	settings, err := s.authoringNaming()
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	folder, seed := ".", settings.RootPackage
	source := r.URL.Query().Get("file")
	if source != "" {
		if _, err := s.filePath(source); err != nil {
			writeError(w, 400, err.Error(), nil)
			return
		}
		if content, err := s.readFile(source); err == nil {
			folder = path.Dir(source)
			model := sysml.Parse(content)
			if element := model.Element(r.URL.Query().Get("id")); element != nil && element.Kind != "root" && element.Name != "" {
				seed = element.Name
			} else {
				for _, element := range model.Elements {
					if element.Kind == "package" && element.ParentID == model.RootID && element.Name != "" {
						seed = element.Name
						break
					}
				}
			}
		}
	}
	fallbackStyle := "pascal-case"
	if seed == "" {
		seed, fallbackStyle = "new-model", "kebab-case"
	}
	file, err := s.availableAuthoredFile(folder, seed, settings.NamingStyle(projects.NamingFiles, fallbackStyle))
	if err != nil {
		writeError(w, 409, err.Error(), nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"suggestedFile": file, "suggestedPackage": starterPackage(file, settings)})
}

// Suggestions only target an existing project directory. Publication repeats
// path checks and never assumes that the suggestion reserved the name.
func (s *Server) availableAuthoredFile(folder, seed, style string) (string, error) {
	stem := authoredFileStem(seed, style)
	root, err := s.projectDirectory().OpenDirectory(folder)
	if err != nil {
		return "", fmt.Errorf("could not open the model folder: %w", err)
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return "", fmt.Errorf("could not read the model folder: %w", err)
	}
	occupied := make(map[string]bool, len(entries))
	for _, entry := range entries {
		occupied[strings.ToLower(entry.Name())] = true
	}
	for n := 1; n <= len(entries)+1; n++ {
		candidate := stem
		if n > 1 {
			candidate += strconv.Itoa(n)
		}
		file := candidate + ".sysml"
		if !occupied[strings.ToLower(file)] {
			return path.Join(folder, file), nil
		}
	}
	return "", fmt.Errorf("could not suggest an unused model filename")
}

func authoredFileStem(seed, style string) string {
	stem := projects.FormatNaming(seed, style)
	if strings.ContainsFunc(stem, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
	}) {
		stem = projects.FormatNaming(seed, "pascal-case")
	}
	stem = strings.TrimRight(stem[:min(len(stem), 100)], "-_")
	if !projects.ModelPath(stem + ".sysml") {
		stem = projects.FormatNaming("Model-"+stem, style)
		if !projects.ModelPath(stem + ".sysml") {
			stem = projects.FormatNaming("Model", style)
		}
	}
	return stem
}
