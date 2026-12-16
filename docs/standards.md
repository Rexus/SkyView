# SysML authority and local code checks

[Back to SkyView](../README.md) · [Viewer direction](viewer-design.md) · [Local development](local-development.md)

SkyView uses the official SysML implementation and matching standard libraries for native code checks.
Published OMG specifications govern language meaning. The Go parser remains a partial projection for
rendering and supported edits; its quick diagnostics are separate from native validation.

## Contents

- [Authority and baseline](#authority-and-baseline)
- [Build channels](#build-channels)
- [Project bundles and updates](#project-bundles-and-updates)
- [Run locally](#run-locally)
- [Editor and API](#editor-and-api)
- [Repository gate](#repository-gate)
- [Release evidence](#release-evidence)
- [Coverage and remaining gaps](#coverage-and-remaining-gaps)
- [Design and verification](#design-and-verification)
- [Dependency and license](#dependency-and-license)
- [References](#references)

## Authority and baseline

The [release lock](../internal/standards/release.json) is the source-controlled identity of the build's
standard. It records the specification versions and published/preview status, official release and
pilot commits, publisher-provided kernel archive SHA-256, exact kernel JAR hash, release archive hash,
complete library-tree hash and hashes of every official example. The runtime embeds this lock.
The official release repository supplies libraries/examples; the pilot repository supplies the checker. [1–5]

The current published selection is **SysML 2.0 / KerML 1.0**, official release **2026-04**, with pilot
kernel **0.59.0**. It is the newest release whose notes explicitly identify the published baseline;
newer upstream releases currently contain preliminary 2.1/1.1 material. A published baseline identifies
the intended language version, not proof that the implementation enforces every normative rule. [4–5]

The installer verifies the original kernel and library archives against the embedded release lock.
For 2026-04, it then replaces bundled Gson, OkHttp and their affected runtime dependencies with
checksum-pinned publisher artifacts. It verifies the assembled JAR against the
[runtime checksum](../internal/standards/pilot_runtime.go). The upstream checker classes, published
language baseline and standard-library sources stay intact.

The checker verifies the installed manifest, runtime JAR and complete library tree before use.
A mismatch is unavailable, never a passing check. Results identify the exact model snapshot, lock and
SkyView adapter hashes. In the **Projects** sidebar, open **Project actions → Project settings** to
see each language edition, its specification link, the bundle's publication date and its source revision.
The footer shows the active release and marks preview bundles and unavailable checkers. Its tooltip
reports verification and pin status. Copy the build report for the exact hashes.
Source edits invalidate model-check results independently of toolchain integrity.

Native project files own model meaning and view JSON owns presentation. The
[SkyView design language](viewer-design.md) guides interaction and appearance. Disagreements with
OMG language rules remain defects or documented gaps in metamodel validation.

## Build channels

From the repository root, with Go 1.25+, Node.js and JDK 21+ installed and `npm --prefix web ci` completed:

```sh
bash deployment/go/build.sh
bin/local/skyview -addr 127.0.0.1:8081
```

The build resolves the release, updates the small lock when necessary, builds the application and
installs matching tools into `bin/local/sysml-<release>`. Keep that directory beside the executable.
All downloaded upstream libraries, examples and binaries stay in ignored `bin/` or the user cache.
They are not added to Git or uploaded to GitHub. Source builds never commit or push changes.

| Build setting | Selection |
| --- | --- |
| `SYSML_CHANNEL=published` (default) | Newest upstream release explicitly tied to published OMG specification documents |
| `SYSML_CHANNEL=latest` | Newest identifiable official release, including preliminary standards; footer marks previews |
| `SYSML_CHANNEL=locked` | Recorded release; no release discovery or lock change |

```sh
SYSML_CHANNEL=latest bash deployment/go/build.sh
SYSML_CHANNEL=locked bash deployment/go/build.sh
```

`make build SYSML_CHANNEL=latest` uses the same workflow inside the Nix environment, which includes JDK21.
The pure `nix build` package embeds the recorded lock and leaves native-tool setup separate, like raw `go build`.
On Windows, use the [AlmaLinux WSL path](../deployment/go/README.md#windows-with-almalinux-wsl), retaining
Smart App Control. A raw `go build` embeds the current lock without checking the internet or installing
the native dependencies; use the build script for a complete local bundle.

`go run ./cmd/skyview standards-update -channel published` only updates the lock and cached downloads;
rebuild afterward to embed it. Update failures stop the build rather than silently choosing a fallback.
Use `locked` when intentionally offline. First setup still needs either network access or the verified
cached archives; native checks themselves are offline after installation.
Running `skyview standards-setup` against an existing, verified 2026-04 installation upgrades its
runtime JAR in place. Setup uses the cache for the pinned replacement dependencies when available.

Docker/Podman use the same channels:

```sh
SYSML_CHANNEL=published SYSML_REFRESH=2026-11-27 bash deployment/docker/build.sh -t skyview:local
docker run --rm -p 127.0.0.1:8081:8080 -v skyview-workspace:/data skyview:local
```

`make docker SYSML_CHANNEL=latest` supplies a fresh timestamp automatically; its default channel is published.
For direct Docker/Podman commands, change `SYSML_REFRESH` or disable build caching for a fresh lookup. Docker otherwise
may reuse a previously resolved layer. Use `SYSML_CHANNEL=latest` for the explicit preview option or
`locked` for repeatable release builds. The image contains `/app/standards-release.json` and matching
local tools. Docker's generated lock stays in the image; refresh the source lock before building when
the selected update should also be reviewable in Git. CI validates the checked-in lock without updating it.

`--target minimal` builds the Go-only runtime without a checker or JDK. It still shows the compiled
language version, with native checking unavailable. The default image includes both.

## Project bundles and updates

Projects use the build default unless they have a `skyview.standards.json` pin. A pin travels with the
project ZIP and records the release tag and exact lock hash. If the destination lacks that lock, SkyView
reports the checker as unavailable for that project. Library navigation, native checks and source
assistance use the same chosen bundle.

Select the standards badge at the bottom left to open **Project settings**. The badge shows the
active SysML and KerML editions, bundle, and status. **Latest** refers to the latest supported
configured bundle in its release channel. **Legacy** means a newer bundle is configured.
**Preview** identifies the preview channel. **Unknown** appears when SkyView cannot establish
freshness, including when discovery is off. **Unavailable** indicates that SkyView could not verify
the checker. Hover or tab to the badge for the project pin or build default, the latest upstream
bundle when known, and any checker failure details. Press Escape to dismiss the tooltip.

When an administrator has provisioned multiple bundles, choose a **Project bundle** in **Project settings**,
then select **Check and switch**. SkyView validates the complete saved project
against that bundle before saving the pin. A failed check leaves the prior selection in place and
shows the project errors. **Build default** clears the explicit pin after the same check.

**Release updates** in **Project settings** lists published standards and stable SkyView releases
independently. It labels any upstream preview separately. Unreachable listings show **Unknown**.
Update checks use a short,
cached request to GitHub for public release metadata. Set `SKYVIEW_OFFLINE=1` on the server to disable
outbound discovery for air-gapped deployments.

To make an additional release selectable, prepare a reviewed lock with **standards-update** and
install it in a server-managed directory. For example, for an explicitly chosen preview:

```sh
skyview standards-update -channel latest -lock additional.release.json
skyview standards-setup -profile-lock additional.release.json -toolchain /srv/skyview/standards/2026-09.1
```

Use the actual locked release tag as the directory name. Start SkyView with
`SKYVIEW_SYSML_PROFILES=/srv/skyview/standards`. Keep this directory outside workspaces and writable
only by administrators. For an offline server, copy the verified directory from a connected build host.

## Run locally

For `go run` or an ordinary executable build, install the pinned checker once:

```sh
go run ./cmd/skyview standards-setup
go run ./cmd/skyview standards-info
go run ./cmd/skyview lint -project-dir examples/inspection-drone -report bin/drone-native.json
```

Setup downloads approximately 220 MB for the current release, verifies its hashes, and installs into
the platform user cache (`~/.cache/skyview/sysml/2026-04` on Linux/WSL). It executes no upstream install
scripts. A JDK is required because the adapter uses Java source launching. In AlmaLinux WSL install
`java-21-openjdk-devel`. Existing installations for other releases are retained.

`SKYVIEW_SYSML_HOME` overrides the installation directory; `SKYVIEW_SYSML_JAVA` overrides the server's
Java executable. CLI options include `-toolchain`, `-java` and setup's `-cache`. `standards-info` reports
the compiled/installed identity and returns failure for unavailable or mismatched tools. Fix or install
the selected release explicitly; an existing directory failing integrity checks is never overwritten.

## Editor and API

**Project actions → Validate project** checks the saved `.sysml` and `.kerml` sources in the project.
In Code, **Validation → Validate project** includes the current unsaved draft. **Check current file**
reports diagnostics from the Go rendering parser.
The official parser indexes the complete project before resolution and runs `CheckMode.ALL`. SkyView's
documented supplementary rules operate on that resolved native model, not regular expressions.

`POST /api/projects/{project}/files/{name}/validate-native` accepts optional `{"content":"draft"}`.
The legacy `/api/files/{name}/validate-native` checks root-level workspace models only. Valid requests
return `status: passed | failed | unavailable`, release and identity metadata, source hash, file count,
and per-file diagnostics. `libraryDiagnostics` separately records inherited defects in the official
library; `passed` means the project checks found no errors. `lint -strict-library` also fails on these
dependency findings. The editor displays them alongside the project outcome. Consumers must inspect status. Invalid inputs return HTTP 400. Missing tools,
busy checks, timeout, process failure and incomplete output never become empty successful results.

The `.sysml` file menu offers **Evaluate calculation** for calculations declared in that saved file.
The equivalent action in Code can use the current unsaved draft. The official pilot checks the
project snapshot and evaluates the selected calculation using positional finite numbers or Booleans.
It returns one finite numeric or Boolean value, or an explicit evaluation error. For the 2026-04
Pilot (0.59.0), SkyView reports an error when `IntegerFunctions::sum` remains unevaluated, including
inside a comparison. The adapter also copies owned predicate arguments before native binding so
testing one element of a sequence preserves the operands for later tests. Both defects were
reproduced directly in the pinned Pilot with the public [sum probe][sum-probe] and
[placement probe][placement-probe]. Native validation still checks these models independently.

Time simulation is a separate engineering analysis. The
[pendulum example](pendulum-example.md) supplies a standalone numerical implementation.

[sum-probe]: https://github.com/Rexus/SkyView/issues/124
[placement-probe]: https://github.com/Rexus/SkyView/issues/125

`GET /api/standards` returns the live build/installation identity with `Cache-Control: no-store`.
`verified` refers to dependency identity; a model is checked only by an explicit validation request.

Messages underline UTF-8 source ranges mapped into the editor's UTF-16 positions. Other-file messages
retain their project-relative path. Editing, reverting or changing documents invalidates old results.
The server prepares saved source indexes in the background at startup and when projects are added or
saved. If you open Code before the index is ready, it can join that run. Code refreshes its
references when the project source revision changes, including changes in other files. The run
can continue after you switch files. The index is scoped to the project, verified standards
bundle and index implementation.

SkyView prepares all eligible SysML and KerML files, including in inactive projects, and reads
supporting files for inventory metadata only. The inventory excludes dot-prefixed entries,
`node_modules`, `bin`, `__pycache__`, common private-key extensions and symbolic links. The project
map follows its own visibility rules. Inventory scans report when the 4,000-file limit is reached.
Internal writes queue a refresh. On Linux, filesystem notifications from project directories
detect external edits, saves that replace a file, renames and deletions. A 15-second scan
reconciles missed notifications and covers other platforms and mounted filesystems.

Each project keeps up to 4,000 compressed cache records and 64 MiB in `.skyview/cache/source-index/`
across restarts. The cache stores a verified manifest and per-file records by content hash.
The native checker loads the project snapshot for name resolution. It regenerates reference and
scope records for changed files, their semantic dependants and lookups affected by changes to
exported names. Unchanged records are reused. If syntax errors or incomplete dependencies make
the affected set uncertain, the checker recomputes all records. Projects that exceed the
incremental cache limits use the bounded batch path. Large rebuilds and a whole-project native
timeout use bounded fragment requests against the same saved inputs. SkyView discards newly computed
results if the saved inputs change during the run. Bundled examples keep records in each account's
workspace cache. Project imports and exports exclude caches.
Use **Project actions → Check source index** to recheck the saved inputs and repair missing or damaged
records. Drafts reuse the saved dependency graph when available and keep their own results in
bounded memory. Superseded draft requests are cancelled.

The Code and Split notices identify queueing, native execution, index processing and publication.
The prepared count advances when files are available to use. SkyView reduces fragment request size
after a native deadline and retains fragments already returned. If recovery exhausts the native budget,
the failure stays visible for the current saved snapshot while its source remains available.
**Retry project indexing** starts or joins current work. A saved source or bundle change permits a
fresh attempt. Once the current index is ready, the open editor reloads its links. Index availability
and model validation are reported separately.

The checker runs one native job per application, with a 120-second native deadline and a 1 GB Java
heap. Time spent waiting for a checker slot does not consume that deadline. Interactive work gets
priority and a waiting background job can claim a later slot. Projects are
bounded to 1,000 source files, 32 MB total and 16 MB per file. No model
simulation runs. Large projects can exceed these bounds and report unavailable. The CLI accepts
`-timeout` for larger batch checks; the repository/CI gate uses five minutes per project because the
official Annex A vehicle example can exceed the interactive deadline. Timeouts remain failed attempts.

![Native project result with separate standard-library findings](images/skyview-native-check.jpg)

## Repository gate

```sh
go run ./cmd/skyview lint -repository -timeout 5m -report bin/sysml-validation/latest.json
```

This is the shared local/GitHub/GitLab entry point. It checks all first-party models, every checksum-pinned
upstream example grouped into its intended project, cross-file/library controls and invalid-model controls.
Independent revisions and the Annex A vehicle model are separate inputs. Three composite-item errors
in the unchanged 2026-04 geometry examples are explicit negative controls, matched by file, constraint and
line against that exact release commit. Their native result remains `failed`; a missing, different or extra
finding fails the regression gate. This does not exempt any user project. Upstream failures remain visible;
upstream fixtures are not edited to satisfy SkyView. The suite records the current attempt as `running`
before execution and updates it throughout. CI retains failed reports. A missing dependency or empty
project fails the gate. The upstream examples provide broad regression coverage, not an exhaustive
OMG conformance test suite. Go/frontend tests independently verify integration and source preservation.

## Release evidence

[![Standards evidence for the latest stable release](https://raw.githubusercontent.com/Rexus/SkyView/screenshots/standards-badge.svg)](https://github.com/Rexus/SkyView/releases/latest/download/sysml-validation.json)

The [release downloads](https://github.com/Rexus/SkyView/releases/latest) include `sysml-validation.json`.
The public badge identifies the stable version behind its claim. The generated badge records the
exact report link and hashes in its [provenance](https://github.com/Rexus/SkyView/blob/screenshots/standards-badge-provenance.json).
Its schema v2 report records the source revision, application version, Go and Java runtimes, checker
and adapter hashes, normative editions, tested source hashes and observed diagnostics. The
**Tested scope passed** badge in About links to the report for the installed official release when
the active checker matches its recorded bundle. The report lists each scope row's check names and
results alongside work that remains unsupported or unevaluated.

| Report row | Specification reference | What the repository gate verifies |
| --- | --- | --- |
| `SY-TEXT` | [SysML 2.0 §8.2.2][sysml-baseline] | The native checker accepts representative SysML declarations and rejects an incomplete definition. |
| `KE-TEXT` | [KerML 1.0 §8.2][kerml-baseline] | The native checker accepts classifier specialization and feature typing and rejects malformed KerML. |
| `STATIC-MODEL` | [SysML §8.3][sysml-baseline], [KerML §8.3][kerml-baseline] | Cross-file name and type resolution, matching SI libraries, and project isolation. |
| `PILOT-CORPUS` | [Informative SysML Annex A][sysml-baseline] and the pinned pilot corpus | The official reference implementation checks unchanged, checksum-pinned examples. Known diagnostics in the corpus are compared against their exact expected locations and rule IDs. |
| `EDIT-EXCHANGE` | [SysML §§8.2.2.6, 8.2.2.11][sysml-baseline] | The graphical authoring engine writes a typed part. A SkyView project ZIP round trip preserves source and saved view bytes, resolves the type again, renders the reopened view and validates its source. |
| `KPAR` | [SysML Clause 2][sysml-baseline], [KerML Clause 10][kerml-baseline] | Unsupported. The project ZIP check covers SkyView's exchange format. |
| `GRAPHICAL` | [SysML §8.2.3][sysml-baseline] | Full graphical notation, viewpoints and native views remain unevaluated. |
| `EXECUTION` | [SysML §8.4 and Clause 9][sysml-baseline], [KerML §8.4 and Clause 9][kerml-baseline] | General execution and semantic conformance remain unevaluated. |
| `SYSTEMS-API` | [Systems Modeling API and Services 1.0][systems-api], `formal/26-03-04` | Unsupported. SkyView serves its own workbench API. |

For an independent replay, check out the report's revision, install the recorded [toolchain and
lock](#run-locally), and run the [repository gate](#repository-gate). Expect `status: passed`,
the same tested scope and expected findings, and matching model, lock and adapter hashes for the
same inputs. Check the [release checksums and attestations](maintainer-releases.md#verify-the-published-evidence)
when using the published artifact. The published baseline is SysML 2.0 `formal/26-03-02` and KerML
1.0 `formal/26-03-01`. Scope rows marked tested describe these particular cases. Full OMG tool
conformance and certification have not been established.

[sysml-baseline]: https://www.omg.org/spec/SysML/2.0/Language/PDF
[kerml-baseline]: https://www.omg.org/spec/KerML/1.0/PDF
[systems-api]: https://www.omg.org/spec/SystemsModelingAPI/1.0/

## Graphical authoring coverage

The [pinned native authoring tests](../internal/standards/graphical_authoring_test.go) check declarations
produced by the same source mutation used by the Diagram toolbar and canvas menu. The
[browser checks](../web/scripts/capture-workbench.mjs) cover the workbench, including creation,
source and view undo, selected saved views, and cross-file satisfaction. The two check layers
cover different parts of the authoring workflow.

| Workflow | Authoring and presentation scope |
| --- | --- |
| Declaration catalogue | The [v0.14 declaration matrix](#v014-declaration-matrix) lists forms offered by the shared toolbar and context menus. Each command checks the selected owner and diagram context. |
| Relationships | Port and part connections, dependencies, allocations, same-type attribute bindings, satisfaction, and verification from an established case objective. Compatible saved diagrams can include off-canvas endpoints during creation and follow role-checked endpoint edits. Source and saved routes share one undo and redo step. |
| Flows and messages | Item-typed streaming flows between compatible outputs and inputs. The Behavior menu creates event occurrences on part usages. A named message links explicit sender and receiver events on sibling participants. The [native flow checks](../internal/standards/graphical_flow_test.go) and [message checks](../internal/standards/graphical_message_test.go) validate generated SysML. |
| Interfaces and successions | Binary interfaces between compatible conjugate port occurrences and named linear successions between sibling actions. The [native relationship checks](../internal/standards/graphical_relationship_test.go) cover native declaration generation. Use Code for custom interface typing, specialization edits, and branching or guarded behavior. Broader graphical behavior is tracked in [#95](https://github.com/Rexus/SkyView/issues/95). |
| Requirement derivation | Named binary derivations between two requirement usages in one writable package. The [native derivation checks](../internal/standards/graphical_derivation_test.go) cover the standard metadata and end roles. |
| Create and link | Atomic creation of a sibling declaration and a satisfaction, action-to-part allocation, original-to-derived requirement, or case-objective verification relationship. |
| Annotations | Named comments about model elements, owned documentation, marker metadata definitions and their typed applications. The [native annotation checks](../internal/standards/graphical_annotations_test.go) validate comments and metadata as model source. Use Code for richer metadata and annotation forms. |
| Views | SkyView saved diagrams can include the supported native elements and edges. Native view and viewpoint declarations are editable source. Executing native exposure filters and viewpoint conditions is tracked in [#51](https://github.com/Rexus/SkyView/issues/51). |
| Source deletion | The preview identifies owned declarations, resolved inbound references, active saved selections, and saved omissions to clear. When the diagram projection cannot resolve a possible reference, the server checks the native model before allowing deletion. Undo restores a deleted relationship with its omissions. View removal is a separate presentation operation. |
| Rename | Properties, Diagram and Code use the native rename preview. The guarded transaction rewrites resolved references and saved selections and provides one in-session undo and redo step. |
| Properties | The inspector edits the supported type, simple multiplicity, value, and documentation fields. Editable relationships use qualified endpoint selectors in the inspector and share the same role checks, conflict checks, and transaction as the diagram command. |
| Change review | Model and saved diagrams share semantic change markers. Split can also list unsaved Code changes. The saved model and saved view are the inputs to ordinary SVG. |

### v0.14 declaration matrix

The [shared catalogue](../web/src/diagramAuthoring.ts) supplies the toolbar and context menus.
The [native declaration test](../internal/standards/graphical_authoring_test.go) checks each family,
including native type resolution for all 16 families that accept a typed usage. It also checks that
the editor rejects incompatible types and owners. The [structural browser journey](../web/scripts/structural-authoring-check.mjs)
covers selected workflows through opening, placing, editing, reverting, and saving diagrams.

| Native kind | Graphical creation | Scope and supporting actions |
| --- | --- | --- |
| Package | Package declaration | Writable model root or package |
| Part | Definition, usage, paired definition and usage, typed usage | Eligible part and namespace owners. Same-file nesting or lifting uses a guarded [ownership edit](../web/scripts/part-ownership-check.mjs). |
| Item | Definition, usage, typed usage | Qualified model and library types in supported owners |
| Attribute | Definition, usage, typed usage | Includes data-bearing action, state, requirement, case, and calculation owners. Properties can edit supported values. |
| Port | Definition, usage, typed usage | Eligible structural owners. Native port definitions and conjugation constrain compatible relationships. |
| Interface | Definition and binary interface usage | Choose compatible conjugate port occurrences to create the usage. Custom interface typing uses Code. |
| Enumeration | Definition | Writable namespace. Configure enumerated values in Code. |
| Requirement | Definition, usage, typed usage | Eligible namespace, part, and requirement owners. Contextual actions link satisfaction, derivation, or verification where legal. |
| Concern | Definition, usage, typed usage | Writable namespace |
| Constraint | Definition, usage, typed usage | Writable namespace. Inspect the declaration in Model or Code and use Code for constraint expressions. |
| Verification case | Definition, usage, typed usage | Writable namespace. An established case objective enables contextual verification links. |
| Action | Definition, usage, typed usage | Also creates action usages in eligible action or part owners. Linear succession uses the relationship command. |
| State | Definition, usage, typed usage | Also creates state usages in eligible state or part owners. Transition authoring is tracked in [#95](https://github.com/Rexus/SkyView/issues/95). |
| Use case | Definition, usage, typed usage | Writable namespace. Specialized role and variation workflows are tracked in [#137](https://github.com/Rexus/SkyView/issues/137) and [#94](https://github.com/Rexus/SkyView/issues/94). |
| Occurrence | Definition, usage, typed usage | Writable namespace. Part usages also offer an event occurrence for eligible messages. |
| Calculation | Definition, usage, typed usage | Writable namespace. Edit expressions in Code. |
| Analysis case | Definition, usage, typed usage | Writable namespace |
| View and viewpoint | Definitions, usages, and typed usages | Writable namespace. Execution of native exposure and viewpoint conditions belongs to [#51](https://github.com/Rexus/SkyView/issues/51). |
| Comment and metadata | Named comment, marker definition, typed marker application | Eligible namespace and structural owners. Context actions can annotate an existing declaration. |

## Coverage and remaining gaps

The official implementation checks textual syntax, name resolution and its implemented metamodel
constraints for the complete language, including constructs the Go renderer cannot display. It loads
the full matching standard libraries. SkyView supplements the published pilot with seven SysML 2.0
checks. These cover non-composite attribute definitions/usages, incoming succession counts for decisions
and forks, outgoing succession counts for joins and merges, and the explicit target multiplicity of a
succession leaving a decision node. Diagnostics identify the normative constraint name. [1,5]

The pilot still has unfinished checks, including some subsetting/redefinition multiplicity constraints,
binding type/cast constraints and other control-node rules. General inherited/redefined control-node
behavior remains unverified. A passing report records zero project errors from the named checker and
source snapshot. Review warnings alongside the result.
The published libraries themselves contain the defect recorded as
[OMG SYSML21-19](https://issues.omg.org/issues/SYSML21-19), including composite constraints inherited
by quantity values. These remain visible in `libraryDiagnostics`, attributed to the dependency.
Use `lint -strict-library` to make them fail the result as well; no official library is patched or its
hash changed.

### Tool conformance

SkyView's fast projection preserves authored symbolic multiplicities and their `ordered` and
`nonunique` modifiers, inline asserted constraints, and binary feature-path bindings. It retains
operand links in parenthesized sequences and recognizes `===`, `!==`, `null`, and `()` in quick
diagnostics. The pinned native checker remains responsible for result type and cardinality.

The fast projection records documentation annotations under their declaring element, in source
order. The card and Properties show the first owned annotation. The model API retains the name,
locale, text, and byte ranges of each annotation.

Shorthand assertions that reference an existing constraint remain in the source and are reported
as a projection gap. Use the native check for validity and constraint interpretation. The browser
and SVG renderer use the same projected identities and saved view geometry.

OMG SysML 2.0 Part 1, Clause 2 requires both abstract syntax and model interchange conformance for
modeling tools. Concrete syntax (textual or graphical) and semantic conformance are further claims. [1]

| Capability | Current SkyView coverage |
| --- | --- |
| Abstract syntax | The pinned validator checks project snapshots. The browser and Go editor expose selected metaclasses and edits. Full metamodel CRUD and constraint coverage remain open. |
| Model interchange | Native text and SkyView project ZIPs are supported. The normative `.kpar` interchange format remains open. |
| Textual notation | The editor preserves SysML source and exposes native diagnostics. The visual projection recognizes a subset. |
| Graphical notation | Shared structural projections have bounded coverage. Native viewpoints, view conditions, and the complete standard view definitions remain open. See the [viewer coverage](viewer-design.md#model-view-coverage). |
| Semantics and service API | General model evaluation, execution, and conformance to the separate OMG Systems Modeling API remain open. |

## Design and verification

[StandardsValidation.sysml](../architecture/models/StandardsValidation.sysml) owns this capability.

| Obligation | Implementation and evidence |
| --- | --- |
| SV-01: exact tools, source and visible version | `toolchain.go`, `identity.go`, manifest/hash tests, footer/API tests |
| SV-02: complete isolated project | Native cross-file controls and `TestProjectSourceIndexPersistsOnlySavedSnapshots` |
| SV-03: preserve source/drafts | Server snapshot and source-editor tests |
| SV-04: honest outcomes | Missing-tool, timeout, range, draft-staleness and invalid-model controls |
| SV-05: published default and explicit preview | `update.go`, build-channel/offline tests, local build script and Docker args |

The [validation record](sysml-validation.json) records the tested release, source identities and current
outcomes. Hosted CI is distinct from local verification and runs only after a future push.

## Dependency and license

SkyView's original Go code and adapter remain MIT. The official pilot/libraries use EPL-2.0. Setup retains
their license, immutable source links and the unchanged JAR's notices. Its bundled PlantUML 1.2022.7 uses
EPL-1.0 and is not used for SkyView rendering. Keep notices and upstream source availability with distributed
bundles and images. See [third-party notices](../THIRD_PARTY_NOTICES.md). [4–6]

## References

1. OMG, [SysML 2.0 language specification](https://www.omg.org/spec/SysML/2.0/Language/PDF), especially clauses 2, 8.3.7 and 8.3.17.
2. OMG, [KerML 1.0](https://www.omg.org/spec/KerML/1.0).
3. OMG, [Systems Modeling API and Services 1.0](https://www.omg.org/spec/SystemsModelingAPI/1.0).
4. Systems-Modeling, [published-baseline release 2026-04](https://github.com/Systems-Modeling/SysML-v2-Release/releases/tag/2026-04).
5. Systems-Modeling, [pilot 2026-04](https://github.com/Systems-Modeling/SysML-v2-Pilot-Implementation/releases/tag/2026-04) and [native validator source](https://github.com/Systems-Modeling/SysML-v2-Pilot-Implementation/blob/20897e3122f2c2f8b29389745f0caaaeb7c6e21a/org.omg.sysml.xtext/src/org/omg/sysml/xtext/validation/SysMLValidator.xtend).
6. Systems-Modeling, [license at the pinned pilot commit](https://github.com/Systems-Modeling/SysML-v2-Pilot-Implementation/blob/20897e3122f2c2f8b29389745f0caaaeb7c6e21a/LICENSE).
