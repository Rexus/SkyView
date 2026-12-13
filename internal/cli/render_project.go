package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func renderProject(root, source, sidecar, view, dest, palette string, check, native bool, out, errOut io.Writer) error {
	if !projects.ModelPath(source) || view == "" || dest == "" {
		return fmt.Errorf("project render requires project-relative -in, -view and -out")
	}
	dir := projects.Directory{Path: root}
	handle, err := dir.Open()
	if err != nil {
		return err
	}
	defer handle.Close()
	dir.Root, dir.Child = handle, "."
	files, err := standards.CollectDirectory(dir)
	if err != nil {
		return fmt.Errorf("load model project: %w", err)
	}
	text, ok := files[source]
	if !ok {
		return fmt.Errorf("model source %q is missing from this project", source)
	}
	if sidecar == "" {
		preferred, legacy := views.SidecarNames(source)
		sidecar, err = dir.MetadataPath(preferred, legacy)
		if err != nil {
			return err
		}
	}
	data, err := dir.ReadFile(sidecar, 4<<20)
	if err != nil {
		return fmt.Errorf("read saved views: %w", err)
	}
	config, err := views.Parse(data)
	if err != nil {
		return err
	}
	selected, err := config.Find(view)
	if err != nil {
		return err
	}
	if palette == "" {
		selected.Palette, _, err = views.ReadProjectPalette(dir.ReadFile)
	} else {
		data, err = dir.ReadFile(palette, views.PaletteSize)
		if err == nil {
			selected.Palette, err = views.ParsePalette(data)
		}
	}
	if err != nil {
		return fmt.Errorf("read project palette: %w", err)
	}
	pin, err := standards.ReadProjectPin(dir.ReadFile)
	if err != nil {
		return err
	}
	if native || pin.Release != "" {
		if err := validateRenderProject(pin, files); err != nil {
			return err
		}
	}
	model := sysml.ParseProject(source, text, files)
	svg, err := views.RenderModel(text, selected, model)
	if err != nil {
		return fmt.Errorf("resolve saved view in project: %w", err)
	}
	printPresentationDiagnostics(errOut, selected)
	inputs := make([]string, 0, len(files)+4)
	for name := range files {
		inputs = append(inputs, filepath.Join(root, filepath.FromSlash(name)))
	}
	for _, name := range []string{sidecar, palette, views.PaletteName, views.LegacyPaletteName, standards.ProjectPinFile} {
		if name != "" {
			inputs = append(inputs, filepath.Join(root, filepath.FromSlash(name)))
		}
	}
	return publishSVG(dest, svg, check, inputs, out)
}

func printPresentationDiagnostics(out io.Writer, view views.View) {
	for _, diagnostic := range view.PresentationDiagnostics() {
		fmt.Fprintln(out, "warning:", diagnostic)
	}
}

func configuredProjectRunner(pin standards.ProjectPin) (*standards.Runner, error) {
	runner := standards.NewRunner(standards.DefaultHome(), os.Getenv("SKYVIEW_SYSML_JAVA"))
	if pin.Release != "" && runner.Release().Version != pin.Release {
		available, err := runner.LoadProfiles(os.Getenv("SKYVIEW_SYSML_PROFILES"))
		if err != nil {
			return nil, err
		}
		runner = available[pin.Release]
	}
	if runner == nil || pin.Lock != "" && runner.LockSHA256() != pin.Lock {
		return nil, fmt.Errorf("install the project's pinned standards bundle %s", pin.Release)
	}
	return runner, nil
}

func validateRenderProject(pin standards.ProjectPin, files map[string]string) error {
	runner, err := configuredProjectRunner(pin)
	if err != nil {
		return err
	}
	result, err := runner.Check(context.Background(), files)
	if err != nil {
		return fmt.Errorf("check project dependencies with installed standards: %w", err)
	}
	if result.Status != "passed" {
		for _, d := range result.Diagnostics {
			if d.Severity == "error" {
				return fmt.Errorf("native project validation failed at %s:%d: %s", d.File, d.Line, d.Message)
			}
		}
		return fmt.Errorf("native project validation failed: %s", result.Error)
	}
	return nil
}

func publishSVG(dest string, svg []byte, check bool, inputs []string, out io.Writer) error {
	if check {
		old, err := os.ReadFile(dest)
		if err != nil {
			return err
		}
		if !bytes.Equal(old, svg) {
			return fmt.Errorf("SVG is stale: %s", dest)
		}
		fmt.Fprintln(out, "SVG is current")
		return nil
	}
	for _, input := range inputs {
		if input != "" && sameFile(dest, input) {
			return fmt.Errorf("output must not replace its inputs")
		}
	}
	if err := writeOperatorOutput(dest, svg, 0o644, false); err != nil {
		return err
	}
	fmt.Fprintln(out, dest)
	return nil
}
