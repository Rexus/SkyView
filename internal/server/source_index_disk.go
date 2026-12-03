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
	sourceIndexDiskVersion = "2"
	sourceIndexDiskEntries = 2 * standards.MaxFiles
	sourceIndexDiskBytes   = 64 << 20
	sourceIndexRecordBytes = sourceIndexCacheBytes + 1024
	sourceIndexPackedBytes = sourceIndexRecordBytes + (64 << 10)
)

type savedSourceIndex struct {
	Key      string          `json:"key"`
	Checksum string          `json:"checksum"`
	Index    json.RawMessage `json:"index"`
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
	var record savedSourceIndex
	if err != nil || len(data) > sourceIndexRecordBytes || json.Unmarshal(data, &record) != nil ||
		record.Key != filepath.Base(path) ||
		len(record.Index) == 0 || len(record.Index) > sourceIndexCacheBytes ||
		record.Checksum != fmt.Sprintf("%x", sha256.Sum256(record.Index)) {
		return nil
	}
	return record.Index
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
	record := savedSourceIndex{Key: name, Checksum: fmt.Sprintf("%x", sha256.Sum256(payload)), Index: payload}
	data, err := json.Marshal(record)
	if err != nil || len(data) > sourceIndexRecordBytes {
		return
	}
	var packed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&packed, gzip.BestSpeed)
	if err != nil {
		return
	}
	_, writeErr := writer.Write(data)
	if err := writer.Close(); err != nil || writeErr != nil || packed.Len() > sourceIndexPackedBytes {
		return
	}
	key, pathErr := s.workspaceName(path)
	if pathErr == nil && s.workspaceDirectory(key).WriteFile(key, packed.Bytes(), 0o600, 0o700) == nil {
		root, openErr := s.openWorkspaceDirectory(dir)
		if openErr == nil {
			defer root.Close()
			trimSavedSourceIndexes(root, name)
		}
	}
}

func trimSavedSourceIndexes(dir *os.Root, keep string) {
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return
	}
	var indexes []fs.FileInfo
	for _, entry := range entries {
		hash, recognized := strings.CutSuffix(strings.TrimSuffix(entry.Name(), ".gz"), ".json")
		if !recognized || len(hash) != sha256.Size*2 || strings.Trim(hash, "0123456789abcdef") != "" {
			continue
		}
		if info, err := dir.Lstat(entry.Name()); err == nil && info.Mode().IsRegular() {
			indexes = append(indexes, info)
		}
	}
	slices.SortStableFunc(indexes, func(a, b fs.FileInfo) int {
		if a.Name() == keep && b.Name() != keep {
			return -1
		}
		if b.Name() == keep && a.Name() != keep {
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
