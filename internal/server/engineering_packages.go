package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/sysml"
)

type engineeringPackageOption struct {
	projects.EngineeringPackage
	Name string `json:"name"`
}

type engineeringPackageOwner struct {
	ID            string   `json:"id"`
	QualifiedName string   `json:"qualifiedName"`
	Members       []string `json:"members"`
	Packages      []string `json:"packages"`
}

type engineeringPackageSelection struct {
	Concern string `json:"concern"`
	Name    string `json:"name"`
}

type engineeringPackageRequest struct {
	Owner           string                        `json:"owner"`
	Packages        []engineeringPackageSelection `json:"packages"`
	PreviewRevision string                        `json:"previewRevision,omitempty"`
}

type engineeringPackageInsertion struct {
	QualifiedName string `json:"qualifiedName"`
	Source        string `json:"source"`
}

func (s *Server) handleEngineeringPackages(w http.ResponseWriter, r *http.Request) {
	var request engineeringPackageRequest
	if r.Method != http.MethodGet {
		dir, err := s.projectDirectory().Open()
		if err != nil {
			writeError(w, 409, "The project folder could not be opened.", nil)
			return
		}
		readOnly := localFolderReadOnly(dir)
		dir.Close()
		if readOnly {
			writeError(w, 403, "The project is on a read-only mount.", nil)
			return
		}
		body, err := readLimited(r.Body, projects.MethodologySize)
		if err != nil || json.Unmarshal(body, &request) != nil {
			writeError(w, 400, "Invalid engineering package selection.", nil)
			return
		}
	}
	if r.Method == http.MethodPut {
		s.mu.Lock()
		defer s.mu.Unlock()
	} else {
		s.mu.RLock()
		defer s.mu.RUnlock()
	}
	name := r.PathValue("name")
	source, err := s.readFile(name)
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	revision := revisionOf(source)
	if r.Method != http.MethodGet && r.Header.Get("If-Match") != revision {
		writeError(w, 409, "The saved model changed. Reload it before previewing packages.", nil)
		return
	}
	settings, metadata, err := projects.ReadMethodology(s.readProjectFile)
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	if settings.Profile != projects.MethodologyUnrestricted {
		writeError(w, 422, "Engineering package suggestions are available for Unrestricted SysML.", nil)
		return
	}
	files, err := s.nativeSnapshotLocked("", nil)
	if err != nil || files[name] != source {
		writeError(w, 409, "SkyView could not read a consistent project model. Reload and try again.", nil)
		return
	}
	model := sysml.ParseProject(name, source, files)
	owners := engineeringPackageOwners(model)
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		options := []engineeringPackageOption{}
		style := settings.NamingStyle(projects.NamingPackages, "")
		for _, option := range projects.EngineeringPackages() {
			options = append(options, engineeringPackageOption{option, projects.FormatNaming(option.Concern, style)})
		}
		writeJSON(w, 200, map[string]any{"revision": revision, "owners": owners, "packages": options})
		return
	}
	if !slices.ContainsFunc(owners, func(owner engineeringPackageOwner) bool { return owner.ID == request.Owner }) {
		writeError(w, 422, "Select an unambiguous top-level package in this model file.", nil)
		return
	}
	updated, insertions, err := planEngineeringPackages(source, model, settings, request)
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	previewRevision := engineeringPackageRevision(name, request, metadata, updated)
	if r.Method == http.MethodPost {
		writeJSON(w, 200, map[string]any{"previewRevision": previewRevision, "additions": insertions})
		return
	}
	current, err := s.readFile(name)
	_, currentMetadata, metadataErr := projects.ReadMethodology(s.readProjectFile)
	if err != nil || metadataErr != nil || current != source || !bytes.Equal(metadata, currentMetadata) || request.PreviewRevision != previewRevision {
		writeError(w, 409, "The model or package preview changed. Reload and preview it again.", nil)
		return
	}
	if err := s.writeFile(name, updated); err != nil {
		writeError(w, 500, err.Error(), nil)
		return
	}
	writeJSON(w, 200, s.makeFileResponse(name, updated))
}

func engineeringPackageOwners(model *sysml.Model) []engineeringPackageOwner {
	owners := []engineeringPackageOwner{}
	if slices.ContainsFunc(model.Diagnostics, func(d sysml.Diagnostic) bool { return d.Severity == sysml.SeverityError }) {
		return owners
	}
	counts := map[string]int{}
	for _, element := range model.ByID {
		if element.ParentID == model.RootID {
			counts[element.QName]++
		}
	}
	for _, element := range model.Children(model.RootID) {
		if element.Kind != "package" || element.Implicit || !model.Owns(element.ID) || counts[element.QName] != 1 {
			continue
		}
		owner := engineeringPackageOwner{ID: element.ID, QualifiedName: element.QName, Members: []string{}, Packages: []string{}}
		for _, child := range model.Children(element.ID) {
			owner.Members = append(owner.Members, child.Name)
			if child.ShortName != "" && child.ShortName != child.Name {
				owner.Members = append(owner.Members, child.ShortName)
			}
			if child.Kind == "package" {
				owner.Packages = append(owner.Packages, child.Name)
			}
		}
		owners = append(owners, owner)
	}
	return owners
}

func planEngineeringPackages(source string, linked *sysml.Model, settings projects.MethodologySettings, request engineeringPackageRequest) (string, []engineeringPackageInsertion, error) {
	guides := map[string]string{}
	for _, option := range projects.EngineeringPackages() {
		guides[option.Concern] = option.Guide
	}
	if len(request.Packages) == 0 || len(request.Packages) > len(guides) {
		return "", nil, fmt.Errorf("select one or more engineering packages")
	}
	model := sysml.Parse(source)
	seen := map[string]bool{}
	additions := make([]engineeringPackageInsertion, 0, len(request.Packages))
	for _, selection := range request.Packages {
		guide, known := guides[selection.Concern]
		if !known || seen[selection.Concern] {
			return "", nil, fmt.Errorf("select each supported engineering concern once")
		}
		seen[selection.Concern] = true
		if name := selection.Name; strings.TrimSpace(name) != name || name == "" || len(name) > 120 {
			return "", nil, fmt.Errorf("provide a name for every selected package")
		}
		if err := settings.CheckGuidedName(projects.NamingPackages, selection.Name); err != nil {
			return "", nil, err
		}
		updated, after, id, err := sysml.CreateElement(source, model, request.Owner, sysml.ElementDeclaration{
			Kind: "package", Name: selection.Name, Doc: guide,
		})
		if err != nil {
			return "", nil, err
		}
		created := after.Element(id)
		additions = append(additions, engineeringPackageInsertion{
			QualifiedName: created.QName, Source: updated[created.Spans.Decl.Start:created.Spans.Decl.End],
		})
		source, model = updated, after
	}
	if len(source) > maxFileSize {
		return "", nil, fmt.Errorf("the proposed model exceeds the size limit")
	}
	if _, err := sysml.ValidateEdit(linked, source); err != nil {
		return "", nil, err
	}
	return source, additions, nil
}

func engineeringPackageRevision(file string, request engineeringPackageRequest, metadata []byte, source string) string {
	digest := sha256.New()
	// The seal binds the previewed edit to its file, owner, saved settings and selection.
	_ = json.NewEncoder(digest).Encode([]any{file, request.Owner, request.Packages, metadata})
	_, _ = digest.Write([]byte(source))
	return hex.EncodeToString(digest.Sum(nil))
}
