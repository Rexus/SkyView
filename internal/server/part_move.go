package server

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
)

func (s *Server) handleMovePart(w http.ResponseWriter, r *http.Request) {
	if s.example != nil {
		writeError(w, http.StatusForbidden, "This example is read-only. Duplicate it to make changes.", nil)
		return
	}
	var request struct {
		ID       string `json:"id"`
		ParentID string `json:"parentId"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	name := r.PathValue("name")
	files, err := s.nativeSnapshot(name, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if source, ok := files[name]; !ok || r.Header.Get("If-Match") != revisionOf(source) {
		writeError(w, http.StatusConflict, "The saved source changed. Reopen it before moving the part.", nil)
		return
	}
	// Legacy flat workspaces present unqualified local IDs. The full native
	// project still participates in validation and reference preservation.
	model := sysml.Parse(files[name])
	if s.recursive {
		model = sysml.ParseProject(name, files[name], files)
	}
	move, err := sysml.PlanPartMove(files[name], model, request.ID, request.ParentID)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	source, err := sysml.ApplyEdits(files[name], move.Edits)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	runner, err := s.projectRunner()
	if err != nil {
		writeRenameCheckError(w, err)
		return
	}
	// Leave time to send a retry response before the server's write deadline.
	// Completed native stages remain available for the next exact attempt.
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	checkError := func(err error) {
		if r.Context().Err() != nil {
			return
		}
		if ctx.Err() == context.DeadlineExceeded {
			err = standards.ErrBusy
		}
		writeRenameCheckError(w, err)
	}
	original, err := s.renameSourceIndex(ctx, runner, files, name)
	if err != nil {
		checkError(err)
		return
	}
	before, err := indexPartMove(files, original)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	part := model.Element(request.ID)
	nativePart := before.sites[partMoveAnchor{name, part.Spans.Name, true}]
	if nativePart == 0 || before.symbols[nativePart].Kind != "PartUsage" {
		writeError(w, http.StatusUnprocessableEntity, "The native checker could not identify the selected part usage.", nil)
		return
	}
	oldOwner, oldOK := before.owner(name, model.Element(part.ParentID))
	destination, destinationOK := before.owner(name, model.Element(request.ParentID))
	if !oldOK || !destinationOK || !before.partBelongsTo(nativePart, oldOwner) {
		writeError(w, http.StatusUnprocessableEntity, "The native checker could not confirm the original part owner and the destination.", nil)
		return
	}
	candidate := maps.Clone(files)
	candidate[name] = source
	positions := partMovePositions{file: name, move: move}
	checked, err := s.checkNativeEditSource(ctx, runner, candidate, name)
	if err != nil {
		checkError(err)
		return
	}
	after, err := indexPartMove(candidate, checked.Index)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	positions.rewrites = positions.planRewrites(files, before, after)
	if len(positions.rewrites) != 0 {
		for file, rewrites := range positions.rewrites {
			edits := make([]sysml.Edit, 0, len(rewrites))
			for _, rewrite := range rewrites {
				edits = append(edits, rewrite.edit)
			}
			candidate[file], err = sysml.ApplyEdits(candidate[file], edits)
			if err != nil {
				writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
				return
			}
		}
		checked, err = s.checkNativeEditSource(ctx, runner, candidate, name)
		if err != nil {
			checkError(err)
			return
		}
		after, err = indexPartMove(candidate, checked.Index)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
			return
		}
	}
	if err := positions.verify(before, after, nativePart, destination); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	if checked.Status != "passed" {
		baseline, err := s.checkNativeEditSource(ctx, runner, files, name)
		if err != nil {
			checkError(err)
			return
		}
		if added := positions.newErrors(files, candidate, baseline.Diagnostics, checked.Diagnostics); len(added) != 0 {
			writeError(w, http.StatusUnprocessableEntity, "Moving the part would introduce native validation errors.", added)
			return
		}
	}
	moved, err := s.movedPartID(name, candidate, part, request.ParentID, positions)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		checkError(err)
		return
	}
	plan := &projectEdit{
		file:   name,
		source: files,
		runner: runner,
		changes: renameFiles{
			before:       standards.SnapshotHash(files),
			after:        standards.SnapshotHash(candidate),
			oldElementID: request.ID,
			newElementID: moved,
		},
	}
	if err := s.prepareMovedPartLayouts(plan, candidate, positions.offset); err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if files[file] == candidate[file] {
			continue
		}
		path, err := s.filePath(file)
		if err == nil {
			err = plan.changes.addWrite(renameWrite{path: path, source: file, before: []byte(files[file]), after: []byte(candidate[file])})
		}
		if err != nil {
			writeError(w, http.StatusConflict, err.Error(), nil)
			return
		}
	}
	if err := ctx.Err(); err != nil {
		checkError(err)
		return
	}
	if err := s.applyProjectEdit(w, plan); err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
	}
}

type nativeEditValidation struct {
	Status      string
	Diagnostics []standards.Diagnostic
	Index       standards.SourceIndex
}

func (s *Server) checkNativeEditSource(ctx context.Context, runner *standards.Runner, files map[string]string, file string) (nativeEditValidation, error) {
	key := sourceIndexKey{project: s, runner: runner, file: file, snapshot: sourceIndexSnapshot(files), nativeEdit: true}
	var checked nativeEditValidation
	// A later validation can run into a background indexing job. Keep completed
	// native checks so Retry-After resumes on the same exact source snapshots.
	if payload := editorIndexes.lookup(key); payload != nil && json.Unmarshal(payload, &checked) == nil {
		identity := runner.Identity()
		if identity.State != "verified" {
			return nativeEditValidation{}, fmt.Errorf("Could not verify the native checker: %s", identity.Error)
		}
		return checked, nil
	}
	result, index, err := runner.CheckSource(ctx, files, file)
	if err != nil {
		return nativeEditValidation{}, err
	}
	checked = nativeEditValidation{Status: result.Status, Diagnostics: result.Diagnostics, Index: index}
	if !index.ReferencesIncomplete {
		if payload, err := json.Marshal(checked); err == nil {
			editorIndexes.remember(key, payload, false)
		}
	}
	return checked, nil
}

func (s *Server) movedPartID(file string, candidate map[string]string, part *sysml.Element, ownerID string, positions partMovePositions) (string, error) {
	model := sysml.Parse(candidate[file])
	if s.recursive {
		model = sysml.ParseProject(file, candidate[file], candidate)
	}
	anchor, ok := positions.offset(file, part.Spans.Name.Start)
	if ok {
		for _, element := range model.Elements {
			if element.Kind == "part" && !element.IsDef && !element.Implicit && element.ParentID == ownerID &&
				element.Spans.Name.Start == anchor && element.Name == part.Name {
				return element.ID, nil
			}
		}
	}
	return "", fmt.Errorf("The moved part could not be located inside the selected owner.")
}

// Keep pre-existing native errors anchored to their original source when
// deciding whether the move introduced a new error.
func (p partMovePositions) newErrors(before, after map[string]string, old, next []standards.Diagnostic) []standards.Diagnostic {
	type key struct {
		file, code, message string
		offset              int
	}
	at := func(d standards.Diagnostic, files map[string]string) int {
		source := files[d.File]
		if d.Range != nil && d.Range.Start >= 0 && d.Range.Start <= len(source) {
			return d.Range.Start
		}
		offset, ok := renameCursor(source, d.Line, d.Column)
		if !ok {
			return -1
		}
		return renameByteOffset(source, offset)
	}
	known := make(map[key]int)
	for _, d := range old {
		if d.Severity == "error" {
			if offset, ok := p.offset(d.File, at(d, before)); ok {
				known[key{d.File, d.Code, d.Message, offset}]++
			}
		}
	}
	var introduced []standards.Diagnostic
	for _, d := range next {
		if d.Severity != "error" {
			continue
		}
		where := key{d.File, d.Code, d.Message, at(d, after)}
		if known[where] == 0 {
			introduced = append(introduced, d)
		} else {
			known[where]--
		}
	}
	return introduced
}

func samePartMoveSymbol(old, next standards.SourceSymbol) bool {
	if old.QualifiedName == "" || old.QualifiedName != next.QualifiedName || old.Kind != next.Kind {
		return false
	}
	if old.Location != nil && next.Location != nil {
		return old.Location.Library == next.Location.Library && old.Location.File == next.Location.File
	}
	return old.Location == nil && next.Location == nil
}
