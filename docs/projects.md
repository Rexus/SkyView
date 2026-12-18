# Projects and portable workspaces

[Back to SkyView](../README.md) · [Run locally](local-development.md) · [API](api.md)

Choose a **Workspace** in the header, then choose a **Project** in the left **Projects** panel.
Use **+** beside either selector to add an item and **…** for its settings and other actions.
The project map follows the selected directory's folder and file paths. Model files and the
folders that contain them appear first at each level. Supporting files and folders use muted text.
While the page is visible, SkyView refreshes the project picker and file listings about every ten
seconds and when you return to the window. New and removed entries appear without replacing the
open document or discarding edits. Opening a link to a specific saved diagram brings up the diagram
while the project file list loads independently.
Dot-prefixed files and SkyView metadata are hidden by default. Choose **Model actions → Show hidden
files** to see them in their actual folders. Git internals and private workspace state stay outside
the project map.
Click a SysML file to preview it in the current workbench mode. SkyView shows the file name
while it loads. Double-click the file or choose **Open in new tab** to keep its tab open.
Expand a SysML file to open its **Diagrams** and **Packages** on the canvas from the indented
model branch. Both panes stay open in **Split**.
Use the file menu's **Open in Code** to read its SysML text. Supporting text and implementation
files open for reference, and the file menu can download an asset. **Model actions** creates and
imports SysML files.

A project is a directory containing model source, saved views and supporting files. A single system
model can span several SysML or KerML files. Diagram, Grid, Requirements and Code follow the
selected model file and resolve supported references across the project.

![SkyView project picker with bundled examples and import options](images/skyview-projects.jpg)

**Contents:** [Start a project](#start-a-project) · [Local folders](#local-folders) ·
[Directory format](#directory-format) · [Limits](#limits) · [Verification](#verification)

## Start a project

Use **Add project** in the selected workspace. You can add several projects and switch among them
from the project selector. Switching workspaces or projects prompts before discarding unsaved edits.

Open **Project actions → Project settings** in the left **Projects** sidebar to review the active
project's [standards bundle](standards.md#project-bundles-and-updates). For managed projects, you can
also change the name or workspace here. Model paths, history and direct links stay the same.
**Export project** downloads a ZIP.
**Remove project** removes the entry from the catalog and retains its saved directory on the server.
Save or discard drafts before removing the current project. The operator manages server folders and
legacy workspace files.

Open **Workspace actions → Workspace settings** to rename a workspace. Move or remove its projects
before removing a named workspace. The default workspace remains available for server folders and
legacy files.

| Option | What happens |
| --- | --- |
| Examples workspace | Browse the drone, inverted pendulum and starter system shipped in this build. Use **Project actions → Duplicate project** to create an editable copy in any writable workspace. |
| New project | Starts with `System.sysml`, previews an engineering template or [repository setup](#set-up-a-project-repository), or copies a bundled example into an editable project. |
| Local | Selects an approved server folder in a separate chooser and opens it in place. |
| Git | Fill in the repository once, then clone a working checkout in standalone mode or download a snapshot from a public GitHub.com or GitLab.com repository. |
| Upload | Imports a directory from a ZIP on your computer. Nested paths, binary assets, model text and view files are retained. |
| Export project | Downloads saved models, view files, layouts, supporting assets and a manifest as a ZIP for review or re-import. Save your source draft before exporting. |

### Start from an engineering template

Select **Guided MBSE**, **Professional MBSE**, **Software architecture**, or **Cyber-physical**
under **Starting point**. Preview the generated files before creating the project. Set a root
package such as `PlantControl` when you want a name other than `System`. Each template creates
editable native models in `models/` and opens its saved System overall view. The software and
cyber-physical templates include a `src/` guide for implementation files.

The root `.skyview.methodology.json` records shared settings independently of workspace membership.
It travels with Git and ZIP exports. A project with no settings uses Unrestricted SysML by default.
Open **Project settings → Methodology** to review the selected profile and dependency pins. Set a
process identifier, root package convention, or guided naming rules, then choose **Preview methodology**
and **Apply methodology settings** to write the sidecar. Existing model paths, declarations and saved views stay
in place. If someone else changes the settings before you apply them, reload and review the new version.
A project can configure names for packages, definitions, usages, model files and directories independently.
Advisory rules allow an engineer to edit the suggested name. Enforced rules apply to the named guided
editing operations. Code editing and native SysML validation use the language's rules.

Use **Engineering packages** in Methodology to extend an existing model. Select the file and its
native package, then select the concerns you want to add. The preview shows the names and owner.
Applying adds only the proposed package declarations. If the source changes after preview, reload
before applying. You can continue to edit inside those packages in Diagram or Code.

A project can carry dependency pins for a library that still needs to be acquired.
For [SkyViewAaC](../libraries/skyview-aac/README.md), Methodology shows whether the vendored
library source matches the declared pin. This check is independent of native project validation.

For **Download snapshot**, enter a public HTTPS repository URL such as `https://github.com/owner/repository`,
its branch, tag or commit, and the model directory. Leave the ref blank or enter `HEAD` to use the default
branch. Leave the directory blank or enter `.` to use the repository root. SkyView resolves the ref to a
full commit ID before downloading [1][2]. The project bar shows the
imported ref, commit and directory; the manifest preserves the complete provenance. A branch moving
later cannot silently change the imported files. Import again to create another independent snapshot.
This action is also available on hosted SkyView. Use **Upload** for a ZIP of a private or
self-hosted repository.

After import, **View files may be missing** appears in the Project pane if a
committed `.gitignore` rule matches a saved-view or layout path absent from the snapshot. Open
the warning to see example paths and matching rule files, including rules above the selected
model directory. If you have those files locally, track and commit them to share them in a
snapshot, or export the source project as a SkyView ZIP and use **Upload**.

For both ZIP and Git imports, one common enclosing archive folder is removed before selecting the
requested directory. For example, `repo-main/models/cart/Plant.sysml` with directory `models/cart`
becomes `Plant.sysml` at the new project root. Exported SkyView ZIPs include a root manifest, so their
relative directory structure is retained without removing a meaningful model folder.

Each import creates a new project ID. It never replaces an existing project. Switching projects asks
before discarding an unsaved source draft and clears the previous model's undo and validation state.
In single-user mode the browser tab remembers the last model, diagram and workbench mode of recently
opened projects. SkyView reads the project's current files when you return and falls back to its
available models if the last file was removed.

The Examples workspace is built in and read-only. Upgrades show the new release's embedded
examples automatically. Copies and previously imported projects live in the account workspace and
can be edited, moved, exported or removed independently. Select the example under **Starting point**
in **Add project → New project** to copy it into the current editable workspace.

Use a [Git checkout](#work-with-a-git-checkout) when you need to edit and synchronize a repository.

### Set up a project repository

In **Add project → New project**, choose **Blank project** or an engineering template and turn on
**Include repository folders**. Choose **Preview files** to see the starting model and the paths
for contracts, developer-owned source, generated artifacts, deployment and verification. The project
records the build's standards release and lock digest in `skyview.standards.json`.

Use the SkyView executable for the same setup directly in a local directory. From the parent
directory of your new project, preview the `control` directory with a `Control` root package:

```bash
skyview repo plan -project-dir control -template software-architecture -root-package Control
```

After reviewing the files, run the matching initialization with `-apply`:

```bash
skyview repo init -project-dir control -template software-architecture -root-package Control -apply
```

`repo init` without `-apply` also previews the files. Both commands accept `-json` for a sorted
report with the scaffold's SHA-256 digests. A repeated apply with the same options skips exact
matches and publishes any missing files. Keep the chosen parent directory in place and use the
same SkyView build to reproduce the original scaffold. Setup works offline.

Run the standalone native validator from the project root after installing the project's pinned
standards bundle. The generated POSIX helper delegates to the SkyView executable on your PATH.

```sh
sh scripts/skyview-repo validate -report validation.json
```

From an existing checkout, preview optional folders with `skyview repo plan -adopt`, then run
`skyview repo init -adopt -apply` to add missing guides. Adoption keeps existing models, files,
standards pins and other metadata. Review and manage the resulting files with your usual Git
workflow. See [Local folders](#local-folders) to open the result in the workbench.

### Inspect and generate an HTTP contract

Declare and vendor the [SkyViewAaC library](../libraries/skyview-aac/README.md) to use the
standalone contract commands. From the project root, run:

```sh
skyview repo contract
skyview repo generate
skyview repo generate -apply
skyview repo verify
```

`contract` validates the saved native model with the project's standards pin and emits typed
mappings, source locations, relationship endpoints and exact input digests. `generate` previews
files and their checksums. `-apply` writes the reviewed outputs into `generated/aac/` with a
versioned manifest. Keep implementation work in `src/`. A repeat with identical input is
idempotent. Publication refuses files it cannot verify as generated.

After an accepted model change, preview regeneration with `skyview repo sync`. Apply it with
`skyview repo sync -apply` after reviewing the plan. Sync requires the previous output to
match its manifest and retains the old directory at the reported `backupPath`. If publication
is interrupted after cutover, the report and `generated/.skyview-aac-lock` identify the recovery
directory. Preserve the recorded trees while resolving the interruption.
Recovery trees stay on local disk and are excluded from project ZIP exports.

The HTTP adapter generates Go, Python and C#/.NET 10 GET and POST stubs with OpenAPI 3.1.1.
Each operation requires an explicitly annotated port usage on an implemented part and a literal
HTTP path. Supported payloads use native Boolean, Integer, Real and String values, including
directly declared record fields. Select query or JSON request binding and the success status
explicitly for record operations. Stubs return deterministic placeholders. Resolved HTTP
connections and local allocations are recorded in `http-topology.json`. The listener defaults to loopback. Set
`SKYVIEW_AAC_LISTEN` to an explicit IPv4 address and port for an isolated integration run.

The in-process adapter generates callable scalar placeholders in C, C++ and Rust. The
[robot arm reference](../examples/architecture-robot-arm/README.md) uses `-ros2-interfaces` to
generate the declared ROS 2 interface package from the model. Use `-ros2-simulation` for interfaces
plus C++ or Python skeletons and launch files for explicitly allocated simulation nodes. Keep the
same flag when you sync or verify those artifacts. Requests for unsupported mappings return a diagnostic.

`verify` checks the current file hashes and independently compares the published OpenAPI, function
contracts or ROS 2 declarations with the native model. The JSON report records native validation,
the configured methodology, architecture conformance, and whether behavioral verification ran.
Unrestricted SysML adds no methodology rules. A configured profile without a verifier returns an
unavailable result for that stage. Integration and requirement behavior have their own executable tests.

## Local folders

A local folder is on the **computer running SkyView**. In WSL this is the Linux environment.
For example, a Windows folder under `C:\Users` is available under `/mnt/c/Users` in a standard
WSL setup. A browser on another computer can upload its project as a ZIP.

1. Run the standalone service at its loopback address and choose **Add project → Local**.
   Enter a display name or leave it blank to use the folder name. Choose **Browse…**.
2. Choose an approved location or one of your **Recent folders** from this browser session.
   Select a child folder with a click or Space. Double-click it or press Enter to browse its contents.
   Use **Parent folder**, the breadcrumbs, or **Refresh folder** as needed. You can also type
   a **Server folder path** and press Enter. Absolute and `~/` paths must resolve inside the approved root.
3. Choose **Select folder** to return the directory to the form, or **Cancel** to keep your previous
   choice. Use **Open folder** in the form to register the directory. Saves edit its files
   directly. An open read-only mount supports inspection. SkyView keeps the registration, drafts,
   source history and index caches in the server's data directory. Portable view and layout files
   belong to the project.

Opening the same model directory from another approved location returns the existing project. Its
name, workspace and links stay the same. A different model directory, worktree or clone is a separate
project. Removing a local registration leaves the original files and private history in place.
Reopening the folder restores the project identity and makes that history available again.

### Approve a directory on the native host

Start the native single-user binary with `-local-folder-approvals` and the workspace you want
to use. On the same host, run the approval command in a second terminal. The workspace must
already exist. For example, from the repository root on Linux or WSL:

```sh
go run ./cmd/skyview -addr 127.0.0.1:8081 -workspace ./workspace -local-folder-approvals
```

```sh
go run ./cmd/skyview local-folder authorize -workspace ./workspace -name models -directory "${HOME}/models"
```

In the picker, choose **Refresh approved locations** and then **models**. Keep the same workspace
and flag when restarting SkyView.
The host terminal grants an exact directory. The browser only browses and opens approved locations.
Hosted mode uses its account workspaces. Container deployments use explicitly mounted roots.

To withdraw an approval, stop SkyView, remove that approval's record from the workspace's
`.skyview/local-folder-approvals/` directory, then restart. For the example above the record is
`models.json`. This removes access through that approval and retains the project files.

### Keep a fixed set of roots

```sh
go run ./cmd/skyview -addr 127.0.0.1:8081 -project-root models="${HOME}/models"
```

Repeat `-project-root NAME=PATH` to approve more roots. The selected root and its project paths must
remain available at the same locations on restart. When a root is configured, SkyView requires a
loopback listener and accepts connections only from the same host. Keep that listener private.
To expose one named project directly at startup:

```sh
go run ./cmd/skyview -addr 127.0.0.1:8081 -project cart=./examples/inverted-pendulum
```

Choose `cart` in the **Default workspace** project selector. Repeat `-project NAME=PATH` for more folders. Names use letters,
digits, dashes or underscores. This opens the actual directory: saves change its files directly,
including files in an existing Git checkout. Use **Examples** when you want an independent copy.
The picker accepts paths under approved roots and rejects symbolic links in subfolder paths.
Removing the project from the picker retains its files.

For standalone Podman on Linux or WSL, bind-mount the authorized host directory and approve its
**container** path. Use host networking and an explicit loopback `-addr` so SkyView sees local
connections directly. Keep the `/data` volume across replacements. The existing `projects` folder is
mounted read/write for in-place saves.

```sh
podman run --rm --network host --userns=keep-id:uid=65532,gid=65532 \
  -v skyview-workspace:/data:U -v "$(pwd)/projects:/projects:Z" \
  skyview:local -addr 127.0.0.1:8081 -project-root host=/projects
```

With Docker Engine on Linux, also use host networking and grant the container's UID/GID 65532 access
to the mount. On SELinux systems `:Z` labels a mount for one container. Adding `:ro` lets SkyView
browse and read the files, and the filesystem rejects saves to the mount. The ordinary named volume
in the [run guide](local-development.md) suffices for uploads, snapshots and examples.

### Work with a Git checkout

1. In standalone mode, open an approved checkout or model folder with **Add project → Local**.
   For a remote checkout, choose **Add project → Git**, enter its HTTPS or SSH URL, optional branch and
   model directory, then choose **Clone repository**. The clone action uses a branch name. Leave it blank
   to use the remote's default branch. Native installs use the Git executable on
   the server's `PATH` (`git.exe` on Windows). A standalone container uses the Git bundled in the
   image. Use the loopback launch shown above for standalone repository operations in a Linux container.
2. Before editing, review the project source, model directory, origin and current branch under
   **Projects**. Ahead and behind refer to the locally recorded upstream. Fetch to refresh that
   record. You can keep browsing the model while Git status loads. After a timeout, use **Refresh
   repository status** to try again. A repository metadata error requires fixing the checkout first.
   Saving a model writes the working files directly and refreshes the project index.
3. Stage the intended model changes and enter a commit message. Review anything already staged in
   the checkout before committing. Use **Pull** to accept an available fast-forward, **Push** to
   publish commits explicitly, or the branch picker to switch among available branches.
4. If a branch diverges or a change is rejected, finish the operation in the terminal. After
   resolving it, refresh Git status in SkyView. The workbench preserves local files and commits.

When you open a model subdirectory, the Repository panel labels its change counts **Model directory**.
Branch and upstream information covers the checkout. Git checks the entire checkout before applying
an action, including changes outside the selected model directory.

Expand **Ignored SkyView files** in the Repository panel if it appears. It shows existing saved
views and layouts in the selected model directory that Git ignores and does not track. To share
those files, review which ones should be tracked, or export the project as a SkyView ZIP.

For private repositories, configure the account running SkyView on the host. For HTTPS, set
`SKYVIEW_GIT_CREDENTIAL_HELPER` to an installed supported system helper such as `manager` or
`libsecret`. Use `SKYVIEW_GIT_CA_FILE` when an HTTPS remote uses a private CA. For SSH, give the
service access to its user's SSH agent (`SSH_AUTH_SOCK`) and known host keys. Set
`SKYVIEW_GIT_SSH_KNOWN_HOSTS` when the service uses a separate known-hosts file. Enter repository
URLs without passwords or tokens. Clone and sync actions are for the standalone operator. Hosted
workspaces can continue to import snapshots and ZIPs.

## Directory format

Managed projects live under `<workspace>/projects/<id>/`. Example contents:

```text
.skyview.project.json
.skyview.palette.json
models/Plant.sysml
models/.Plant.views.json
assets/reference.png
README.md
.skyview/layouts/models/Plant.layout.json
.skyview/history/<source-path-hash>/...
```

`.skyview.project.json` version 1 stores a display name and origin (`new`, `example`, `upload` or `git`).
SkyView keeps reading and saving existing undotted manifests, palettes, and view files at
their original paths. New files use dot-prefixed names. If both names exist, the dot-prefixed
file takes precedence. New projects and project ZIP exports use the dot-prefixed manifest.
Workspace names and IDs are stored in `.skyview/workspaces.json` at the server data root. Managed
projects record their `workspaceId` in the on-disk manifest. A missing ID means **Default workspace**.
ZIP exports omit the server workspace ID, and imports use the selected destination workspace.
Removing a managed project marks its manifest with `removed: true`. To restore it, stop SkyView,
remove that flag, and set `workspaceId` to an existing workspace or omit it for the default.

A managed ID is its directory name. Display names may repeat. Imported origin metadata is descriptive
and grants no access to a path, repository or account. A configured local folder needs no manifest.
To make a managed project visible after copying it into the catalog, copy its files first and
publish its valid project manifest last. A directory without a manifest stays out of the picker.

Native `.sysml` files own model meaning. [Shared-view sidecars](model-exchange.md) own selections and
layout. Interactive diagram layouts remain under `.skyview/layouts/`. ZIP exports include layouts and
supporting files but omit Git metadata and SkyView's private revision history. They are reviewable
snapshots, not complete backups. Back up the whole workspace and any separately configured folders
while SkyView is stopped to retain history too.

Existing files at the server data root remain accessible as **Workspace files** within **Default workspace**,
using their original paths and history. Server-configured folders also start in **Default workspace**. The old `/api/files` routes and CLI behavior remain supported. Those legacy routes
list only root-level models; new projects support nested paths. Existing workspace data is not moved.
The versioned example sources now live under [`examples/`](../examples/) and are embedded in builds.

## Limits

- ZIPs: 64 MiB compressed and selected expanded content, 16 MiB per file, 4,000 archive entries.
  At least one visible `.sysml` model is required; its text must be UTF-8. Binary supporting files are allowed.
- SkyView confines project file operations and import staging to their selected directories.
- Imports reject traversal, absolute paths, symlinks, special files, reserved Windows names and
  duplicate/case-colliding paths. A failed import publishes no partial project. Imported files are data;
  SkyView does not run them. Local folders are trusted operator inputs; concurrent external filesystem
  changes are not a supported synchronization mechanism.
- Model files stay separate. The workbench resolves supported types and relationships across
  the selected project's SysML files. The official checker and Code reference index use the
  complete project snapshot. Diagram and Grid stay scoped to the open file. Use **Rename symbol**
  in Code when a declaration is referenced by other model files.
- Local mode uses a single user's catalog. Hosted mode restricts each catalog to the signed-in account.
  Projects within an account share that account's permissions.
- The editor modifies SysML sources. Supporting files open as read-only references and travel
  with ZIP exports. The server opens model and supporting files through a filesystem handle rooted
  at the selected project. Reads reject symbolic links and special files.

## Verification

The native [project contract](../architecture/models/ProjectWorkspaces.sysml) defines PW-01–PW-06.
Its complete source passed the published SysML v2 pilot 2026-04 checker with standard libraries on
2026-12-03, with no reported model errors or warnings. The implementation map is in the
[architecture guide](../architecture/README.md).

| Contract | Executable evidence |
| --- | --- |
| PW-01: preserve paths, source, assets and views | `TestPortableProjectRoundTrip`, `TestProjectLifecycle`, `TestProjectCLIExchange` |
| PW-02: confined access, sibling isolation | `TestArchiveBoundaries`, `TestResolveRejectsSymlinks`, `TestProjectArtifactReadConfinement`, `TestLocalFolderAndStateConfinement`, `TestNestedHistoryIsolation`, `TestProjectLifecycle` |
| PW-03: complete publication only | `TestRejectedImportsPublishNothing`, rejected upload and restart checks in `TestProjectLifecycle` |
| PW-04: pinned snapshot without remote writes | `TestRepositorySnapshot`: both provider adapters, slash-containing refs, commit-pinned retrieval, host/redirect restrictions |
| PW-05: workspace selection and project identity | `TestWorkspaceCatalogPreservesProjectIdentityAndPortability`, `TestCatalogSettingsAndRemoval`, and `web/tests/projects.test.mjs` |
| PW-06: protected templates, tree and independent copies | `TestBundledWorkspaceTreeAndCopy`, `TestBundledExamplesAreIndependent` |

The standalone local-folder checks cover loopback access, registration persistence and Git status.
Native AlmaLinux and rootless Podman both opened an approved checkout, saved a model change in place
and reported the edit without modifying the checkout index.

The current browser check opened the bundled pendulum, followed links across model files and into
its simulation, and duplicated it into an editable workspace. Earlier browser checks also exported
and uploaded a project ZIP and imported the public SkyView GitHub
`main` branch's `workspace` directory at commit `b7ab4021222b0a170fc70108fea6fe99843a556d`.
The imported drone loaded with zero diagnostics and five subsystem nodes. Final-build browser checks
also exercised unsaved-draft switch cancellation, inline lint hover/jump/correction without saving,
revert, and the saved-project download button. The Docker image was built
with Go 1.24 and checked for all three bundled examples, a configured bind-mounted folder, ZIP export
and project survival after container removal/recreation with the same named volume. Disposable test
containers and their volume were removed. GitLab protocol behavior
is covered by controlled HTTP tests; a live GitLab import has not been checked. These checks establish
project storage and supported UI behavior. For hosted account checks, see the [deployment design](../architecture/README.md#deployment).

## References

1. GitHub, [repository ZIP archives](https://docs.github.com/en/rest/repos/contents#download-a-repository-archive-zip).
2. GitLab, [repository archives](https://docs.gitlab.com/api/repositories/#get-file-archive) and
   [commit lookup](https://docs.gitlab.com/api/commits/#get-a-single-commit).
