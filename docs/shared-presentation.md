# Custom diagram views and boundary layout

[Model exchange](model-exchange.md) · [Projects](projects.md) · [API](api.md)

Custom views save a diagram's element selection, geometry, nesting and local layout choices beside
its native model. Automatic and saved views use the same interactive canvas and native node
components. One Go drawing engine supplies their individually addressable node/edge glyphs and
the offline CLI SVG export. A saved view is not a separate whole-SVG viewer. Opening a saved view
does not run auto layout; other SkyView instances display its saved geometry.

**Contents:** [Use the controls](#use-the-controls) · [Diagram workspace](#diagram-workspace) ·
[Portable format](#portable-format) ·
[Meaning and presentation](#meaning-and-presentation) · [Verification](#verification)

## Use the controls

1. Open **Diagram** and choose a saved diagram from **Diagram view**, or expand the file in **Projects**
   and open **Views**. Choose **New saved view** (+) to create a view from a native scope or open
   **Diagram actions → Import view file** to load one.
2. Shift-click sibling elements, then choose **Diagram actions → Group selected elements**. The boundary groups
   presentation elements without adding a SysML part. Drag its background to move its contents together.
3. Open **Settings → Layout properties** and select a box or group on the canvas. The panel follows
   the selection. Use **Layout target** to select another box by name or **Whole view** to edit the
   outer arrangement, title and owner folder. Choose **Automatic (compact)**, a flow direction
   (**Top to bottom**, **Bottom to top**, **Left to right**, or **Right to left**), **Single row**,
   **Single column**, or **Grid**. Grid also offers a column count.
   Enter **X** and **Y** in absolute canvas units, or use **Width** and **Height** to resize a box.
   Select one model element and drag its right, bottom, or corner handle for the same size edit.
   **Esc** cancels a drag. Both controls reserve room for displayed descendants, compartments and
   interior connector paths. Compact imported cards can keep their existing clearances.
   Right-click a part and choose **Reset layout** to restore its default card size and arrange the
   displayed boxes inside it. The selected part keeps its position and the surrounding diagram
   keeps its placement. Reset uses the saved arrangement choices and shares the normal Undo and Redo
   history. Unlock the subtree before resetting. If a reset would replace an authored route or needs
   space outside its containing group, SkyView leaves the current layout in place and shows the conflict.
   For a boundary, choose **Group**, **Tier**, **Zone**, or **Network**. Imported classifications
   stay as recorded until explicitly changed. These labels describe presentation only.
   Under **Whole view**, set **Canvas width** and **Canvas height** or choose **Fit canvas to
   contents** to set the SVG bounds around all boxes, routes, and labels. A size that would clip
   content is rejected. **Fit diagram to window** adjusts viewport zoom.
4. Click the top-right padlock on any box to pin or unpin it. The padlock is open when unlocked
   and closed and red when locked. A pinned box's position and size stay fixed relative
   to its containing group or the canvas. Pinned groups also preserve their contents. To preserve
   a group's interior while allowing the group to move as a unit, use **Lock contents** in the panel.
   An inherited lock stays in effect while the containing group is locked. Use **Go to locking group**
   to edit that lock. A child can also have its own placement lock.
5. Use the arrow beside **Auto layout** to choose the whole view's arrangement. The checkmark shows
   the current choice. Click the wand to arrange unlocked boxes around pinned siblings. This starts
   inside each group and then sizes and arranges unlocked containers and outside elements. **Automatic (compact)** groups
   connected elements and folds long chains to favour a square to 4:3 canvas with fewer connector
   crossings and overlaps. A flow direction places connected, unlocked boxes in that reading
   direction. Loops and pinned placements can constrain individual connectors. **Arrange contents**
   applies the selected container's arrangement locally, then fits its ancestors and surrounding
   groups while preserving peers' internal layouts.
6. Drag a box to place it. The canvas expands in any direction. A drop that overlaps another box
   or leaves its containing group returns that box to its previous position. Valid layout edits
   are autosaved to a recoverable draft. Select **Undo** in the diagram toolbar
   or press **Ctrl+Z** (**Cmd+Z** on macOS) to reverse the last layout edit in the open view,
   including Auto layout. **Redo** reapplies the change. Each view keeps its history as you switch
   diagrams or models. A new edit clears the redo steps for that view.
7. **Save views** publishes validated draft edits and sets the reset point. **Reset to last save**
   restores the published layout for the current view. Opening the model again recovers any
   autosave recorded against the current published layout.
   Undo the reset to recover the previous placement and draft. **Diagram actions** offers SVG and view JSON
   downloads. Export the project ZIP to carry the saved geometry to another instance.

While a preview is being checked, the last validated diagram stays visible with an updating message;
saving waits for the current draft to pass. Settings remain reachable through the **Layout target** selector when a draft cannot render. Error messages
identify invalid nesting, overlaps, missing identities or detached routes. A failed preview cannot
replace the saved file. Saving detects changed source and changed existing view revisions.

The **Diagram view** picker begins with **Model diagram** for the automatic layout and lists saved
diagrams beneath it. On first open, a file whose only top-level element is a populated package shows
that package’s contents. **Entire model** shows the package and its immediate contents when it is the
only top-level element. In **Containment**, ownership lines join the package to those elements.
In **Interconnection**, the file overview shows their model relationships. Files with several
top-level elements start with those elements. In **Model diagram**, choose an arrangement from the arrow
beside **Auto layout**, then click the wand to arrange and fit the current scope. SkyView remembers the
applied arrangement for that scope in its model layout metadata and reuses it across projections,
view switches, and project reopening. Your browser remembers your scope selection for each model and
your projection choice for each scope. Links and tabs for a specific scope open that scope. A link with
`?view=` opens the named saved diagram directly.
In **Interconnection**, a resolved satisfaction or verification link can show a requirement
from another project file. Open **Show in Code** on its card to go to the declaration in
that file. Include the same relationship in a saved view to download it as SVG.

Saved wiring follows each connector's endpoint path to the innermost card shown in the view,
even when the saved route was attached to enclosing cards. If the endpoint is omitted, the line
reaches the nearest visible card on that path and identifies any hidden port by name. Editing the
displayed route saves its displayed attachments. An inherited connector follows the selected
usage's own member cards. **Show in Code** opens the shared declaration, and the renderer rejects
endpoints from another usage or an edge in the opposite direction.

Dragging a box records a placement step for that model scope and projection. Use **Undo** or
**Redo** in the diagram toolbar to move the affected boxes back or forward in Diagram or Split.
Placement history lasts for the workbench session and changes are saved as model layout metadata.
The canvas, titled frame, native elements and shared keyword colours apply to both.

### Linear Action flow

Choose **Action flow** in the diagram picker and select an action definition or usage
with a single sequence of named actions. A directed edge comes from a modeled succession.
SkyView shows Start or Done when a succession references that endpoint. The supported
forms include named `succession ... first ... then ...;` and ordered declarations such as
`first start; then action inspect; then done;`.

Select an action or succession and choose **Diagram actions → Show in Code** to reach
its declaration. **Create saved view** opens an editable layout with the existing placement
locks, undo, redo, and save controls. The SVG export uses the same identities and geometry.
When edited source changes the sequence or its identities, reopen **Action flow** to inspect
the current model and create a fresh saved layout.

The view reports ambiguous or missing endpoints, disconnected actions, branches, cycles,
and unsupported control constructs. Graphical edits apply to presentation. Action and
succession authoring, parallel behavior, guarded transitions, nested flows, and simulation
are outside this scope.

## Diagram workspace

Diagram is the initial workspace. The left navigator provides three tabs.

- **Projects** lets you switch, import and export projects and browse model files, views and packages.
- **Model** lets you browse or search the open model and inspect its relationships and imports.
  Drag a part, item, package or requirement onto the canvas. A saved view places it near the
  drop point in open space. **Add selected to view** is the keyboard alternative for saved views.
  The model diagram positions the card in its native scope and shows that scope on drop.
  Choose another model in Projects to browse that file.
- **Settings** has **Language colours** for the project and **Layout properties** for the selected
  box or saved diagram. The diagram toolbar's **Layout properties** command opens the same panel.

Draw a connection from a real port on one part usage to a real port on another usage with the
same native owner. SkyView writes the connection into the SysML file immediately. In a saved view,
choose **Save views** to keep the resulting connector and other placement changes. Unlock a group
before adding an internal connector to its layout.

In **Add connection**, choose a container and focus either endpoint field to see its features.
Type a part name, port name, or path to filter suggestions. Use the arrow keys and Enter to
choose a result, or enter a feature path directly.

Connectors sharing a native port can meet at one junction. The aligned connector stays straight.
Nearby branches fan out at progressively steeper angles as their ports move away from that axis.
Saved diagrams and SVG exports apply this to clear, simple port routes and preserve manually routed
connectors.

Automatic routing prefers short paths with few turns, separate lanes for distinct connections, and
clearance around unrelated parts and along the full route. Parallel connector runs aim for a
14-unit gap when the layout has room. A connector meets its own card or named port perpendicularly.
An ordinary card attachment leaves room for markers on any visible port row. Routes between
stacked cards can approach a named port from either side. A small gap identifies a remaining
crossing without a junction.

Drag a connector label directly to move it. Its offset from the middle of the route follows the
connector when it changes, and a dotted leader shows which connector it belongs to. Drag the label
back to the midpoint to restore automatic placement.

Saved diagrams and SVG exports show the same route and crossing gaps. Clear manual routes and locked
interiors keep their geometry. For automatic routes, the renderer removes unnecessary bends while
keeping clear port attachments, and separates overlapping tracks when an alternative fits.
**Presentation diagnostics** identifies a manual or locked route that passes through a card or
attaches too close to a visible port. The preview uses a clear detour when available and retains
the authored geometry in the saved view. The SVG records the same conflict in its connector description.
The workbench reports connectors with no clear route until there is enough room to draw them.

Choose **Grid** beside **Diagram** to work in the editable model table.

Selecting a native box or connector updates the dedicated **Properties** tab when it is open.
See [element properties](viewer-design.md#visual-direction) for other docking options.
A presentation boundary has layout settings in the left navigator.
**Language colours** in Settings is the sole colour editor. Changes preview across Model diagram and
saved views. **Save colours** applies them to all project diagrams and their exports. The keyword
tint fills compact native cards and colours the header of cards with detail compartments or nested
contents. Detail compartments use theme paper.
Small saved boxes show the detail that fits using the same type sizes as automatic diagrams.
Enlarge a box to show more compartments. Group boundaries have one consistent visual style.

The palette is optional `.skyview.palette.json` at the project root, included in project ZIP exports.
Use CLI `render -palette .skyview.palette.json` for matching offline output. For existing projects
with an undotted palette filename, pass that path instead.

Code and its **Validate project** action remain available. Pan/zoom, minimap and fit controls are shared. The cursor
shows an open hand for panning, move for movable nodes/frames, a closed hand during dragging,
a crosshair for connection handles and a pointer for selectable locked children. Header projection diagnostics are not native validation
results; the footer separately identifies the running official checker release and integrity.

### Open related diagrams

Double-click a part or package to open the diagram for its model identity. SkyView first looks for a
saved view of that element in the current source, then its resolved type or specialization. The view
with the shortest owner path opens as the overview. Choose from the available diagrams if several
views share that level. A part without a saved view opens its automatic model scope.

Single-click a model or diagram to browse it in the italic preview tab. The next single-click reuses
that slot. Double-click a project entry or the preview tab to keep it open. Double-click a part on
the canvas to keep its related diagram open. **Open in new tab** in **Projects** and **Keep open**
on the preview tab also keep tabs open. Editing a preview keeps it open automatically.
**Diagram**, **Split**, and **Code** share the same tabs, and refreshing restores them.
The dot marks unsaved source or layout changes. Switching tabs keeps diagram drafts
while you work, including across source files in the same project. **Save views** saves the layouts for
that source file. **Reset to last save** restores the selected view's reset point. Right-click a tab for **Close**, **Close others**,
and **Close all**. SkyView asks before a close would discard a draft. The diagram picker and project tree
can reopen closed diagrams. Source edits stay open while switching tabs for the same file in Code or Split.

### Drawing and export ownership

The native model is semantic authority; the effective tool view (source plus selected IDs and
presentation configuration) is visual authority. Existing version-1/version-2 selections and coordinates
remain valid. Opening them does not regenerate them from a previously exported SVG. New views use
native compartments by default; compact captions are explicit presentation choices in existing files.

The backend resolves identities once per scene and provides individually editable node/edge drawings.
The browser binds those drawings to the common canvas's native element IDs, handles and parent groups.
It does not reconstruct a model from an SVG or redraw the same symbols using independent templates.
The same canonical drawing produces the full SVG for browser download and the CLI.

**Compartments** in **Layout properties** controls documentation, attributes and ports in a
saved view. **Whole view** sets defaults. A model element may inherit each choice or use
**Automatic**, **Show** or **Hide**. Automatic keeps the size-driven display of legacy views.
Show keeps the compartment visible when its native content exists. If it cannot fit, the
preview explains what needs more room. Increase the card height, widen the card to reduce
wrapping, or make space before any contained cards. Saving waits for valid geometry.
Long entries use the native card's wrapping and ellipsis.
Unlock elements that inherit a default before changing that default.

Each visible port uses its label's row for both connection handles. Card resizing reserves enough
height for every port row unless the port compartment is hidden. In a compact saved layout, give the
card more height or move its children to reveal any rows that could not fit. The existing card
placement is preserved, and a clipped row has no handle until its label fits.

Hidden information remains available in Code and Properties. When a connected port is hidden,
the connector approaches the card boundary and identifies the native port by name. Its
semantic endpoint, direction, relationship and type stay in the model. The same choices apply
to browser diagrams, saved SVGs, and offline renders.

**Presentation labels** are supplementary text inside a model card. Their positions use the
card's top-left corner. The renderer keeps each label within the card and retains the native
name and identifiers. Select a connector to edit its **Presentation caption** in
**Layout properties**. The caption appears with the native relationship name and any hidden-port
endpoint names. It leaves the relationship's direction, line style and marker intact.

The native outline is used when the shape is omitted or set to `rectangle`. Imported
`cylinder` and `hexagon` values produce a field-specific presentation diagnostic. The browser
shows it under **Presentation diagnostics**, and the exported SVG records it in the description.
The imported value remains in the view file until **Use native outline** clears it.

**Download SVG** exports the current validated layout draft, including unsaved colour/position changes.
It stays disabled while the draft is pending or invalid; it never silently downloads older saved geometry.
The offline CLI reads saved view configuration, so save/export that same configuration before comparing
CLI output. Pan and zoom are viewport controls and do not alter exported model coordinates. Handles,
selection outlines and settings buttons are editor controls, not exported model symbols.

## Portable format

Use `.Model.views.json` beside `Model.sysml`, including inside project subdirectories. Autosave drafts
live in the project's hidden `.skyview/view-drafts/` directory and stay local to the workspace.
Version 1 supports flat selections. Version 2 adds nested placement and arrangement with
`presentation: true`. Both versions render through the same native drawing primitives.

| Field | Meaning |
| --- | --- |
| `id`, `title`, `owner`, `subject` | Stable view identity, display name, owner folder and native subject selector |
| `nodes[].element`, `edges[].element` | Unique native short name or qualified name; no duplicated semantic elements |
| `nodes[].parent` | Native container selector or annotation ID; native nesting must agree with model ownership |
| `omittedEdges` | View-local records of deliberately hidden relationships, including any previous route and label placement |
| `boundaries[]` | Annotation `id`, `label`, optional `kind` (`tier`, `zone`, `network`, `group`), geometry and parent |
| `origin`, `width`, `height` | View extent. The optional `origin` coordinate pair defaults to `[0, 0]`. |
| `nodes[].x`, `nodes[].y` and boundary coordinates | Absolute positions, including nested members. Positions may be negative. |
| `layout` | Local `pattern`, `direction`, `columns`, `gap`, `padding`, `locked`, and `positionLocked`. Flow with an omitted direction is compact. Explicit flow directions are `TB`, `BT`, `LR`, and `RL`. |
| `styles` | File-level named palettes with six-digit hex `fill`, `stroke`, `color` and optional numeric `dash` |
| `nodes[].style`, `boundaries[].style` | Reference to one named palette |
| `compartments`, `nodes[].compartments` | Optional `documentation`, `attributes`, and `ports` visibility with `auto`, `show`, and `hide`. An omitted node choice inherits the view. An omitted view choice is automatic. |
| `nodes[].detail` | Preserved legacy Boolean. Existing files use automatic, size-driven presentation for compartments without an explicit setting. |
| `nodes[].shape` | Native outline for omitted or `rectangle`. Imported `cylinder` and `hexagon` values are preserved and reported as unsupported. |
| `nodes[].labels` | Supplementary text with box-relative `x`, `y`, `text`, and optional font `size` (defaults to 12) |
| `edges[].from`, `to`, `points`, `label` | Verified native endpoints, orthogonal route, location of the native relationship label |
| `edges[].labelMoved` | Keeps an explicitly moved label at its offset from the route midpoint and draws its leader in the canvas and SVG |
| `edges[].caption` | Supplementary text displayed alongside the native relationship label |

The view-content picker writes file-qualified identities when selecting across a project.
For example, `file:model%2FSubsystem.sysml#Subsystem::box` identifies the declaration in
`model/Subsystem.sysml`. The picker records the usage path for an inherited occurrence, so
two occurrences can share a declaration and still appear as separate boxes. Saved allocation
edges bind to those exact endpoints.

For example, a boundary with `"layout": {"pattern": "grid", "columns": 2, "locked": false}` arranges
its immediate members in two columns. Nested members use their own settings. `locked: true` makes
the group's current internal geometry authoritative until unlocked. `positionLocked: true` pins a
box relative to its parent and freezes its interior. A pattern change takes effect when you arrange the view.

A model can define up to 100 views. Each view can contain up to 200 native nodes, 100 annotations
and 500 edges. Canvas coordinates must be finite. Saved presentation views support parts, packages,
items and requirements, with binary dependencies, connections, projected flows and allocations.
Endpoints must match the source model.
Port paths resolve to selected top-level usages; independent port symbols are not rendered here.
Use-case/actor, action, sequence and verification notation remain outside this renderer's coverage.

The CLI `render -check` checks saved output without writing. Layout calculation currently runs in
the workbench; CLI and CI render the settled geometry without a browser or layout dependency.
Old `styles`, node shapes, captions and detail flags remain readable for file compatibility. They
do not replace native notation. Changing model meaning requires a source edit and native validation.

## Meaning and presentation

SysML v2 defines view usages and renderings, including graphical renderings [1]. Its graphical
rendering library does not define these concrete coordinates, boundary grouping or local lock/grid
controls. This JSON is SkyView's versioned presentation format, not standard SysML interchange.
Future native rendering support can map it explicitly; it must preserve source identity and meaning.

Tier and network-zone boxes are annotations unless the native model actually defines a corresponding
element. Their membership does not invent composition or deployment. Actual native nesting is
checked even when annotation boxes sit between a parent and child. The project palette is a presentation resource, separate from native model components.

## Verification

[SharedPresentation.sysml](../architecture/models/SharedPresentation.sysml) owns SP-01 (source and
identity preservation), SP-02 (portable rendering) and SP-03 (container-relative pins and locked interiors) and SP-04 (shared language colours).

| Obligation | Executable checks |
| --- | --- |
| Canonical glyph/export and native-compartment parity | `TestInteractiveSceneAndExportShareDrawing`, `TestDetailedNativeNodeIsSharedWithSavedView` |
| Shared canvas geometry and semantic connection path | `web/tests/diagramScene.test.mjs` |
| Source, identity and meaning | `TestPresentationRejectsFalseMeaningAndInvalidGeometry`, `TestNativeFlowAndRedefinedMemberProjection`, `TestSharedPreviewPublicationAndConflicts` |
| Saved rendering and settings | `TestSavedViewGeometryRoundTrip`, `TestSavedCompartmentsRoundTrip`, `TestSavedPresentationMetadataRoundTrip`, browser saved-view journeys |
| Recursive layout and locks | `web/tests/sharedLayout.test.mjs` |
| Shared palette, isolation and export parity | `TestProjectColoursReachAutomaticSavedAndOfflineRenderers`, `TestProjectPaletteIsolatedFromSiblingProjects` |
| Settings, delayed previews, save/reopen and conflicts | `web/tests/sharedPresentation.test.mjs` |
| Diagram modes, draft protection, native reuse and palette persistence | `web/tests/diagramWorkspace.test.mjs` |
| Project-file navigation and resolved relationship direction | `web/tests/workbenchSidebar.test.mjs` |

The native model passes the pinned official checker. Application tests establish bounded presentation
behavior, not full SysML graphical conformance. Project-specific SVG migration and acceptance evidence
belong to their owning project.

## References

1. OMG, [SysML 2.0 Language Specification](https://www.omg.org/spec/SysML/2.0/Language/PDF),
   §7.15 (allocations), §7.26.1 (views and renderings), §9.2.19.2.5 (`GraphicalRendering`).
