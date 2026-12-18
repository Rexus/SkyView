package server

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

const sourceGraphFileName = "incremental.json.gz"
const sourceGraphVersion = 1

type storedSourceGraphEntry struct {
	Fingerprint string `json:"fingerprint"`
	Chunk       string `json:"chunk"`
}

type storedSourceGraph struct {
	Version  int                               `json:"version"`
	Adapter  string                            `json:"adapter"`
	Bundle   string                            `json:"bundle"`
	Snapshot [32]byte                          `json:"snapshot"`
	Files    map[string]storedSourceGraphEntry `json:"files"`
	Library  string                            `json:"library"`
}

func (key sourceIndexKey) sourceGraphPath() string {
	if path := key.persistedPath(); path != "" {
		return filepath.Join(filepath.Dir(path), sourceGraphFileName)
	}
	return ""
}

func (key sourceIndexKey) readSourceGraph() *projectSourceGraph {
	path := key.sourceGraphPath()
	if path == "" {
		return nil
	}
	owner := key.cacheOwner()
	var stored savedSourceIndex
	if json.Unmarshal(owner.readPackedSourceIndex(path), &stored) != nil || stored.Key != sourceGraphFileName ||
		stored.Checksum != indexContentHash(stored.Index) {
		return nil
	}
	var record storedSourceGraph
	if json.Unmarshal(stored.Index, &record) != nil || record.Version != sourceGraphVersion ||
		record.Adapter != standards.BuildIdentity().AdapterSHA256 || record.Bundle != key.runner.LockSHA256() ||
		len(record.Files) == 0 || len(record.Files) > standards.MaxFiles {
		return nil
	}
	graph := &projectSourceGraph{snapshot: record.Snapshot, files: make(map[string]sourceGraphFile, len(record.Files))}
	dir := filepath.Dir(path)
	remaining := standards.SourceGraphBytes
	read := func(hash string, fragment *standards.SourceFragment) bool {
		chunk := owner.readSourceIndexChunk(dir, hash)
		remaining -= len(chunk)
		return len(chunk) > 0 && remaining >= 0 && json.Unmarshal(chunk, fragment) == nil && fragment.Valid()
	}
	if !read(record.Library, &graph.library) {
		return nil
	}
	for name, entry := range record.Files {
		file := sourceGraphFile{Fingerprint: entry.Fingerprint}
		if !projects.Relative(name) {
			return nil
		}
		if !read(entry.Chunk, &file.Fragment) {
			file.Fragment = standards.SourceFragment{}
			graph.snapshot = [32]byte{}
		}
		graph.files[name] = file
	}
	return graph
}

func (key sourceIndexKey) writeSourceGraph(ctx context.Context, graph *projectSourceGraph) error {
	path := key.sourceGraphPath()
	if path == "" {
		return nil
	}
	owner := key.cacheOwner()
	dir := filepath.Dir(path)
	record := storedSourceGraph{Version: sourceGraphVersion, Adapter: standards.BuildIdentity().AdapterSHA256,
		Bundle: key.runner.LockSHA256(), Snapshot: graph.snapshot, Files: make(map[string]storedSourceGraphEntry, len(graph.files))}
	keep := map[string][]byte{}
	remaining := standards.SourceGraphBytes
	encode := func(fragment standards.SourceFragment) (string, error) {
		data, err := json.Marshal(fragment)
		if err != nil {
			return "", err
		}
		remaining -= len(data)
		if remaining < 0 {
			return "", standards.ErrSourceDeltaLimit
		}
		hash := indexContentHash(data)
		keep[hash] = data
		return hash, nil
	}
	var err error
	if record.Library, err = encode(graph.library); err != nil {
		return err
	}
	for name, file := range graph.files {
		hash, err := encode(file.Fragment)
		if err != nil {
			return err
		}
		record.Files[name] = storedSourceGraphEntry{Fingerprint: file.Fingerprint, Chunk: hash}
	}
	manifest, err := json.Marshal(record)
	if err != nil {
		return err
	}
	data, err := json.Marshal(savedSourceIndex{Key: sourceGraphFileName, Checksum: indexContentHash(manifest), Index: manifest})
	if err != nil {
		return err
	}
	owner.sourceIndexMu.Lock()
	defer owner.sourceIndexMu.Unlock()
	if _, err := owner.statePath(path); err != nil {
		return err
	}
	protected := []string{sourceGraphFileName}
	for hash, chunk := range keep {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !owner.storeSourceIndexChunk(dir, hash, chunk) {
			return errors.New("could not persist the source index fragment")
		}
		protected = append(protected, hash+".chunk.gz")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !owner.writePackedSourceIndex(path, data) {
		return errors.New("could not publish the source index manifest")
	}
	root, err := owner.openWorkspaceDirectory(dir)
	if err == nil {
		defer root.Close()
		trimSavedSourceIndexes(root, protected...)
	}
	return nil
}
