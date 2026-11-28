package standards

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
}

type SourceScope struct {
	From    int   `json:"from"`
	To      int   `json:"to"`
	Symbols []int `json:"symbols"`
}

type SourceIndex struct {
	Symbols   []SourceSymbol `json:"symbols"`
	Sites     []SourceSite   `json:"sites"`
	Scopes    []SourceScope  `json:"scopes"`
	Truncated bool           `json:"truncated"`
}

func (r *Runner) IndexSource(ctx context.Context, files map[string]string, name string) (SourceIndex, error) {
	var index SourceIndex
	if err := ValidateSnapshot(files); err != nil {
		return index, err
	}
	if _, found := files[name]; !found {
		return index, fmt.Errorf("source file is outside the indexed snapshot")
	}
	data, err := r.runPilot(ctx, map[string]any{"files": files, "sourceIndex": name})
	if err != nil {
		return index, err
	}
	if err := json.Unmarshal(data, &index); err != nil || index.Sites == nil || index.Symbols == nil || index.Scopes == nil {
		return SourceIndex{}, fmt.Errorf("incomplete native source index")
	}
	return index, nil
}

// ReadLibrarySource reads from the checked library tree only.
func (r *Runner) ReadLibrarySource(name string) (string, error) {
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") ||
		(!strings.HasSuffix(name, ".kerml") && !strings.HasSuffix(name, ".sysml")) {
		return "", fmt.Errorf("invalid library source path")
	}
	if err := Verify(r.Home); err != nil {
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
