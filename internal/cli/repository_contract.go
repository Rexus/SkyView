package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/Rexus/SkyView"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/repository"
	"github.com/Rexus/SkyView/internal/standards"
)

type methodologyVerification struct {
	Profile string `json:"profile,omitempty"`
	Status  string `json:"status"`
	Finding string `json:"finding,omitempty"`
}

type repositoryVerification struct {
	NativeValidation        string                               `json:"nativeValidation"`
	NativeReport            *standards.Result                    `json:"nativeReport,omitempty"`
	Methodology             methodologyVerification              `json:"methodology"`
	ArchitectureConformance string                               `json:"architectureConformance"`
	BehaviorVerification    string                               `json:"behaviorVerification"`
	ArtifactState           *repository.GeneratedFilesReport     `json:"artifactState"`
	OpenAPIFindings         []repository.HTTPContractFinding     `json:"openAPIFindings"`
	FunctionFindings        []repository.FunctionContractFinding `json:"functionFindings"`
	ROSFindings             []repository.ROSContractFinding      `json:"rosFindings,omitempty"`
	TopologyFinding         string                               `json:"topologyFinding,omitempty"`
	Problem                 string                               `json:"problem,omitempty"`
	Passed                  bool                                 `json:"passed"`
}

func extractRepositoryContract(args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet("repo contract", flag.ContinueOnError)
	flags.SetOutput(errOut)
	project := flags.String("project-dir", ".", "project directory")
	timeout := flags.Duration("timeout", 2*time.Minute, "maximum native check duration")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *timeout <= 0 {
		return fmt.Errorf("provide only flags and a positive native check timeout")
	}
	dir := projects.Directory{Path: *project}
	root, err := dir.Open()
	if err != nil {
		return err
	}
	defer root.Close()
	dir.Root, dir.Child = root, "."
	contract, err := readRepositoryContract(context.Background(), dir, *timeout, nil)
	if err != nil {
		return err
	}
	return emitReport("", contract, out)
}

func readRepositoryContract(ctx context.Context, dir projects.Directory, timeout time.Duration, report *repositoryVerification) (repository.Contract, error) {
	settings, methodologyBytes, err := projects.ReadMethodology(dir.ReadFile)
	if err != nil {
		if report != nil {
			report.Methodology = methodologyVerification{Status: "invalid-settings", Finding: err.Error()}
		}
		return repository.Contract{}, err
	}
	if report != nil {
		report.Methodology = methodologyVerification{Profile: settings.Profile, Status: "no-rules"}
		if settings.Profile != projects.MethodologyUnrestricted {
			report.Methodology.Status = "unavailable"
			report.Methodology.Finding = "This installation has no verifier for the configured methodology profile."
		}
	}
	library := repository.InspectRealizationLibrary(settings, dir.ReadFile)
	if library == nil {
		return repository.Contract{}, fmt.Errorf("declare the SkyViewAaC dependency in %s", projects.MethodologyFile)
	}
	if library.Status != "available" {
		return repository.Contract{}, fmt.Errorf("SkyViewAaC dependency at %s: %s", library.Path, library.Status)
	}
	pinBytes, pinReadErr := dir.ReadFile(standards.ProjectPinFile, 4096)
	pin, err := standards.ReadProjectPin(func(string, int64) ([]byte, error) { return pinBytes, pinReadErr })
	if err != nil {
		return repository.Contract{}, err
	}
	runner, err := configuredProjectRunner(pin)
	if err != nil {
		return repository.Contract{}, err
	}
	files, err := standards.CollectDirectory(dir)
	if err != nil {
		return repository.Contract{}, err
	}
	if snapshot := repository.InspectRealizationLibrary(settings, func(name string, _ int64) ([]byte, error) {
		data, found := files[name]
		if !found {
			return nil, os.ErrNotExist
		}
		return []byte(data), nil
	}); snapshot.Status != "available" {
		return repository.Contract{}, fmt.Errorf("SkyViewAaC changed while collecting the native project")
	}
	runner.Timeout = timeout
	snapshot, err := runner.Realizations(ctx, files)
	if report != nil {
		report.NativeValidation = snapshot.Validation.Status
		report.NativeReport = &snapshot.Validation
	}
	if err != nil {
		return repository.Contract{}, err
	}
	for _, annotation := range snapshot.Annotations {
		if annotation.Definition.File != library.Path {
			return repository.Contract{}, fmt.Errorf("realization definition resolved outside the declared library: %s", annotation.Definition.File)
		}
	}
	contract, err := repository.NormalizeContract(snapshot)
	if err != nil {
		return repository.Contract{}, err
	}
	contract.Configuration = []repository.ContractInput{
		contractInput(projects.MethodologyFile, methodologyBytes),
		contractInput(standards.ProjectPinFile, pinBytes),
	}
	return contract, nil
}

func contractInput(path string, data []byte) repository.ContractInput {
	input := repository.ContractInput{Path: path}
	if data != nil {
		input.SHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	return input
}

func verifyRepositoryInputs(dir projects.Directory, contract repository.Contract) error {
	current, err := standards.CollectDirectory(dir)
	if err != nil {
		return err
	}
	if standards.SnapshotHash(current) != contract.SourceSHA256 {
		return fmt.Errorf("the native sources changed during this operation")
	}
	configuration := make([]repository.ContractInput, 0, len(contract.Configuration))
	for _, file := range contract.Configuration {
		data, err := dir.ReadFile(file.Path, projects.MethodologySize)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		configuration = append(configuration, contractInput(file.Path, data))
	}
	if !slices.Equal(configuration, contract.Configuration) {
		return fmt.Errorf("the project configuration changed during this operation")
	}
	return nil
}

func handleRepositoryGeneration(command string, args []string, out, errOut io.Writer) (operationErr error) {
	flags := flag.NewFlagSet("repo "+command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	project := flags.String("project-dir", ".", "project directory")
	timeout := flags.Duration("timeout", 2*time.Minute, "maximum native check duration")
	rosInterfaces := flags.Bool("ros2-interfaces", false, "process only declared ROS 2 interface packages")
	rosSimulation := flags.Bool("ros2-simulation", false, "process declared ROS 2 interfaces and simulation packages")
	apply := false
	if command == "generate" {
		flags.BoolVar(&apply, "apply", false, "publish a reviewed first generation")
	} else if command == "sync" {
		flags.BoolVar(&apply, "apply", false, "replace verified generated output and retain a backup")
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *timeout <= 0 {
		return fmt.Errorf("provide only flags and a positive native check timeout")
	}
	if *rosInterfaces && *rosSimulation {
		return fmt.Errorf("choose either -ros2-interfaces or -ros2-simulation")
	}
	var verification *repositoryVerification
	if command == "verify" {
		verification = &repositoryVerification{
			NativeValidation: "not-run", Methodology: methodologyVerification{Status: "not-run"},
			ArchitectureConformance: "not-run", BehaviorVerification: "not-run",
		}
		defer func() {
			if operationErr != nil {
				verification.Problem = operationErr.Error()
			}
			if err := emitReport("", verification, out); operationErr == nil {
				operationErr = err
			}
		}()
	}
	dir := projects.Directory{Path: *project}
	root, err := dir.Open()
	if err != nil {
		return err
	}
	defer root.Close()
	dir.Root, dir.Child = root, "."
	contract, err := readRepositoryContract(context.Background(), dir, *timeout, verification)
	if err != nil {
		return err
	}
	generate := repository.GenerateArtifacts
	var verifyROS func(projects.Directory, repository.Contract) ([]repository.ROSContractFinding, error)
	if *rosInterfaces {
		generate = repository.GenerateROSArtifacts
		verifyROS = repository.VerifyROSContracts
	}
	if *rosSimulation {
		generate = repository.GenerateROSSimulationArtifacts
		verifyROS = repository.VerifyROSSimulationContracts
	}
	digest, files, err := generate(contract, skyview.Current().Version)
	if err != nil {
		if verification != nil {
			verification.ArchitectureConformance = "unsupported"
		}
		return err
	}
	if apply {
		if err := verifyRepositoryInputs(dir, contract); err != nil {
			return err
		}
		publish := repository.PublishGeneratedFiles
		if command == "sync" {
			publish = repository.SyncGeneratedFiles
		}
		report, applyErr := publish(dir, digest, files)
		if applyErr == nil {
			applyErr = verifyRepositoryInputs(dir, contract)
		}
		if report != nil {
			if err := emitReport("", report, out); err != nil {
				return err
			}
		}
		return applyErr
	}
	report, err := repository.PlanGeneratedFiles(dir, digest, files)
	if err != nil {
		return err
	}
	if verification != nil {
		return verifyRepositoryArtifacts(dir, contract, report, digest, files, verifyROS, verification)
	}
	return emitReport("", report, out)
}

func verifyRepositoryArtifacts(dir projects.Directory, contract repository.Contract, outputs *repository.GeneratedFilesReport, digest string, files map[string][]byte,
	verifyROS func(projects.Directory, repository.Contract) ([]repository.ROSContractFinding, error), report *repositoryVerification) error {
	report.ArtifactState = outputs
	report.ArchitectureConformance = "unavailable"
	var err error
	if verifyROS != nil {
		report.ROSFindings, err = verifyROS(dir, contract)
	} else {
		report.OpenAPIFindings, err = repository.VerifyHTTPContracts(dir, contract)
		if err == nil {
			report.FunctionFindings, err = repository.VerifyFunctionContracts(dir, contract)
		}
		if err == nil {
			report.TopologyFinding, err = repository.VerifyHTTPTopology(dir, contract)
		}
	}
	if err != nil {
		return err
	}
	if outputs.State == "current" {
		report.ArtifactState, err = repository.PlanGeneratedFiles(dir, digest, files)
		if err != nil {
			return err
		}
	}
	if err := verifyRepositoryInputs(dir, contract); err != nil {
		return err
	}
	conforms := report.ArtifactState.State == "current" && len(report.OpenAPIFindings) == 0 &&
		len(report.FunctionFindings) == 0 && len(report.ROSFindings) == 0 && report.TopologyFinding == ""
	if !conforms {
		report.ArchitectureConformance = "failed"
		return fmt.Errorf("generated output or a published contract differs from the native model")
	}
	report.ArchitectureConformance = "passed"
	if report.Methodology.Status == "unavailable" {
		return fmt.Errorf("no verifier for methodology profile %q", report.Methodology.Profile)
	}
	report.Passed = true
	return nil
}
