// Package examples embeds immutable first-party project templates in every build.
package examples

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/Rexus/SkyView/internal/projects"
)

//go:embed */.skyview.project.json */README.md all:*/models
//go:embed inspection-drone/tools/*.py inverted-pendulum/simulation/*.py inverted-pendulum/simulation/*.json inverted-pendulum/simulation/requirements.txt
var content embed.FS

func List() []projects.Info {
	result := []projects.Info{}
	for _, id := range []string{"inspection-drone", "inverted-pendulum", "starter"} {
		raw, _ := content.ReadFile(id + "/" + projects.ManifestName)
		var example projects.Info
		if err := json.Unmarshal(raw, &example); err != nil {
			panic(err)
		}
		example.ID = id
		result = append(result, example)
	}
	return result
}
func Open(id string) (fs.FS, error) {
	for _, example := range List() {
		if example.ID == id {
			return fs.Sub(content, id)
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
