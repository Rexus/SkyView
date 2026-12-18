package ProjectWorkspaces {
    doc /* SkyView project boundary. A project owns source files, view selections/layouts
        and supporting assets beneath one directory. A view is a projection within a project.
        See docs/projects.md for the implementation, limits and checked journeys. */
    private import ScalarValues::*;
    part def Workspace {
        doc /* A named workspace groups projects within a server catalog. Existing and configured
            projects begin in the default workspace; managed project membership can change. */
        part projects : Project [0..*];
        attribute projectChoicesMatchWorkspace : Boolean;
        attribute projectIdentityPreserved : Boolean;
        attribute workspaceMembershipPersisted : Boolean;
        attribute bundledContentProtected : Boolean;
        attribute exampleCopiesIndependent : Boolean;
    }
    part def Project {
        attribute relativePathsPreserved : Boolean;
        attribute outsideRootAccessed : Boolean;
        attribute allFilesPublished : Boolean;
        attribute sourceRevisionRecorded : Boolean;
        attribute remoteWritten : Boolean;
        attribute modelsAndViewsExported : Boolean;
    }
    part def Browser {
        doc /* Choose a workspace in the header and a project in the Projects panel. Both selectors use the same add and management controls.
            Upload a ZIP, start a blank project, preview and start an engineering template,
            copy a bundled example, or export for review.
            The Add project Git tab shares repository fields while keeping clone and commit-pinned
            snapshot actions explicit. The Local form names the requested registration and opens a
            separate chooser for approved server locations. Choosing a directory updates the form.
            The server validates access and reuses canonical project identity on explicit open.
            Refresh the catalog and project listings without switching the active project or replacing an open draft.
            Project switching unloads drafts, diagnostics and undo state after an unsaved-edit check.
            A native browser tab can remember the last file, diagram scope and editor mode for each
            project. Opening the project checks its current catalog before restoring that location.
            Engineering guidance helps users find authored declarations and saved views. Related
            suggestions follow resolved model relationships from the selected declaration. It reports
            pending or incomplete evidence. Personal assistance settings belong to the account and
            leave shared project settings, validation and source editing behavior intact.
            Each hands-on lesson creates a separate managed practice project in its own tab so
            an existing workbench draft remains in its original tab. Later lessons start independently
            from modeled ventilation checkpoints. Lessons use the normal editor, saved-view and
            native-validation operations. Completion checks the authored elements and required links
            after reopening and requires a passing result for that source snapshot. Properties
            authoring resolves case members and verification objectives by native declaration
            identity through the normal guarded edit route. Catalog
            removal requires explicit confirmation and targets only the practice project. */
    }
    part def ProjectCatalog {
        doc /* Catalog managed project directories and explicitly configured server-local directories.
            Legacy root models remain accessible in the default workspace. Renaming retains catalog IDs. Removing a managed project retains its saved directory.
            Only empty named workspaces can be removed. Standalone local selections stay within
            an operator-approved filesystem root and persist under the workspace data directory.
            An opt-in native loopback service can also load exact folder grants from its workspace
            after local terminal approval. Browsing and registration stay within authorized roots.
            Resolve repeated selections of the same model directory to the original project.
            Renaming or unregistering does not destroy that identity or its private history.
            Distinct model directories and Git worktrees retain their own registrations. */
    }
    part def ProjectStore {
        doc /* Native files remain authoritative; preserve nested relative paths and binary assets.
            Stage bounded imports and publish only after validation; never replace an existing project.
            Preserve shared methodology and dependency settings alongside the model files.
            Shared naming rules govern guided package, element and file operations independently
            of native language rules. Suggestions preserve a portable project path and check collisions.
            Applying shared settings checks the prior revision and leaves existing model files intact.
            Extending an existing model adds only explicitly selected packages to the chosen native owner
            after a confirmed preview at the current source revision.
            An existing project without settings uses Unrestricted SysML.
            When a project declares the optional realization library, report whether its local source
            matches the supported version and checksum. Compatible definitions are available in
            diagram commands, Code and Properties. The declaration does not acquire files.
            Reject traversal, symlinks, duplicate/case-colliding archive names and reserved internal state. */
    }
    part def SnapshotImporter {
        doc /* Public GitHub.com/GitLab.com HTTPS repositories, chosen ref and subdirectory.
            Resolve ref to a commit before downloading; retain repository/ref/commit/directory provenance.
            Read committed ignore rules in and above the chosen directory. When they match absent
            saved-view or layout paths, attach an advisory to the imported snapshot and identify
            example paths and their rule files. The archive alone cannot establish local file presence.
            No credentials, hooks, checkout scripts, submodule execution, commits, pushes or automatic pulls. */
    }
    part def RepositoryWorkspace {
        doc /* Standalone operators can open an approved checkout or clone an HTTPS or SSH
            remote. The selected model directory remains the project boundary. Show its source,
            Git origin, branch, pending changes and relationship to the upstream branch.
            Read status in the background so slow checkouts leave the model usable. Show that a
            read is pending, allow it to finish across repeated requests, and distinguish a retryable
            timeout from unreadable repository metadata. Keep results tied to the selected checkout.
            Read branch and upstream for the checkout. For a selected model subdirectory, show its
            change counts. Use the complete checkout for safety checks before Git actions.
            Warn when existing saved-view or layout files in the selected model directory are
            ignored and untracked. Report a count and example path without altering checkout state.
            Stage, commit, fetch, fast-forward pull, switch and push only on explicit request.
            Refuse unsafe branch changes, divergence and rejected pushes without discarding edits.
            Use the standalone operator's approved Git credentials and verify the peer. Remote
            writes are separate from archive/snapshot import and unavailable in hosted accounts. */
    }
    part def RepositoryScaffold {
        doc /* The project wizard and standalone CLI use the same plan for a new repository.
            Preview lists the project-relative files before creation. Explicit adoption adds only
            missing scaffold files and preserves the existing source, configuration and standards pin.
            The model, contracts, implementation, generated artifacts and verification occupy
            separate paths. CLI publication refuses existing different files. Verification reports
            native validation, configured methodology and architecture conformance independently.
            Executable integration and behavior checks have separate evidence. */
    }
    part def ExampleLibrary {
        doc /* Versioned first-party project directories embedded in native/container builds.
            Expose the release contents in a read-only Examples workspace. Duplicate its projects
            into an editable workspace with a new identity and independent storage. */
    }
    part def ModelWorkbench {
        doc /* All source, view, layout, history and download calls carry project identity.
            The project tree shows relative folders and files. A diagram retains its owning model
            file and can resolve supported references against sibling models in the same project.
            Model interconnections include external endpoints of resolved satisfaction and
            verification relationships. Code navigation opens the endpoint's owning file.
            The shared graphical command catalogue creates supported native declarations and
            resolves compatible relationship ends in an authorized project. A typed flow transfers
            a selected item type between resolved output and input features. A named message
            transfers an item between explicit sender and receiver events. A requirement
            derivation links original and derived usages using standard end roles. Endpoint edits
            retain the native relationship identity and update compatible saved selections.
            A part can move into an owned sibling or up one level within its source file.
            Before writing, the pinned checker confirms that resolved references retain their
            declarations. Source and compatible diagrams share one guarded undo and redo step.
            Move to file relocates a supported named part or part definition to an existing
            model file or a new file under an approved project folder. Preview shows the new
            namespace, affected sources and saved views. The project edit publishes the
            verified declaration, compatible reference changes and view selections together.
            Undo and redo retain the source and destination preimages, including a new file's
            absence before the move. Ambiguous bindings or unsafe view changes block publication.
            Contextual property edits, named comments and marker metadata apply to the
            selected source revision. Native rename previews resolved references and commits
            source and saved selections together, with guarded undo and redo. Deletion
              previews owned declarations, blocks inbound references and active saved selections,
              and checks uncertain references with the pinned checker before writing. Owners can
              preview compatible relationships by dragging between declarations, and retarget
              supported endpoints in Properties. Relationship deletion removes its saved omissions.
              These relationship edits retain exact source and presentation preimages for guarded undo and redo.
            Removing a selection from a saved view changes only the presentation. Saved model
            projections share linked declarations across files in the exact project source snapshot.
            Read-only navigation can reuse the linked snapshot while the observed exact source
            revision matches it. Initial navigation can read the observed source paths when the
            complete byte fingerprint agrees. Background source collection permits simultaneous
            browsing and excludes edits. The workbench may retain recent documents and saved
            drawings in memory. The server confirms the project, file and exact projection before
            reuse, including the selected view, submitted layout and effective colours for drawings.
            The native reference index uses normalized source. The browser
            reuses bounded verified saved results only for the same project, file revision and
            standards lock. Drafts and source edits use current source, and observed disk changes
            supersede the affected results. Reopening an explicitly addressed document does not
            wait for the full file listing. The server refreshes the watched browsing inventory
            independently of native indexing and expires incomplete or superseded observations.
            The workbench confirms when an open file is unavailable, withholds its stale projection
            and protects drafts under their original path until it can be opened or recovered. */
    }
    part def WorkspaceService {
        part catalog : ProjectCatalog;
        part storage : ProjectStore;
        part snapshotImporter : SnapshotImporter;
        part repositoryWorkspace : RepositoryWorkspace;
        part repositoryScaffold : RepositoryScaffold;
        part examples : ExampleLibrary;
        part workbench : ModelWorkbench;
    }
    part service : WorkspaceService;
    part browser : Browser;
    dependency chooseProject from browser to WorkspaceService::catalog;
    dependency persistFiles from WorkspaceService::catalog to WorkspaceService::storage;
    dependency importSnapshot from WorkspaceService::snapshotImporter to WorkspaceService::storage;
    dependency locateCheckout from WorkspaceService::repositoryWorkspace to WorkspaceService::catalog;
    dependency scaffoldProject from WorkspaceService::catalog to WorkspaceService::repositoryScaffold;
    dependency copyExample from WorkspaceService::examples to WorkspaceService::storage;
    dependency openProject from WorkspaceService::workbench to WorkspaceService::storage;
    package Intent {
        requirement protectedExamples {
            subject workspace : Workspace;
            doc /* PW-06: Release examples shall be browsable in a protected workspace. Duplicating
                an example shall create an editable, independent project in the selected workspace. */
            require constraint { workspace.bundledContentProtected and workspace.exampleCopiesIndependent }
        }
        requirement workspaceSelection {
            subject workspace : Workspace;
            doc /* PW-05: Workspace selection shall show only the workspace's projects. Creation,
                import and assignment shall persist workspace membership. Reassignment shall
                preserve the project's identity, model paths, file bytes and direct links. */
            require constraint { workspace.projectChoicesMatchWorkspace and
                workspace.projectIdentityPreserved and workspace.workspaceMembershipPersisted }
        }
        requirement portableProject {
            subject project : Project;
            doc /* PW-01: ZIP import/export shall preserve selected source/assets and model-view
                sidecars by relative path and bytes. Saved diagram layouts travel with the project. */
            require constraint { project.relativePathsPreserved and project.modelsAndViewsExported }
        }
        requirement confinedAccess {
            subject project : Project;
            doc /* PW-02: Model and archive operations shall remain inside the selected root;
                reject traversal and symlink entries. Sibling projects shall remain unchanged. */
            require constraint { not project.outsideRootAccessed }
        }
        requirement completeImport {
            subject project : Project;
            doc /* PW-03: An imported project shall become selectable only after every accepted
                file has been persisted. A rejected or interrupted import shall not publish a partial project. */
            require constraint { project.allFilesPublished }
        }
        requirement snapshotOnly {
            subject project : Project;
            doc /* PW-04: Git imports shall record the selected commit and perform no remote writes.
                Account-bound collaborative commit/push workflows are deferred to a later distributed edition. */
            require constraint { project.sourceRevisionRecorded and not project.remoteWritten }
        }
    }
    package Journeys {
        use case organizeProjects {
            subject system : WorkspaceService = service;
            objective { doc /* Create and rename a workspace, add multiple projects, rename or move a managed project,
                and switch workspaces to see their distinct lists. Remove a managed project while retaining its files.
                Remove a named workspace once empty. */ }
        }
        verification workspaceCatalog {
            subject workspace : Workspace;
            objective { verify Intent::workspaceSelection; }
        }
        use case uploadProject {
            subject system : WorkspaceService = service;
            objective { doc /* Upload a ZIP, choose a contained directory, open a nested model,
                edit its source/layout, export a ZIP and reopen it as a separate project. */ }
        }
        use case importRepository {
            subject system : WorkspaceService = service;
            objective { doc /* Choose Download snapshot in the Git tab for a public branch,
                tag, or commit and selected subdirectory.
                Review recorded provenance; export changes for review in the repository owner workflow. */ }
        }
        use case openLocalFolder {
            subject system : WorkspaceService = service;
            objective { doc /* Operator authorizes a directory or a mounted parent root. Browser
                can type a location or browse from an approved root, confirm a folder in place over
                a loopback connection, see it after restart,
                and can remove its registration while retaining its files. History, drafts and index
                caches remain in server state. Opening the same directory through an alternate
                approved location returns the original project. */ }
        }
        use case synchronizeRepository {
            subject system : WorkspaceService = service;
            objective { doc /* Open an approved working tree or choose Clone repository in the
                Git tab with its selected model directory.
                Continue to browse the model while status is loading. Review the selected
                repository's branch and pending changes, edit and save the original source, and
                explicitly stage, commit and synchronize. A diverged upstream leaves local
                changes for external resolution. */ }
        }
        use case organizeModelFiles {
            subject system : WorkspaceService = service;
            objective { doc /* Select a supported authored declaration in the model tree or
                diagram. Preview the move into an existing or new SysML file. Apply it, follow
                a reference and reopen the same saved view. Undo restores the prior selection
                and project files. */ }
        }
        use case startExample {
            subject system : WorkspaceService = service;
            objective { doc /* Browse a release example, then duplicate it into a chosen editable workspace. */ }
        }
        verification bundledExampleCopy {
            subject workspace : Workspace;
            objective { verify Intent::protectedExamples; }
        }
        verification projectRoundTrip {
            subject project : Project;
            objective { verify Intent::portableProject; }
        }
        verification boundaryAndFailureChecks {
            subject project : Project;
            objective { verify Intent::confinedAccess; verify Intent::completeImport; }
        }
        verification repositorySnapshot {
            subject project : Project;
            doc /* Check advisories for absent saved-view and layout files matched by committed ignore
                rules. Check that tracked files and effective exceptions avoid an advisory. */
            objective { verify Intent::snapshotOnly; }
        }
        verification ignoredRepositoryPresentations {
            subject workspace : RepositoryWorkspace;
            objective { doc /* Check that ignored, untracked presentations beside an existing model
                are reported. Check that tracked files, unrelated files and other model directories
                do not contribute, and that status leaves the original checkout untouched. */ }
        }
        verification repositoryStatusScope {
            subject workspace : RepositoryWorkspace;
            objective { doc /* Check that changes outside a selected model folder do not affect its
                displayed counts. Check that the same changes still apply to checkout-wide Git
                action guards. */ }
        }
    }
}
