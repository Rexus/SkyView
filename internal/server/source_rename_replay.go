package server

import (
	"net/http"
	"slices"

	"github.com/Rexus/SkyView/internal/standards"
)

const (
	maxRenameReceipts = 8
	maxRenameBytes    = 128 << 20
)

type renameReceipt struct {
	token, file string
	result      string
	newFile     bool
	files       renameFiles
	runner      *standards.Runner
	applied     bool
	edit        bool
	viewFiles   []string
}

func (r renameReceipt) resultFile(reverse bool) string {
	if !reverse && r.result != "" {
		return r.result
	}
	return r.file
}

func (s *Server) rememberRename(plan *sourceRename) *renameReceipt {
	return s.rememberProjectChange(renameReceipt{file: plan.file, files: plan.renameFiles, runner: plan.runner})
}

func (s *Server) rememberProjectChange(receipt renameReceipt) *renameReceipt {
	receipt.token = randomSuffix(24)
	receipt.applied = true
	total := receipt.files.retainedBytes
	keep := 0
	for _, entry := range slices.Backward(s.renameReceipts) {
		total += entry.files.retainedBytes
		if total > maxRenameBytes || keep == maxRenameReceipts-1 {
			break
		}
		keep++
	}
	s.renameReceipts = slices.Clone(s.renameReceipts[len(s.renameReceipts)-keep:])
	s.renameReceipts = append(s.renameReceipts, receipt)
	return &s.renameReceipts[len(s.renameReceipts)-1]
}

func (s *Server) handleReplaySourceRename(w http.ResponseWriter, r *http.Request) {
	s.replayProjectChange(w, r, false)
}

func (s *Server) handleReplayProjectEdit(w http.ResponseWriter, r *http.Request) {
	s.replayProjectChange(w, r, true)
}

func (s *Server) replayProjectChange(w http.ResponseWriter, r *http.Request, edit bool) {
	change := "project rename"
	if edit {
		change = "project edit"
	}
	var request struct {
		Token, Direction string
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if s.example != nil {
		writeError(w, http.StatusForbidden, "This example is read-only. Duplicate it to make changes.", nil)
		return
	}
	reverse := request.Direction == "undo"
	if request.Token == "" || !reverse && request.Direction != "redo" {
		writeError(w, http.StatusBadRequest, "Choose undo or redo for a "+change+".", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	name := r.PathValue("name")
	index := slices.IndexFunc(s.renameReceipts, func(entry renameReceipt) bool {
		return entry.token == request.Token && (entry.file == name || entry.result != "" && entry.result == name) && entry.edit == edit
	})
	if index < 0 {
		writeError(w, http.StatusConflict, "This "+change+" is no longer available to undo or redo.", nil)
		return
	}
	receipt := &s.renameReceipts[index]
	if receipt.runner != nil {
		runner, err := s.projectRunner()
		if err != nil || runner != receipt.runner {
			writeError(w, http.StatusConflict, "The project standards bundle changed after the "+change+".", nil)
			return
		}
	}
	if receipt.applied != reverse {
		writeError(w, http.StatusConflict, "The "+change+" is already in that state.", nil)
		return
	}
	expected := receipt.files.before
	if reverse {
		expected = receipt.files.after
	}
	files, err := s.nativeSnapshotLocked(receipt.file, nil)
	if err != nil || standards.SnapshotHash(files) != expected {
		writeError(w, http.StatusConflict, "Project source changed after the "+change+". Undo the intervening changes first.", nil)
		return
	}
	if receipt.newFile && !reverse {
		if err := s.checkMoveFileDestination(receipt.file, moveFileDestination{File: receipt.result, NewFile: true}, files); err != nil {
			writeError(w, http.StatusConflict, err.Error(), nil)
			return
		}
	}
	if err := s.replaceRenameFiles(receipt.files, reverse); err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	receipt.applied = !reverse
	s.renamePreview = nil
	s.invalidateSourceIndex()
	s.writeRenameResponse(w, receipt, receipt.resultFile(reverse), reverse, files)
}

func (s *Server) writeRenameResponse(w http.ResponseWriter, receipt *renameReceipt, name string, reverse bool, files map[string]string) {
	content := files[name]
	for _, changed := range receipt.files.writes {
		if changed.source == name {
			content = string(changed.after)
			if reverse {
				content = string(changed.before)
			}
			break
		}
	}
	result := s.makeFileResponse(name, content)
	if receipt.edit {
		result.ProjectEditToken = receipt.token
		result.AffectedViewFiles = receipt.viewFiles
		result.MovedElementID = receipt.files.newElementID
		if reverse {
			result.MovedElementID = receipt.files.oldElementID
		}
	} else {
		result.RenameUndoToken = receipt.token
		result.RenamedElementID = receipt.files.newElementID
		if reverse {
			result.RenamedElementID = receipt.files.oldElementID
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}
