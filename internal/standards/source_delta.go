package standards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	Files   map[string]SourceFragment `json:"files"`
	Library *SourceFragment           `json:"library"`
	Limited bool                      `json:"limited"`
}

var ErrSourceDeltaLimit = errors.New("incremental source index exceeds the output limit")

func (r *Runner) IndexSourceDelta(ctx context.Context, files map[string]string, previous map[string]SourceDependencies, changed []string, library, background bool) (SourceDelta, error) {
	if err := ValidateSnapshot(files); err != nil {
		return SourceDelta{}, err
	}
	request := map[string]any{"files": files, "sourceDelta": map[string]any{
		"previous": previous, "changed": changed, "library": library,
	}}
	data, err := r.runPilotWithPriority(ctx, request, background)
	if err != nil {
		return SourceDelta{}, err
	}
	var delta SourceDelta
	if err := json.Unmarshal(data, &delta); err != nil {
		return SourceDelta{}, fmt.Errorf("decode incremental native source index: %w", err)
	}
	if delta.Limited {
		return SourceDelta{}, ErrSourceDeltaLimit
	}
	if delta.Files == nil || library && (delta.Library == nil || !delta.Library.Valid()) {
		return SourceDelta{}, errors.New("incomplete incremental native source index")
	}
	for name, fragment := range delta.Files {
		if _, present := files[name]; !present || !fragment.Valid() {
			return SourceDelta{}, fmt.Errorf("invalid native source fragment for %q", name)
		}
	}
	return delta, nil
}
