package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
)

type sourceRename struct {
	Token   string       `json:"token"`
	Name    string       `json:"name"`
	Changes []renameSite `json:"changes"`
	edits   map[string][]renameSite
	changed map[string]string
	renameFiles
	snapshot       string
	file           string
	runner         *standards.Runner
	expires        time.Time
	guidedCategory string
	guidedName     string
}

type renameSite struct {
	standards.SourceSite
	Before string `json:"before"`
	After  string `json:"after"`
	delta  int
}

var sysmlRenameName = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z_0-9]*|'(?:[^'\\\r\n]|\\[^\r\n])+')$`)

func (s *Server) handleSourceRenamePreview(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Line, Column int
		Name         string
		ID           string
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if s.example != nil {
		writeError(w, http.StatusForbidden, "This example is read-only. Duplicate it to make changes.", nil)
		return
	}
	if (request.ID == "" && (request.Line < 1 || request.Column < 1) ||
		request.ID != "" && (request.Line != 0 || request.Column != 0)) ||
		len(request.Name) > 500 || !sysmlRenameName.MatchString(request.Name) {
		writeError(w, http.StatusBadRequest, "Enter a SysML identifier or a single-quoted name.", nil)
		return
	}
	file := r.PathValue("name")
	files, err := s.nativeSnapshot(file, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if r.Header.Get("If-Match") != revisionOf(files[file]) {
		writeError(w, http.StatusConflict, "The source has changed. Reopen it before renaming.", nil)
		return
	}
	position, ok := renameCursor(files[file], request.Line, request.Column)
	var guidedCategory, guidedName string
	if request.ID != "" {
		model := sysml.ParseProject(file, files[file], files)
		element := model.Element(request.ID)
		if element == nil || element.File != file || element.Kind == "root" || element.Implicit ||
			element.Spans.Name.End <= element.Spans.Name.Start {
			writeError(w, http.StatusUnprocessableEntity, "Select a named declaration owned by this model file.", nil)
			return
		}
		guidedCategory = declarationNamingCategory(element.Kind, element.IsDef)
		guidedName = sysml.Lex(request.Name)[0].Text
		if err := s.checkAuthoringName(guidedCategory, guidedName); err != nil {
			writeError(w, 422, err.Error(), nil)
			return
		}
		position, ok = len(utf16.Encode([]rune(files[file][:element.Spans.Name.Start]))), true
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "The cursor is outside the saved source.", nil)
		return
	}
	runner, err := s.projectRunner()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	index, err := s.renameSourceIndex(r.Context(), runner, files, file)
	if err != nil {
		writeRenameCheckError(w, err)
		return
	}
	plan, err := planSourceRename(files, index, file, position, request.Name)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	if request.ID != "" && !slices.ContainsFunc(plan.edits[file], func(site renameSite) bool {
		return site.Declaration && site.From == position
	}) {
		writeError(w, http.StatusUnprocessableEntity, "The native checker could not identify the selected declaration.", nil)
		return
	}
	if guidedCategory != "" {
		plan.guidedCategory, plan.guidedName = guidedCategory, guidedName
	} else if plan.guidedCategory != "" {
		if err := s.checkAuthoringName(plan.guidedCategory, plan.guidedName); err != nil {
			writeError(w, 422, err.Error(), nil)
			return
		}
	}
	plan.runner = runner
	candidate := make(map[string]string, len(files))
	for name, content := range files {
		candidate[name] = content
	}
	for name, content := range plan.changed {
		candidate[name] = content
	}
	checked, after, err := runner.CheckSource(r.Context(), candidate, file)
	if err != nil {
		writeRenameCheckError(w, err)
		return
	}
	if checked.Status != "passed" {
		original, err := runner.Check(r.Context(), files)
		if err != nil {
			writeRenameCheckError(w, err)
			return
		}
		if added := introducedRenameErrors(files, candidate, plan, original.Diagnostics, checked.Diagnostics); len(added) != 0 {
			writeError(w, http.StatusUnprocessableEntity, "The rename would introduce native validation errors.", added)
			return
		}
	}
	if err := plan.verifyReferences(index, after); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.nativeSnapshotLocked(file, nil)
	if err != nil || plan.snapshot != standards.SnapshotHash(current) {
		writeError(w, http.StatusConflict, "The project source changed during the rename preview.", nil)
		return
	}
	if err := s.prepareRenamedFiles(files, candidate, plan); err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	plan.Token = randomSuffix(24)
	plan.expires = time.Now().Add(10 * time.Minute)
	s.renamePreview = plan
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) renameSourceIndex(ctx context.Context, runner *standards.Runner, files map[string]string, file string) (standards.SourceIndex, error) {
	key := sourceIndexKey{project: s, runner: runner, file: file, snapshot: sourceIndexSnapshot(files), renameFull: true}
	var index standards.SourceIndex
	// Keep the full native index across a busy validation retry. Editor indexes
	// may normalize source offsets or include recovered references.
	if payload := editorIndexes.lookup(key); payload != nil && json.Unmarshal(payload, &index) == nil {
		return index, nil
	}
	index, err := runner.IndexSource(ctx, files, file)
	if err == nil && !index.Truncated {
		if payload, encodeErr := json.Marshal(index); encodeErr == nil {
			editorIndexes.remember(key, payload, false)
		}
	}
	return index, err
}

func writeRenameCheckError(w http.ResponseWriter, err error) {
	if errors.Is(err, standards.ErrBusy) {
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, err.Error(), nil)
		return
	}
	writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
}

func (s *Server) handleApplySourceRename(w http.ResponseWriter, r *http.Request) {
	var request struct{ Token string }
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if s.example != nil {
		writeError(w, http.StatusForbidden, "This example is read-only. Duplicate it to make changes.", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	plan := s.renamePreview
	runner, err := s.projectRunner()
	if err != nil || plan == nil || plan.runner != runner || plan.Token != request.Token || plan.file != r.PathValue("name") || time.Now().After(plan.expires) {
		writeError(w, http.StatusConflict, "This rename preview expired. Preview the rename again.", nil)
		return
	}
	files, err := s.nativeSnapshotLocked(plan.file, nil)
	if err != nil || plan.snapshot != standards.SnapshotHash(files) {
		writeError(w, http.StatusConflict, "The project source changed after the preview. Preview the rename again.", nil)
		return
	}
	if plan.guidedCategory != "" {
		if err := s.checkAuthoringName(plan.guidedCategory, plan.guidedName); err != nil {
			writeError(w, 422, err.Error(), nil)
			return
		}
	}
	if err := s.replaceRenameFiles(plan.renameFiles, false); err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	s.renamePreview = nil
	s.invalidateSourceIndex()
	receipt := s.rememberRename(plan)
	s.writeRenameResponse(w, receipt, plan.file, false, files)
}

func renameCursor(source string, line, column int) (int, bool) {
	position := 0
	for line > 1 {
		before, after, ok := strings.Cut(source, "\n")
		if !ok {
			return 0, false
		}
		position += len(utf16.Encode([]rune(before))) + 1
		source = after
		line--
	}
	before, _, _ := strings.Cut(source, "\n")
	return position + column - 1, column <= len(utf16.Encode([]rune(strings.TrimSuffix(before, "\r"))))+1
}

func planSourceRename(files map[string]string, index standards.SourceIndex, file string, position int, newName string) (*sourceRename, error) {
	if index.ReferencesIncomplete {
		return nil, fmt.Errorf("The project reference index reached its limit.")
	}
	var picked standards.SourceSite
	for _, site := range index.Sites {
		if site.File != file || site.From > position || site.To < position {
			continue
		}
		if picked.To == 0 || site.From == position || (picked.From != position && site.To-site.From < picked.To-picked.From) {
			picked = site
		}
	}
	var symbol standards.SourceSymbol
	for _, entry := range index.Symbols {
		if entry.ID == picked.Symbol {
			symbol = entry
			break
		}
	}
	if symbol.Location == nil || symbol.Location.Library || !strings.HasSuffix(symbol.Location.File, ".sysml") {
		return nil, fmt.Errorf("Choose a resolved symbol declared in a project SysML file.")
	}
	if err := checkRenameName(index, symbol, newName); err != nil {
		return nil, err
	}
	plan := &sourceRename{Name: symbol.Name, file: file, snapshot: standards.SnapshotHash(files),
		edits: make(map[string][]renameSite), changed: make(map[string]string)}
	switch {
	case symbol.Kind == "Package":
		plan.guidedCategory = projects.NamingPackages
	case strings.HasSuffix(symbol.Kind, "Definition"):
		plan.guidedCategory = projects.NamingDefinitions
	case strings.HasSuffix(symbol.Kind, "Usage"):
		plan.guidedCategory = projects.NamingUsages
	}
	plan.guidedName = sysml.Lex(newName)[0].Text
	positions := make(map[standards.SourceSite]bool)
	encoded := make(map[string][]uint16)
	declaredName := sysml.Lex(symbol.Name)[0].Text
	declared := false
	for _, site := range index.Sites {
		if site.Symbol != symbol.ID || site.Alias || positions[site] {
			continue
		}
		data, found := encoded[site.File]
		if !found {
			data = utf16.Encode([]rune(files[site.File]))
			encoded[site.File] = data
		}
		if site.From < 0 || site.To <= site.From || site.To > len(data) {
			return nil, fmt.Errorf("The checker returned an invalid range in %s.", site.File)
		}
		spelling := string(utf16.Decode(data[site.From:site.To]))
		tokens := sysml.Lex(spelling)
		if len(tokens) != 2 || tokens[0].Kind != sysml.TokIdent || tokens[0].Text != declaredName {
			continue
		} // Alternate names can resolve to the same declaration.
		if !strings.HasSuffix(site.File, ".sysml") {
			return nil, fmt.Errorf("A reference is in read-only KerML source %s.", site.File)
		}
		positions[site] = true
		declared = declared || site.Declaration
		plan.edits[site.File] = append(plan.edits[site.File], renameSite{SourceSite: site, Before: spelling, After: newName})
	}
	if !declared || symbol.Name == newName {
		return nil, fmt.Errorf("Choose a different name for the authored declaration.")
	}
	replacement := utf16.Encode([]rune(newName))
	for name, sites := range plan.edits {
		slices.SortFunc(sites, func(a, b renameSite) int { return a.From - b.From })
		data := encoded[name]
		var result []uint16
		end, delta := 0, 0
		for i, site := range sites {
			if site.From < end {
				return nil, fmt.Errorf("Overlapping reference ranges in %s.", name)
			}
			result = append(result, data[end:site.From]...)
			result = append(result, replacement...)
			end = site.To
			delta += len(replacement) - (site.To - site.From)
			sites[i].delta = delta
		}
		result = append(result, data[end:]...)
		plan.changed[name] = string(utf16.Decode(result))
		plan.Changes = append(plan.Changes, sites...)
	}
	slices.SortFunc(plan.Changes, func(a, b renameSite) int {
		if a.File != b.File {
			return strings.Compare(a.File, b.File)
		}
		return a.From - b.From
	})
	return plan, nil
}

func checkRenameName(index standards.SourceIndex, target standards.SourceSymbol, newName string) error {
	if target.QualifiedName == "" {
		return nil
	}
	owner := func(name string) string {
		tokens := sysml.Lex(name)
		if len(tokens) < 2 {
			return name
		}
		return name[:tokens[len(tokens)-2].Start]
	}
	namespace := owner(target.QualifiedName)
	name := sysml.Lex(newName)[0].Text
	for _, other := range index.Symbols {
		if other.ID != target.ID && other.Location != nil && other.QualifiedName != "" &&
			sysml.Lex(other.Name)[0].Text == name && owner(other.QualifiedName) == namespace {
			return fmt.Errorf("A declaration named %s already exists in this namespace.", newName)
		}
	}
	return nil
}

func joinRenameErrors(message string, cause error, rollback []error) error {
	return fmt.Errorf("%s: %w", message, errors.Join(append([]error{cause}, rollback...)...))
}

func movedOffset(edits []renameSite, offset int) int {
	count := sort.Search(len(edits), func(i int) bool { return edits[i].To > offset })
	if count == 0 {
		return offset
	}
	return offset + edits[count-1].delta
}

func introducedRenameErrors(before, after map[string]string, plan *sourceRename, old, next []standards.Diagnostic) []standards.Diagnostic {
	type key struct {
		file, code, message string
		offset              int
	}
	anchor := func(d standards.Diagnostic, files map[string]string) int {
		if d.Range != nil && d.Range.Start >= 0 && d.Range.Start <= len(files[d.File]) {
			return len(utf16.Encode([]rune(files[d.File][:d.Range.Start])))
		}
		offset, ok := renameCursor(files[d.File], d.Line, d.Column)
		if !ok {
			return -1
		}
		return offset
	}
	known := map[key]int{}
	for _, diagnostic := range old {
		if diagnostic.Severity != "error" {
			continue
		}
		position := movedOffset(plan.edits[diagnostic.File], anchor(diagnostic, before))
		known[key{diagnostic.File, diagnostic.Code, diagnostic.Message, position}]++
	}
	var introduced []standards.Diagnostic
	for _, diagnostic := range next {
		if diagnostic.Severity != "error" {
			continue
		}
		where := key{diagnostic.File, diagnostic.Code, diagnostic.Message, anchor(diagnostic, after)}
		if known[where] == 0 {
			introduced = append(introduced, diagnostic)
		} else {
			known[where]--
		}
	}
	return introduced
}

type sourceAnchor struct {
	file        string
	from, to    int
	declaration bool
}

func (p *sourceRename) verifyReferences(before, after standards.SourceIndex) error {
	if after.ReferencesIncomplete {
		return fmt.Errorf("The updated project exceeds the reference index limit.")
	}
	newSites := make(map[sourceAnchor]int, len(after.Sites))
	for _, site := range after.Sites {
		newSites[sourceAnchor{site.File, site.From, site.To, site.Declaration}] = site.Symbol
	}
	newDeclarations := make(map[int]int)
	for _, site := range before.Sites {
		if !site.Declaration {
			continue
		}
		edits := p.edits[site.File]
		newDeclarations[site.Symbol] = newSites[sourceAnchor{site.File, movedOffset(edits, site.From), movedOffset(edits, site.To), true}]
	}
	oldSymbols, newSymbols := make(map[int]standards.SourceSymbol), make(map[int]standards.SourceSymbol)
	for _, symbol := range before.Symbols {
		oldSymbols[symbol.ID] = symbol
	}
	for _, symbol := range after.Symbols {
		newSymbols[symbol.ID] = symbol
	}
	for _, change := range p.Changes {
		if !change.Declaration {
			continue
		}
		id := newDeclarations[change.Symbol]
		name := newSymbols[id].QualifiedName
		if id == 0 || name == "" {
			return fmt.Errorf("Could not identify the renamed declaration.")
		}
		for other, symbol := range newSymbols {
			if other != id && symbol.QualifiedName == name {
				return fmt.Errorf("A declaration named %s already exists in this namespace.", name)
			}
		}
	}
	for _, site := range before.Sites {
		if site.Symbol == 0 || site.Declaration {
			continue
		}
		edits := p.edits[site.File]
		candidate := newSites[sourceAnchor{site.File, movedOffset(edits, site.From), movedOffset(edits, site.To), false}]
		if declaration, project := newDeclarations[site.Symbol]; project {
			if candidate != 0 && candidate == declaration {
				continue
			}
		} else if old, next := oldSymbols[site.Symbol], newSymbols[candidate]; candidate != 0 &&
			old.QualifiedName != "" && old.QualifiedName == next.QualifiedName && old.Kind == next.Kind {
			continue
		}
		return fmt.Errorf("Rename would change what a reference resolves to at %s:%d:%d.", site.File, site.Line, site.Column)
	}
	return nil
}
