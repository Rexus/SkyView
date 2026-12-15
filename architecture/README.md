# SkyView architecture

[Back to SkyView](../README.md) · [Project workflow](../docs/projects.md)

Open **Examples → SkyView architecture** to browse the release snapshot. The project opens on
**System overall**. Select **Project data and trust** for the storage and account boundaries.
**Project actions → Duplicate project** creates an independent copy. The build revision in About
identifies the snapshot's source, and the project manifest records its repository and revision.

[SkyView.sysml](models/SkyView.sysml) connects the existing project, presentation, deployment, and
standards models. The source-adjacent saved views select elements from that model. The pipeline
qualifies and publishes the application from outside the running workbench. Standalone and hosted
deployments use the same project service with different access boundaries. The workbench can import
Git snapshots, and the standalone operator can manage an approved working checkout. Follow the
[standalone Git work](https://github.com/Rexus/SkyView/issues/9),
[advanced Git and shared projects](https://github.com/Rexus/SkyView/issues/21), and
[enterprise release roadmap](https://github.com/Rexus/SkyView/milestones) for planned capabilities.

## Maintain the canonical project

From a SkyView Git checkout, start a separate local workbench for the architecture.

```sh
go run ./cmd/skyview -self-model -addr 127.0.0.1:8082
```

Open [the standalone workbench](https://127.0.0.1:8082). It opens **SkyView architecture
(checkout)**. If starting outside that checkout, pass
`-self-model-path /path/to/skyview/architecture` with `-self-model`. Save Code and view changes
to update the checked-out model and its layout sidecar. History, drafts and index caches are kept
in the separate workspace directory. Review the saved changes with `git diff -- architecture`
and use the ordinary signed PR workflow.

The local mode requires a SkyView Git checkout and a loopback listener. It authorizes the
architecture directory as one project. Use the bundled example for ordinary released deployments.

## Verify the architecture project

Run these checks from the repository root with the pinned checker installed.

```sh
go run ./cmd/skyview lint -project-dir architecture/models -report bin/architecture-validation.json
go test ./cmd/skyview ./internal/server ./architecture -run 'Test.*(Architecture|SelfModel)'
```

| Model obligation | Owning implementation | Evidence |
| --- | --- | --- |
| PW-06 protects the release snapshot and makes copies independent | [Example catalogue](../examples/examples.go), [bundled project routes](../internal/server/project_tree.go), [bundled architecture #32](https://github.com/Rexus/SkyView/issues/32) | [Architecture example round trip](../internal/server/self_model_test.go) checks the read-only example, copy, and reopened ZIP. |
| PW-01 and SP-02 preserve saved geometry and source paths | [Project archive](../internal/projects/archive.go), [saved view service](../internal/server/views.go) | The round trip checks both saved views, their native edge identities, and matching SVG exports. |
| PW-02 confines in-place editing to approved roots | [Native approval records](../internal/projects/local_approvals.go), [local folder service](../internal/server/local_folders.go) | [Approval checks](../internal/server/local_folder_approvals_test.go) cover native loopback, isolation, live approval, in-place editing and restart. [Registration checks](../internal/server/local_folders_test.go) verify alternate approved roots, distinct model directories and returning to the same project history. |
| PW-02 and PW-04 keep local opening, cloning and snapshots distinct | [Add project](../web/src/components/ProjectBar.tsx), [Git actions](../web/src/components/GitProjectForm.tsx), [local folder chooser](../web/src/components/LocalFolderPicker.tsx) | [Local folder capture](../web/scripts/local-folder-picker-check.mjs) exercises authorization, navigation, identity reuse and in-place editing. [Project form checks](../web/tests/projects.test.mjs) exercise separate Git actions and capability restrictions. |
| Repository setup previews a portable layout and preserves existing projects | [Shared scaffold](../internal/repository/), [standalone repository command](../internal/cli/repository.go), [Add project](../web/src/components/ProjectBar.tsx) | [Project setup checks](../internal/server/project_methodology_test.go) cover preview, creation and ZIP exchange. |
| Shared naming and personal guidance have separate owners | [Project methodology](../internal/projects/methodology.go), [engineering overview](../internal/server/engineering_overview.go) and [account preferences](../internal/server/assistance_preferences.go) | [Overview checks](../internal/server/engineering_overview_test.go) cover native identities and shared naming. [Assistance checks](../internal/server/assistance_preferences_test.go) verify that separate account choices preserve the model and project settings. |
| PW-01 preserves project location while loading current source | [Saved projection cache](../internal/server/project_model.go), [project linking](../internal/sysml/project.go), [recent project locations](../web/src/recentProjects.ts) | [Source snapshot checks](../internal/server/project_model_test.go) exercise linking across file switches, snapshot reuse for diagrams, external edits, and draft and project isolation. [Project switching](../web/scripts/recent-projects-check.mjs) verifies restoring a saved view and recovering after a file is removed. [Open file recovery](../web/scripts/missing-active-file-check.mjs) checks live rename and deletion across work areas, draft preservation, and restoration at the original path. |
| PW-01 keeps navigation available during background scans and checks recent results before reuse | [Source observation](../internal/server/source_index_background.go), [document requests](../web/src/api.ts), [scene requests](../web/src/diagramScene.ts) | [Concurrent reads](../internal/server/source_observation_test.go) verify that browsing can continue while edits wait. [Navigation checks](../internal/server/navigation_test.go) cover source, layout, palette and inventory changes. [Document](../web/tests/navigationCache.test.mjs) and [scene](../web/tests/sceneNavigation.test.mjs) tests cover reuse and eviction. |
| SP-01 and SP-02 preserve multi-file selections, relationship direction and saved layout | [View identity resolution](../internal/sysml/view_identity.go), [Project SVG rendering](../internal/cli/render_project.go) | [Placement round trip](../internal/server/multifile_views_test.go) checks contextual identity, native allocation endpoints, inherited ports, byte-identical API and offline SVG, and ZIP reopening. |
| SP-01 and SP-02 preserve projected identities and authored view geometry | [Model projection](../internal/sysml/parser.go), [native card rendering](../internal/views/node_glyph.go) | [Projection round trip](../internal/server/projection_roundtrip_test.go) checks bound features, multiplicities and owned documentation across the model API, browser scene, and offline SVG. |
| SP-01 and SP-02 preserve contextual relationship endpoints | [Endpoint projection](../internal/sysml/relationship_context.go), [view selection](../internal/sysml/view_identity.go) | [Contextual round trip](../internal/server/contextual_views_test.go) checks members from both supertypes, inherited connectors, nested dotted connectors, inner dependencies, overview endpoints and identical saved, reopened and offline SVG. |
| PW-01 and SP-02 preserve cross-file satisfaction and verification | [Model endpoint glyphs](../internal/views/node_glyph.go), [source navigation](../web/src/App.tsx) | [Model interconnection checks](../web/scripts/model-diagram-check.mjs) open external declarations and verify the corresponding saved SVG. |
| PW-01 and SP-02 preserve same-file ownership edits | [Part move transaction](../internal/server/part_move.go), [reference checks](../internal/server/part_move_refs.go), [layout rebasing](../internal/server/part_move_layout.go) | [Native move regression](../internal/server/part_move_test.go) checks shadowed types, sibling references, exact replay and reopened SVG. |
| PW-01, PW-02 and SP-02 preserve cross-file moves | [Move preview and apply](../internal/server/move_file.go), [native source planning](../internal/server/move_file_source.go), [saved view rebasing](../internal/server/move_file_views.go) | [Move to file regression](../internal/server/move_file_test.go) covers referenced declarations, existing and new destinations, layouts and guarded undo and redo. |
| PW-01 and SP-02 preserve authoring identity and saved selections | [Endpoint editing](../internal/sysml/relationship_retarget.go), [guarded project edits](../internal/server/project_edit.go), [typed flows](../internal/sysml/flow_authoring.go), [messages](../internal/sysml/message_authoring.go), [requirement derivation](../internal/sysml/derivation.go), [annotations](../internal/sysml/annotations.go) | The [relationship journey](../web/scripts/relationship-authoring-check.mjs) exercises endpoint cancellation and retargeting in Properties, undo, saved views and SVG. [Saved selection checks](../internal/server/relationship_retarget_views_test.go) cover compatible retargeting and refusal when a diagram cannot accommodate the new ends. |
| PW-01 and SP-02 preserve project rename identity and geometry | [Native rename](../internal/server/source_rename.go), [transaction replay](../internal/server/source_rename_replay.go) | The [Properties journey](../web/scripts/properties-rename-check.mjs) exercises preview, cross-file references, saved geometry and undo. |
| SKY-01 confines explicit checkout editing | [Local startup](../cmd/skyview/self_model.go), [project routing](../internal/server/projects.go), [folder access #8](https://github.com/Rexus/SkyView/issues/8), [security #25](https://github.com/Rexus/SkyView/issues/25) | [Checkout tests](../cmd/skyview/self_model_test.go) and [request tests](../internal/server/self_model_test.go) verify path selection, in-place writes, and rejection of external access. |
| SV-01 binds validation to the checked inputs | [Native runner](../internal/standards/validate.go), [repository gate](../internal/cli/standards.go), [standards evidence #28](https://github.com/Rexus/SkyView/issues/28) | The CI native gate checks the architecture sources with the pinned bundle. The [release evidence](../docs/standards.md#release-evidence) records the checker and source identities. |
| SV-07 preserves operands and reports failed scalar evaluation | [Native calculation adapter](../internal/standards/SkyViewValidator.java), [calculation API](../internal/server/calculation.go) | [Native calculation tests](../internal/standards/calculation_test.go) cover failed sums inside comparisons, valid false results, duplicate placements and distinct permutations. |
| Native realization metadata identifies supported mappings on a validated snapshot | [Optional SysML library](../libraries/skyview-aac/), [native extraction](../internal/standards/realizations.go), [project library pin](../internal/repository/library.go) | [Library tests](../libraries/skyview-aac/library_test.go) exercise the pinned metadata and native controls. The [workbench check](../web/scripts/realization-library-check.mjs) covers metadata discovery, a saved annotation and native validation. |
| Repository outputs retain model identities and report independent conformance findings | [Contract normalization](../internal/repository/contracts.go), [generated files](../internal/repository/generated_files.go), [OpenAPI verification](../internal/repository/http_verify.go) | [Output ownership tests](../internal/repository/generated_files_test.go) and [contract checks](../internal/repository/http_verify_test.go) exercise intact inputs, drift and interpreted OpenAPI. |
| Explicit ROS 2 node and allocation metadata drives simulation packages | [ROS simulation scope](../internal/repository/ros_simulation.go), [published ROS contract checks](../internal/repository/ros_simulation_verify.go) | [Generated runtime](../examples/architecture-robot-arm/tests/run-generated-simulation.sh) and [authored runtime](../examples/architecture-robot-arm/tests/run-integration.sh) check startup and typed integration separately. |

CI checks these traces for missing local paths and exercises the project as part of the normal Go
and native gates. The [browser check](../web/scripts/architecture-check.mjs) opens both diagrams,
duplicates the example, saves a source edit and downloads the exported project. Update the model
alongside the implementation when a change affects a modeled contract. Review the model and trace
links in the same PR. Verification reports record the behaviors exercised by tests.

## Project workspaces

SkyView keeps its Go service and React workbench. Project management is an in-process capability:
there is no extra service, database or Git daemon. The native
[ProjectWorkspaces model](models/ProjectWorkspaces.sysml) owns the accepted project responsibilities,
use cases and workspace, storage and import guardrails. It is an incremental contract for this feature, not a
claim that the entire application has been modeled.

| Native responsibility | Owning implementation | Consumer |
| --- | --- | --- |
| Browser | `web/src/components/ProjectBar.tsx`, `web/src/projects.ts` | Header workspace selector, project picker, examples, ZIP and Git forms |
| ProjectCatalog | `internal/server/projects.go`, `workspaces.go`, `project_tree.go` | Workspace assignments, CLI-configured folders and project trees |
| ProjectStore | `internal/projects/paths.go`, `projects.go`, `archive.go` | Bounded import, atomic publication, ZIP export |
| SnapshotImporter | `internal/projects/git.go` | Public provider APIs, pinned commit provenance |
| ExampleLibrary | `examples/examples.go`, adjacent example directories | Read-only release workspace and independent editable project copies |
| ModelWorkbench | `internal/server/routes.go`, file/view handlers, `web/src/api.ts`, `internal/cli/cli.go` | Every model/view/history call carries the selected project identity |

The [verification record](../docs/projects.md#verification) maps each modeled obligation to exercised
checks and records remaining live-provider limits. Source/editor behavior and shared-renderer ownership
are described in [model exchange](../docs/model-exchange.md) and the [API](../docs/api.md).

## Workbench help

The [user guide](../docs/help/README.md) is embedded in the binary and served from `/api/help`
under the workbench base path. Hosted mode adds its account and deployment topics after sign-in.
The browser uses the same topic IDs for the guide, field help and guided tour. The account's workspace
store holds its automatic-tour preference. Skip and Finish turn it off when the tour opens automatically.
Each browser window remembers its own step and temporary dismissal. The tour opens a bundled
read-only model and uses the existing project-copy control for hands-on editing.

The six hands-on lessons start in separate managed practice tabs. Later lessons use native model
checkpoints so each chapter can start independently.
The lessons use the normal semantic edit, saved view and validation routes. Completion checks the
authored elements and any required relationship in the reopened view, then matches the native
validation result to the saved source snapshot. Properties edits for use-case actor and subject
members and verification objectives use the same guarded authoring route and the chosen native
declaration IDs. The managed-project catalog requires
confirmation to remove the practice project. The [lesson browser checks](../web/scripts/blank-project-lesson-check.mjs)
exercise those paths and check that the original tab keeps its draft.

## Deployment

[Deployment.sysml](models/Deployment.sysml) defines the local and hosted access boundaries.
The [Go](../deployment/go/) and [Docker or Podman](../deployment/docker/) deployment paths serve
one local workspace each, with HTTPS and a persistent certificate by default. In
[hosted mode](../deployment/caas/), the trusted ingress can terminate HTTPS and
`internal/server/hosted.go` checks accounts before handing requests to a separate workspace catalog.
The optional native HTTP listener serves redirects to the configured HTTPS origin. Hosted ingress
deployments own this redirect at the edge. [Transport tests](../cmd/skyview/transport_test.go) cover
redirect scope, host and forwarding boundaries, HSTS opt-in and WebSocket upgrade.
The initial `root` account adopts the existing volume workspace. The deployment operator owns account
configuration. Account-bound Git writes remain a future capability.

`TestHostedModeSeparatesAccountWorkspaces` checks DP-01 through the HTTP routes. It covers anonymous
access, a root workspace upgrade, an example imported into a second account, cross-account reads
and exports, restart persistence and credential rotation. Hosted authentication tests also check
independently salted verifiers, bounded password checking and health probe availability.

The [release security gates](../docs/maintainer-releases.md#maintain-continuous-security-gates)
check dependency changes before merge and qualify the exact signed release image before publishing.
The scheduled recheck verifies the stable image's attestation and uses the same scanner on its digest.

## Standards validation

[StandardsValidation.sysml](models/StandardsValidation.sysml) defines the native checker boundary,
project snapshot behavior, build and project bundle selection, and verification guardrails. `internal/standards/` owns toolchain
setup and isolated execution; `internal/cli/standards.go` owns the shared repository gate;
`internal/server/standards.go` and `SourceView.tsx` expose draft validation. See the
[authority, operating and verification map](../docs/standards.md) and [viewer direction](../docs/viewer-design.md).

The release job binds the standards report to the checked source revision and runs the
[performance baseline](../docs/local-development.md#release-performance-baseline) on the official
Linux binary. Both reports record their checker identity. The standards report contains the
[tested scope and limits](../docs/standards.md#release-evidence), and the performance workload uses
the same parse, scene and connector paths as the workbench.

## Shared presentation

[SharedPresentation.sysml](models/SharedPresentation.sysml) separates native model meaning from view
geometry and defines source preservation, portable rendering and locked-group obligations.
`internal/views/` owns source validation and the canonical drawing engine. `scene.go` decomposes its
exact drawing into native node/edge glyphs plus annotation glyphs; `node_glyph.go` supplies the native
compartment drawing used by automatic diagrams and detailed saved nodes. `internal/server/views.go`
serves these from the same service/parser and enforces source/view revision checks.
The [attachment checks](../internal/views/connector_attachments_test.go) cover native port clearance
and protected route conflicts. The [crossing checks](../internal/views/connector_crossings_test.go)
trace the same gap geometry through the saved scene and SVG export.

`DiagramCanvas.tsx` is the sole ReactFlow surface. Both automatic scopes and saved view selections
use `SysmlNode.tsx`, native port handles and `diagramConnections.ts`; `useSavedDiagram.ts` adapts saved
geometry to native node IDs and relative parent positions. `WorkbenchSidebar.tsx` owns navigation;
`CustomViews.tsx`, `SharedSettings.tsx` and `KeywordPalette.tsx` manage presentation drafts. The old
whole-SVG surface is removed. SVG is an export of the effective view, not an alternate viewer.

`sharedLayout.ts` and `sharedRouting.ts` arrange bounded selections from the inside out. Saved-view
resize limits protect descendant geometry and connector clearance. A selected part can reset its
subtree using the renderer's default card dimensions and the saved arrangement choices. The
[presentation guide](../docs/shared-presentation.md) maps controls, format and checks.
The [linear Action flow projection](../internal/views/action_flow.go) derives its sequence
from native successions. The [browser journey](../web/scripts/action-flow-check.mjs) and
[renderer tests](../internal/views/action_flow_test.go) cover source navigation, saved
geometry and export for SP-05.
