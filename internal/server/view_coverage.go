package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

type coverageView struct {
	File   string `json:"file"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type coverageEntry struct {
	Key       string         `json:"key"`
	ElementID string         `json:"elementId,omitempty"`
	Name      string         `json:"name"`
	Kind      string         `json:"kind"`
	Status    string         `json:"status"`
	Views     []coverageView `json:"views"`
}

type viewCoverage struct {
	State    string          `json:"state"`
	Reason   string          `json:"reason,omitempty"`
	Revision string          `json:"revision"`
	Entries  []coverageEntry `json:"entries"`
}

type coverageSidecar struct {
	file string
	data []byte
}

type coverageObservation struct {
	sidecars     []coverageSidecar
	digest       string
	incomplete   bool
	sourceEvents uint64
	viewEvents   uint64
	generation   uint64
	observedAt   time.Time
}

var recentCoverageSidecars struct {
	sync.Mutex
	project *Server
	input   coverageObservation
}

var recentCoverageNative struct {
	sync.Mutex
	key      sourceIndexKey
	authored []standards.SourceDeclaration
	state    string
}

// Keep only the most recent coverage result. The content seal includes hidden
// and legacy sidecars independently of the source-only background index.
var recentCoverage struct {
	sync.Mutex
	project *Server
	input   string
	result  viewCoverage
}

func (s *Server) handleViewCoverage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.mu.Lock()
	result, err := s.viewCoverageLocked(name, r.Header.Get(projectionRevisionHeader))
	s.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) viewCoverageLocked(name, projection string) (viewCoverage, error) {
	events := s.indexWatchChanges.Load()
	viewEvents := s.savedViewChanges.Load()
	generation := s.indexGeneration.Load()
	source, err := s.readFile(name)
	if err != nil {
		return viewCoverage{}, err
	}
	if projection == "" {
		projection = s.projections.observation.revision
	}
	model, exactRevision := s.projectProjectionAtRevision(name, source, projection)
	observed := s.observeCoverageSidecars(events, viewEvents, generation)
	authored, nativeState := s.coverageAuthored(name, source, exactRevision)
	nativeData, _ := json.Marshal(authored)
	if events != s.indexWatchChanges.Load() || viewEvents != s.savedViewChanges.Load() || generation != s.indexGeneration.Load() {
		return viewCoverage{State: "pending", Reason: "The project changed while checking view coverage.", Entries: []coverageEntry{}}, nil
	}
	input := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s\x00%t", name, revisionOf(source), exactRevision,
		observed.digest, nativeState+indexContentHash(nativeData), observed.incomplete)
	recentCoverage.Lock()
	cacheable := !s.recursive || exactRevision != ""
	if cacheable && recentCoverage.project == s && recentCoverage.input == input {
		result := recentCoverage.result
		recentCoverage.Unlock()
		return result, nil
	}
	recentCoverage.Unlock()

	result := buildViewCoverage(name, model, authored, nativeState, observed.sidecars, observed.incomplete)
	if events != s.indexWatchChanges.Load() || viewEvents != s.savedViewChanges.Load() || generation != s.indexGeneration.Load() {
		return viewCoverage{State: "pending", Reason: "The project changed while checking view coverage.", Entries: []coverageEntry{}}, nil
	}
	if cacheable {
		result.Revision = indexContentHash([]byte(input))
		recentCoverage.Lock()
		recentCoverage.project, recentCoverage.input, recentCoverage.result = s, input, result
		recentCoverage.Unlock()
	} else {
		payload, _ := json.Marshal(result)
		result.Revision = indexContentHash(payload)
	}
	return result, nil
}

func (s *Server) observeCoverageSidecars(sourceEvents, viewEvents, generation uint64) coverageObservation {
	// Reconcile bytes even when notifications are unavailable (for example
	// host-side WSL mounts). Ordinary saves also invalidate the observation synchronously.
	const coverageReconcileAfter = sourceIndexRescan
	recentCoverageSidecars.Lock()
	cached := recentCoverageSidecars.input
	known := recentCoverageSidecars.project == s && cached.sourceEvents == sourceEvents &&
		cached.viewEvents == viewEvents && cached.generation == generation
	recentCoverageSidecars.Unlock()
	if known && (s.example != nil || time.Since(cached.observedAt) < coverageReconcileAfter) {
		return cached
	}
	files, listErr := s.listFiles()
	result := s.readCoverageSidecars(files)
	result.incomplete = result.incomplete || listErr != nil
	result.sourceEvents, result.viewEvents, result.observedAt = sourceEvents, viewEvents, time.Now()
	result.generation = generation
	recentCoverageSidecars.Lock()
	recentCoverageSidecars.project, recentCoverageSidecars.input = s, result
	recentCoverageSidecars.Unlock()
	return result
}

func (s *Server) readCoverageSidecars(files []FileInfo) coverageObservation {
	const maxProjectCoverage = 24 << 20
	remaining := maxProjectCoverage
	hash := sha256.New()
	var result coverageObservation
	result.incomplete = len(files) > standards.MaxFiles
	files = files[:min(len(files), standards.MaxFiles)]
scan:
	for _, file := range files {
		data, err := s.readViews(file.Name)
		switch {
		case os.IsNotExist(err):
			fmt.Fprintf(hash, "%d:%s-missing", len(file.Name), file.Name)
		case err != nil:
			fmt.Fprintf(hash, "%d:%s-unreadable", len(file.Name), file.Name)
			result.incomplete = true
		case len(data) > remaining:
			fmt.Fprintf(hash, "%d:%s-over-limit", len(file.Name), file.Name)
			result.incomplete = true
			break scan
		default:
			fmt.Fprintf(hash, "%d:%s%d:", len(file.Name), file.Name, len(data))
			hash.Write(data)
			remaining -= len(data)
			result.sidecars = append(result.sidecars, coverageSidecar{file.Name, data})
		}
	}
	result.digest = hex.EncodeToString(hash.Sum(nil))
	return result
}

func (s *Server) coverageAuthored(name, source, exactRevision string) ([]standards.SourceDeclaration, string) {
	runner, err := s.projectRunner()
	if err != nil {
		return nil, "partial"
	}
	var snapshot [sha256.Size]byte
	if s.recursive {
		observed, indexed := s.indexProjection.Load(), s.indexSource.Load()
		if exactRevision == "" || observed == nil || observed.revision != exactRevision || indexed == nil {
			return nil, "pending"
		}
		data, err := hex.DecodeString(*indexed)
		if err != nil || len(data) != len(snapshot) {
			return nil, "partial"
		}
		copy(snapshot[:], data)
	} else {
		files, err := s.nativeSnapshotLocked("", nil)
		if err != nil || files[name] != source {
			return nil, "partial"
		}
		snapshot, _ = sourceRevisionSnapshots(files)
	}
	key := sourceIndexKey{project: s, runner: runner, snapshot: snapshot, file: name}
	recentCoverageNative.Lock()
	if recentCoverageNative.key == key {
		authored, state := recentCoverageNative.authored, recentCoverageNative.state
		recentCoverageNative.Unlock()
		return authored, state
	}
	recentCoverageNative.Unlock()

	graph := recentSourceGraph(key)
	if graph == nil || graph.snapshot != snapshot {
		graph = key.readSourceGraph()
	}
	if graph != nil && graph.snapshot == snapshot {
		if file, found := graph.files[name]; found {
			return rememberCoverageNative(key, file.Fragment.Index)
		}
	}
	// Bounded large-project indexing can publish per-file indexes instead.
	var index standards.SourceIndex
	editorIndexes.mu.Lock()
	cached := editorIndexes.lookupLocked(key)
	editorIndexes.mu.Unlock()
	payload := cached.payload
	if !cached.saved {
		payload = key.cacheOwner().readSavedSourceIndex(key.persistedPath())
	}
	if payload != nil && json.Unmarshal(payload, &index) == nil {
		return rememberCoverageNative(key, index)
	}
	if progress := s.indexProgress.Load(); progress == nil || progress.State == "unavailable" || progress.State == "ready" {
		return nil, "partial"
	}
	return nil, "pending"
}

func rememberCoverageNative(key sourceIndexKey, index standards.SourceIndex) ([]standards.SourceDeclaration, string) {
	var authored []standards.SourceDeclaration
	if index.Authored != nil {
		authored = *index.Authored
	}
	state := "ready"
	if index.Authored == nil || index.AuthoredTruncated {
		state = "partial"
	}
	recentCoverageNative.Lock()
	recentCoverageNative.key, recentCoverageNative.authored, recentCoverageNative.state = key, authored, state
	recentCoverageNative.Unlock()
	return authored, state
}

func buildViewCoverage(name string, model *sysml.Model, authored []standards.SourceDeclaration, nativeState string,
	sidecars []coverageSidecar, incomplete bool) viewCoverage {
	const maxMatches = 20000
	const maxViews = 4096
	const maxSelections = 100000
	result := viewCoverage{State: nativeState, Entries: []coverageEntry{}}
	positions := map[string]int{}
	interested := map[string]bool{}
	seenNames := map[string]bool{}
	seenLocations := map[[2]int]bool{}
	for _, element := range model.Elements {
		if element.Kind == "root" || element.Implicit {
			continue
		}
		kind, supported := views.CoverageKind(element)
		status := "unrepresented"
		if !supported {
			status = "unsupported"
		}
		positions[element.ID] = len(result.Entries)
		interested[element.ID] = true
		result.Entries = append(result.Entries, coverageEntry{
			Key: element.ViewKey(), ElementID: element.ID, Name: element.QName, Kind: kind, Status: status, Views: []coverageView{},
		})
		seenNames[element.QName] = true
		seenLocations[[2]int{element.Line, element.Col}] = true
	}
	// The native declaration decides its kind when the drawing projection
	// records an unsupported construct at the same source position.
	for _, declaration := range authored {
		location := [2]int{declaration.Line, declaration.Column}
		if seenLocations[location] || declaration.QualifiedName != "" && seenNames[declaration.QualifiedName] {
			continue
		}
		label := declaration.QualifiedName
		if label == "" {
			label = declaration.Name
		}
		if label == "" {
			label = declaration.Kind
		}
		kind := "element"
		if declaration.Relationship {
			kind = "relationship"
		}
		seenLocations[location] = true
		result.Entries = append(result.Entries, unsupportedCoverage(name, label, kind, location))
	}
	for _, declaration := range model.Unsupported {
		location := [2]int{declaration.Line, declaration.Column}
		if seenLocations[location] {
			continue
		}
		seenLocations[location] = true
		result.Entries = append(result.Entries, unsupportedCoverage(name, declaration.Keyword, "element", location))
	}
	matches := 0
	viewCount, selections := 0, 0
scan:
	for _, sidecar := range sidecars {
		config, err := views.Parse(sidecar.data)
		if err != nil {
			incomplete = true
			continue
		}
		for _, view := range config.Views {
			viewCount++
			selections += len(view.Nodes) + len(view.Edges) + len(view.OmittedEdges)
			if viewCount > maxViews || selections > maxSelections {
				incomplete = true
				break scan
			}
			selection, complete := view.Coverage(model, interested)
			incomplete = incomplete || !complete
			if matches+len(selection) > maxMatches {
				incomplete = true
				break scan
			}
			matches += len(selection)
			for element, status := range selection {
				entry := &result.Entries[positions[element]]
				entry.Views = append(entry.Views, coverageView{File: sidecar.file, ID: view.ID, Name: view.Title, Status: status})
				if coveragePriority(status) > coveragePriority(entry.Status) {
					entry.Status = status
				}
			}
		}
	}
	sourceInvalid := slices.ContainsFunc(model.Diagnostics, func(diagnostic sysml.Diagnostic) bool {
		return diagnostic.Severity == sysml.SeverityError
	})
	switch {
	case incomplete:
		result.State, result.Reason = "partial", "Some saved views are unreadable, stale or outside the coverage limit."
	case sourceInvalid:
		result.State, result.Reason = "partial", "Some source declarations cannot be resolved."
	case nativeState == "pending":
		result.Reason = "The background index has not verified the current source yet."
	case nativeState == "partial":
		result.Reason = "A complete native declaration inventory is unavailable."
	}
	if result.State != "ready" {
		for i := range result.Entries {
			entry := &result.Entries[i]
			if entry.Status == "unrepresented" {
				entry.Status = "unknown"
			}
		}
	}
	slices.SortFunc(result.Entries, func(a, b coverageEntry) int {
		if order := strings.Compare(a.Name, b.Name); order != 0 {
			return order
		}
		return strings.Compare(a.Key, b.Key)
	})
	return result
}

func unsupportedCoverage(file, name, kind string, position [2]int) coverageEntry {
	return coverageEntry{
		Key: fmt.Sprintf("source:%s:%d:%d", file, position[0], position[1]), Name: name, Kind: kind,
		Status: "unsupported", Views: []coverageView{},
	}
}

func coveragePriority(status string) int {
	switch status {
	case views.CoverageRepresented:
		return 3
	case views.CoverageOmitted:
		return 2
	case views.CoverageExcluded:
		return 1
	}
	return 0
}
