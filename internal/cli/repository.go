package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/repository"
	"github.com/Rexus/SkyView/internal/standards"
)

func runRepository(args []string, out, errOut io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, err := fmt.Fprintln(out, "skyview repo init|plan|validate|contract|generate|sync|verify (use -h for flags)")
		return err
	}
	command := args[0]
	if command == "validate" {
		return validateRepository(args[1:], out, errOut)
	}
	if command == "contract" {
		return extractRepositoryContract(args[1:], out, errOut)
	}
	if command == "generate" || command == "sync" || command == "verify" {
		return handleRepositoryGeneration(command, args[1:], out, errOut)
	}
	if command != "init" && command != "plan" {
		return fmt.Errorf("unknown repo command %q", command)
	}
	flags := flag.NewFlagSet("repo "+command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	project := flags.String("project-dir", ".", "project directory")
	template := flags.String("template", "", "engineering starting point (default blank)")
	rootPackage := flags.String("root-package", "", "root SysML package (default System)")
	name := flags.String("name", "", "project display name (defaults to the root package)")
	adopt := flags.Bool("adopt", false, "add optional folders to an existing project without changing source or metadata")
	asJSON := flags.Bool("json", false, "write a JSON report")
	apply := false
	if command == "init" {
		flags.BoolVar(&apply, "apply", false, "publish missing files from the plan")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	report, err := repository.SetUp(*project, repository.SetupOptions{
		Template: *template, RootPackage: *rootPackage, Name: *name, Adopt: *adopt, Apply: apply,
	})
	if report != nil {
		if outputErr := printSetupReport(out, report, *asJSON); err == nil {
			err = outputErr
		}
	}
	return err
}

func validateRepository(args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet("repo validate", flag.ContinueOnError)
	flags.SetOutput(errOut)
	project := flags.String("project-dir", ".", "project directory")
	timeout := flags.Duration("timeout", 2*time.Minute, "maximum native check duration")
	report := flags.String("report", "", "write the native result to a new JSON file")
	strict := flags.Bool("strict-library", false, "fail also on inherited official library defects")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *timeout <= 0 {
		return fmt.Errorf("provide only flags and a positive native check timeout")
	}
	if *report != "" && !strings.EqualFold(filepath.Ext(*report), ".json") {
		return fmt.Errorf("choose a new .json file for the native result")
	}
	result, checkErr := checkRepositoryProject(*project, *timeout, *strict)
	if *report != "" {
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return err
		}
		directory := projects.Directory{Path: filepath.Dir(*report)}
		if err := directory.CreateFile(filepath.Base(*report), append(data, '\n'), 0o644, 0o755); err != nil {
			return fmt.Errorf("publish native result to a new file: %w", err)
		}
	}
	if err := emitReport("", result, out); err != nil {
		return err
	}
	if checkErr != nil {
		return checkErr
	}
	if result.Status != "passed" {
		return fmt.Errorf("native SysML validation failed")
	}
	return nil
}

func checkRepositoryProject(project string, timeout time.Duration, strict bool) (standards.Result, error) {
	unavailable := func(err error) (standards.Result, error) {
		return standards.Result{
			Status: "unavailable", Release: standards.Pinned(), Error: err.Error(),
			Diagnostics: []standards.Diagnostic{},
		}, err
	}
	dir := projects.Directory{Path: project}
	root, err := dir.Open()
	if err != nil {
		return unavailable(err)
	}
	defer root.Close()
	dir.Root, dir.Child = root, "."
	pin, err := standards.ReadProjectPin(dir.ReadFile)
	if err != nil {
		return unavailable(err)
	}
	runner, err := configuredProjectRunner(pin)
	if err != nil {
		return unavailable(err)
	}
	files, err := standards.CollectDirectory(dir)
	if err != nil {
		return unavailable(err)
	}
	runner.Timeout = timeout
	runner.StrictLibrary = strict
	return runner.Check(context.Background(), files)
}

func printSetupReport(out io.Writer, report *repository.SetupReport, asJSON bool) error {
	if asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	}
	for _, file := range report.Files {
		if _, err := fmt.Fprintf(out, "%-9s %s\n", file.Action, file.Path); err != nil {
			return err
		}
	}
	if report.Applied {
		return nil
	}
	_, err := fmt.Fprintln(out, "Use repo init -apply to publish the missing files.")
	return err
}
