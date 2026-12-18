package standards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// SourceDependencies records native bindings and names consulted during linking.
type SourceDependencies struct {
	Exports      []string `json:"exports"`
	Lookups      []string `json:"lookups"`
	Dependencies []string `json:"dependencies"`
	Uncertain    bool     `json:"uncertain"`
}

// SourceFragment is the semantic output owned by one resource. Keys identify
// declarations across fragments while local integer IDs keep the wire compact.
type SourceFragment struct {
	Index   SourceIndex        `json:"index"`
	Keys    []string           `json:"keys"`
	Summary SourceDependencies `json:"summary"`
}

func (f SourceFragment) Valid() bool {
	return f.Index.Symbols != nil && f.Index.Sites != nil && f.Index.Scopes != nil &&
		len(f.Index.Symbols) == len(f.Keys) && f.Summary.Exports != nil && f.Summary.Lookups != nil && f.Summary.Dependencies != nil
}

type SourceDelta struct {
	Files     map[string]SourceFragment `json:"files"`
	Library   *SourceFragment           `json:"library"`
	Remaining []string                  `json:"remaining"`
	Limited   bool                      `json:"limited"`
}

var ErrSourceDeltaLimit = errors.New("incremental source index exceeds the output limit")

// Bound one workbench graph while allowing more than one native response.
const SourceGraphBytes = 64 << 20

func (r *Runner) IndexSourceDelta(ctx context.Context, files map[string]string, previous map[string]SourceDependencies, changed []string, library, background bool) (SourceDelta, error) {
	if err := ValidateSnapshot(files); err != nil {
		return SourceDelta{}, err
	}
	request := map[string]any{
		"previous": previous, "changed": changed, "library": library,
	}
	delta, _, err := r.indexSourceDelta(ctx, files, request, library, background)
	if err == nil && len(delta.Remaining) != 0 {
		return SourceDelta{}, fmt.Errorf("unexpected native index continuation")
	}
	return delta, err
}

// IndexSourceDeltaPages keeps one native snapshot and its dependency selection
// across bounded requests. A busy runner preserves work already returned.
func (r *Runner) IndexSourceDeltaPages(ctx context.Context, files map[string]string, previous map[string]SourceDependencies, changed []string, library, background bool, onRun func()) (SourceDelta, error) {
	if err := ValidateSnapshot(files); err != nil {
		return SourceDelta{}, err
	}
	result := SourceDelta{Files: make(map[string]SourceFragment, len(files))}
	pageSize := SourceIndexBatchSize / 2
	remainingBytes := SourceGraphBytes
	var remaining []string
	required := make([]string, 0, len(changed))
	for _, name := range changed {
		if _, present := files[name]; present {
			required = append(required, name)
		}
	}
	for {
		if err := ctx.Err(); err != nil {
			return SourceDelta{}, err
		}
		request := map[string]any{"previous": previous, "changed": changed, "library": library, "pageSize": pageSize}
		if remaining != nil {
			request = map[string]any{"remaining": remaining, "library": library, "pageSize": pageSize}
		}
		page, size, err := r.indexSourceDelta(ctx, files, request, library, background)
		if errors.Is(err, ErrBusy) {
			select {
			case <-ctx.Done():
				return SourceDelta{}, ctx.Err()
			case <-time.After(500 * time.Millisecond):
				continue
			}
		}
		onRun()
		if err != nil {
			if pageSize > 1 && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
				pageSize /= 2
				continue
			}
			return SourceDelta{}, err
		}
		remainingBytes -= size
		if remainingBytes < 0 {
			return SourceDelta{}, ErrSourceDeltaLimit
		}
		if err := checkSourceDeltaPage(result.Files, remaining, required, page); err != nil {
			return SourceDelta{}, err
		}
		for name, fragment := range page.Files {
			result.Files[name] = fragment
		}
		if library {
			result.Library = page.Library
			library = false
		}
		if len(page.Remaining) == 0 {
			return result, nil
		}
		remaining = page.Remaining
		// Return the native slot to interactive operations between pages.
		select {
		case <-ctx.Done():
			return SourceDelta{}, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func checkSourceDeltaPage(completed map[string]SourceFragment, previous, required []string, page SourceDelta) error {
	if page.Remaining == nil {
		return fmt.Errorf("missing native source index continuation")
	}
	if len(page.Files) == 0 && len(page.Remaining) != 0 {
		return fmt.Errorf("native source index continuation made no progress")
	}
	next := make(map[string]bool, len(page.Files)+len(page.Remaining))
	for name := range page.Files {
		next[name] = true
	}
	for _, name := range page.Remaining {
		if next[name] {
			return fmt.Errorf("duplicate file in native source index continuation")
		}
		next[name] = true
	}
	for name := range next {
		if _, present := completed[name]; present {
			return fmt.Errorf("native source index continuation repeated a completed file")
		}
	}
	if previous != nil {
		if len(previous) != len(next) {
			return fmt.Errorf("native source index continuation changed scope")
		}
		for _, name := range previous {
			if !next[name] {
				return fmt.Errorf("native source index continuation changed scope")
			}
		}
	} else {
		for _, name := range required {
			if !next[name] {
				return fmt.Errorf("native source index continuation omitted a changed file")
			}
		}
	}
	return nil
}

func (r *Runner) indexSourceDelta(ctx context.Context, files map[string]string, request map[string]any, library, background bool) (SourceDelta, int, error) {
	data, err := r.runPilotWithPriority(ctx, map[string]any{"files": files, "sourceDelta": request}, background)
	if err != nil {
		return SourceDelta{}, 0, err
	}
	var delta SourceDelta
	if err := json.Unmarshal(data, &delta); err != nil {
		return SourceDelta{}, 0, fmt.Errorf("decode incremental native source index: %w", err)
	}
	if delta.Limited {
		return SourceDelta{}, 0, ErrSourceDeltaLimit
	}
	if delta.Files == nil || library && (delta.Library == nil || !delta.Library.Valid()) {
		return SourceDelta{}, 0, errors.New("incomplete incremental native source index")
	}
	for name, fragment := range delta.Files {
		if _, present := files[name]; !present || !fragment.Valid() {
			return SourceDelta{}, 0, fmt.Errorf("invalid native source fragment for %q", name)
		}
	}
	for _, name := range delta.Remaining {
		if _, present := files[name]; !present {
			return SourceDelta{}, 0, fmt.Errorf("native source index continuation is outside the snapshot")
		}
	}
	return delta, len(data), nil
}
