package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
)

const (
	sourceIndexDirectory   = ".skyview/cache/source-index"
	sourceIndexDiskVersion = "3"
	sourceIndexDiskEntries = 4 * standards.MaxFiles
	sourceIndexDiskBytes   = 64 << 20
	sourceIndexRecordBytes = sourceIndexCacheBytes + 1024
	sourceIndexPackedBytes = sourceIndexRecordBytes + (64 << 10)
)

type savedSourceIndex struct {
	Key      string          `json:"key"`
	Checksum string          `json:"checksum"`
	Index    json.RawMessage `json:"index"`
	Symbols  string          `json:"symbols,omitempty"`
	Sites    string          `json:"sites,omitempty"`
	Scopes   string          `json:"scopes,omitempty"`
}

type diskSourceIndexFields struct {
	Symbols              json.RawMessage `json:"symbols,omitempty"`
	Sites                json.RawMessage `json:"sites,omitempty"`
	Scopes               json.RawMessage `json:"scopes,omitempty"`
	Truncated            json.RawMessage `json:"truncated,omitempty"`
	ReferencesIncomplete json.RawMessage `json:"referencesIncomplete,omitempty"`
	Authored             json.RawMessage `json:"authored,omitempty"`
	AuthoredTruncated    json.RawMessage `json:"authoredTruncated,omitempty"`
}

func (key sourceIndexKey) cacheOwner() *Server {
	if key.project != nil && key.project.example != nil {
		return key.project.exampleOwner
	}
	return key.project
}

func (key sourceIndexKey) persistedPath() string {
	owner := key.cacheOwner()
	if owner == nil || key.runner == nil {
		return ""
	}
	inputs := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%x", sourceIndexDiskVersion,
		key.runner.LockSHA256(), standards.BuildIdentity().AdapterSHA256, key.file, key.snapshot)
	name := fmt.Sprintf("%x.json.gz", sha256.Sum256([]byte(inputs)))
	directory := sourceIndexDirectory
	if key.project.example != nil {
		directory += "/examples/" + key.project.exampleID
	}
	if _, err := owner.workspaceDirectory(directory + "/" + name).Resolve(directory + "/" + name); err != nil {
		return ""
	}
	return filepath.Join(owner.workspace, filepath.FromSlash(directory), name)
}

func (s *Server) readSavedSourceIndex(path string) []byte {
	data := s.readPackedSourceIndex(path)
	var record savedSourceIndex
	if json.Unmarshal(data, &record) != nil || record.Key != filepath.Base(path) || len(record.Index) == 0 {
		return nil
	}
	if record.Symbols != "" || record.Sites != "" || record.Scopes != "" {
		var fields diskSourceIndexFields
		if json.Unmarshal(record.Index, &fields) != nil {
			return nil
		}
		dir := filepath.Dir(path)
		fields.Symbols = s.readSourceIndexChunk(dir, record.Symbols)
		fields.Sites = s.readSourceIndexChunk(dir, record.Sites)
		fields.Scopes = s.readSourceIndexChunk(dir, record.Scopes)
		if fields.Symbols == nil || fields.Sites == nil || fields.Scopes == nil ||
			len(fields.Symbols)+len(fields.Sites)+len(fields.Scopes)+len(record.Index) > sourceIndexRecordBytes {
			return nil
		}
		var err error
		record.Index, err = json.Marshal(fields)
		if err != nil {
			return nil
		}
	}
	if len(record.Index) > sourceIndexCacheBytes || record.Checksum != indexContentHash(record.Index) {
		return nil
	}
	return record.Index
}

func indexContentHash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func (s *Server) readSourceIndexChunk(dir, hash string) []byte {
	if len(hash) != sha256.Size*2 || strings.Trim(hash, "0123456789abcdef") != "" {
		return nil
	}
	data := s.readPackedSourceIndex(filepath.Join(dir, hash+".chunk.gz"))
	if len(data) == 0 || !json.Valid(data) || indexContentHash(data) != hash {
		return nil
	}
	return data
}

func (s *Server) readPackedSourceIndex(path string) []byte {
	if path == "" {
		return nil
	}
	data, err := s.readWorkspaceFile(path, sourceIndexPackedBytes)
	if err != nil {
		return nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	defer reader.Close()
	reader.Multistream(false)
	data, err = io.ReadAll(io.LimitReader(reader, sourceIndexRecordBytes+1))
	if err != nil || len(data) > sourceIndexRecordBytes {
		return nil
	}
	return data
}

func (s *Server) storeSavedSourceIndex(path string, payload []byte) {
	if len(payload) == 0 || len(payload) > sourceIndexCacheBytes {
		return
	}
	s.sourceIndexMu.Lock()
	defer s.sourceIndexMu.Unlock()
	path, err := s.statePath(path)
	if err != nil {
		return
	}
	dir := filepath.Dir(path)
	name := filepath.Base(path)
	record := savedSourceIndex{Key: name, Checksum: indexContentHash(payload), Index: payload}
	keep := []string{name}
	// Project-wide symbol and reference tables are shared across files. File
	// scopes and common tables survive revisions when their verified bytes agree.
	var fields diskSourceIndexFields
	if json.Unmarshal(payload, &fields) == nil && len(fields.Symbols)+len(fields.Sites) >= 1024 {
		canonical, _ := json.Marshal(fields)
		if bytes.Equal(canonical, payload) && len(fields.Symbols) > 0 && len(fields.Sites) > 0 && len(fields.Scopes) > 0 {
			symbols, sites, scopes := indexContentHash(fields.Symbols), indexContentHash(fields.Sites), indexContentHash(fields.Scopes)
			if s.storeSourceIndexChunk(dir, symbols, fields.Symbols) &&
				s.storeSourceIndexChunk(dir, sites, fields.Sites) && s.storeSourceIndexChunk(dir, scopes, fields.Scopes) {
				fields.Symbols, fields.Sites, fields.Scopes = nil, nil, nil
				record.Index, _ = json.Marshal(fields)
				record.Symbols, record.Sites, record.Scopes = symbols, sites, scopes
				keep = append(keep, symbols+".chunk.gz", sites+".chunk.gz", scopes+".chunk.gz")
			}
		}
	}
	data, err := json.Marshal(record)
	if err != nil || len(data) > sourceIndexRecordBytes {
		return
	}
	if s.writePackedSourceIndex(path, data) {
		root, openErr := s.openWorkspaceDirectory(dir)
		if openErr == nil {
			defer root.Close()
			trimSavedSourceIndexes(root, keep...)
		}
	}
}

func (s *Server) storeSourceIndexChunk(dir, hash string, data []byte) bool {
	return s.readSourceIndexChunk(dir, hash) != nil || s.writePackedSourceIndex(filepath.Join(dir, hash+".chunk.gz"), data)
}

func (s *Server) writePackedSourceIndex(path string, data []byte) bool {
	var packed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&packed, gzip.BestSpeed)
	if err != nil {
		return false
	}
	_, writeErr := writer.Write(data)
	if err := writer.Close(); err != nil || writeErr != nil || packed.Len() > sourceIndexPackedBytes {
		return false
	}
	key, pathErr := s.workspaceName(path)
	return pathErr == nil && s.workspaceDirectory(key).WriteFile(key, packed.Bytes(), 0o600, 0o700) == nil
}

func trimSavedSourceIndexes(dir *os.Root, keep ...string) {
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return
	}
	var indexes []fs.FileInfo
	for _, entry := range entries {
		hash, recognized := strings.CutSuffix(strings.TrimSuffix(entry.Name(), ".gz"), ".json")
		if !recognized {
			hash, recognized = strings.CutSuffix(entry.Name(), ".chunk.gz")
		}
		if entry.Name() != sourceGraphFileName && (!recognized || len(hash) != sha256.Size*2 || strings.Trim(hash, "0123456789abcdef") != "") {
			continue
		}
		if info, err := dir.Lstat(entry.Name()); err == nil && info.Mode().IsRegular() {
			indexes = append(indexes, info)
		}
	}
	slices.SortStableFunc(indexes, func(a, b fs.FileInfo) int {
		keepA, keepB := slices.Contains(keep, a.Name()), slices.Contains(keep, b.Name())
		if keepA && !keepB {
			return -1
		}
		if keepB && !keepA {
			return 1
		}
		return b.ModTime().Compare(a.ModTime())
	})
	remaining := int64(sourceIndexDiskBytes)
	for i, entry := range indexes {
		if i >= sourceIndexDiskEntries || entry.Size() > remaining {
			_ = dir.Remove(entry.Name())
		} else {
			remaining -= entry.Size()
		}
	}
}
