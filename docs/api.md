# SkyView HTTP API

[Back to the project README](../README.md)

This is the application's own project and file API. It is not documented as an implementation
of the OMG Systems Modeling API and Services specification.

Paths are relative to the SkyView server address. `{name}` identifies a workspace `.sysml` file.
Request and response details are defined by [the handlers](../internal/server/handlers.go)
and [the frontend client](../web/src/api.ts).

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/health` | Service health |
| GET | `/api/about` | Embedded build identity, deployment mode and current account |
| GET | `/api/help` | Embedded Markdown guide for the active deployment mode. The Help menu, tour and field help use the same local content. |
| GET, PUT | `/api/help/tour` | Read or set the current account's tour preference. PUT accepts an `enabled` boolean. |
| GET | `/api/files` | List workspace models |
| POST | `/api/files` | Create a model or import content |
| GET | `/api/files/{name}` | Read source, parsed model and diagnostics |
| HEAD | `/api/files/{name}` | Read the saved source fingerprint in `SkyView-Source-Revision` |
| PUT | `/api/files/{name}` | Save source |
| DELETE | `/api/files/{name}` | Delete a model, its layouts and history. If supplied, `If-Match` must match the current source revision. |
| GET | `/api/files/{name}/download` | Download model source |
| POST | `/api/files/{name}/element` | Add an element |
| PATCH | `/api/files/{name}/element` | Edit element fields |
| GET | `/api/files/{name}/element/delete-impact?id=` | Preview semantic deletion against the saved source revision |
| DELETE | `/api/files/{name}/element?id=` | Delete an element by ID |
| POST | `/api/files/{name}/connection` | Add a connection |
| GET | `/api/files/{name}/flow-endpoints?parent=` | List resolved streaming endpoints in an owning scope |
| POST | `/api/files/{name}/relationship` | Add a supported native relationship by endpoint IDs |
| PATCH | `/api/files/{name}/relationship` | Change the endpoints of an existing native relationship |
| PATCH | `/api/files/{name}/part-owner` | Nest a named part in an eligible sibling or lift it to the enclosing owner |
| GET | `/api/projects/{project}/files/{name}/move-file-options?id=` | List destinations for a supported declaration |
| POST | `/api/projects/{project}/files/{name}/move-file-preview` | Verify a cross-file move and preview affected files and layouts |
| POST | `/api/projects/{project}/files/{name}/move-file-apply` | Apply a verified cross-file move and return the destination document |
| POST | `/api/files/{name}/project-edit/replay` | Undo or redo a source edit with its saved diagrams |
| POST | `/api/files/{name}/satisfy` | Add a satisfaction link |
| GET/PUT | `/api/files/{name}/layout` | Read diagram layout and scope arrangements, or save layout geometry and notes |
| PATCH | `/api/files/{name}/layout` | Remember a Model diagram arrangement for one scope |
| GET | `/api/projects/{project}/files/{name}/view-coverage` | Report how the file's model content is represented in the project's saved views |
| GET | `/api/files/{name}/history` | List model snapshots |
| POST | `/api/files/{name}/restore` | Restore a model snapshot |
| POST | `/api/files/{name}/validate` | Parse submitted source and return diagnostics |

Deletion impact takes the saved source revision in `If-Match` and returns
`{ownedDeclarations, blockers}`. The impact includes `omittedEntries` when confirming would clear
saved omissions. Deletion rechecks resolved inbound references, selections in saved views and
layout drafts before it writes. Resolve each blocker before retrying.

View coverage returns a `state` of `ready`, `partial`, or `pending`, and lists the model entries for
the selected file. Each entry has a `key`, `name`, `kind`, `status`, and matching `views` identified
by their file and view ID. The report checks a relationship's selection separately from its endpoints.
An explicit omission is reported for the view that records it. The response can report unavailable
evidence without changing model or view files.

Relationship creation takes `{kind, parent, sourceId, targetId}` and the saved revision in
`If-Match`. It validates roles and scope and returns the new declaration's
`addedElementId` with the updated file. Compound creation on `/element` accepts a
compatible local sibling `linkTo` endpoint and returns `addedRelationshipId` alongside the new
element. `linkKind` defaults to `satisfy`. Use `allocation` for a new part linked from an action,
`derivation` for a new derived requirement linked from the original requirement, or `verify` for a
new requirement linked from a verification case with one explicit objective.
For `kind: "interface"`, send `{kind, parent, from, to}`. Each end identifies its part
and port as `{nodeId, portId}`.

For `kind: "flow"`, use the occurrence IDs from `GET /flow-endpoints?parent=…` for
`sourceId` and `targetId` and include the shared `payloadId` for both endpoints. The catalogue
includes directions and resolved payload types. An
optional `relationship` query parameter also returns the selected endpoints and payload of an
existing typed flow. Send the saved revision in `If-Match` when requesting the catalogue.

For `kind: "message"`, send the explicit event IDs as `sourceId` and `targetId` and the
item definition's ID as `payloadId`. The server verifies their participant roles and scope.

For `kind: "derivation"`, send the original requirement usage as `sourceId` and the
derived requirement usage as `targetId`. Both must be direct members of the selected
writable package. SkyView writes the standard Requirement Derivation metadata and end roles.

Endpoint edits send `{id, sourceId, targetId}` with `If-Match`. Port connections can instead
use `{id, from, to}` with port feature paths. The write preserves the relationship ID and
payload type. Saved connectors that can be attached to the new ends are updated along with the
source. When a saved view cannot accommodate the edit or a current draft would be affected, the
request identifies the view or file before writing.

Endpoint edits and relationship deletion return `projectEditToken`. When saved presentation
files change, `affectedViewFiles` lists their owning source paths. Send `{token, direction}` to
the replay route, with `direction` set to `"undo"` or `"redo"`. Replay restores the exact source
and saved presentation bytes within the current server session. Conflicting intervening changes
return HTTP 409.

Part moves send `{id, parentId}` with the saved source revision in `If-Match`. SkyView checks
the original bindings against the pinned native checker and verifies them after the move.
It can update qualified references in other project SysML files while the declaration remains
in its owning file. A successful response includes `movedElementId` and `projectEditToken`.
Use the same replay route to undo or redo the move. Replay returns the part identity for the
restored state and the owning files of any affected layouts.

Move to file offers destinations with `GET /files/{name}/move-file-options?id=…`. It returns
the existing files with their package and file-root choices, available project folders and a
suggested filename. `POST /files/{name}/move-file-preview` accepts `{id, destination}` and the saved
source revision in `If-Match`. For an existing file, send `{file, ownerId?}` as the destination.
For a new file, send `{file, newFile: true, package?}`. An empty owner or package selects a file
root. The preview includes old and new qualified names, rewritten reference count and affected
file paths. Send `{token}` and the same `If-Match` to `POST /files/{name}/move-file-apply`.
The returned document opens the destination and identifies the moved part. Use the existing
project edit replay route on either file. Undo opens the original file and removes a newly
created destination. Redo opens the destination. The server rechecks changed source, saved
views and current drafts before publication.

To create a named comment, send `{kind: "comment", parent, about, commentText}` to
`POST /element`. To create a marker application, send `{kind: "metadata", parent, about, type}`
with a visible marker metadata definition. `about` identifies the target by element ID.
`PATCH /element` accepts `{id, commentText}` for an existing named comment. Annotation
mutations require the saved revision in `If-Match`.

The same `POST /element` route accepts case members identified by `{kind, parent, targetId, name?}`
and the saved revision in `If-Match`. Use `actor` to add a named actor typed by a visible part
definition, or `subject` to bind a use-case subject to an existing part usage. A new subject takes
an optional name. Setting an existing supported subject preserves its identity.
Use `objective` on a verification case usage with a requirement usage as the target.
The response identifies the saved member with `addedElementId`.
Adding the objective also creates its SysML verification link and returns `addedRelationshipId`.

## Access

Local Go and local containers run in single-user mode. With the [hosted deployment](../deployment/caas/),
all application routes use HTTP Basic authentication over HTTPS. The account owns its workspace and
project routes, including the legacy aliases. `/api/health` remains available to probes without credentials
and returns only service status.
Hosted requests receive `429` with `Retry-After` when the password verification queue is full.

`/api/about` responds with `{build, mode, account}` and uses `Cache-Control: no-store`. The account
is `local` in single-user mode and the authenticated username in hosted mode. `build` is the
same identity returned by `skyview version -json`. See [build identity](../CONTRIBUTING.md#build-identity).
Its `copyright` field is the short project display label. The bundled license is available at
`/LICENSE`. The in-app credits read their Markdown from `/CREDITS.md`.

## Project routes

All file routes above and shared-view routes below also exist under
`/api/projects/{project}/files/...`. Use that form for new clients. `{project}` is a catalog ID;
`{name}` is a project-relative path encoded as **one URL segment**, e.g. `models%2FPlant.sysml`.
`workspace` addresses legacy root-level files. Project selection never changes another request's root.

| Method | Path | Body / result |
| --- | --- | --- |
| GET | `/api/projects` | Workspaces and projects, including the read-only Examples workspace. Built-in entries include `readOnly: true`. `localFolders` indicates that the standalone picker is available. |
| GET | `/api/project-templates` | Available engineering template IDs, names and descriptions |
| POST | `/api/project-templates/preview` | JSON `{template?, rootPackage?, repositoryTemplate?}` returns the planned file paths and default view without creating a project. Omit `template` for a blank repository starting point with `repositoryTemplate: true`. |
| POST | `/api/projects` | JSON `{name, workspaceId?, example?, template?, practice?, rootPackage?, repositoryTemplate?}` creates a project. Choose an example, a template, or a practice checkpoint (`requirements`, `context`, `architecture`, `detailed-design`, `verification`). Optional repository folders can accompany a blank project or a template. Specify a root package with either template or repository setup. |
| GET | `/api/projects/{project}/methodology` | Effective `settings`, `revision`, profile availability and declared realization library status |
| PUT | `/api/projects/{project}/methodology` | Save portable methodology settings using `If-Match` from the last read |
| GET | `/api/projects/{project}/files/new-options` | Current filename and starter-package suggestion. Optional `file` and `id` select the source context. |
| GET | `/api/projects/{project}/files/{name}/engineering-packages` | Source revision, eligible top-level owners, and supported engineering packages. |
| POST | `/api/projects/{project}/files/{name}/engineering-packages` | Preview `{owner, packages: [{concern, name}]}` with an exact source `If-Match`. Returns the declared additions and `previewRevision`. |
| PUT | `/api/projects/{project}/files/{name}/engineering-packages` | Apply that selection with the same `If-Match` and `previewRevision`. Returns the saved file. |
| GET | `/api/projects/{project}/engineering-overview` | Project profile, inventory state and linked model declarations and saved views |
| GET | `/api/help/assistance` | Account-local `settings` and `revision`. A new account starts in Tips mode. |
| PUT | `/api/help/assistance` | Save `{mode, disciplines?}` for the current account using `If-Match` |
| GET | `/api/local-folders` | `{roots, localApprovals, approvalWarnings}` without a query. With `root` and optional `path`, returns the selected approved `{path, folders}` and `readOnly: true` for a detected read-only mount. |
| GET | `/api/projects/{project}/source-index/inventory` | Background inventory `{state, files: [{name, kind, size, modified}]}`. Model and supporting files are distinguished. Supporting file contents are excluded. |
| POST | `/api/projects/{project}/source-index/retry` | Queues a background recheck and repair of the current source index. Returns 202. |
| POST | `/api/projects/local` | JSON `{root, path, name?, workspace?}` opens the original folder and persists a catalog registration. Returns 200 for a folder already registered. |
| GET | `/api/projects/{project}/git-status` | Standalone checkout status, available branches, source kind, location, model directory, sanitized origin and action availability. See [Git status reads](#git-status-reads). |
| POST | `/api/projects/{project}/git/actions` | JSON `{action, branch?, message?}`. Standalone actions are `stage-model`, `commit`, `switch`, `fetch`, `pull`, `push` and `publish`. Returns updated Git status. Pull only accepts a fast-forward. |
| GET | `/api/projects/{project}/files` | Model files, optional `defaultView: {file, id}` for bundled examples and optional `sourceIndex` with `state`, `completed`, `total`, `nativeRuns`, `indexedFiles`, `watchEvents`, `watching`, `inventoryCount` and `inventoryState`. The three counters cover this project's native attempts, files processed for semantic indexing and coalesced filesystem notifications since startup. |
| GET | `/api/projects/{project}/tree` | `{entries: [{name, kind, skyview?}]}` with actual project-relative paths and kinds `directory`, `model`, and `file`. `skyview: true` marks the manifest, palette and view sidecars, including legacy names. The UI can reveal dot-prefixed paths and these sidecars in place. |
| GET | `/api/projects/{project}/artifact?path={path}` | Read a UTF-8 project file. Add `download=1` for an attachment. |
| POST | `/api/workspaces` | JSON `{name}` creates a named workspace |
| PATCH | `/api/workspaces/{workspace}` | JSON `{name}` renames the workspace and preserves its ID |
| DELETE | `/api/workspaces/{workspace}` | Removes an empty named workspace. A populated workspace returns `409` |
| PATCH | `/api/projects/{project}` | JSON `{name?, workspaceId?}` changes a managed project's settings and preserves its ID |
| DELETE | `/api/projects/{project}` | Removes a managed project from the catalog and retains its files |

Methodology settings are stored in the project's `.skyview.methodology.json`. A project without
the sidecar has revision `default` and uses Unrestricted SysML. This read leaves the filesystem
untouched. Saving metadata uses the exact observed revision and leaves model source and layouts
intact. A stale revision returns 409. Profile availability describes support in the installation.
Dependency pins are project metadata. If the project declares SkyViewAaC, the response also
includes `realizationLibrary` with its local path and pin status. This read only inspects the
vendored source. Normal native project validation checks the model and its imports.

Optional `settings.naming` maps `packages`, `definitions`, `usages`, `files` and `directories` to
`{style, enforcement}`. Styles are `pascal-case`, `camel-case`, `snake-case`, `preserve`, and
`kebab-case` for filenames and directories. Use `advisory` to suggest names and `enforced` to check
supported guided edits. Package and file suggestions use the shared settings. Package apply returns
409 if the saved source or methodology settings changed after preview.

Engineering overview entries identify a declaration by file, source line and qualified name when
available, or a saved diagram by file and view ID. The response includes shared naming rules and
reports `ready`, `partial`, or `pending` according to the available project evidence.

Assistance modes are `guided`, `tips`, `professional` and `custom`. Custom accepts optional
discipline overrides with `guided`, `tips` or `off`. Settings live in the current account workspace
and a stale revision returns 409. Project exports contain project settings and model assets.

The local folder routes operate on approved standalone directories. For native approvals,
use the host-terminal workflow in the [local folder guide](projects.md#local-folders).
| PATCH | `/api/projects/{project}/workspace` | JSON `{workspaceId}` reassigns a managed project and returns its metadata |
| POST | `/api/projects` | JSON `{name, example?, workspaceId?}` creates an independent project, optionally copied from a bundled example |
| POST | `/api/projects/upload` | Multipart `file` (ZIP), `name`, `directory`, optional `workspaceId`; name optional when ZIP has a manifest |
| POST | `/api/projects/git` | JSON `{name, repository, ref, directory, workspaceId?}`; resolves and imports a public snapshot |
| POST | `/api/projects/git/clone` | JSON `{name, repository, ref?, directory?, workspaceId?}`; registers a standalone Git clone with the selected model directory. |
| GET | `/api/projects/{project}/export` | ZIP of saved source, views, layouts, assets and manifest |
| GET | `/api/projects/{project}/palette` | Effective language keyword colours, overrides and revision |
| PUT | `/api/projects/{project}/palette` | Save `{version: 1, colours: {keyword: "#rrggbb"}}` with the current `If-Match` revision |
| GET | `/api/examples` | `{examples: [{id, version, name, origin}]}` |

`sourceIndex.phase` can be `inventory`, `queue`, `native`, `processing`, or `publication`.
The phase is optional when no work or failure is being reported. The optional `queueMs`,
`nativeMs`, `processingMs`, and `publicationMs` report elapsed time by phase for the current
preparation. `nativeBudgetMs` describes the effective checker deadline after slot acquisition.
An unavailable index can include `failure: {code, message}`. A `timeout` remains associated
with the saved snapshot until a Retry request or a change to the source or toolchain inputs.
Index status describes availability of reference data. Validation findings come from the
separate validation endpoints.

The diagram node and saved view preview endpoints accept an optional `SkyView-Preview-Palette`
header with the same JSON format. It colours the returned drawing for the request. A `PUT` to the
project palette publishes the colours used by subsequent requests.

Creation returns 201 with metadata. A missing `workspaceId` selects `default`, and an unknown
workspace ID returns 404. Existing project IDs and file routes are stable across reassignment.
When a Git Snapshot import finds missing paths matched by a committed `.gitignore` rule, its
project metadata includes `gitIgnoreWarnings: [{kind, path, ruleFile, count}]`. The optional list
contains one example per affected kind (`saved-views` or `layouts`), with paths relative to the
repository root. Each count covers the matching paths for that kind.
ZIP exports strip server workspace membership and Git Snapshot warnings. Invalid imports return 400 without publishing a project;
unknown project IDs return 404. Local-folder routes require configured standalone roots, a loopback
listener and a loopback connection. Local Git status also requires a loopback connection. See the
[project guide](projects.md) for path selection rules and archive limits.
The CLI's `import` and `export` accept `-project ID`; `-name` may contain nested paths.

### Git status reads

A completed read returns `200`. An ordinary folder also returns `200` with `status: null`.
When a checkout scan needs longer, `202` includes `pending: true`, `status: null` and
`Retry-After`. Poll the same route to collect the result. A `429` with `Retry-After` means
the available scan slots are in use. Requests for the same registered checkout share an
active scan, and the server keeps its result briefly for polling. Use `?refresh=1` on the
first request of an explicit refresh to skip a finished result. Follow-up polls use the
plain route.

When a project selects a model subdirectory, completed status and action responses include
`statusScope: "model"`. `staged`, `modified`, `untracked`, and `conflicts` cover that directory.
Branch, revision, upstream and ahead/behind cover the checkout. Git actions check the complete
checkout before writing.

A completed checkout status can include `status.ignoredModelFiles: [{kind, path, count}]`.
Each row covers existing, ignored and untracked files for one kind (`saved-views` or `layouts`)
and gives one example path relative to the selected model directory. Status remains available
when this advisory cannot be collected within its read limit.

A checkout read failure returns `503` with its cause. A scan that reaches its deadline returns `504`.

## Shared views

See [Model exchange and shared views](model-exchange.md) for the CLI, versioned configuration,
ownership and current rendering limits.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/files/{name}/diagram/nodes` | Native compartment glyphs keyed by model ID; source `If-Match` required |
| POST | `/api/files/{name}/diagram/action-flow?scope={scope}` | Derive the supported action flow for draft `{content}`; saved source `If-Match` required |
| GET | `/api/files/{name}/view-members?parent={selector}` | List selectable effective members of a declaration or occurrence using the current source `If-Match` |
| POST | `/api/files/{name}/views/preview?view={view}&format=scene` | Validated native nodes, annotation frames, edges and canonical SVG for the same draft |
| POST | `/api/files/{name}/views/preview?view={view}&format=scene&draft=1` | Preview a view against unsaved source with `{content, config}` and the saved source `If-Match` |
| GET | `/api/files/{name}/views` | Download the exact shared-view sidecar |
| PUT | `/api/files/{name}/views` | Validate and publish selections; `If-Match` must contain the source `revision` |
| POST | `/api/files/{name}/views/preview?view={view}` | Validate/render a complete draft config without saving; source `If-Match` required |
| GET | `/api/files/{name}/views/{view}` | Render the selected view as SVG, identical to the CLI |

The unsaved-source previews do not write source or layout and do not participate in saved
scene revalidation. A named view keeps its explicit selections and authored geometry for
members that can be resolved in the draft. The browser keeps its last usable drawing when
an unsaved draft cannot be rendered.

The member list supplies a saved-view `key`, an occurrence or declaration `id`, a display name,
kind and the owning file. Contextual occurrences also carry `declarationId` for opening their
native source. An ambiguous or missing parent returns 422. A source revision mismatch returns 409.

Scene nodes carry their `elementId` for selection, `declarationId` for contextual occurrences,
a view key, parent key,
absolute geometry, native port handles and the canonical per-node SVG glyph. Edges retain native
relationship identity/direction and their canonical drawing. `scene.svg` is the exact full export for
that validated view. The browser attaches these objects to its common interactive canvas; it never
infers semantic elements from SVG markup. The CLI uses the same drawing engine directly.
Scene previews report `scene` and `routing` durations in milliseconds through `Server-Timing`.
The routing duration is part of scene generation. File reads, diagram glyphs and scene previews
also report time spent waiting for the project lock and preparing the source projection.

File read responses may include a `projectionRevision` for the saved project snapshot.
Clients can send it as `SkyView-Projection-Revision` on file navigation, glyph, Action flow
or view preview requests to reuse the snapshot already open in the client. The server checks
the requested file's current bytes, and `If-Match` still applies to diagram requests.
On initial navigation, `SkyView-Projection-Revision: observed` selects the latest observed
revision. Before linking the first document, SkyView can read just the observed model paths
and check the complete byte fingerprint. An unavailable or mismatched snapshot falls back
to collecting the current source. For local projects, a model watcher event, changed root or
an observation older than 45 seconds also requires a fresh snapshot. This bounds cache reuse
when a mounted filesystem misses a watcher notification. Ordinary reads without the header,
edits and publication still collect current source.

The workbench can keep recent responses in memory within the current page. File GETs with
a reusable projection return an opaque `ETag`. Send that tag in `If-None-Match` on a subsequent
GET of the same file. A matching `304` confirms the document, including its sibling declarations.
For a scene preview POST, send the previous response's `SkyView-Scene-Revision` header with
the requested layout and the usual `If-Match`. SkyView returns `204` with that same tag when
the source snapshot, file, selected view, layout bytes and effective palette still match.
Otherwise a successful request returns the complete drawing. A stale active source still
returns `409`. Both validators are scoped to the running server and project.

Sidecar GET and successful PUT return `ETag`. Send the current tag in `If-None-Match` to check a
saved view catalogue. An unchanged sidecar returns `304` without a body. The workbench checks the
active catalogue on its existing focus and refresh cycle while the source and layouts are clean.
The check reads the saved sidecar without loading the model or source index.

Clients can send `If-View-Match` on PUT to protect an existing sidecar against concurrent
changes. Mismatches return `409`. Browser saves use both source and view revisions.

View publication rejects unknown fields and invalid selections. A changed model revision returns
409; an unsupported or inconsistent selection returns 422. Read routes return 404 for missing
models/views. Deleting a model also deletes its shared sidecar. These are application APIs, not an
implementation of the OMG Systems Modeling API.

## Source diagnostics

`POST /api/files/{name}/validate` accepts `{"content":"..."}` and returns `diagnostics` for that
exact draft without changing stored source. File read/save responses also include diagnostics.
These are SkyView's partial parser checks, not full native SysML conformance results.
The `Server-Timing` header reports the `model` projection duration in milliseconds.

For Split, submit `includeModel: true` and `includeDiagramNodes: true` with the draft content
and the exact saved revision in `If-Match`. The no-store response includes the draft model and
its canonical `diagramNodes` when projection reports no errors. Node glyphs use the current
project palette or the supplied `SkyView-Preview-Palette`. Draft responses do not replace the
saved source revision used for subsequent edits.

Each diagnostic has `severity`, `message`, 1-based `line` and UTF-8-byte `column`, and optionally
`elementId`. `range: {"start": n, "end": m}` is a half-open UTF-8 byte range in the submitted text;
an empty range marks an insertion point, including end-of-file. Clients must convert offsets to
their editor's character encoding (CodeMirror uses UTF-16). Optional `hint` gives review guidance
for a possible correction. Existing fields remain available for older consumers.

An empty successful diagnostic list means no issues were detected by the supported checks.
A failed validation request must be reported as unavailable, never as a successful empty result.

## Native project validation

`POST /api/projects/{project}/files/{name}/validate-native` (or the legacy `/api/files/{name}/validate-native`)
accepts optional `{"content":"unsaved source"}`. It checks a bounded complete source snapshot without saving.
The JSON result has `status` (`passed`, `failed`, `unavailable`), `release`, `identity` (lock and adapter hashes), `sourceSHA256`, `filesChecked`,
`diagnostics` (with project-relative `file`, severity, message and UTF-8 ranges), separate
`libraryDiagnostics` for official-library defects, and optional `error`. A project pass can retain library
findings; the CLI `-strict-library` option fails on those too.
HTTP 200 means a validation attempt returned a typed outcome; clients must inspect `status`.
Invalid requests return HTTP 400. See [native checker details](standards.md#editor-and-api).

`POST /api/projects/{project}/files/{name}/calculate` accepts `name` (a qualified calculation name),
`arguments` (an array of finite numbers and Booleans), and optional `content` (the current draft).
The calculation must be declared in the selected file. The official pilot returns either `value`
(one finite number or Boolean) or `evaluationError`. Nothing is saved.

### Source navigation

`POST /api/projects/{project}/files/{name}/source-index` accepts the same draft field as native
validation. It returns symbols, project reference and declaration sites, completion scopes for the
active file, and a `truncated` flag for bounded results. Sites use zero-based UTF-16 offsets and
one-based line and column numbers. A reference with symbol ID zero has no indexed target.
Each completion scope may include an `owner` symbol ID for the declaration that owns it.
The project file list can include a `sourceRevision` fingerprint for the latest SysML and KerML
snapshot observed by background indexing. It uses editor-normalized line endings and can change
before a new index is ready. Bundled examples enter the background index when opened in the
workbench. Listing the catalog leaves unopened examples out of the index queue. Opening an
unindexed model and saving or observing a source change can advance that project between
background jobs. A native job already running keeps its existing deadline.
Verified saved-source index responses include `SkyView-Source-Revision`,
`SkyView-Project-Source-Revision` and `SkyView-Source-Standards`. These identify the exact saved file,
normalized project snapshot and configured standards lock that the response used. Draft results
do not carry a saved-source receipt.

The file list also reports `projectionRevision` when the background watcher has observed an
exact project snapshot. Read-only file and scene requests may send an earlier model response's
`SkyView-Projection-Revision` to reuse its linked projection while that revision is current.
Model edits still verify current source revisions independently.

The workbench can request `/files?observed=1` for opening and polling. SkyView refreshes the
observed file inventory independently of native indexing. A recent, complete observation can
still answer while a metadata refresh is in flight. If a change supersedes the inventory or the
server cannot establish its coverage or freshness, the request uses the current disk listing.
Without `observed=1`, the file list reads the current directory on each request.
The project map uses `/tree?observed=1` for the same bounded inventory while dotfiles and
dot directories are hidden. If that inventory omits visible paths, the server walks the
directory. Show hidden files and explicit tree reads use the full `/tree` route.
`GET /api/projects/{project}/standards/libraries` lists browsable source and metadata paths and their pinned release.
`GET /api/standards/library?file={path}` returns read-only UTF-8 source or release-supplied `.meta.json`
and `.project.json` from the verified installation. `GET /api/standards/library-index?file={path}`
uses the installed SysML or KerML resource to resolve the library file's references. Index requests
return `429` with `Retry-After` while the shared native checker is busy.
`GET /api/projects/{project}/files/{name}/readonly-source` serves project SysML and KerML text
in the same read-only source format. The legacy `/api/files/{name}` namespace supports both project
file routes.

`POST /api/projects/{project}/files/{name}/rename-preview` accepts `{line, column, name}` or
`{id, name}` for an owned declaration. Send the active file revision in `If-Match`. The preview
returns a token and the declaration and reference edits after native validation. A busy native
checker returns `429` with `Retry-After`.
`POST /api/projects/{project}/files/{name}/rename` accepts `{token}` and returns the active file
after saving previewed source and layout changes, with `renameUndoToken` and `renamedElementId`
when applicable. `POST /api/projects/{project}/files/{name}/rename-replay` accepts
`{token, direction}` with the undo token and `undo` or `redo`. Replays are kept in a bounded
project history for the running service. A changed project snapshot, incompatible layout change,
or expired receipt returns a conflict. The legacy file routes are also available.

`GET /api/projects/{project}/standards` returns the effective `release`, `bundle` and its structured
editions, the project pin, choices configured by the administrator, `lockSHA256`, `adapterSHA256`,
`state` (`verified` or `unavailable`), validation `scope` and optional `error`. It verifies installed
artifact hashes against the selected lock, uses `Cache-Control: no-store`, and supplies the
footer. A verified installation is not a model validation result or full-conformance claim.
`PUT /api/projects/{project}/standards` accepts `{release}`. An empty release restores the build
default. The server checks the complete saved snapshot and returns project diagnostics if the
candidate fails. Successful selection saves the exact lock hash. The `/api/standards` routes without
a project ID refer to Workspace files.
`GET /api/standards/updates` reports the latest published bundle, an upstream preview where known,
and the latest stable SkyView release. Each lookup can be missing independently.
