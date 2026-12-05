package views

import (
	"errors"
	"os"
	"path"
	"strings"
)

// SidecarNames returns the source-adjacent view file and the legacy flat name.
func SidecarNames(source string) (preferred, legacy string) {
	legacy = strings.TrimSuffix(source, ".sysml") + ".views.json"
	return path.Join(path.Dir(source), "."+path.Base(legacy)), legacy
}

func ReadProjectPalette(read func(string, int64) ([]byte, error)) (Palette, []byte, error) {
	data, err := read(PaletteName, PaletteSize)
	if errors.Is(err, os.ErrNotExist) {
		data, err = read(LegacyPaletteName, PaletteSize)
	}
	if errors.Is(err, os.ErrNotExist) {
		return DefaultPalette(), nil, nil
	}
	if err != nil {
		return Palette{}, nil, err
	}
	palette, err := ParsePalette(data)
	return palette, data, err
}
