package server

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func (s *Server) prepareMoveFile(name string, files map[string]string, source *moveFileSourcePlan, runner *standards.Runner, newFile bool) (*moveFilePreview, error) {
	candidate, destination := source.candidate, source.destination
	edit := &projectEdit{file: name, result: destination, source: files, runner: runner, newFile: newFile,
		viewFiles: []string{}, changes: renameFiles{
			before: standards.SnapshotHash(files), after: standards.SnapshotHash(candidate),
			oldElementID: source.oldElementID, newElementID: source.newElementID,
			exclusiveCreation: true,
		}}
	preview := &moveFilePreview{SourceFile: name, File: destination, edit: edit, newFile: newFile,
		OldQualifiedName: source.oldQualifiedName, NewQualifiedName: source.newQualifiedName,
		MovedElementID: source.newElementID, ReferenceCount: source.referenceCount}
	// Publish the destination first. The guarded write set rolls it back if
	// replacing a later source or saved layout fails.
	order := append([]string{destination}, slices.Sorted(maps.Keys(files))...)
	for i, file := range order {
		before, existed := files[file]
		after, present := candidate[file]
		if !present || (existed && before == after) || i > 0 && file == destination {
			continue
		}
		resolved, err := s.filePath(file)
		if err != nil {
			return nil, err
		}
		change := renameWrite{path: resolved, source: file, after: []byte(after)}
		if existed {
			change.before = []byte(before)
		}
		if err := edit.changes.addWrite(change); err != nil {
			return nil, err
		}
		preview.AffectedFiles = append(preview.AffectedFiles, file)
	}
	slices.Sort(preview.AffectedFiles)
	if err := s.prepareMoveFileViews(preview, source); err != nil {
		return nil, err
	}
	preview.AffectedViews = edit.viewFiles
	return preview, nil
}

type moveFileLayout struct{ before, after []byte }

func (s *Server) prepareMoveFileViews(preview *moveFilePreview, source *moveFileSourcePlan) error {
	origin, destination := preview.SourceFile, preview.File
	files, candidate := preview.edit.source, source.candidate
	layouts, err := s.prepareCrossFilePlacement(origin, destination, files, source)
	if err != nil {
		return err
	}
	for _, anchor := range slices.Sorted(maps.Keys(candidate)) {
		if !strings.HasSuffix(anchor, ".sysml") {
			continue
		}
		// Unrelated files that have no stored presentation still need guards:
		// a view referencing the moved declaration may be saved after preview.
		var before, after *sysml.Model
		var translate func(*sysml.Element) *sysml.Element
		load := func() {
			if before == nil {
				before = sysml.ParseProject(anchor, files[anchor], files)
				after = sysml.ParseProject(anchor, candidate[anchor], candidate)
				translate = declarationsBySourceAnchor(before, after, source.offset)
			}
		}
		newAnchor := preview.newFile && anchor == destination
		changed, err := s.prepareRebasedLayouts(anchor, &preview.edit.changes, presentationRebase{
			action: "moving this declaration", guardNextBase: true,
			views: func(raw []byte) ([]byte, error) {
				if raw == nil {
					return nil, nil
				}
				if newAnchor {
					return nil, fmt.Errorf("a saved view or draft already uses the new filename")
				}
				load()
				return rebaseMovedViewConfig(raw, func(views.View) (*sysml.Model, *sysml.Model) { return before, after }, func(key string) (string, error) {
					if _, err := before.Select(key); err != nil {
						if _, err := after.Select(key); err == nil {
							return "", fmt.Errorf("stored selection %q would bind to a different declaration", key)
						}
						return key, nil
					}
					return sysml.RebaseViewIdentity(before, after, key, translate)
				})
			},
			model: func(raw []byte) ([]byte, error) {
				if layout, ok := layouts[anchor]; ok {
					if !bytes.Equal(raw, layout.before) || (raw == nil) != (layout.before == nil) {
						return nil, fmt.Errorf("the layout changed during preview")
					}
					if newAnchor && raw != nil {
						return nil, fmt.Errorf("an existing layout already uses the new filename")
					}
					return layout.after, nil
				}
				if raw == nil {
					return nil, nil
				}
				load()
				return rebaseModelLayout(raw, before, after, translate)
			},
		})
		if err != nil {
			return err
		}
		if changed {
			preview.edit.viewFiles = append(preview.edit.viewFiles, anchor)
		}
	}
	return nil
}
