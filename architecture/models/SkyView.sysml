package SkyViewArchitecture {
    private import ScalarValues::*;

    doc /* System context for the SkyView workbench. The browser uses a Go HTTP service
        that owns project operations, saved presentation and standards integration.
        Local and hosted deployments use the same application with different access boundaries.
        Functions here link to existing subsystem definitions. The release pipeline is outside
        the running workbench. */

    part def Modeler {
        doc /* A local operator or a signed-in hosted user opens, edits and checks models.
            Maintainers also qualify releases and review changes to this project. */
    }

    part def ReleasePipeline {
        doc /* Check the signed source revision, qualify the build, and publish versioned OCI
            and native artifacts. Publish validation and performance evidence for that revision.
            Run the security checks against the release inputs and attested image digest. */
    }

    part def RepositoryContractTool {
        doc /* The standalone tool validates a project using its pinned standards, then reads
            resolved realization metadata and architectural contracts. An explicit adapter
            maps supported contracts to deterministic outputs. Publication stays inside the
            generated directory. Verification checks the recorded input and output digests and
            compares the actual published interfaces with the model's declared operations. */
        attribute inputsMatchValidation : Boolean;
        attribute developerFilesPreserved : Boolean;
        attribute observedContractsMatch : Boolean;
    }

    part operator : Modeler;
    part browser : ProjectWorkspaces::Browser;
    part workspaceService : ProjectWorkspaces::WorkspaceService;
    part presentation : SharedPresentation::Renderer;
    part validation : StandardsValidation::ValidationService;
    part releasePipeline : ReleasePipeline;
    part localDeployment : Deployment::LocalRuntime;
    part hostedDeployment : Deployment::HostedRuntime;
    part projectStorage : ProjectWorkspaces::ProjectStore;
    part repositoryContracts : RepositoryContractTool;

    dependency openWorkbench from operator to browser;
    dependency projectRequests from browser to workspaceService;
    dependency requestDiagram from browser to presentation;
    dependency checkSnapshot from workspaceService to validation;
    dependency qualifyModels from releasePipeline to validation;
    dependency localProjects from localDeployment to workspaceService;
    dependency accountProjects from hostedDeployment to workspaceService;
    dependency confinedFiles from workspaceService to projectStorage;
    dependency validateRepositorySnapshot from repositoryContracts to validation;

    package Journeys {
        use case inspectSystem {
            subject system : ProjectWorkspaces::WorkspaceService = workspaceService;
            objective { doc /* Open the offline release example, explore the subsystem
                contracts, then duplicate it into an independent workspace for edits.
                Save a view and export the edited project for review. */ }
        }
        use case maintainArchitecture {
            subject system : ProjectWorkspaces::WorkspaceService = workspaceService;
            objective { doc /* A repository maintainer explicitly authorizes the architecture
                directory on a loopback standalone instance. Save model and view edits in the
                checkout, run validation, and review the files through the signed PR workflow. */ }
        }
    }

    part def CheckoutEditing {
        attribute operatorOptedIn : Boolean;
        attribute localStandaloneOnly : Boolean;
        attribute confinedToArchitecture : Boolean;
        attribute savedInCheckout : Boolean;
    }

    requirement def CheckoutScope {
        subject edit : CheckoutEditing;
        doc /* SKY-01: Direct architecture edits require explicit local standalone authorization.
            Persist source and presentation in the authorized checkout directory and keep
            neighboring repository files outside its project boundary. */
        require constraint { edit.operatorOptedIn and edit.localStandaloneOnly and
            edit.confinedToArchitecture and edit.savedInCheckout }
    }
    requirement explicitCheckoutScope : CheckoutScope;

    verification checkoutIsolation {
        subject edit : CheckoutEditing;
        objective { verify explicitCheckoutScope; }
    }

    requirement repositoryContractIntegrity {
        subject tool : RepositoryContractTool;
        doc /* SKY-02: Bind generated outputs to the validated source, preserve developer
            files, and report when published interfaces differ from the supported native model. */
        require constraint { tool.inputsMatchValidation and tool.developerFilesPreserved and
            tool.observedContractsMatch }
    }
    verification standaloneContractCheck {
        subject tool : RepositoryContractTool;
        objective { verify repositoryContractIntegrity; }
    }
}
