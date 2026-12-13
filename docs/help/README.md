# SkyView user guide

## Use the guided tour

Open **Help → Guided tour** to start a tour of the workbench. The switch beside **Guided tour**
controls whether it appears in each new SkyView window. Your account remembers the switch across
sign-ins. Turning it back on starts the tour from the first step.

**Skip** and **Finish** turn automatic onboarding off for your account. **Close** dismisses the
tour in the current window. Open the tour manually from Help any time, or turn the switch back on
to show it automatically again. The tour uses a read-only example and lets you make an editable
practice copy.

## Open a project

Choose a workspace in the header and a project in **Projects**. Start in **Examples** to
explore a bundled model. Use **Project actions → Duplicate project** to make an editable copy.
The bundled model stays read-only and the copy belongs to its destination workspace.

In **Add project → New project**, choose **Blank project**, an engineering template, or a bundled
example. Each template uses Unrestricted SysML.
Choose **Include repository folders** with a blank project or an engineering template to prepare
folders for implementation, contracts, generated artifacts, deployment and verification.
For an engineering template or repository setup, set an optional **Root package** and choose
**Preview files** to inspect the paths before creating the project.
Use **Local** to [open an approved folder](#open-a-local-folder),
**Git** to [clone a repository or download a snapshot](#work-with-git), or **Upload** to import
a ZIP. For a ZIP, use `.` for the whole archive or a
relative directory such as `models/subsystem`. The archive and extracted project must fit
within 64 MiB limits and each file within 16 MiB. Keep symlinks out of the archive.

## Find engineering artifacts

Open **Help → Engineering overview** to find requirements, functions, architecture, verification
and saved views in the current project. Open an entry to see its declaration or saved view. Use
**Model diagram** on a named declaration to open the corresponding model scope. With an element
selected, Guided can suggest a next step based on its resolved relationships. The overview
identifies pending or incomplete source information.

**Help → Assistance settings** controls personal guidance. **Guided** gives contextual next steps,
**Tips** gives shorter prompts, and **Professional** keeps the overview available on demand.
Choose **Custom** to set the level for each discipline. These settings follow your account.
The guided-tour switch, document validation and autocomplete have their own controls.

## Explore the SkyView architecture

1. In **Examples**, open **SkyView architecture**. **System overall** shows the workbench, project
   service, diagram renderer, native checker, and release pipeline.
2. Switch to **Project data and trust** to see how standalone access and hosted accounts reach
   project storage. Expand the model files in **Projects** to inspect the subsystem requirements
   and verification cases. Use **Split** to follow the same elements in the diagram and Code.
3. Use **Project actions → Duplicate project** to make an editable copy. Save your changes there
   and use **Export project** to download a ZIP of its source and saved diagrams. To export one
   view, use **Download SVG** in the diagram menu.

The bundled source and views work offline. To check a copy with the official checker, install the
project's pinned bundle and [validate the model](#validate-the-model). The
[canonical architecture project](https://github.com/Rexus/SkyView/tree/main/architecture) links
the model to SkyView's source and tests.

## Name model files and packages

Use a project-relative path ending in `.sysml`, such as `models/Control.sysml`. New file
paths accept letters, digits, dots, dashes, underscores and folder separators. Choose a
parent package or part to own the element in SysML. A saved diagram can show an element
without changing its owner.

SkyView creates a starter package in a new file. Use meaningful package and element names
such as `Control` and `controller`. A name containing spaces is a quoted name in SysML,
for example `'Balance controller'`. When the Add element Name field is blank, SkyView
uses the first available generated name in the declaration's owning scope, even when
other names in that scope are hidden in the diagram.

## Navigate the model

Use **Diagram** for the model and saved views, **Code** for SysML source, or **Split**
to see both. In Split, open Element properties and select a diagram element to locate
its declaration in Code.

Right-click a symbol in Code to go to its definition or find its references. Hover
over an import or reference for resolution details. Library source is available under
**Standard libraries**. The indexing notice in Code and Split shows whether the project
is waiting for the checker, running the checker, processing results, or publishing the
index. Use **Open code now** to edit while links are still being prepared. If indexing
fails, use **Retry project indexing** for the saved files. Links return in the open
editor when the current index is ready. **Project actions → Check source index** also
rechecks the saved files. Model validation runs through the separate **Validation** menu.

If an open file changes on disk, use **Reload file** in Code to read the new version.
SkyView keeps unsaved edits open. Copy edits you want to keep before reverting and reloading.
If the open file is moved or removed outside SkyView, each work area shows **File unavailable on
disk** and pauses the old projection. You can copy a retained draft from Code or Split. Open the
file at its new location in **Projects**, or restore it at the original path to resume there.

## Use the Diagram toolbar

Choose a model scope or saved view, then use **Element properties** to inspect a selected element.
In editable diagrams, use **Auto layout** to arrange movable boxes and **Diagram actions** for tools
such as **Layout properties** and SVG export.

The question mark at the right opens **Diagram help**. For layout-specific guidance, open the arrow
next to **Auto layout** and choose [Auto layout help](#arrange-and-save-views).

In **Model diagram**, open **View coverage** to see how the current file's elements and relationships
appear across the project's saved views. Choose a view listed for an entry to open it. An omitted
connector can appear in the report even when both endpoint cards are visible in the view. Coverage
reports unsupported model content and flags results it cannot determine while data is unavailable.
Opening the report preserves source and saved layouts.

## Use the Code toolbar

Use the Code toolbar to fold sections, validate SysML, and save or revert edits. **History** opens
saved versions when available. In Split, Code has its own toolbar beside the diagram.

The question mark at the right opens **Code help**. See [Navigate the model](#navigate-the-model)
for source navigation and [Validate the model](#validate-the-model) for the checklist actions.

## Create elements and connections

In an editable diagram, open **Add model element** in the toolbar or right-click the
canvas. Use Shift+F10 to open the context menu from the keyboard. The current scope and
selection determine which groups appear. Expand **Structure**, **Requirements**, **Behavior**,
**Analysis**, or **Model organization** to choose a declaration. Use the arrow keys to navigate
the canvas menu and Right Arrow or Enter to expand a group.

Right-click a port's label or handle to work with that port. From the keyboard,
focus its handle and press Shift+F10. Inherited ports open their declaration in Code.

A **Definition** is a reusable type. A **Usage** can use that type. **Add part and new
definition** creates both in one edit. An untyped part uses the SysML base type.

1. In a copy of the bundled Inverted pendulum project, open **System overall**.
2. Use **Add part** in the canvas menu, or drag **Add model element** from the toolbar
   onto the canvas to place a new part in the current scope.
   Create another part in the same model container.
3. Right-click each part and choose **Add port**. From the first part's menu, choose
   **Connect ports**. Select one port on each part and choose **Create connection**.
   You can also drag from one port handle to the other.
4. Open **Element properties** to review names, types and documentation. Use its save
   button to apply property edits to the SysML file. Arrange and save the view separately.

The context menu on a definition can create a typed usage. The menu on a part can add
owned features. **From library** lets you choose a compatible type from the indexed standard
libraries. The creation commands write a SysML declaration. Dragging an existing
element from **Model** into a saved view adds its representation to that view. See
[how to choose endpoints](#choose-connection-endpoints) for the connection picker.

## Choose connection endpoints

Choose a container that contains both ends, then select features such as
`controller.command` and `actuator.command`. The source and target identify the ends in
that order. Use the sender first for a directed relationship or flow. An ordinary
connection links its endpoints without assigning a flow direction.

**Connect ports** preselects the part's owning container and its first available port.
Dragging between existing port handles identifies both endpoints. When the picker shows
no matches, check the selected container and confirm the ports exist there.
A port declared by a part's type can appear as a feature of that usage. Use
`part.port` with a dot for composed features and `Package::Name` with double colons for a
qualified SysML name.

Drag from a declaration’s relationship handle to a highlighted declaration to
preview a link. Drop to choose one of the relationship kinds available for that
pair. Press **Escape** to cancel. You can also choose a relationship and its
endpoints from the keyboard-accessible **Relationships** menu.

For other links, open **Relationships** and choose a connection between parts, dependency,
allocation, attribute binding, or satisfaction link. A verification case with an existing
objective can link that objective to a requirement. On a part, **Satisfies requirement…**
sets the selected part as the satisfier. Search for the other end by its name or qualified
name and select it from the list. When both ends are already in a compatible saved view
and their group can be edited, the new link appears in that view's draft. Save the view to
keep its presentation. In saved views, select **Show missing endpoints in this view** while creating
a compatible relationship to place its endpoints and connector. Use **Add existing relationship**
to place a link that already exists in the model.

Use **Add typed flow** in **Relationships** to transfer an item from an output to a
compatible input. The picker shows the feature path and payload type. After you select
the source, the target list shows inputs that accept that payload. Trace the arrow
from the sending feature to the receiving feature.

Use **Add message** for a discrete item transfer between explicit events on sibling
participants. Choose the payload item definition, sender event and receiver event.
Use **Add event occurrence** under **Behavior** on each participant part to create
the events from the diagram. The named message remains linked to its events when
placed in a saved diagram.

Use **Add requirement derivation** to link an original requirement to a derived
requirement in the same package. Choose two requirement usages in their respective
roles. The diagram follows the original-to-derived direction.

On an action, original requirement or verification case with one explicit objective,
the creation menu can add a sibling declaration and its allocation, derivation or
verification relationship in one undoable edit.

Use **Add interface between ports** to connect two sibling parts through conjugate
ports with the same resolved port definition. In an action scope, **Add linear
succession** orders one action before another. Select two sibling actions that keep
the action sequence linear. The **Action Flow** projection shows the resulting order.

## Edit relationship endpoints

Select an editable relationship and choose **Edit endpoints** in Properties. Its
searchable endpoint fields open in the inspector. Pick compatible ends and choose
**Apply endpoints**, or close the draft with **Cancel**. The diagram context menu
also offers **Edit endpoints**, which opens the same editor in Properties. SkyView checks the roles
against the current source revision.
SkyView saves the new connection in each affected saved view and keeps moved labels
relative to the route. Undo and redo restore the source and saved diagrams together.
For a relationship outside the current diagram, select its row in **Grid** and open
Properties there.

If a named saved view needs the new endpoint on its canvas, add the endpoint to that
view, save it, and retry. You can also omit the connector from that view before
retrying. Save or discard any affected diagram draft when prompted.

## Move a part into or out of an owner

Hold **Shift** and drag a named part onto a highlighted sibling part to nest it
in the SysML model. Shift-drag a nested part onto **Move out to…** to lift it
one level. You can also use **Model organization** in the part’s context menu
to choose a destination with the keyboard. Ordinary dragging moves the box on
the canvas.

The move keeps the declaration in its current file. SkyView checks its native
references, updates resolvable references and compatible saved diagrams, and
saves the changes together. Undo and redo restore the source and layouts
together during the current session. If a draft or an incompatible saved
diagram prevents the move, SkyView identifies what needs attention.

## Move an element to another file

Right-click a named part or part definition owned by a package or file root, then choose
**Move to file…**. In Diagram, find it under **Model organization**. The Model tree and
the **Parts** list under a model file in the Project map offer the same command. Focus an
element and press **Shift+F10** to open its context menu with the keyboard.

Choose an existing file and its destination owner, or choose **Create new file** and pick
a folder. Review the suggested file and package names. The project’s shared naming settings apply
to the suggested names. Advisory rules let you edit either name. A blank package name places the
declaration at the new file's model root.
A folder organizes files, while a package or root determines a declaration's qualified name.

Choose **Preview move** to see the new qualified name and affected files and saved views.
Choose **Move and save** to save the source and compatible layouts together. The destination
opens with the moved part selected. Undo and redo restore the full move during the session.
Cancel leaves the project unchanged. Save or discard pending edits before moving, and review
the diagnostic if a collision, unresolved reference or incompatible saved view blocks the move.

## Annotate the model

Open **Annotations** in the Diagram creation palette or an element's context menu. A
named comment can describe a model element and records its target in SysML. Edit its
text in Properties. Use a marker metadata definition and a typed metadata usage when
the annotation represents a machine-readable classification. Use the existing
**Documentation** field for documentation owned by the selected declaration.

Use view notes and boundaries for presentation context. Their text and placement live
in the diagram settings. Native comments and metadata live in the source file.

## Edit element properties

Use **Element properties** to edit the selected element's Type, Multiplicity or
Documentation where available. Saving updates the SysML declaration. For a structural
usage, enter a simple multiplicity such as `1`, `1..3` or `0..*` without brackets. Leave
the field empty to clear the explicit bounds. Use Code to edit symbolic bounds.

Use the diagram toolbar for placement, locks and connector routing. Removing an element
from a saved view changes that view. **Delete from model** opens a preview of the source
change, including owned declarations it would remove. Resolve inbound references and remove
active selections from the listed saved views or layout drafts before confirming. Deleting a
relationship also clears its saved omissions. Undo restores those omissions with the source.
You can also open the preview with **Delete element** in Properties.

To rename a declaration, choose **Rename symbol** beside its name in Properties, use the
element's diagram menu, or open the Code context menu. Enter the new name, select **Preview
changes**, and review the affected files before applying it. For a name with spaces, enter
the quoted SysML name, such as `'Intake controller'`. Save or discard open diagram edits
before applying a project rename. Workbench Undo and Redo replay the source and saved-view
changes together while the file stays open and the project remains compatible with that change.

The **Model** sidebar's element details describe model metadata.
See [type references](#choose-a-sysml-type) for qualified names and suggestions.

## Choose a SysML type

A type refers to a compatible definition, such as `Control::BalanceController` for a
part or `ScalarValues::Real` for an attribute. Use a short name if it resolves in scope.
If names collide, enter the qualified name. A definition's own declaration has no usage Type.

In **Element properties** and editable **Grid** type cells, start typing to filter type
suggestions. Choose a match with the mouse or with the arrow keys and Enter. In Grid,
Enter applies the edit and Escape cancels it. When a name cannot be resolved, check the
declaration, package and imports, then [validate the project](#validate-the-model).

## Review diagram changes

Select **Review diagram changes** in the canvas controls. The review marks added and modified
elements and lists removed declarations. **Saved since review baseline** compares the current
file with the saved version from when it became active. Use **Reset saved review baseline**
to compare against the current saved version instead. Switching between Diagram and Split or
opening another view of the same file preserves that comparison. Opening a different file or
reloading the app establishes a fresh baseline.

In Split, **Unsaved Code changes** compares the editor draft with the latest saved file.
New draft declarations appear in the list until saved. The diagram and ordinary SVG use
the saved model. Layout changes have their own view history.

## Arrange and save views

Use the arrow by **Auto layout** to choose Automatic, a connection direction such as
**Left to right**, a single row or column, or a grid. Auto layout arranges movable boxes in
the current scope or saved view. A locked box keeps its placement. Choose **Auto layout help**
at the bottom of the dropdown to return to this topic.

In an editable saved view, select one model element and drag its right, bottom, or corner
handle to resize it. Press **Esc** during a drag to cancel. Right-click a box and choose
**Layout properties** to enter **X**, **Y**, **Width**, or **Height**. X and Y use the same
canvas coordinates as the saved layout. Unlock the box or its containing group when a lock
prevents the edit. Read-only views allow inspection and export.

Choose **Whole view** in **Layout properties** to set **Canvas width** and **Canvas height**
or use **Fit canvas to contents**. These controls set the saved SVG bounds. **Fit diagram to
window** adjusts the screen zoom. Choose a boundary to set its presentation kind.

In **Layout properties → Compartments**, choose **Automatic**, **Show**, or **Hide** for
documentation, attributes, and ports. **Whole view** sets the defaults. Select a model element
to override a default or choose **Inherit view setting** to restore it. Automatic uses the
space available on the card. If an explicit choice needs more room, enlarge the card or
adjust the selection before saving. A hidden port keeps its connection and is named on
the connector at the card boundary.

Use **Presentation labels** to annotate a card at a position measured from its top-left
corner. Select a connector and open **Layout properties** to add a **Presentation caption**.
The native names and relationship markers remain visible. Imported cylinder and hexagon
outlines show a diagnostic and use the native card outline. Choose **Use native outline**
to clear an imported shape.

Select a connector to adjust permitted route segments or drag its label. **Save views** keeps
layout edits, and yellow dots mark unsaved changes. Save Code edits through the Code toolbar.

Use **View content → Add existing element** to find elements across project files. Select a
typed usage and choose **Browse members** to select a member in that usage's context.
Right-click a contextual member and choose **Show in Code** to open its declaration.

Use **View content → Add existing relationship** to display a native connector, including an
allocation. If a box is missing, **Add endpoints and relationship** places the existing endpoints
and shows their connector in one edit. Right-click a connector and choose **Omit from this view**,
or right-click a box and choose **Remove from this view**. These edits support undo and redo
and leave the SysML and other views intact. Move or remove contained boxes before removing their
container. Choose **Save views** to keep the new selection.

Choose **Action flow** in the diagram picker and select an action scope. Select a step or
succession, then choose **Diagram actions → Show in Code** to open its declaration.
Choose **Create saved view** to arrange or lock the boxes, then **Save views** to keep the
layout. **Diagram actions → Download SVG** exports either the preview or saved view.

## Configure a project

Open **Project actions → Project settings** to inspect the project's standards bundle.
**Build default** follows the installed release. Choose a configured bundle and
**Check and switch** to validate compatibility before changing the project pin.

The standards badge also opens Project settings and shows the active release. Editable
managed projects can change name or workspace here. The selected project bundle affects
library sources and native validation for that project. If the required checker is
unavailable, compare the pinned bundle with the configured bundles before retrying.

## Open a local folder

In **Add project → Local**, enter a display name or leave it blank to use the folder name.
Choose **Browse…** and select an approved location or a recent folder from this browser session.
Click a child to select it. Double-click it or press Enter to browse it. Use the breadcrumbs,
**Parent folder**, or **Server folder path** to navigate inside the approved location.

**Select folder** returns the path to the form. **Cancel** keeps your previous choice.
**Open folder** registers the selected directory on the computer running SkyView. Saves edit
its original files. A read-only mount can be opened for inspection.

- **Native Linux or WSL.** Start the server with `-local-folder-approvals`. In the server terminal,
  run `skyview local-folder authorize -workspace <workspace> -name <id> -directory <path>` and
  then choose **Refresh approved locations** in **Browse folders**. In WSL, use the Linux path
  visible to the service.
- **Containers.** Ask the operator to mount the directory and approve the path inside the container.
- **Hosted SkyView.** Use **Git → Download snapshot** to import from a public repository or
  **Upload** to import a ZIP from your device.

Opening the same model directory reuses its project, name and history. **Project actions →
Unregister folder** removes it from the workspace selector and keeps its files and SkyView
history available for reopening.

## Work with Git

On standalone SkyView, open a checkout with **Add project → Local** in an
[approved local folder](#open-a-local-folder), or choose **Add project → Git** and enter an HTTPS or SSH
repository address. Choose a branch and, if needed, a model directory such as `architecture`, then
select **Clone repository**. For private
repositories, the SkyView server needs a credential helper or SSH agent with permission to access
the repository.

The **Repository** panel shows the source location, branch, status and upstream. Save or
discard workbench drafts first. Use **Git actions** to switch branches, fetch, pull
fast-forward updates, stage model files, commit staged changes or push. A branch without
an upstream can be published to its configured remote. Resolve divergent branches or
conflicts in Git before retrying.

In the same **Git** tab, use **Download snapshot** to import an independent copy of a public GitHub.com
or GitLab.com repository at a branch, tag or commit. Leave the ref blank to use the default branch.
Choose `.` or a relative folder inside the repository. The import records the resolved commit and
has no Git synchronization. Hosted SkyView supports snapshots. A working checkout requires a
standalone session with Git. To review a newer revision, import it separately.
[Read the repository workflow and setup details](https://github.com/Rexus/SkyView/blob/main/docs/projects.md#work-with-a-git-checkout).

## Validate the model

Open the **Validation** checklist in Code or Split. **Check current file** gives fast
feedback on the current draft. **Validate project** checks the project against the
active bundle with the official SysML checker and includes the open draft. Open **Issues**
or a diagnostic marker to inspect the message and jump to a source location. You can also reach this
topic from [Code help](#use-the-code-toolbar).

Use **Requirements** to review coverage and trace relationships. A declared verification
case is a plan. The existence of a case alone does not establish a passing result.

Open **Help → About SkyView** or select the footer version for release identity and any
available validation evidence. **Tested scope passed** opens the official release's standards
report. **Performance baseline** opens the measurements for that release. **Copy diagnostic report**
provides build and checker details for an issue report.
