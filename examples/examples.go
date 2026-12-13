// Package examples embeds immutable first-party project templates in every build.
package examples

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/Rexus/SkyView"
	"github.com/Rexus/SkyView/architecture"
	"github.com/Rexus/SkyView/internal/projects"
)

//go:embed */.skyview.project.json */README.md all:*/models
//go:embed inspection-drone/tools/*.py inverted-pendulum/simulation/*.py inverted-pendulum/simulation/*.json inverted-pendulum/simulation/requirements.txt
//go:embed architecture-storefront/.skyview.methodology.json architecture-storefront/skyview.standards.json architecture-storefront/LICENSE all:architecture-storefront/licenses all:architecture-storefront/src all:architecture-storefront/tests
//go:embed architecture-robot-arm/.skyview.methodology.json architecture-robot-arm/skyview.standards.json architecture-robot-arm/LICENSE all:architecture-robot-arm/src all:architecture-robot-arm/tests
var content embed.FS

var ids = []string{"inspection-drone", "inverted-pendulum", "architecture-storefront", "architecture-robot-arm", architecture.ExampleID, "starter"}

func List() []projects.Info {
	result := make([]projects.Info, 0, len(ids))
	for _, id := range ids {
		root, err := Open(id)
		if err != nil {
			panic(err)
		}
		raw, err := fs.ReadFile(root, projects.ManifestName)
		if err != nil {
			panic(err)
		}
		var example projects.Info
		if err := json.Unmarshal(raw, &example); err != nil {
			panic(err)
		}
		example.ID = id
		if id == architecture.ExampleID {
			example.Origin.Commit = skyview.Current().Revision
		}
		result = append(result, example)
	}
	return result
}
func Open(id string) (fs.FS, error) {
	if id == architecture.ExampleID {
		return architecture.Snapshot(), nil
	}
	for _, known := range ids {
		if known == id {
			return fs.Sub(content, known)
		}
	}
	return nil, fmt.Errorf("example not found")
}

func Files(id string) (map[string][]byte, error) {
	root, err := Open(id)
	if err != nil {
		return nil, err
	}
	result := map[string][]byte{}
	err = fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		result[name] = data
		return nil
	})
	return result, err
}

func Starter() []byte {
	data, err := content.ReadFile("starter/models/example-model.sysml")
	if err != nil {
		panic(err)
	}
	return data
}
