package server

import (
	"fmt"
	"net/http"
	"time"
)

// The same handlers serve legacy files and project-scoped files. Project identity
// is resolved once per request; each project retains one shared write lock.
func (s *Server) registerFileRoutes(mux *http.ServeMux) {
	routes := []struct {
		method, path string
		handle       func(*Server, http.ResponseWriter, *http.Request)
	}{
		{"GET", "/standards", (*Server).handleStandardsIdentity},
		{"PUT", "/standards", (*Server).handleSelectStandards},
		{"GET", "/standards/libraries", (*Server).handleLibraryCatalog},
		{"GET", "/standards/library", (*Server).handleReadLibrarySource},
		{"GET", "/standards/library-index", (*Server).handleLibrarySourceIndex},
		{"GET", "/files", (*Server).handleListFiles},
		{"GET", "/files/new-options", (*Server).handleNewFileOptions},
		{"GET", "/source-index/inventory", (*Server).handleSourceIndexInventory},
		{"POST", "/source-index/retry", (*Server).handleRetrySourceIndex},
		{"POST", "/files", (*Server).handleCreateFile},
		{"GET", "/files/{name}", (*Server).handleGetFile},
		{"PUT", "/files/{name}", (*Server).handleSaveFile},
		{"DELETE", "/files/{name}", (*Server).handleDeleteFile},
		{"GET", "/files/{name}/download", (*Server).handleDownloadFile},
		{"POST", "/files/{name}/validate", (*Server).handleValidate},
		{"POST", "/files/{name}/validate-native", (*Server).handleValidateNative},
		{"POST", "/files/{name}/calculate", (*Server).handleEvaluateCalculation},
		{"POST", "/files/{name}/source-index", (*Server).handleSourceIndex},
		{"POST", "/files/{name}/rename-preview", (*Server).handleSourceRenamePreview},
		{"POST", "/files/{name}/rename", (*Server).handleApplySourceRename},
		{"POST", "/files/{name}/rename-replay", (*Server).handleReplaySourceRename},
		{"POST", "/files/{name}/project-edit/replay", (*Server).handleReplayProjectEdit},
		{"GET", "/files/{name}/readonly-source", (*Server).handleReadProjectSource},
		{"GET", "/files/{name}/engineering-packages", (*Server).handleEngineeringPackages},
		{"POST", "/files/{name}/engineering-packages", (*Server).handleEngineeringPackages},
		{"PUT", "/files/{name}/engineering-packages", (*Server).handleEngineeringPackages},
		{"POST", "/files/{name}/element", (*Server).handleAddElement},
		{"POST", "/files/{name}/element-name", (*Server).handleElementName},
		{"PATCH", "/files/{name}/element", (*Server).handlePatchElement},
		{"PATCH", "/files/{name}/part-owner", (*Server).handleMovePart},
		{"GET", "/files/{name}/move-file-options", (*Server).handleMoveFileOptions},
		{"POST", "/files/{name}/move-file-preview", (*Server).handleMoveFilePreview},
		{"POST", "/files/{name}/move-file-apply", (*Server).handleMoveFileApply},
		{"GET", "/files/{name}/element/delete-impact", (*Server).handleElementDeletionImpact},
		{"DELETE", "/files/{name}/element", (*Server).handleDeleteElement},
		{"POST", "/files/{name}/connection", (*Server).handleAddConnection},
		{"POST", "/files/{name}/relationship", (*Server).handleAddRelationship},
		{"PATCH", "/files/{name}/relationship", (*Server).handleRetargetRelationship},
		{"POST", "/files/{name}/satisfy", (*Server).handleAddSatisfy},
		{"GET", "/files/{name}/flow-endpoints", (*Server).handleFlowEndpoints},
		{"GET", "/files/{name}/diagram/nodes", (*Server).handleDiagramNodes},
		{"GET", "/files/{name}/diagram/action-flow", (*Server).handleActionFlow},
		{"POST", "/files/{name}/diagram/action-flow", (*Server).handleActionFlow},
		{"GET", "/files/{name}/layout", (*Server).handleGetLayout},
		{"PUT", "/files/{name}/layout", (*Server).handlePutLayout},
		{"PATCH", "/files/{name}/layout", (*Server).handlePatchLayoutArrangement},
		{"GET", "/files/{name}/history", (*Server).handleHistory},
		{"POST", "/files/{name}/restore", (*Server).handleRestore},
		{"GET", "/files/{name}/views", (*Server).handleViews},
		{"GET", "/files/{name}/view-coverage", (*Server).handleViewCoverage},
		{"GET", "/files/{name}/view-members", (*Server).handleViewMembers},
		{"PUT", "/files/{name}/views", (*Server).handlePutViews},
		{"GET", "/files/{name}/view-draft", (*Server).handleViewDraft},
		{"PUT", "/files/{name}/view-draft", (*Server).handleViewDraft},
		{"DELETE", "/files/{name}/view-draft", (*Server).handleViewDraft},
		{"POST", "/files/{name}/views/preview", (*Server).handlePreviewView},
		{"GET", "/files/{name}/views/{view}", (*Server).handleViewSVG},
	}
	for _, route := range routes {
		mux.HandleFunc(route.method+" /api"+route.path, func(w http.ResponseWriter, r *http.Request) { route.handle(s, w, r) })
		mux.HandleFunc(route.method+" /api/projects/{project}"+route.path, func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			project, _, err := s.project(r.PathValue("project"))
			if route.method == http.MethodGet && route.path == "/files" {
				w.Header().Add("Server-Timing", fmt.Sprintf("catalog;dur=%.6f", time.Since(started).Seconds()*1000))
			}
			if err != nil {
				writeError(w, 404, err.Error(), nil)
				return
			}
			if project.example != nil && route.method != "GET" && !exampleReadOperation(route.path) {
				writeError(w, 403, "This example is read-only. Duplicate it to make changes.", nil)
				return
			}
			route.handle(project, w, r)
		})
	}
}
