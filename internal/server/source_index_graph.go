package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/Rexus/SkyView/internal/standards"
)

type sourceGraphFile struct {
	Fingerprint string
	Fragment    standards.SourceFragment
}

type projectSourceGraph struct {
	snapshot [32]byte
	files    map[string]sourceGraphFile
	library  standards.SourceFragment
}

// Keep one recent graph across all projects. The workspaces own durable copies.
var sourceGraphs struct {
	sync.Mutex
	key   sourceIndexKey
	graph *projectSourceGraph
}

var errSourceGraphBatches = errors.New("the project reference index requires bounded batches")

func sourceGraphBudgetExceeded(ctx context.Context, err error) bool {
	return ctx.Err() == nil && (errors.Is(err, standards.ErrSourceDeltaLimit) || errors.Is(err, context.DeadlineExceeded))
}

func forgetSourceGraph(project *Server) {
	sourceGraphs.Lock()
	defer sourceGraphs.Unlock()
	if sourceGraphs.key.project == project {
		sourceGraphs.key, sourceGraphs.graph = sourceIndexKey{}, nil
	}
}

func recentSourceGraph(key sourceIndexKey) *projectSourceGraph {
	sourceGraphs.Lock()
	defer sourceGraphs.Unlock()
	if sourceGraphs.key.project == key.project && sourceGraphs.key.runner == key.runner {
		return sourceGraphs.graph
	}
	return nil
}

func rememberSourceGraph(key sourceIndexKey, graph *projectSourceGraph) {
	sourceGraphs.Lock()
	defer sourceGraphs.Unlock()
	sourceGraphs.key, sourceGraphs.graph = key, graph
}

func (s *Server) savedProjectGraph(ctx context.Context, key sourceIndexKey, files map[string]string, background bool) (*projectSourceGraph, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key.file = ""
	if graph := recentSourceGraph(key); graph != nil && graph.snapshot == key.snapshot {
		return graph, nil
	}
	job, err := s.runSourceIndexJob(ctx, key, func(ctx context.Context, job *projectSourceIndexJob) {
		job.graph, job.err = s.buildSourceGraph(ctx, key, files, background)
		if errors.Is(job.err, standards.ErrSourceDeltaLimit) {
			// The same saved inputs can be indexed in smaller native requests.
			// Keep the full graph's outcome with this project's shared job.
			job.err = fmt.Errorf("%w: %v", errSourceGraphBatches, job.err)
		}
	})
	if err != nil {
		return nil, err
	}
	return job.graph, nil
}

func (s *Server) buildSourceGraph(ctx context.Context, key sourceIndexKey, files map[string]string, background bool) (*projectSourceGraph, error) {
	prior := previousSourceGraph(key)
	if prior != nil && prior.snapshot == key.snapshot {
		rememberSourceGraph(key, prior)
		return prior, nil
	}
	graph, err := s.updateSourceGraph(ctx, key, files, prior, background)
	if err != nil {
		return nil, err
	}
	if err := s.checkSourceIndexSnapshot(ctx, key.snapshot, true); err != nil {
		return nil, err
	}
	if runner, err := s.projectRunner(); err != nil || runner != key.runner {
		return nil, errSourceIndexChanged
	}
	standards.ReportSourceIndexPhase(ctx, standards.SourceIndexPublication, 0)
	if err := key.writeSourceGraph(ctx, graph); err != nil {
		return nil, err
	}
	rememberSourceGraph(key, graph)
	return graph, nil
}

func previousSourceGraph(key sourceIndexKey) *projectSourceGraph {
	if graph := recentSourceGraph(key); graph != nil {
		return graph
	}
	return key.readSourceGraph()
}

func (s *Server) updateSourceGraph(ctx context.Context, key sourceIndexKey, files map[string]string, prior *projectSourceGraph, background bool) (*projectSourceGraph, error) {
	if prior != nil {
		for name, file := range prior.files {
			if _, present := files[name]; !present && !file.Fragment.Valid() {
				// The disappeared file's exported names cannot be recovered.
				prior = nil
				break
			}
		}
	}
	previous := make(map[string]standards.SourceDependencies)
	fingerprints := make(map[string]string, len(files))
	var changed []string
	graph := &projectSourceGraph{snapshot: key.snapshot, files: make(map[string]sourceGraphFile, len(files))}
	for name, source := range files {
		fingerprints[name] = indexContentHash([]byte(source))
	}
	if prior != nil {
		graph.library = prior.library
		for name, file := range prior.files {
			if file.Fragment.Valid() {
				previous[name] = file.Fragment.Summary
			}
			if fingerprints[name] == file.Fingerprint && file.Fragment.Valid() {
				graph.files[name] = file
			} else if _, exists := files[name]; !exists {
				changed = append(changed, name)
			}
		}
	}
	for name := range files {
		if _, retained := graph.files[name]; !retained {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	var delta standards.SourceDelta
	var err error
	if key.file != "" || len(changed) <= standards.SourceIndexBatchSize {
		delta, err = key.runner.IndexSourceDelta(ctx, files, previous, changed, prior == nil, background)
		if !errors.Is(err, standards.ErrBusy) {
			s.indexRuns.Add(1)
		}
	}
	if key.file == "" && (len(changed) > standards.SourceIndexBatchSize || sourceGraphBudgetExceeded(ctx, err)) {
		delta, err = key.runner.IndexSourceDeltaPages(ctx, files, previous, changed, prior == nil, background, func() {
			s.indexRuns.Add(1)
		})
	}
	if err != nil {
		return nil, err
	}
	s.indexFiles.Add(uint64(len(delta.Files)))
	for name, part := range delta.Files {
		graph.files[name] = sourceGraphFile{Fingerprint: fingerprints[name], Fragment: part}
	}
	if delta.Library != nil {
		graph.library = *delta.Library
	}
	if len(graph.files) != len(files) || !graph.library.Valid() {
		return nil, errors.New("native index did not cover the current project")
	}
	return graph, nil
}

func (g *projectSourceGraph) editorPayload(active string) ([]byte, error) {
	index, err := g.editorIndex(active)
	if err != nil {
		return nil, err
	}
	return json.Marshal(index)
}

func (g *projectSourceGraph) editorIndex(active string) (standards.SourceIndex, error) {
	file, ok := g.files[active]
	if !ok {
		return standards.SourceIndex{}, fmt.Errorf("source file is outside the indexed snapshot")
	}
	result := standards.SourceIndex{Symbols: []standards.SourceSymbol{}, Sites: []standards.SourceSite{}, Scopes: []standards.SourceScope{}}
	identities := make(map[string]int)
	// Give the open file and its resolved targets the first slots in the
	// bounded editor response, regardless of the path's alphabetical order.
	appendSourceFragment(&result, identities, file.Fragment, true)
	for _, name := range slices.Sorted(maps.Keys(g.files)) {
		if name != active {
			appendSourceFragment(&result, identities, g.files[name].Fragment, false)
		}
	}
	appendSourceFragment(&result, identities, g.library, false)
	return result, nil
}

func appendSourceFragment(result *standards.SourceIndex, identities map[string]int, fragment standards.SourceFragment, active bool) {
	remap := make([]int, len(fragment.Keys)+1)
	result.Truncated = result.Truncated || (active && fragment.Index.Truncated)
	result.ReferencesIncomplete = result.ReferencesIncomplete || fragment.Index.ReferencesIncomplete
	for i, symbol := range fragment.Index.Symbols {
		key := fragment.Keys[i]
		id := identities[key]
		if id == 0 {
			if len(result.Symbols) >= 10000 {
				result.ReferencesIncomplete = true
				continue
			}
			id = len(result.Symbols) + 1
			symbol.ID = id
			result.Symbols = append(result.Symbols, symbol)
			if key != "" {
				identities[key] = id
			}
		}
		remap[i+1] = id
	}
	mapID := func(id int) int {
		if id > 0 && id < len(remap) {
			return remap[id]
		}
		return 0
	}
	for _, site := range fragment.Index.Sites {
		if len(result.Sites) >= 20000 {
			result.ReferencesIncomplete = true
			break
		}
		site.Symbol = mapID(site.Symbol)
		result.Sites = append(result.Sites, site)
	}
	if active {
		result.Authored = fragment.Index.Authored
		result.AuthoredTruncated = fragment.Index.AuthoredTruncated
		for _, scope := range fragment.Index.Scopes {
			ids := make([]int, 0, len(scope.Symbols))
			for _, id := range scope.Symbols {
				if id = mapID(id); id != 0 {
					ids = append(ids, id)
				}
			}
			scope.Owner, scope.Symbols = mapID(scope.Owner), ids
			result.Scopes = append(result.Scopes, scope)
		}
	}
	result.Truncated = result.Truncated || result.ReferencesIncomplete
}
