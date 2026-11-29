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
The native index uses the active draft and the saved sources in the rest of the project.
The **Indexing references…** notice above the editor appears when preparing links takes more than a moment.
Under **Validation**, enable **Wait for reference index** to show Code or Split after links are
ready. Choose **Open Code now** to keep working while the index runs. Switching away from Code
keeps an in-progress saved-file index available when you return. Saved project indexes survive
page refreshes and app restarts. SkyView rebuilds an index when the source snapshot, standards
bundle or index format changes. Unsaved drafts are indexed in memory.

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

The **Validation** icon shows the official check status. Amber means a check is needed or unavailable,
blue means it is running, green means it passed, and red means it found issues. Editing the draft
clears the result. Hover over the icon for the current status.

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
Use **Export project** and **Projects → Upload ZIP** to move models, views, layouts and assets between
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
