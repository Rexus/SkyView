package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

const (
	sourceIndexDirectory   = ".skyview/cache/source-index"
	sourceIndexDiskVersion = "1" // Bump when the on-disk format or index encoding changes.
	sourceIndexDiskEntries = 32
	sourceIndexDiskBytes   = 64 << 20
	sourceIndexRecordBytes = sourceIndexCacheBytes + 1024
)

type savedSourceIndex struct {
	Key      string          `json:"key"`
	Checksum string          `json:"checksum"`
	Index    json.RawMessage `json:"index"`
}

func (key sourceIndexKey) persistedPath() string {
	if key.project == nil || key.project.example != nil || key.runner == nil {
		return ""
	}
	inputs := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%x", sourceIndexDiskVersion,
		key.runner.LockSHA256(), standards.BuildIdentity().AdapterSHA256, key.file, key.snapshot)
	name := fmt.Sprintf("%x.json", sha256.Sum256([]byte(inputs)))
	path, err := projects.Resolve(key.project.workspace, sourceIndexDirectory+"/"+name)
	if err != nil {
		return ""
	}
	return path
}

func readSavedSourceIndex(path string) []byte {
	if path == "" {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > sourceIndexRecordBytes {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := readLimited(file, sourceIndexRecordBytes)
	var record savedSourceIndex
	if err != nil || json.Unmarshal(data, &record) != nil || record.Key != filepath.Base(path) ||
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
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	name := filepath.Base(path)
	record := savedSourceIndex{Key: name, Checksum: fmt.Sprintf("%x", sha256.Sum256(payload)), Index: payload}
	data, err := json.Marshal(record)
	if err == nil && atomicWriteWithMode(path, data, 0o600) == nil {
		trimSavedSourceIndexes(dir, name)
	}
}

func trimSavedSourceIndexes(dir, keep string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var indexes []fs.FileInfo
	for _, entry := range entries {
		hash, recognized := strings.CutSuffix(entry.Name(), ".json")
		if !recognized || len(hash) != sha256.Size*2 || strings.Trim(hash, "0123456789abcdef") != "" {
			continue
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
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
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		} else {
			remaining -= entry.Size()
		}
	}
}
