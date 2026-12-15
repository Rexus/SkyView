package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/Rexus/SkyView/architecture"
	"github.com/Rexus/SkyView/examples"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/views"
)

type localProject struct {
	root   string
	info   projects.Info
	folder *projects.Directory
}

func (s *Server) ConfigureProject(name, root string) error {
	if !projects.ValidID(name) || len(name) > 84 {
		return fmt.Errorf("local project name must use 1–84 letters, digits, dashes or underscores")
	}
	root, err := projects.ExpandHomePath(root)
	if err != nil {
		return err
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("local project must be a directory")
	}
	id := "local-" + name
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if _, exists := s.localProjects[id]; exists {
		return fmt.Errorf("duplicate local project name")
	}
	s.localProjects[id] = localProject{root: absolute, info: localProjectInfo(id, name, "", "local")}
	return nil
}

// ConfigureSelfModel opens a pinned checkout directory. The caller owns root's lifetime.
func (s *Server) ConfigureSelfModel(root *os.Root) error {
	folder := projects.Directory{Path: root.Name(), Root: root, Child: "."}
	raw, err := folder.ReadFile(projects.ManifestName, 16<<10)
	if err != nil {
		return fmt.Errorf("read architecture project manifest: %w", err)
	}
	var manifest projects.Manifest
	if json.Unmarshal(raw, &manifest) != nil || manifest.Version != 1 || manifest.Origin.Example != architecture.ExampleID ||
		manifest.DefaultView == nil || !projects.ModelPath(manifest.DefaultView.File) {
		return fmt.Errorf("invalid SkyView architecture project manifest")
	}
	if _, err := folder.ReadFile(manifest.DefaultView.File, maxFileSize); err != nil {
		return fmt.Errorf("open architecture entry model: %w", err)
	}
	id := architecture.CheckoutProjectID
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if _, exists := s.localProjects[id]; exists {
		return fmt.Errorf("duplicate local architecture project")
	}
	if s.localStateRoot == nil {
		s.localStateRoot, err = os.OpenRoot(s.workspace)
		if err != nil {
			return fmt.Errorf("open self-model workspace: %w", err)
		}
	}
	state := s.localProjectState(id)
	if err := state.Root.MkdirAll(state.Child, 0o700); err != nil {
		return fmt.Errorf("prepare self-model workspace state: %w", err)
	}
	info := localProjectInfo(id, "SkyView architecture (checkout)", "", "local")
	info.DefaultView = manifest.DefaultView
	s.localProjects[id] = localProject{root: folder.Path, info: info, folder: &folder}
	s.selfModel = true
	return nil
}

func (s *Server) projectRoot() string { return filepath.Join(s.workspace, "projects") }
func (s *Server) project(id string) (*Server, projects.Info, error) {
	if id == "workspace" {
		return s, projects.Info{ID: id, Manifest: projects.Manifest{Version: 1, Name: "Workspace files", Origin: projects.Origin{Kind: "legacy"}}}, nil
	}
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	root := ""
	var info projects.Info
	var err error
	var folder *projects.Directory
	var gitState *projects.Directory
	if local, ok := s.localProjects[id]; ok {
		root, info = local.root, local.info
		folder = local.folder
	} else if example, ok := bundledProject(id); ok {
		child := s.projectServers[id]
		if child == nil {
			content, openErr := examples.Open(example.Origin.Example)
			if openErr != nil {
				return nil, example, openErr
			}
			child = &Server{example: content, exampleOwner: s, exampleID: id, defaultView: example.DefaultView, recursive: true,
				native: s.native, standardProfiles: s.standardProfiles, indexContext: s.indexContext, indexWatcher: s.indexWatcher,
				indexWake: s.indexWake, indexPriority: s.indexPriority}
			s.projectServers[id] = child
			s.wakeSourceIndex()
		}
		return child, example, nil
	} else {
		info, err = projects.Read(s.projectRoot(), id)
		if err != nil {
			return nil, info, fmt.Errorf("project not found: %s", id)
		}
		root = filepath.Join(s.projectRoot(), id)
		if info.Origin.Kind == gitCloneOrigin {
			model, openErr := managedGitProject(root, info.Origin.Directory)
			if openErr != nil {
				return nil, info, openErr
			}
			gitState = &projects.Directory{Path: root}
			root = model.Path
		}
	}
	child := s.projectServers[id]
	if child == nil {
		child = &Server{workspace: root, recursive: true, native: s.native, standardProfiles: s.standardProfiles,
			indexContext: s.indexContext, indexWatcher: s.indexWatcher, indexWake: s.indexWake, indexPriority: s.indexPriority,
			localFolder: folder, defaultView: info.DefaultView}
		if folder != nil {
			child.localState = s.localProjectState(id)
		} else if gitState != nil {
			child.localState = gitState
		}
		s.projectServers[id] = child
	}
	return child, info, nil
}
func (s *Server) registerProjectRoutes(mux *http.ServeMux, standalone bool) {
	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		s.handleProjects(w, r, standalone && localRequest(r) && gitAvailable())
	})
	if standalone {
		s.registerGitRoutes(mux)
	}
	mux.HandleFunc("POST /api/workspaces", s.handleWorkspaceSettings)
	mux.HandleFunc("PATCH /api/workspaces/{workspace}", s.handleWorkspaceSettings)
	mux.HandleFunc("DELETE /api/workspaces/{workspace}", s.handleRemoveWorkspace)
	mux.HandleFunc("PATCH /api/projects/{project}", s.handleProjectSettings)
	mux.HandleFunc("DELETE /api/projects/{project}", s.handleRemoveProject)
	mux.HandleFunc("PATCH /api/projects/{project}/workspace", s.handleMoveProject)
	mux.HandleFunc("POST /api/projects", s.handleCreateProject)
	mux.HandleFunc("GET /api/project-templates", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"templates": projects.EngineeringTemplates()})
	})
	mux.HandleFunc("POST /api/project-templates/preview", s.handleEngineeringTemplatePreview)
	mux.HandleFunc("GET /api/projects/{project}/methodology", s.handleProjectMethodology)
	mux.HandleFunc("PUT /api/projects/{project}/methodology", s.handleProjectMethodology)
	mux.HandleFunc("GET /api/projects/{project}/engineering-overview", s.handleEngineeringOverview)
	mux.HandleFunc("POST /api/projects/upload", s.handleUploadProject)
	mux.HandleFunc("POST /api/projects/git", s.handleGitProject)
	mux.HandleFunc("GET /api/local-folders", s.handleLocalFolders)
	mux.HandleFunc("POST /api/projects/local", s.handleOpenLocalFolder)
	mux.HandleFunc("GET /api/projects/{project}/export", s.handleExportProject)
	mux.HandleFunc("GET /api/projects/{project}/tree", s.handleProjectTree)
	mux.HandleFunc("GET /api/projects/{project}/artifact", s.handleProjectArtifact)
	for _, method := range []string{"GET", "PUT"} {
		mux.HandleFunc(method+" /api/projects/{project}/palette", func(w http.ResponseWriter, r *http.Request) {
			project, _, err := s.project(r.PathValue("project"))
			if err != nil {
				writeError(w, 404, err.Error(), nil)
				return
			}
			if project.example != nil && r.Method != http.MethodGet {
				writeError(w, 403, "This example is read-only. Duplicate it to make changes.", nil)
				return
			}
			project.handlePalette(w, r)
		})
	}
	mux.HandleFunc("GET /api/examples", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"examples": examples.List()})
	})
}
func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request, gitActions bool) {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	list, err := projects.List(s.projectRoot())
	if err != nil {
		writeError(w, 500, err.Error(), nil)
		return
	}
	for _, id := range slices.Sorted(maps.Keys(s.localProjects)) {
		list = append(list, s.localProjects[id].info)
	}
	list = append(list, projects.Info{ID: "workspace", Manifest: projects.Manifest{Version: 1, Name: "Workspace files", Origin: projects.Origin{Kind: "legacy"}}})
	list = append(list, bundledProjects()...)
	workspaces, err := s.listWorkspaces()
	if err != nil {
		writeError(w, 500, err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"projects": list, "workspaces": workspaces, "localFolders": s.localApprovals || len(s.localRoots) > 0, "gitActions": gitActions})
}
func (s *Server) publishProject(w http.ResponseWriter, manifest projects.Manifest, files map[string][]byte) {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if !s.checkWorkspace(w, manifest.WorkspaceID) {
		return
	}
	raw, exists := files[views.PaletteName]
	if !exists {
		raw, exists = files[views.LegacyPaletteName]
	}
	if exists {
		if _, err := views.ParsePalette(raw); err != nil {
			writeError(w, 400, err.Error(), nil)
			return
		}
	}
	info, err := projects.Create(s.projectRoot(), manifest, files)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	writeJSON(w, 201, info)
	s.wakeSourceIndex()
}
const requirementsPracticeModel = `package System {
    doc /* A room ventilation system supplies fresh air to an occupied room. */

    part def RoomVentilation {
        doc /* The ventilation equipment includes a fan. The room and its occupants
               are outside that equipment boundary. */
        part fan;
    }

    part roomVentilation : RoomVentilation;
}
`

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name               string `json:"name"`
		Example            string `json:"example"`
		Template           string `json:"template"`
		Practice           string `json:"practice"`
		RootPackage        string `json:"rootPackage"`
		RepositoryTemplate bool   `json:"repositoryTemplate"`
		WorkspaceID        string `json:"workspaceId"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	if (request.Practice != "" && (request.Example != "" || request.Template != "" || request.RepositoryTemplate)) ||
		(request.Example != "" && (request.Template != "" || request.RepositoryTemplate)) ||
		(request.Template == "" && !request.RepositoryTemplate && request.RootPackage != "") {
		writeError(w, 400, "Choose one starting point and set a root package only for an engineering template or repository setup.", nil)
		return
	}
	files := map[string][]byte{"System.sysml": []byte(starterModel("System.sysml"))}
	manifest := projects.Manifest{Name: request.Name, WorkspaceID: request.WorkspaceID, Origin: projects.Origin{Kind: "new"}}
	if request.Practice != "" {
		if request.Practice != "requirements" {
			writeError(w, 400, "practice checkpoint not found", nil)
			return
		}
		files["System.sysml"] = []byte(requirementsPracticeModel)
	} else if request.Template != "" || request.RepositoryTemplate {
		var err error
		files, manifest.DefaultView, err = planEngineeringProject(request.Template, request.RootPackage, request.RepositoryTemplate)
		if err != nil {
			writeError(w, 422, err.Error(), nil)
			return
		}
	} else if request.Example != "" {
		example, ok := bundledProject("example-" + request.Example)
		if !ok {
			writeError(w, 400, "example not found", nil)
			return
		}
		var err error
		files, err = examples.Files(request.Example)
		if err != nil {
			writeError(w, 400, err.Error(), nil)
			return
		}
		manifest.Origin = example.Origin
		manifest.DefaultView = example.DefaultView
	}
	s.publishProject(w, manifest, files)
}
func (s *Server) handleUploadProject(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, projects.MaxArchive+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeError(w, 400, "upload a ZIP archive up to 64 MiB", nil)
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, 400, "ZIP file is required", nil)
		return
	}
	defer file.Close()
	data, err := readLimited(file, projects.MaxArchive)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	files, err := projects.Unpack(data, r.FormValue("directory"))
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	manifest := projects.Manifest{Name: r.FormValue("name"), WorkspaceID: r.FormValue("workspaceId"), Origin: projects.Origin{Kind: "upload", Directory: r.FormValue("directory")}}
	raw, exists := files[projects.ManifestName]
	if !exists {
		raw, exists = files[projects.LegacyManifestName]
	}
	if exists {
		var previous projects.Manifest
		if len(raw) > 16<<10 || json.Unmarshal(raw, &previous) != nil || previous.Version != 1 {
			writeError(w, 400, "invalid project manifest", nil)
			return
		}
		if manifest.Name == "" {
			manifest.Name = previous.Name
		}
		// Provenance travels as data only; it never grants paths or credentials.
		manifest.Origin = previous.Origin
		if manifest.Origin.Kind == gitCloneOrigin {
			manifest.Origin.Kind = "git"
		}
		manifest.DefaultView = previous.DefaultView
	}
	s.publishProject(w, manifest, files)
}
func (s *Server) handleGitProject(w http.ResponseWriter, r *http.Request) {
	var request struct {
		projects.GitRequest
		WorkspaceID string `json:"workspaceId"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	s.catalogMu.Lock()
	validWorkspace := s.checkWorkspace(w, request.WorkspaceID)
	s.catalogMu.Unlock()
	if !validWorkspace {
		return
	}
	files, origin, err := projects.FetchSnapshot(r.Context(), projects.SnapshotClient(), request.GitRequest)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	s.publishProject(w, projects.Manifest{Name: request.Name, Origin: origin, WorkspaceID: request.WorkspaceID}, files)
}
func (s *Server) handleExportProject(w http.ResponseWriter, r *http.Request) {
	project, info, err := s.project(r.PathValue("project"))
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	project.mu.Lock()
	defer project.mu.Unlock()
	var data []byte
	if project.example != nil {
		var files map[string][]byte
		files, err = examples.Files(info.Origin.Example)
		if err == nil {
			manifest := info.Manifest
			manifest.WorkspaceID = ""
			files[projects.ManifestName], err = json.MarshalIndent(manifest, "", "  ")
			if err == nil {
				data, err = projects.Pack(files)
			}
		}
	} else {
		if info.Origin.Kind == gitCloneOrigin {
			info.Origin.Kind = "git"
		}
		data, err = project.projectDirectory().Export(info, project.recursive)
	}
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.zip"`, info.ID))
	w.Write(data)
}
