# Work with a local SkyView installation

[Back to the README](../README.md) · [Deployment options](../deployment/README.md)

Start SkyView [with Go](../deployment/go/) or [with Docker or Podman](../deployment/docker/).

## Source validation

Open a model's **Code** tab or choose **Split** to see the editor beside the current diagram.
Drag the divider to resize the panes, or focus it and use the arrow keys. Select an element
in the diagram to reveal its declaration. Moving the caret within a saved declaration highlights
that element or its visible owner in the diagram. Save source edits to refresh the diagram and
resume linked navigation. The editor's 80-column ruler is a visual guide.

Open **History** at the right edge of the toolbar in **Code** or **Split** to see saved snapshots
and restore an earlier version.
Restoring keeps a snapshot of the current version. Save or revert unsaved source edits first.
Use **Fold all** and **Unfold all** above the line numbers to collapse or expand every block,
including nested ones. Place the caret beside either brace to highlight both ends of the block.
**Undo** and **Redo** follow the editor's text history. To download a saved model,
open its **…** menu in the Project map.

The code gutter marks added lines in green, edited lines in blue, and the location of deleted
lines in red. These markers compare the draft with the last saved file and clear on save or revert.

Supported SysML keywords show syntax help on hover, and common constructs such as `part def` show an
example and the relevant OMG specification section. Hover over a resolved symbol to see its kind,
type, documentation and source location when available. The source and resolved type links jump to
their declarations. In the symbol context menu, **Go to type definition** opens a single resolved type.
The breadcrumb above the code follows your cursor through named model declarations. Select a name
to jump to its declaration.

Resolved imports with a source declaration have a dotted underline. Click the underlined import to
open its declaration. **F12** and
**Ctrl+click** (macOS **Cmd+click**) also open declarations for other resolved references.
Right-click a symbol in **Code** or **Split** for **Rename symbol**, **Go to definition**,
**Peek references**, and **Find all references**. **Shift+F10** opens the menu at the caret.
**Shift+Alt+F12** opens the **References** pane with matches grouped by file. Selecting a
result opens its location and keeps the pane visible. **Shift+F12** opens an inline Peek
with read-only code context. Double-click a Peek result to open that location in Code.
Use **F4** and **Shift+F4** to step through results, and **Escape** to close Peek.
Library declarations open read-only from the installed official release.
**Ctrl+Space** opens suggestions, and **Tab** accepts the
selected suggestion when the list is open. Suggestions include keywords and indexed symbols in scope.
Select a suggestion to preview its help or available declaration details before inserting it.
Type `::` for members of an indexed namespace or type. Type `.` after a resolved feature to see
its indexed members and the members of its declared type. The editor highlights resolved occurrences
of the symbol at the caret, including its declaration when the declaration is in that file.
Code and Split highlight `doc` as a SysML keyword and show documentation text in amber. Ordinary
comments keep their muted style.
The native index uses the active draft and the saved sources in the rest of the project.
The **Indexing references…** notice above the editor appears when preparing links takes more than a moment.
Under **Validation**, enable **Wait for reference index** to show Code or Split after links are
ready. Choose **Open Code now** to keep working while the index runs. Switching away from Code
keeps an in-progress saved-file index available when you return. Saved project indexes survive
page refreshes and app restarts. After an edit, only changed files and affected dependants
normally need fresh index records. A new standards bundle or index format starts a fresh
index. Unsaved drafts are indexed in memory.

The server prepares saved `.sysml` and `.kerml` files in the background. On Linux it watches
project directories for external edits, and on all platforms a periodic scan reconciles changes.
See [source indexing in the standards guide](standards.md) for exclusions, cache limits and recovery.
Opening an uncached file requests its index on demand. Code shows the project's progress during a background
pass. If it reports **Project indexing unavailable**, resolve the problem and choose
**Retry project indexing** to request another pass.
The background worker rotates through projects one batch at a time and cancels work
superseded by a saved edit or new source snapshot. Interactive work waiting for the
native checker gets the next available slot.

Under **Projects → Standard libraries**, browse or search the pinned release outside the project
file tree. You can open KerML Kernel libraries, SysML Systems and Domain libraries, and their
release-supplied project metadata. **Project actions → Project settings** links to the OMG specifications
and exact upstream release source. Imports in the official source reader link to other library files.

To rename a SysML symbol across the project, place the caret on its original name in a declaration
or reference. Right-click it and choose **Rename symbol**, or press **F2**. If you've already typed
over the name, undo that edit first so SkyView can resolve its references.
Enter the new name and choose **Preview changes**. SkyView checks for new native validation errors
and verifies that the indexed references still resolve to their original declarations. Review the
files and locations, then choose **Apply and save**. SkyView saves the changed source files together,
keeps their prior revisions in **History**, and updates affected saved-view references.
The command is available for declarations in editable `.sysml` files. A rename that would require
editing read-only KerML is blocked.

SkyView checks the current draft after a short typing pause. Open **Validation** in the Code toolbar
to run either check on demand.

- **Check current file** runs the same quick check immediately. It reports what SkyView's diagram
  parser can read in the open file.
- **Validate project** uses the pinned official SysML v2 and KerML checker on the whole project,
  including the draft in the editor. Use it to check language rules and references across files.

The **Validation** icon shows the official check status. Amber marks a needed or unavailable
check or a pass with warnings. Blue means it is running, green means it passed without warnings,
and red means it found errors. Editing the draft clears the result. Hover over the icon for the
current status or use the question mark on the right for validation help.

- Select a marked element in **Model** to see the saved model check's message and guidance in its
  metadata. The same details appear in **Properties** and the header's **Issues** menu. Select the
  line and column to open the marked source in **Code**.
- A text-only constraint is valid SysML. SkyView shows a note when it sees documentation without
  an explicit Boolean expression. Add an expression if the constraint needs to be evaluated.
- Errors and warnings underline the affected text and appear in the gutter and scrollbar overview.
- Hover over the marked text or gutter marker for the reason and a suggested fix when available.
- Click a diagnostic row or scrollbar marker to select its exact source range. **F8** moves to the next diagnostic;
  **Ctrl+Shift+M** (macOS: **Cmd+Shift+M**) opens CodeMirror's diagnostic panel.
- Editing clears outdated highlights immediately. Results from earlier drafts or another file/project
  cannot replace current results. A connection failure is shown as **Validation unavailable**.

Suggestions are review guidance; SkyView does not apply them automatically. Its parser supports a
subset of SysML v2, so an unresolved library reference can be a tool limitation. Keep the project's
native SysML validation as the conformance gate. Opening a CRLF file does not mark it as edited;
source editing uses LF line endings when saved.

![Unsaved source warning with an exact underline, gutter marker and suggested fix](images/skyview-source-warning.jpg)

The HTTP diagnostic format is described in [the API reference](api.md#source-diagnostics).
Frontend regression tests cover ranges, hover content, draft changes and validation failures.
Run them from `web/` with `npm test`; GitHub and GitLab CI use the same command.

## Data and recovery

The native app's `./workspace` and the container's named volume are separate workspaces.
Use **Export project** and **Add project → Upload** to move models, views, layouts and assets between
them. Copy the entire workspace when you also need revision history. Back up any separately configured
local project folders too; they are not copied into the workspace.

For a container backup, stop SkyView and copy its workspace to a new local directory:

```sh
docker stop skyview
docker cp skyview:/data ./skyview-backup
docker start skyview
```

Use the equivalent `podman` commands for a Podman container. To inspect a backup with the native app,
run `go run ./cmd/skyview -addr 127.0.0.1:8081 -workspace ./skyview-backup` after stopping any other
SkyView process on port 8081.

The History dialog can restore saved model snapshots. Deleting a model in the UI also deletes its
history and layout, so retain independent backups. Removing the named volume deletes all its data.

If startup fails, check the logs and whether port 8081 is already in use. For a native workspace,
check that your account can write to the selected directory. For containers, use a fresh named volume
or ensure an existing one is writable by the container user.

The local deployment uses single-user mode. Use the [CaaS deployment](../deployment/caas/) for a shared host.

## Official native checker

Install JDK 21+ alongside Go, then run `go run ./cmd/skyview standards-setup` to enable
**Validation → Validate project**. The default Docker/Podman image includes the native toolchain.
See [native validation](standards.md) for WSL setup, CLI lint, CI gates, configuration, version limits
and the optional smaller Go-only container target.

## Source-index benchmark

Run the benchmark from the repository root on Linux or AlmaLinux WSL with Python 3 and the installed
native checker. Use a built SkyView executable or the official native release binary with the same
SysML bundle for each comparison.

```sh
go build -o bin/skyview ./cmd/skyview
python3 -B scripts/benchmark_source_index.py bin/skyview --samples 3
```

The benchmark starts SkyView on a temporary loopback port and uses fresh copies of the inspection
drone and inverted pendulum models for each sample. It measures the editor's source-index HTTP
request from submission through the full response. Use `--fixture inspection-drone` for a shorter
run or `--output bin/source-index-before.json` to retain a separate report for comparison.
On builds with background indexing, add `--verify-background` to check a second fresh startup without
opening a source file. The report includes the time to prepare all fixture files and the first-open
latency once their indexes are ready. It also checks that references are updated after an external
file is created, renamed or deleted. If the checker is busy, the timer includes the retry wait.
Add `--verify-large-project` to check a 40-file background pass, a second inactive project,
new project creation, warm restart, cache repair, and compressed cache size. The report includes
the native run count before and after navigation, child CPU time, and peak child resident memory.

Use `--warm-navigation-only` to measure workbench requests after indexing a larger synthetic
project. It switches among four model files and two saved views, recording end-to-end HTTP
latency, available server timings, response sizes, and the change in native indexing counters.
The benchmark requests the observed inventory and sends the same [navigation validators](api.md)
as the workbench when the server supplies them. In a stable run on a build that supports reuse,
the five return visits to model files report HTTP 304. Reopening the first saved view reports
HTTP 204. Both responses have zero body bytes. The benchmark checks the returned tags and
verifies the projected types, selected nodes and edges using the confirmed results. Older builds
can return full responses. Compare first opens and return visits separately.

For the regression check used in CI and release qualification, run the warmed 40-model project
with 2,000 supporting files and require conditional reuse:

```sh
python3 -B scripts/benchmark_source_index.py bin/skyview --warm-navigation-only \
  --verify-warm-navigation --navigation-support-files 2000 --samples 3 \
  --output bin/warm-navigation.json
```

Each sample must confirm all six cached responses with empty bodies and show zero additional
native indexing runs and zero files reindexed during navigation. Keep the same supporting-file
count and omit `--verify-warm-navigation` on older comparison builds. Timing measurements are
reported separately from these correctness checks.

Use the same checker and fixture storage for before-and-after measurements. This workload
measures server requests, including source collection, index lookup and toolchain verification.
The [browser replay](../web/scripts/warm-navigation-check.mjs) measures visible workbench load,
index readiness and resolved reference links separately. Its `--prepare` mode creates a
disposable fixture and workspace for a dedicated loopback listener. Run `--mode baseline` first
and supply that report through `--baseline` in candidate mode. The comparison also checks
unchanged navigation, a saved-view reload while the initial file list is pending, an external
sibling edit, a retained draft and stale-save refusal.

| Scenario | What it measures |
| --- | --- |
| `cold_saved` | First request with an empty project index cache and a fresh server |
| `repeat_saved` | Repeating the unchanged request in the same process |
| `switch_file`, `return_to_file` | Opening another file for the first time and returning to the original file in the pendulum project |
| `draft_edit` | Indexing an unsaved change while verifying that the saved revision and persisted cache stay intact |
| `restart_saved` | Reopening an unchanged file in a fresh process and checking that it reuses the saved index |
| `saved_edit` | Indexing a saved change and verifying that it gets its own cache entry |
| `background_ready` | With `--verify-background`, time from server launch to all fixture indexes being persisted before any file opens |
| `first_open_after_background` | With `--verify-background`, first request after startup preparation finishes |
| `background_external_create`, `background_external_rename`, `background_external_delete` | With `--verify-background`, time until the affected snapshot is indexed before opening Code |

`bin/source-index-benchmark.json` records per-request timings, index sizes and completeness flags,
fixture hashes, build and checker identity, and host details. Compare medians and the observed ranges
on the same machine with the same fixture hashes and checker. A cold sample starts with an empty SkyView
index cache. The operating system's file cache and preinstalled checker can already be warm.
To compare mounted and native filesystems on WSL, set `TMPDIR` to an existing directory on the
filesystem you want to measure and record that location alongside the report.
Record where the pinned toolchain lives as well. If a Windows-mounted toolchain dominates
verification time, install the same pinned bundle on the Linux filesystem and rerun the comparison
with `SKYVIEW_SYSML_HOME` pointing to that installation. Both runs must verify the same lock.

### v0.16 warm navigation comparison

On AlmaLinux WSL2, three paired runs compared official v0.15.0 to the v0.16 workbench
candidate based on commit `a4f95fe8`. Each run used the pinned 2026-04 native runtime on the
Linux filesystem, a synthetic project with 40 model files and 2,000 supporting files, and
the same cross-file references and saved views. Each build's adapter identity is recorded
in its report. The build order alternated and each run used a new disposable workspace.

```sh
python3 -B scripts/benchmark_source_index.py bin/skyview --warm-navigation-only \
  --navigation-support-files 2000 --samples 1 --output bin/warm-navigation.json
```

Each run made 34 warm requests and recorded zero native indexing runs and zero files reindexed
during navigation. These are medians of the three run medians.

| Warm HTTP operation | v0.15.0 | v0.16 candidate |
| --- | ---: | ---: |
| First model request after indexing | 80.1 ms | 61.4 ms |
| Return to an open model | 105.9 ms | 1.6 ms |
| Return to a saved diagram scene | 37.8 ms | 1.3 ms |
| Load the project tree | 12.4 ms | 10.3 ms |

The five repeated model responses and one repeated scene response went from about 1.42 MB
in total to zero response bytes. Initial background preparation took 11.6 s and 13.7 s
respectively. These measurements cover HTTP requests on the synthetic fixture. To check
visible workbench interactions and freshness, run the [warm navigation replay](../web/scripts/warm-navigation-check.mjs)
and [open file recovery](../web/scripts/missing-active-file-check.mjs) against disposable projects.

### Release performance baseline

The [release downloads](https://github.com/Rexus/SkyView/releases/latest) include
`performance-baseline.json` once the release publishes this evidence. Use the same pinned checker
and executable to reproduce the measurements on Linux or AlmaLinux WSL.

```sh
bin/skyview standards-setup
python3 -B scripts/benchmark_source_index.py bin/skyview --samples 3 --workbench \
  --verify-background --verify-large-project --verify-warm-navigation \
  --navigation-support-files 2000 --output bin/performance-baseline.json
```

The report records the executable hash and revision, checker identity, CPU, operating system,
fixture hashes, individual samples and the median and range for each scenario.

| Workload | Measurement |
| --- | --- |
| Project parsing | Server time for the workbench to parse and project an uncached draft in both bundled models. |
| Saved SVG | End-to-end HTTP time to produce the pendulum's control-loop SVG. |
| Interactive diagram | Server time to build its scene, with connector routing measured separately inside that duration. |
| Memory | Linux peak RSS for the Go server per sample. The 40-file run also records child-process resource usage. |
| Indexing | Cold, warm, restart, draft, incremental and background indexing on the bundled models. The large-project check verifies a 40-file project and a separate one-file project. |

Use the recorded workload sizes when comparing systems. The scenarios cover project indexing and
those saved views. Browser paint, GPU memory and larger or distributed deployments remain outside
the benchmark. The PR smoke check verifies the model, rendered nodes, and routed connectors within
bounded request timeouts. Review timing comparisons from comparable runners.

For the PR smoke workload on a local binary, use `--workbench-only --fixture inverted-pendulum --samples 1`.
This exercises the Go workbench without installing the native checker.

### v0.6.0 indexing baseline

The official Linux build at `58e6474` ran on AlmaLinux WSL2 on 2 December 2026 with an Intel Core
Ultra 7 258V (8 logical CPUs), OpenJDK 21.0.13.1, and standards bundle `2026-04`. Each median comes
from three fresh copies of the fixture under the Linux temporary directory.

| Source-index request | Inspection drone (1 file) | Inverted pendulum (8 files) |
| --- | ---: | ---: |
| First open | 7.54 s | 7.97 s |
| Repeat unchanged | 81 ms | 83 ms |
| First switch to another file | — | 7.58 s |
| Return to previous file | — | 89 ms |
| Unsaved edit | 7.30 s | 7.66 s |
| Reopen after server restart | 82 ms | 82 ms |
| Saved edit | 7.11 s | 7.74 s |

The restart samples reused the persisted response without rewriting its cache file. Cold requests,
first-time file switches, and new drafts and saves are the scenarios to compare when evaluating
[background indexing](https://github.com/Rexus/SkyView/issues/48).

### v0.7 background indexing comparison

The development build ran on the same host and pinned standards bundle with the same fixture hashes.
Each value is the median of three fresh samples. The `--verify-background` runs also checked that
every fixture file's index was ready before requesting a source file.

| Source-index request | Drone v0.6.0 | Drone development | Pendulum v0.6.0 | Pendulum development |
| --- | ---: | ---: | ---: | ---: |
| First open with an empty cache | 7.54 s | 8.83 s | 7.97 s | 8.60 s |
| Repeat unchanged | 81 ms | 93 ms | 83 ms | 80 ms |
| First switch to another file | — | — | 7.58 s | 82 ms |
| Return to previous file | — | — | 89 ms | 76 ms |
| Unsaved edit | 7.30 s | 8.98 s | 7.66 s | 7.77 s |
| Reopen after server restart | 82 ms | 92 ms | 82 ms | 83 ms |
| Saved edit | 7.11 s | 9.84 s | 7.74 s | 8.86 s |
| Startup to background readiness | — | 9.31 s | — | 9.04 s |
| First open after background readiness | — | 94 ms | — | 83 ms |

The pendulum's first file switch took about 99% less time. Startup preparation still took around
nine seconds for the benchmark project, which was the first project in the queue. Opening it before
preparation finished still waited for the native checker. An unseen draft or saved revision still
needed a new semantic pass.

### v0.9 background indexing verification

One sample per fixture ran on AlmaLinux WSL2 with the same two bundled models and the `2026-04`
standards bundle. Opening Code after preparation took 135 ms for the drone and 99 ms for the
pendulum. Detecting and indexing an external model creation took about 22 seconds with the
periodic scan. Renaming and deleting that model also updated its dependent references.

The 40-file test prepared its project in 41 seconds with two native indexing runs. Opening a
diagram and switching between the first and last files started zero native runs. Warm startup
and reopening took 783 ms with zero native runs. The inactive and newly created projects were
prepared before they were opened. The project cache used about 32 KiB and a manual recheck repaired
an intentionally damaged record in 5.2 seconds. An earlier v0.9 development run of the same 40-file
fixture took 118 seconds to prepare and stored 313 KiB before the cache shared graph data. These
timings are single development measurements.

With per-file indexing and Linux filesystem notifications, two runs of the same 40-file fixture
prepared in 14.3 and 16.9 seconds with one native run each. Warm startup and first open took
219–237 ms and ran no native jobs. An independent external save refreshed one file in
7.6–8.7 seconds. A draft also refreshed one file in memory, and manual repair rebuilt only
the damaged record. The project cache used about 27 KiB with the same standards bundle.

On a Windows-backed WSL workspace, the reconciliation scan detected edits made from both
AlmaLinux and Windows. Editing a shared declaration refreshed its file and its reader,
leaving the other 28 records intact. The saved model returned to its original 27 files
after the temporary test inputs were removed.
