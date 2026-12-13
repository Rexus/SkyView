package standards

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// SourceLocation identifies authored text in the current project or pinned library.
type SourceLocation struct {
	File    string `json:"file"`
	Library bool   `json:"library"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
}

type SourceSymbol struct {
	ID            int             `json:"id"`
	Name          string          `json:"name"`
	QualifiedName string          `json:"qualifiedName,omitempty"`
	Kind          string          `json:"kind"`
	Documentation string          `json:"documentation,omitempty"`
	Location      *SourceLocation `json:"location,omitempty"`
	Types         []string        `json:"types,omitempty"`
}

type SourceSite struct {
	File        string `json:"file"`
	From        int    `json:"from"`
	To          int    `json:"to"`
	Line        int    `json:"line"`
	Column      int    `json:"column"`
	Symbol      int    `json:"symbol"`
	Import      bool   `json:"isImport"`
	Declaration bool   `json:"declaration"`
	Alias       bool   `json:"alias,omitempty"`
}

type SourceScope struct {
	From    int   `json:"from"`
	To      int   `json:"to"`
	Owner   int   `json:"owner,omitempty"`
	Symbols []int `json:"symbols"`
}

// SourceDeclaration records an authored node from the active native resource.
// The declaration start remains useful for anonymous model elements.
type SourceDeclaration struct {
	Name          string `json:"name,omitempty"`
	QualifiedName string `json:"qualifiedName,omitempty"`
	Kind          string `json:"kind"`
	Relationship  bool   `json:"relationship"`
	Line          int    `json:"line"`
	Column        int    `json:"column"`
}

type SourceIndex struct {
	Symbols              []SourceSymbol       `json:"symbols"`
	Sites                []SourceSite         `json:"sites"`
	Scopes               []SourceScope        `json:"scopes"`
	Truncated            bool                 `json:"truncated"`
	ReferencesIncomplete bool                 `json:"referencesIncomplete"`
	Authored             *[]SourceDeclaration `json:"authored,omitempty"`
	AuthoredTruncated    bool                 `json:"authoredTruncated,omitempty"`
}

const SourceIndexBatchSize = 32

// IndexSources builds editor indexes in one native session. Large responses may
// return a prefix of names so callers can request the remaining files separately.
func (r *Runner) IndexSources(ctx context.Context, files map[string]string, names []string) (map[string]SourceIndex, error) {
	return r.indexSources(ctx, files, names, false)
}

func (r *Runner) IndexSourcesInBackground(ctx context.Context, files map[string]string, names []string) (map[string]SourceIndex, error) {
	return r.indexSources(ctx, files, names, true)
}

func (r *Runner) indexSources(ctx context.Context, files map[string]string, names []string, background bool) (map[string]SourceIndex, error) {
	if err := ValidateSnapshot(files); err != nil {
		return nil, err
	}
	if len(names) == 0 || len(names) > SourceIndexBatchSize {
		return nil, fmt.Errorf("invalid source index batch size")
	}
	for _, name := range names {
		if _, ok := files[name]; !ok {
			return nil, fmt.Errorf("source file is outside the indexed snapshot")
		}
	}
	data, err := r.runPilotWithPriority(ctx, map[string]any{"files": files, "sourceIndexes": names}, background)
	if err != nil {
		return nil, err
	}
	var response struct {
		Common SourceIndex `json:"common"`
		Files  map[string]struct {
			Symbols           []SourceSymbol       `json:"symbols"`
			Scopes            []SourceScope        `json:"scopes"`
			Truncated         bool                 `json:"truncated"`
			Authored          *[]SourceDeclaration `json:"authored,omitempty"`
			AuthoredTruncated bool                 `json:"authoredTruncated,omitempty"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &response); err != nil || response.Files == nil {
		return nil, fmt.Errorf("incomplete native source index batch")
	}
	if len(response.Files) > 0 && (response.Common.Sites == nil || response.Common.Symbols == nil) {
		return nil, fmt.Errorf("missing shared native source index")
	}
	indexes := make(map[string]SourceIndex, len(response.Files))
	for _, name := range names {
		if file, ok := response.Files[name]; ok {
			if file.Scopes == nil || file.Symbols == nil {
				return nil, fmt.Errorf("missing native index for %s", name)
			}
			index := response.Common
			index.Symbols = slices.Concat(index.Symbols, file.Symbols)
			if index.Symbols == nil {
				index.Symbols = []SourceSymbol{}
			}
			index.Scopes = file.Scopes
			index.Truncated = index.Truncated || file.Truncated
			index.Authored = file.Authored
			index.AuthoredTruncated = file.AuthoredTruncated
			indexes[name] = index
		}
	}
	return indexes, nil
}

func (r *Runner) IndexSource(ctx context.Context, files map[string]string, name string) (SourceIndex, error) {
	return r.indexSource(ctx, files, name, false)
}

func (r *Runner) IndexSourceInBackground(ctx context.Context, files map[string]string, name string) (SourceIndex, error) {
	return r.indexSource(ctx, files, name, true)
}

func (r *Runner) indexSource(ctx context.Context, files map[string]string, name string, background bool) (SourceIndex, error) {
	var index SourceIndex
	if err := ValidateSnapshot(files); err != nil {
		return index, err
	}
	if _, found := files[name]; !found {
		return index, fmt.Errorf("source file is outside the indexed snapshot")
	}
	data, err := r.runPilotWithPriority(ctx, map[string]any{"files": files, "sourceIndex": name}, background)
	if err != nil {
		return index, err
	}
	return decodeSourceIndex(data)
}

func decodeSourceIndex(data []byte) (SourceIndex, error) {
	var index SourceIndex
	if err := json.Unmarshal(data, &index); err != nil || index.Sites == nil || index.Symbols == nil || index.Scopes == nil {
		return SourceIndex{}, fmt.Errorf("incomplete native source index")
	}
	return index, nil
}

func isLibraryModel(name string) bool {
	return strings.HasSuffix(name, ".sysml") || strings.HasSuffix(name, ".kerml")
}

func libraryEntry(name string) bool {
	return isLibraryModel(name) || filepath.Base(name) == ".project.json" || filepath.Base(name) == ".meta.json"
}

func (r *Runner) LibraryFiles() ([]string, error) {
	if err := verifyRelease(r.Home, r.release); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(filepath.Join(r.Home, "sysml.library"))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	files := []string{}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() && libraryEntry(name) {
			files = append(files, name)
		}
		return err
	})
	slices.Sort(files)
	return files, err
}

// IndexLibrarySource uses an original library resource, preserving its released identity.
func (r *Runner) IndexLibrarySource(ctx context.Context, name string) (SourceIndex, error) {
	if !isLibraryModel(name) {
		return SourceIndex{}, fmt.Errorf("expected a SysML or KerML library source file")
	}
	source, err := r.ReadLibrarySource(name)
	if err != nil {
		return SourceIndex{}, err
	}
	data, err := r.runPilot(ctx, map[string]any{"librarySourceIndex": name})
	if err != nil {
		return SourceIndex{}, err
	}
	index, err := decodeSourceIndex(data)
	if err != nil {
		return SourceIndex{}, err
	}
	normalizeLibraryIndexOffsets(&index, source, name)
	return index, nil
}

func normalizeLibraryIndexOffsets(index *SourceIndex, source, name string) {
	if !strings.Contains(source, "\r\n") {
		return
	}
	var removed []int
	units := utf16.Encode([]rune(source))
	for i := 0; i+1 < len(units); i++ {
		if units[i] == '\r' && units[i+1] == '\n' {
			removed = append(removed, i)
		}
	}
	adjust := func(offset int) int { return offset - sort.SearchInts(removed, offset) }
	for i := range index.Sites {
		if site := &index.Sites[i]; site.File == name {
			site.From, site.To = adjust(site.From), adjust(site.To)
		}
	}
	for i := range index.Scopes {
		scope := &index.Scopes[i]
		scope.From, scope.To = adjust(scope.From), adjust(scope.To)
	}
}

// ReadLibrarySource reads from the checked library tree only.
func (r *Runner) ReadLibrarySource(name string) (string, error) {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") || !libraryEntry(name) {
		return "", fmt.Errorf("invalid library source path")
	}
	if err := verifyRelease(r.Home, r.release); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(filepath.Join(r.Home, "sysml.library"))
	if err != nil {
		return "", err
	}
	defer root.Close()
	file, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return "", fmt.Errorf("library source is not a bounded regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, (16<<20)+1))
	if err != nil {
		return "", err
	}
	if len(data) > 16<<20 || !utf8.Valid(data) {
		return "", fmt.Errorf("invalid library source")
	}
	return string(data), nil
}
