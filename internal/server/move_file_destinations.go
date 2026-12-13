package server

import (
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/sysml"
)

type moveFileOwner struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	QualifiedName string `json:"qualifiedName"`
}

type moveFileOption struct {
	File   string          `json:"file"`
	Owners []moveFileOwner `json:"owners"`
}

func (s *Server) handleMoveFileOptions(w http.ResponseWriter, r *http.Request) {
	if !s.requireMoveFileWorkspace(w) {
		return
	}
	name := r.PathValue("name")
	files, err := s.nativeSnapshot(name, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	model, element, err := moveFileElement(name, files, r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	owners := make(map[string][]moveFileOwner)
	for _, element := range model.External {
		if element.Kind == "package" && !element.Implicit && element.Spans.Name.End > element.Spans.Name.Start {
			owners[element.File] = append(owners[element.File], moveFileOwner{element.ID, element.Name, element.QName})
		}
	}
	options := []moveFileOption{}
	for _, candidate := range slices.Sorted(maps.Keys(files)) {
		if candidate == name || !projects.ModelPath(candidate) || !moveFileFolder(path.Dir(candidate)) {
			continue
		}
		choices := append([]moveFileOwner{{Name: "File root"}}, owners[candidate]...)
		options = append(options, moveFileOption{candidate, choices})
	}
	folders := []string{"."}
	err = s.walkProject(func(folder string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || !entry.IsDir() || folder == "." {
			return walkErr
		}
		if !moveFileFolder(folder) {
			return fs.SkipDir
		}
		folders = append(folders, folder)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusConflict, "Could not list the project folders.", nil)
		return
	}
	settings, err := s.authoringNaming()
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	suggestedFolder := path.Dir(name)
	if !slices.Contains(folders, suggestedFolder) {
		suggestedFolder = "."
	}
	suggested, err := s.availableAuthoredFile(suggestedFolder, element.Name, settings.NamingStyle(projects.NamingFiles, "pascal-case"))
	if err != nil {
		writeError(w, 409, err.Error(), nil)
		return
	}
	packageSeed := strings.TrimSuffix(path.Base(suggested), ".sysml") + "-model.sysml"
	parent := model.Element(element.ParentID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"files": options, "folders": folders, "fileName": path.Base(suggested), "suggestedFolder": suggestedFolder,
		"sourceOwner": parent.QName, "suggestedPackage": starterPackage(packageSeed, settings),
	})
}

func moveFileFolder(folder string) bool {
	if folder == "." {
		return true
	}
	if !projects.ModelPath(path.Join(folder, "Model.sysml")) || !visibleProjectPath(folder) {
		return false
	}
	for segment := range strings.SplitSeq(folder, "/") {
		if segment == "bin" || segment == "node_modules" {
			return false
		}
	}
	return true
}

func moveFileElement(name string, files map[string]string, id string) (*sysml.Model, *sysml.Element, error) {
	model := sysml.ParseProject(name, files[name], files)
	element := model.Element(id)
	if element == nil || element.File != name || !sysml.FileMoveEligible(model, id) {
		return nil, nil, fmt.Errorf("Choose a named part or part definition authored in this file.")
	}
	return model, element, nil
}

func (s *Server) checkMoveFileDestination(source string, dest moveFileDestination, files map[string]string) error {
	file := dest.File
	if _, err := s.filePath(file); err != nil || !moveFileFolder(path.Dir(file)) || !visibleProjectPath(file) {
		return fmt.Errorf("Choose a project-relative .sysml filename in an existing project folder.")
	}
	if strings.EqualFold(source, file) {
		return fmt.Errorf("Choose a different destination file.")
	}
	if !dest.NewFile {
		if _, present := files[file]; !present {
			return fmt.Errorf("The selected destination file no longer exists.")
		}
		return nil
	}
	dir, err := s.projectDirectory().OpenDirectory(path.Dir(file))
	if err != nil {
		return fmt.Errorf("The selected model folder no longer exists or cannot be opened.")
	}
	dir.Close()
	return s.projectDirectory().CheckNewPath(file, nil)
}

func (s *Server) checkMoveFileNaming(dest moveFileDestination) error {
	if !dest.NewFile {
		return nil
	}
	settings, err := s.authoringNaming()
	if err != nil {
		return err
	}
	if err := settings.CheckGuidedName(projects.NamingFiles, strings.TrimSuffix(path.Base(dest.File), ".sysml")); err != nil {
		return err
	}
	if name := strings.TrimSpace(dest.Package); name != "" {
		return settings.CheckGuidedName(projects.NamingPackages, name)
	}
	return nil
}
