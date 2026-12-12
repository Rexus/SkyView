package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/views"
)

type projectEdit struct {
	file      string
	result    string
	newFile   bool
	source    map[string]string
	viewFiles []string
	changes   renameFiles
	runner    *standards.Runner
}

// prepareProjectEdit captures the source and presentation preimages together.
// The caller holds the project write lock through applyProjectEdit.
func (s *Server) prepareProjectEdit(name string, files map[string]string, next string, transform func(string, views.View) (views.View, bool, error)) (*projectEdit, error) {
	path, err := s.filePath(name)
	if err != nil {
		return nil, err
	}
	candidate := maps.Clone(files)
	candidate[name] = next
	if err := standards.ValidateSnapshot(candidate); err != nil {
		return nil, err
	}
	plan := &projectEdit{
		file:   name,
		source: files,
		changes: renameFiles{
			before: standards.SnapshotHash(files),
			after:  standards.SnapshotHash(candidate),
		},
	}
	for _, owner := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasSuffix(owner, ".sysml") {
			continue
		}
		if err := s.prepareProjectEditViews(plan, owner, transform); err != nil {
			return nil, err
		}
	}
	if err := plan.changes.addWrite(renameWrite{path: path, source: name, before: []byte(files[name]), after: []byte(next)}); err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *Server) prepareProjectEditViews(plan *projectEdit, owner string, transform func(string, views.View) (views.View, bool, error)) error {
	base, nextBase := "", ""
	changed := false
	for _, relative := range []string{sharedViewFileName(owner), legacyViewFileName(owner)} {
		path, err := s.projectDirectory().Resolve(relative)
		if err != nil {
			return err
		}
		raw, err := s.renameFileBytes(path, maxLayoutSize)
		if err != nil {
			return fmt.Errorf("Could not check the saved views in %s: %w", relative, err)
		}
		next, err := transformProjectEditViews(raw, owner, transform)
		if err != nil {
			return fmt.Errorf("Could not update saved diagrams for %s: %w", owner, err)
		}
		fileChanged := next != nil
		if !fileChanged {
			next = raw
		}
		if base == "" && raw != nil {
			base, nextBase = revisionOf(string(raw)), revisionOf(string(next))
		}
		if err := plan.changes.addMetadata(path, relative, maxLayoutSize, raw, next); err != nil {
			return err
		}
		changed = changed || fileChanged
	}
	draftPath, err := s.viewDraftPath(owner)
	if err != nil {
		return err
	}
	rawDraft, err := s.renameFileBytes(draftPath, maxLayoutSize+128)
	if err != nil {
		return fmt.Errorf("Could not check the diagram draft for %s: %w", owner, err)
	}
	if rawDraft != nil {
		var draft viewDraft
		if err := json.Unmarshal(rawDraft, &draft); err != nil {
			return fmt.Errorf("Resolve the unreadable diagram draft for %s before editing the relationship.", owner)
		}
		if draft.Base == base || draft.Base == nextBase {
			next, err := transformProjectEditViews(draft.Config, owner, transform)
			if base != nextBase || next != nil || err != nil {
				return fmt.Errorf("Save or discard the diagram draft for %s before editing the relationship.", owner)
			}
		}
	}
	if changed {
		plan.viewFiles = append(plan.viewFiles, owner)
	}
	return plan.changes.addMetadata(draftPath, "diagram draft for "+owner, maxLayoutSize+128, rawDraft, rawDraft)
}

// A nil response means that the sidecar can be left byte-for-byte unchanged.
func transformProjectEditViews(raw []byte, owner string, transform func(string, views.View) (views.View, bool, error)) ([]byte, error) {
	if raw == nil {
		return nil, nil
	}
	config, err := views.Parse(raw)
	if err != nil {
		return nil, err
	}
	var changedViews map[int]views.View
	for i, view := range config.Views {
		next, updated, err := transform(owner, view)
		if err != nil {
			return nil, fmt.Errorf("view %q: %w", view.Title, err)
		}
		if updated {
			if changedViews == nil {
				changedViews = make(map[int]views.View)
			}
			changedViews[i] = next
		}
	}
	if len(changedViews) == 0 {
		return nil, nil
	}
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, err
	}
	var document struct {
		Views []json.RawMessage
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	for i, next := range changedViews {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(document.Views[i], &fields); err != nil {
			return nil, err
		}
		before := config.Views[i]
		if !reflect.DeepEqual(before.Edges, next.Edges) {
			edges, err := json.Marshal(next.Edges)
			if err != nil {
				return nil, err
			}
			replaceProjectViewField(fields, "edges", edges)
		}
		if !reflect.DeepEqual(before.OmittedEdges, next.OmittedEdges) {
			var omitted json.RawMessage
			if len(next.OmittedEdges) > 0 {
				omitted, err = json.Marshal(next.OmittedEdges)
				if err != nil {
					return nil, err
				}
			}
			replaceProjectViewField(fields, "omittedEdges", omitted)
		}
		document.Views[i], err = json.Marshal(fields)
		if err != nil {
			return nil, err
		}
	}
	selected, err := json.Marshal(document.Views)
	if err != nil {
		return nil, err
	}
	replaceProjectViewField(stored, "views", selected)
	postimage, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return nil, err
	}
	postimage = append(postimage, '\n')
	if len(postimage) > maxLayoutSize {
		return nil, fmt.Errorf("The updated saved views exceed the size limit.")
	}
	return postimage, nil
}

// Match the JSON reader's case-insensitive handling of struct fields, including
// older view files that use a different spelling of the same key.
func replaceProjectViewField(fields map[string]json.RawMessage, name string, value json.RawMessage) {
	for key := range fields {
		if strings.EqualFold(key, name) {
			delete(fields, key)
		}
	}
	if value != nil {
		fields[name] = value
	}
}

func (s *Server) applyProjectEdit(w http.ResponseWriter, plan *projectEdit) error {
	current, err := s.nativeSnapshotLocked(plan.file, nil)
	if err != nil {
		return err
	}
	if standards.SnapshotHash(current) != plan.changes.before {
		return fmt.Errorf("Project source changed while checking the edit. Reload and retry.")
	}
	if plan.runner != nil {
		runner, err := s.projectRunner()
		if err != nil || runner != plan.runner {
			return fmt.Errorf("The project standards bundle changed while checking the edit.")
		}
	}
	if err := s.replaceRenameFiles(plan.changes, false); err != nil {
		return err
	}
	receipt := s.rememberProjectChange(renameReceipt{
		file:      plan.file,
		result:    plan.result,
		newFile:   plan.newFile,
		files:     plan.changes,
		runner:    plan.runner,
		edit:      true,
		viewFiles: plan.viewFiles,
	})
	s.renamePreview = nil
	s.invalidateSourceIndex()
	s.writeRenameResponse(w, receipt, receipt.resultFile(false), false, plan.source)
	return nil
}
