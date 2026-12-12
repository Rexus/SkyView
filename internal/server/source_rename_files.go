package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

type renameFiles struct {
	metadata                   []renameFileGuard
	writes                     []renameWrite
	before, after              string
	oldElementID, newElementID string
	retainedBytes              int
	exclusiveCreation          bool
}

type renameFileGuard struct {
	path, label   string
	limit         int64
	before, after renameFingerprint
}

type renameWrite struct {
	path, source  string
	before, after []byte
}

type renameFingerprint struct {
	exists bool
	hash   [32]byte
}

func fingerprintRenameFile(data []byte) renameFingerprint {
	if data == nil {
		return renameFingerprint{}
	}
	return renameFingerprint{true, sha256.Sum256(data)}
}

func (s *Server) renameFileBytes(path string, limit int64) ([]byte, error) {
	raw, err := s.readWorkspaceFile(path, limit)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}

func (files *renameFiles) addMetadata(path, label string, limit int64, before, after []byte) error {
	files.metadata = append(files.metadata, renameFileGuard{path, label, limit,
		fingerprintRenameFile(before), fingerprintRenameFile(after)})
	if !bytes.Equal(before, after) {
		return files.addWrite(renameWrite{path: path, before: before, after: after})
	}
	return nil
}

func (files *renameFiles) addWrite(write renameWrite) error {
	files.retainedBytes += len(write.before) + len(write.after)
	if files.retainedBytes > maxRenameBytes {
		return fmt.Errorf("This project edit is too large to retain a complete undo.")
	}
	files.writes = append(files.writes, write)
	return nil
}

// The caller holds the project lock. Capture every effective saved layout and
// current autosave, including those whose owning source does not need editing.
func (s *Server) prepareRenamedFiles(files, candidate map[string]string, plan *sourceRename) error {
	if err := standards.ValidateSnapshot(candidate); err != nil {
		return err
	}
	before := sysml.ParseProject(plan.file, files[plan.file], files)
	after := sysml.ParseProject(plan.file, candidate[plan.file], candidate)
	translate := renameDeclarations(before, after, files, plan.edits)
	plan.renameFiles.before, plan.renameFiles.after = plan.snapshot, standards.SnapshotHash(candidate)
	for _, change := range plan.edits[plan.file] {
		if !change.Declaration {
			continue
		}
		position := renameByteOffset(files[plan.file], change.From)
		for _, e := range before.Elements {
			if e.Kind != "root" && !e.Implicit && e.Spans.Name.Start == position {
				if next := translate(e); next != nil {
					plan.oldElementID, plan.newElementID = e.ID, next.ID
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasSuffix(name, ".sysml") {
			continue
		}
		var scopedBefore, scopedAfter *sysml.Model
		models := func(view views.View) (*sysml.Model, *sysml.Model) {
			if view.Projection != views.ActionFlowProjection || name == plan.file {
				return before, after
			}
			if scopedBefore == nil {
				scopedBefore = sysml.ParseProject(name, files[name], files)
				scopedAfter = sysml.ParseProject(name, candidate[name], candidate)
			}
			return scopedBefore, scopedAfter
		}
		if err := s.prepareRenameLayouts(name, before, after, models, translate, &plan.renameFiles); err != nil {
			return err
		}
		if replacement, changed := plan.changed[name]; changed {
			path, err := s.filePath(name)
			if err != nil {
				return err
			}
			if err := plan.addWrite(renameWrite{path, name, []byte(files[name]), []byte(replacement)}); err != nil {
				return err
			}
		}
	}
	return nil
}

func renameByteOffset(source string, target int) int {
	position := 0
	for index, char := range source {
		if position >= target {
			if position == target {
				return index
			}
			return -1
		}
		position++
		if char > 0xffff {
			position++
		}
	}
	if position == target {
		return len(source)
	}
	return -1
}

// A projected declaration is matched by its own file, declaration start and
// kind. The native rename is the only allowed source change between snapshots.
func renameDeclarations(before, after *sysml.Model, files map[string]string, edits map[string][]renameSite) func(*sysml.Element) *sysml.Element {
	// Translate native UTF-16 ranges to byte offsets only once per edited file.
	byteEdits := make(map[string][]sysml.Edit, len(edits))
	for name, sites := range edits {
		offsets := make(map[int]int, 2*len(sites))
		for _, edit := range sites {
			offsets[edit.From], offsets[edit.To] = 0, 0
		}
		source := files[name]
		position := 0
		for index, char := range source {
			if _, needed := offsets[position]; needed {
				offsets[position] = index
			}
			position++
			if char > 0xffff {
				position++
			}
		}
		offsets[position] = len(source)
		for _, site := range sites {
			byteEdits[name] = append(byteEdits[name], sysml.Edit{
				Start: offsets[site.From], End: offsets[site.To], Text: site.After,
			})
		}
	}
	return declarationsByOffset(before, after, func(file string, start int) (int, bool) {
		delta := 0
		for _, edit := range byteEdits[file] {
			if start <= edit.Start {
				break
			}
			if start < edit.End {
				return 0, false
			}
			delta += len(edit.Text) - (edit.End - edit.Start)
		}
		return start + delta, true
	})
}

func declarationsByOffset(before, after *sysml.Model, offset func(string, int) (int, bool)) func(*sysml.Element) *sysml.Element {
	return declarationsBySourceAnchor(before, after, func(file string, at int) (string, int, bool) {
		next, ok := offset(file, at)
		return file, next, ok
	})
}

func declarationsBySourceAnchor(before, after *sysml.Model, offset func(string, int) (string, int, bool)) func(*sysml.Element) *sysml.Element {
	type anchor struct {
		file, kind string
		offset     int
	}
	newAnchors := make(map[anchor]*sysml.Element)
	for _, group := range [][]*sysml.Element{after.Elements, after.External} {
		for _, e := range group {
			if e.Implicit || e.Kind == "root" {
				continue
			}
			key := anchor{e.File, e.Kind, e.Spans.Decl.Start}
			if _, duplicate := newAnchors[key]; duplicate {
				newAnchors[key] = nil
			} else {
				newAnchors[key] = e
			}
		}
	}
	return func(e *sysml.Element) *sysml.Element {
		if e == nil || e.Implicit || e.Kind == "root" || before.Element(e.ID) != e {
			return nil
		}
		file, next, ok := offset(e.File, e.Spans.Decl.Start)
		if !ok {
			return nil
		}
		return newAnchors[anchor{file, e.Kind, next}]
	}
}

func (s *Server) prepareRenameLayouts(name string, before, after *sysml.Model, models func(views.View) (*sysml.Model, *sysml.Model), translate func(*sysml.Element) *sysml.Element, files *renameFiles) error {
	rebase := func(key string) (string, error) {
		return sysml.RebaseViewIdentity(before, after, key, translate)
	}
	_, err := s.prepareRebasedLayouts(name, files, presentationRebase{
		action: "renaming",
		views:  func(raw []byte) ([]byte, error) { return rebaseViewConfig(raw, models, rebase) },
		model:  func(raw []byte) ([]byte, error) { return rebaseModelLayout(raw, before, after, translate) },
	})
	return err
}

type presentationRebase struct {
	action        string
	guardNextBase bool
	views         func([]byte) ([]byte, error)
	model         func([]byte) ([]byte, error)
}

func (s *Server) prepareRebasedLayouts(name string, files *renameFiles, change presentationRebase) (bool, error) {
	base, basePost := "", ""
	changed := false
	for _, relative := range []string{sharedViewFileName(name), legacyViewFileName(name)} {
		path, err := s.projectDirectory().Resolve(relative)
		if err != nil {
			return false, err
		}
		raw, err := s.renameFileBytes(path, maxLayoutSize)
		if err != nil {
			return false, fmt.Errorf("Could not check the saved views in %s: %w", relative, err)
		}
		next, err := change.views(raw)
		if err != nil {
			return false, fmt.Errorf("Could not preserve the saved views in %s while %s: %w", relative, change.action, err)
		}
		if base == "" && raw != nil {
			base, basePost = revisionOf(string(raw)), revisionOf(string(next))
		}
		if err := files.addMetadata(path, relative, maxLayoutSize, raw, next); err != nil {
			return false, err
		}
		changed = changed || !bytes.Equal(raw, next)
	}
	draftPath, err := s.viewDraftPath(name)
	if err != nil {
		return false, err
	}
	rawDraft, err := s.renameFileBytes(draftPath, maxLayoutSize+128)
	if err != nil {
		return false, fmt.Errorf("Could not check the diagram draft for %s: %w", name, err)
	}
	if rawDraft != nil {
		var draft viewDraft
		if err := json.Unmarshal(rawDraft, &draft); err != nil {
			return false, fmt.Errorf("Resolve the unreadable diagram draft for %s before %s.", name, change.action)
		}
		if draft.Base == base || change.guardNextBase && draft.Base == basePost {
			next, err := change.views(draft.Config)
			if err != nil || base != basePost || !bytes.Equal(next, draft.Config) {
				return false, fmt.Errorf("Save or discard the diagram draft for %s before %s.", name, change.action)
			}
		}
	}
	if err := files.addMetadata(draftPath, "diagram draft for "+name, maxLayoutSize+128, rawDraft, rawDraft); err != nil {
		return false, err
	}

	path, err := s.statePath(s.layoutPath(name))
	if err != nil {
		return false, err
	}
	layout, err := s.renameFileBytes(path, maxLayoutSize)
	if err != nil {
		return false, fmt.Errorf("Could not check the Model diagram layout for %s: %w", name, err)
	}
	next, err := change.model(layout)
	if err != nil {
		return false, fmt.Errorf("Could not preserve the Model diagram layout for %s while %s: %w", name, change.action, err)
	}
	return changed || !bytes.Equal(layout, next), files.addMetadata(path, "Model diagram layout for "+name, maxLayoutSize, layout, next)
}

func rebaseViewConfig(raw []byte, models func(views.View) (*sysml.Model, *sysml.Model), rebase func(string) (string, error)) ([]byte, error) {
	config, err := rebaseViewSelections(raw, models, rebase)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return raw, nil
	}
	next, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(next)+1 > maxLayoutSize {
		return nil, fmt.Errorf("the updated saved views exceed the size limit")
	}
	return append(next, '\n'), nil
}

func rebaseViewSelections(raw []byte, models func(views.View) (*sysml.Model, *sysml.Model), rebase func(string) (string, error)) (*views.Config, error) {
	if raw == nil {
		return nil, nil
	}
	config, err := views.Parse(raw)
	if err != nil {
		return nil, err
	}
	changed := false
	for i := range config.Views {
		view := &config.Views[i]
		before, after := models(*view)
		wasValid := view.Validate(before) == nil
		local := make(map[string]bool)
		for _, boundary := range view.Boundaries {
			local[boundary.ID] = true
		}
		var oldActionScope, newActionScope *sysml.Element
		if view.Projection == views.ActionFlowProjection {
			oldActionScope, _ = before.Select(view.Subject)
		}
		rewrite := func(key *string, container bool) error {
			if *key == "" || container && local[*key] {
				return nil
			}
			if view.Projection == views.ActionFlowProjection && strings.HasPrefix(*key, "builtin:") {
				if oldActionScope != nil && newActionScope != nil {
					for _, end := range []string{"::start", "::done"} {
						if *key == "builtin:"+oldActionScope.ID+end {
							next := "builtin:" + newActionScope.ID + end
							changed = changed || next != *key
							*key = next
							return nil
						}
					}
				}
				return fmt.Errorf("view %q: could not preserve the Action flow marker %q", view.Title, *key)
			}
			next, err := rebase(*key)
			if err != nil {
				return fmt.Errorf("view %q: %w", view.Title, err)
			}
			changed = changed || next != *key
			*key = next
			return nil
		}
		if err := rewrite(&view.Subject, false); err != nil {
			return nil, err
		}
		if view.Projection == views.ActionFlowProjection {
			newActionScope, _ = after.Select(view.Subject)
		}
		for j := range view.Nodes {
			if err := rewrite(&view.Nodes[j].Element, false); err != nil {
				return nil, err
			}
			if err := rewrite(&view.Nodes[j].Parent, true); err != nil {
				return nil, err
			}
		}
		for j := range view.Boundaries {
			if err := rewrite(&view.Boundaries[j].Parent, true); err != nil {
				return nil, err
			}
		}
		for _, edges := range [][]views.Edge{view.Edges, view.OmittedEdges} {
			for j := range edges {
				for _, key := range []*string{&edges[j].Element, &edges[j].From, &edges[j].To} {
					if err := rewrite(key, false); err != nil {
						return nil, err
					}
				}
			}
		}
		if err := view.Validate(after); wasValid && err != nil {
			return nil, fmt.Errorf("view %q would break: %w", view.Title, err)
		}
	}
	if !changed {
		return nil, nil
	}
	return config, nil
}

func (s *Server) replaceRenameFiles(files renameFiles, reverse bool) error {
	for _, check := range files.metadata {
		expected := check.before
		if reverse {
			expected = check.after
		}
		raw, err := s.renameFileBytes(check.path, check.limit)
		if err != nil || fingerprintRenameFile(raw) != expected {
			return fmt.Errorf("The %s changed after the project edit was checked.", check.label)
		}
	}
	var changes []renameWrite
	for _, file := range files.writes {
		if reverse {
			file.before, file.after = file.after, file.before
		}
		raw, err := s.renameFileBytes(file.path, int64(max(len(file.before), len(file.after))))
		if err != nil || fingerprintRenameFile(raw) != fingerprintRenameFile(file.before) {
			return fmt.Errorf("A project file changed while checking the edit.")
		}
		if file.source != "" && file.before != nil {
			path := filepath.Join(s.historyDir(file.source), newHistoryRevision())
			changes = append(changes, renameWrite{path: path, after: file.before})
		}
		changes = append(changes, file)
	}
	apply := func(path string, before, data []byte) error {
		if data == nil {
			return s.removeWorkspacePath(path, false)
		}
		if files.exclusiveCreation && before == nil {
			name, err := s.workspaceName(path)
			if err != nil {
				return err
			}
			return s.workspaceDirectory(name).CreateFile(name, data, 0o644, 0o755)
		}
		return s.writeWorkspaceFile(path, data)
	}
	if err := commitRenameWrites(changes, s.renameFileBytes, apply); err != nil {
		return err
	}
	for _, file := range files.writes {
		if file.source == "" {
			continue
		}
		if dir, err := s.openWorkspaceDirectory(s.historyDir(file.source)); err == nil {
			_ = pruneHistory(dir, maxHistoryKeep)
			_ = dir.Close()
		}
	}
	return nil
}

func commitRenameWrites(changes []renameWrite, read func(string, int64) ([]byte, error), apply func(string, []byte, []byte) error) error {
	for i, change := range changes {
		raw, err := read(change.path, int64(max(len(change.before), len(change.after))))
		switch {
		case err != nil:
		case fingerprintRenameFile(raw) != fingerprintRenameFile(change.before):
			err = fmt.Errorf("a project file changed during the edit")
		default:
			err = apply(change.path, change.before, change.after)
		}
		if err != nil {
			var rollback []error
			for _, saved := range slices.Backward(changes[:i]) {
				raw, failure := read(saved.path, int64(max(len(saved.before), len(saved.after))))
				if failure == nil {
					if fingerprintRenameFile(raw) == fingerprintRenameFile(saved.after) {
						failure = apply(saved.path, saved.after, saved.before)
					} else {
						failure = fmt.Errorf("a concurrently changed project file could not be rolled back")
					}
				}
				if failure != nil {
					rollback = append(rollback, failure)
				}
			}
			return joinRenameErrors("Could not save the project edit", err, rollback)
		}
	}
	return nil
}
