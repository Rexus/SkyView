# SkyView design language

[Back to SkyView](../README.md) · [Standards](standards.md) · [Custom diagram views](shared-presentation.md)

SkyView is a diagram-first SysML v2 workbench. Its design makes model structure, relationships,
and requirements easy to read and edit. The same model identity follows the user between diagrams,
tables, the inspector, and code.

## Contents

- [Visual direction](#visual-direction)
- [Workbench interactions](#workbench-interactions)
- [Sequence diagrams](#sequence-diagrams)
- [Behavior targets](#behavior-targets)
- [Model view coverage](#model-view-coverage)
- [Review requirements](#review-requirements)
- [Acceptance journeys](#acceptance-journeys)
- [References](#references)

## Visual direction

SkyView's own identity uses a cyan hexagon around three model nodes. Use fine, right-angled
connectors that reflect the workbench's diagram routing, rather than heavy diagonal strokes.
The original [logo asset](../web/public/skyview.svg) is shared by the README, app header,
loading and empty-workspace states, About dialog and browser icon. The header uses
the compact label **SysML v2 design tool**. The welcome and About areas show the
full product description below; `BrandMark.tsx` owns the shared in-app wording and logo component.
Its sky-blue field, pale cyan and white nodes, and fine white connectors keep the mark clear at
header size in both themes. Use the same asset and palette in both modes; surrounding text follows
the selected theme. Preserve its proportions, with no additional tile, shadow or gradient behind it.
The opening description is **An open-source graphical design tool for SysML v2**, supported by
**Create, visualize, edit and validate system models in your browser.** Describe SkyView as a tool
for working graphically on native SysML v2 models. Diagrams, requirements tables and source editing
operate on the same model; native source owns meaning while saved views own selection and layout.
Keep the wording formal, focused on that purpose and within the documented language-support limits.
Brand colours identify SkyView, while the project keyword palette continues to own model colours.

**Graphite Paper** gives SkyView a drafting-table appearance: neutral surfaces, compact controls
and restrained blue/cyan accents that belong with its name and emblem. Light mode uses a light top
bar, a warm off-white canvas lighter than the surrounding panels, white detail compartments and a white
code editing surface. Dark mode uses neutral graphite panels and a charcoal canvas, with lighter grey
detail compartments.
Blue/cyan identifies links, actions, selection and focus. Keyword colours distinguish model
elements in both themes.
The app-version control uses compact status tags: green **Official** for a verified stable release,
blue **Preview** for a verified prerelease, and red **Unofficial** for local or test builds. Pair each
label with its semantic foreground and soft surface; colour alone must not convey release status.
About centres the app identity, version and project links above the technical details. Contributors
and standards details share the same surface and sit side by side when there is room.

The shared controls use 3px corners, navigation uses 8px outer padding, and the diagram has a 40px
square grid with low-contrast lines. Dark diagrams pair a charcoal canvas with neutral light-gray compartments.
The project keyword palette supplies the same colours in light and dark themes.
Fine orthogonal connectors use dark grey in light mode and light grey on charcoal.
Light-mode scope frames use a stronger graphite outline with a closed caption border. Warning
indicators use saturated amber, paired with darker amber text for readable counts and labels.
Bright yellow dots mark unsaved files, diagrams, and settings in both themes. The Code gutter uses
green for added lines, blue for modified lines, and red for the location of deleted lines.

Grid and Requirements use workbench sans-serif typography, aligned columns and subtle horizontal
row separators. Requirement prose uses high-contrast neutral ink; names and references use blue.
Text, links and status colours have paired surfaces in both themes. Filled buttons
retain contrasting text on hover and press. Selected navigation, tools, rows and diagram elements
have distinct hover feedback while preserving their selection marker.

[`web/src/theme.css`](../web/src/theme.css) owns workbench colours; the existing stylesheets own
controls and layout. [`internal/views/diagram.css`](../internal/views/diagram.css) owns shared canvas,
paper, ink and connector tokens. The server supplies those same tokens to the app and embeds them
in SVG exports. Automatic and saved views use the same native glyphs. Browser SVG downloads select
the current workbench theme without changing drawing geometry or project colours; CLI and direct
API exports default to light. Theme preferences remain browser-local, separate from portable view JSON.

## Workbench interactions

Keep project identity visible and use a compact navigator and properties panel to give the canvas room.
Use model-kind labels, visible selection and focus, and consistent role colours.
Diagram opens first and remains the main work area. Choose the automatic layout or a saved view
from one **Diagram view** picker. Both use the same glyphs, project language colours and compact
viewport controls for selecting, panning, zooming and fitting. **Escape** cancels an unfinished drag
or connection, returns from Pan to Select, or clears the selection. Model diagrams arrange and fit
when opened or when the scope or projection changes. Dragging stores manual positions for that
scope and projection. Use **… → Restore saved positions** to revisit them. Saved views open
with their saved geometry. **Auto layout** fits the arranged diagram to the available canvas.
Drag a box near another box's edge or centre to align it. Matching gaps display paired spacing
guides. Hold **Alt** while dragging to place a box freely.
Automatic routing takes a clear straight path between facing sides, centred on the narrower
face when it fits. Select a connector and drag its square handle between the boxes to move both
attachments onto a straight path. Hold **Alt** to adjust only that segment. Arrow keys on the
square handle make smaller adjustments. Drag a round handle to move one attachment. The arrow
keys on a round handle select a side. Attachments and segments snap to nearby alignments with a
guide. Hold **Alt** for free placement. Separate relationships leave space between arrowheads.
Connections attached to a named port keep that port.
With a connector selected, drag its label or focus the label and use the arrow keys. A dotted
leader ties a moved label to its connector. Model diagrams remember label positions by scope and
projection. In saved views, **Save views** also saves the label position and its leader appears in
the SVG export.
Model diagrams store the manual route with their positions. Choose **… → Restore saved positions
and routes** to reuse that layout. In an editable saved view, **Reset connector route** clears
one manual override and returns the connector to automatic routing with its native endpoints.
Locked interiors block a reset. The edit keeps node positions, other saved routes, and the selected
connector’s caption and label offset. It participates in layout undo and redo. Use **Save views**
to publish the draft.
A thin titled frame follows the
canvas and identifies the displayed scope. Presentation boundaries inside the frame group selected
elements. The left navigator puts **Projects**, **Model** and, by default, **Properties**
before **Settings**. Select an entry in **Model** to highlight it and see its read-only metadata below
the tree. The panel shows the element kind, owner, type and source location when available.
Open **Properties** to edit the selected element's name, documentation and other supported fields.
Its top toolbar groups **Undo**, **Redo**, **Save**, and **Show in Code**. Undo and redo follow the
order of draft edits across fields, including Markdown while Preview is open. **Save** writes the
draft to the SysML source. Use the workbench's model history for saved edits. **Delete element**
is in the lower-right corner of Properties. Use **Properties
position** to move it to the right, below the workbench, or into a floating panel. SkyView remembers
the position. The **Element properties** list icon in the active work area's toolbar opens the inspector
in its chosen dock. In **Split**, use the icon in the diagram toolbar.
Closing Properties keeps the selection, and clicking the empty canvas clears it. Put actions beside
the selector they affect.
**Type** on a usage takes a reference to a definition or data type. Type a name to filter suggestions
from the current model, indexed scope and, for attributes, the installed ScalarValues library.
Use the arrow keys and **Enter** to insert a qualified reference, or enter a reference directly.
Use **Validate project** to check kind compatibility and resolve references against the project's bundle.
Use **+** to add an item and **…** for settings
and other actions. Reuse the same button, menu, tooltip and dialog behavior wherever these controls
appear. Keep general **Help** at the right end of its toolbar or header. When the header has a
**Close** button, put **Help** immediately before it and leave **Close** rightmost. When a toolbar
ends with an overflow menu, put **Help** immediately before **…**. Keep the same order for keyboard
navigation and group these controls even when the toolbar wraps. Keep field help beside its field.
Use icon buttons with tooltips for common actions in compact toolbars, including **Save**,
**Undo**, **Redo**, and **Show in Code**. Keep visible labels for filters, settings with counts,
and dialog confirmations. The sidebar toggle sits where the navigator meets the view toolbar.
When the sidebar is hidden, use the same button at the left edge of the view. **Ctrl+B** (**Cmd+B** on macOS) also
toggles it, and SkyView remembers your choice. The sidebar slides in and out and respects the
browser’s reduced-motion setting. The diagram toolbar groups **Undo**, **Redo**,
**Save views** for saved views, and **Auto layout** beside the selector. The Auto layout button gives a brief
description on hover or focus, and its dropdown opens the detailed guide. **Diagram help** sits
beside **…**, where you can find **Layout properties**. The **Overview map** starts visible and
remembers your choice for the browser tab session. Expand a file in the project map
to find its packages and views. Open a package diagram by selecting its name and use the chevron
beside it to browse nested packages. **Diagram**, **Split** and **Code** sit together in that order,
followed by **Grid** and **Requirements**. Refresh restores the active mode and open tabs in the
same browser tab. [Model tab behavior](shared-presentation.md#open-related-diagrams)

The **Model** tab follows source ownership. Use **+** to create an element in the SysML file, or
drag an existing element onto the diagram. Icons beside names distinguish model kinds in the tree
and search results. A folder marks a package, a cube marks a part usage, stacked cubes mark a part
definition, and a clipboard marks a requirement. Dependencies, connections, and flows use distinct
symbols in the tree and the **Relationships and imports** section. The keyword gives the exact kind.
A separate check at the end of a row marks a card, port, or connector shown in the current diagram.
A branch icon marks collapsed rows with elements shown in the diagram. Expand those rows to find them.
**Grid** is the model-wide table for comparing and editing names, types, values, and documentation.
Its edit history and creation actions are on the left, with search, kind filter, and row count on the right.
**Requirements** puts edit history, **Add requirement**, and the selected row’s actions on the left,
with CSV export on the right. Table filters occupy their own row. Coverage counts sit below the table.

**Split** puts the code editor and the selected diagram side by side. **Unfold all** and **Fold all**
sit directly above the line-number gutter. The boundary between those controls and **Undo**, **Redo**,
**Revert**, and **Save** follows the gutter’s right edge. The sync status and line count sit on the right.
The **Validation** menu opens below its icon and stays inside the Code pane, including in **Split**.
The Code controls, line count and **History** share a vertical centerline. **History** sits next to
**Code help** at the right edge of the toolbar. The file name appears in
the model tab, with the declaration path in a breadcrumb row above the code. **Revert**, **Save**,
and **History** use icons with tooltips at every width.
With an element selected in the diagram, **Code** and **Split** scroll to its declaration in the
saved model and shade its lines as a block.
Moving the caret follows the enclosing element. Use the arrows beside the line numbers to fold
and expand individual blocks.
The editor also provides an 80-column ruler and a clickable diagnostic overview beside the scrollbar.
**Search** expands left from its compact header control over a blurred workbench. Long results wrap
within the dropdown, which scrolls vertically. Click outside or press **Escape** to collapse Search
back into the header. Suggested commands and keyboard hints give way to matching commands and model
elements as you type.
**Issues** lists the active model's diagnostics. Select an
issue to open its line in Code. **Notices** links to the installed version's release notes or,
for a development build, the release history. Future administrator announcements about
maintenance or downtime belong to hosted multi-user deployments.

Use **Documentation → Code** in Properties or requirement details to edit Markdown. The editor expands
as you type and scrolls once it reaches the available height. **Undo** and **Redo** also work while
viewing the rendered draft. **Preview** highlights fenced code when you specify a supported language,
such as `sysml`, `kerml`, `bash` or `json`. **Save** writes the Markdown to native SysML documentation.
In Element Properties, **Revert** restores every editable field to its last saved value. **Undo**
recovers the draft you reverted.


**Settings → Language colours** lists SkyView's supported projected keywords as editable swatches.
Defaults use muted blue-grey for structure, rose for behaviour, cyan for ports and items,
lavender for requirements and constraints, and green or teal for attributes and analyses.
The swatch tints a compact card or the header of a detailed card. Detail compartments use
theme paper and their own text colour. Colour previews keep the diagram's current pan and zoom.
**Custom** marks colours that differ from their defaults. Use the reset button beside a swatch to
restore only that colour, or **Reset all** to restore the whole palette. **Save colours** applies
the swatches to the project. **Revert** restores its saved colours.
The project palette applies to every model and both diagram modes. Custom views select, place and
group native elements. Both modes share cards, relationship lines and labels, toolbar styling and zoom limits.
Fit-to-view can produce different zoom levels when model extents differ.
Imported legacy appearance fields are accepted as compatibility data and have no drawing effect.

Keep source navigation close to the selected element. Labels and line styles carry meaning alongside
colour. Use SkyView's shared controls, icons and renderer to preserve identity across modes and exports.

## Sequence diagrams

Use the same titled canvas and viewport controls. Draw a labeled occurrence frame for the scenario,
participant heads across the top, dotted lifelines below, and horizontal message arrows with labels
close to their lines. Participant heads use the project keyword palette. Reserve actor symbols for
participants explicitly modeled as actors. Derive message endpoints and temporal order from native
SysML occurrences, messages and successions. When ordering is partial, the diagram must preserve
that distinction. Sequence rendering remains planned.

## Behavior targets

| Capability | SkyView design rule | Current coverage |
| --- | --- | --- |
| Tree and nested presentation | Connected navigation and scoped views of the same model identities | Partial: tree, containment and custom diagram views exist |
| Load one element, children or descendants; remove only from view | Explicit, portable selections; separate hide from semantic deletion | The Model tab can add existing parts/items/packages to custom views; full contextual expansion remains planned |
| Hierarchical/orthogonal, incremental layout | Keep Auto layout; preserve saved geometry and intentional grouping | Shared layout compares layered and folded arrangements. Model diagrams reserve space for labels, and fit includes connectors and labels. |
| Ports, crossing cues and readable multi-ended relationships | Correct endpoints and relationship meaning before routing decoration | Model diagrams separate independent attachments and fan out connections sharing a native port. A small gap marks a clear crossing without a junction. N-ary relationship diagrams remain planned. |
| Sequence view with lifelines, events and messages | Derive diagrams from native occurrences and messages | Native behavior is partly projected; interactive sequence rendering remains planned |
| Consistent keyword coloring | Shared notation/palette with deliberate project overrides | Project language colours feed both diagram modes and SVG export. Settings is the only colour editor. |

Store saved geometry beside its model and share keyword colours through the project palette.

## Model view coverage

Start at System Overall and follow the same native element identities into focused subsystem views.
Use Logical design for responsibilities and interactions, and Solution design for selected elements and
connections. These labels describe engineering concerns. The SysML StandardViewDefinitions library
specifies General, Interconnection, ActionFlow, StateTransition, Sequence, Geometry, Grid and Browser
views and what each may contain. [1]

| View or workflow | Current coverage |
| --- | --- |
| Automatic and saved structural diagrams | Plain connections, directed flows, dashed dependencies and owner-side containment have distinct notation. Saved routes meet visible native ports. A connector to a port inside a collapsed card includes the native path. Reference usage labels preserve `ref`. |
| Saved view navigation | Shared SysML identities, view-local positions and annotation boundaries. Double-click follows a part into its saved overview or automatic scope in a tab. Project entries can open tabs from their context menu. Native `view`, `expose`, and viewpoint conditions remain open. |
| View coverage | From Model diagram, check the current file against the project's saved views. Filtering and gap highlighting are temporary. Relationship coverage comes from the resolved relationship selection, and partial evidence stays visible. See [the workbench guide](help/README.md#use-the-diagram-toolbar). |
| Requirements | The table shows authored IDs, projected constraints and assumptions, documentation, explicit satisfaction assertions, and planned verification. It reports separate coverage for declared dependencies and owned subrequirements. Native refinement, cross-file targets, and execution evidence have incomplete coverage. |
| Linear Action flow | The projection reads supported named and shorthand successions, shows the resulting linear sequence, locates declarations in Code, and supports presentation edits, saved layouts and SVG export. See [the supported syntax and limits](shared-presentation.md#linear-action-flow). |
| Other behavior and allocation | Decisions, parallel behavior, loops, dedicated sequence, state, use-case and allocation views remain open. The drone sequence preview covers its selected scenario outside the workbench. |
| Multi-file projects | The native checker loads the whole project. The workbench shows the active file and resolves supported references across project files, including [qualified inherited dependency endpoints](model-exchange.md#exchange-source). Native references outside the projection's supported subset can still be unresolved in a diagram. |

An isolated two-file model passed the pinned native checker while the projection missed a cross-file
verification reference, an implicit satisfier, and a message without an explicit payload.
The official View, State, Use Case and Verification examples exercise additional known
projection gaps. Keep their source intact when filling these gaps. [1–2]

## Review requirements

Open **Requirements** for the current model file. Use the quick filter to search titles, IDs, text,
subjects, and linked cases. **All coverage** can narrow the table to missing IDs, projected
constraints, satisfaction assertions, or verification plans. Review flags describe the data available
from the model. An authored requirement can also use informal documentation. [1]

Sort by clicking a column heading. Hold Shift or use **Sort** to add a second key. Turn on **Column
filters** to search individual fields. Use **Columns** to show the subject, owner, assumptions,
satisfaction assertions, kind, or qualified name. Drag a header grip to move a column or drag its
right edge to resize it. The focused grip and resize handle also accept the left and right arrow keys.
**Export CSV** writes the filtered rows in the displayed sort and column order, including full cell text.

Select a row to enable **Details**, **Show in Code**, and **Add satisfaction link** in the top toolbar.
**Details** shows the linked elements and lets you edit Markdown documentation. Under **Constraints**,
**Preview** shows language-tagged prose and **Code** shows the authored representation. Formal
expressions stay in code. The separate **Documentation** control edits the requirement's Markdown.
Changing either view leaves the model and its satisfaction status intact. The footer counts
the displayed rows by satisfaction status. Green means a positive model assertion is recorded,
amber means the assertion is missing, mixed, or unresolved, and red means a negative assertion is
recorded. Definitions appear separately. **Planned verification** links to cases and objectives.
Use execution evidence to establish real-world verification outcomes. [1]

**Dependencies** counts the requirements named by outgoing dependency links. **Subrequirements**
counts authored, nested requirement usages. Each column reports its own assertion coverage, with
individual statuses in **Details**. Cross-file targets can show as unresolved in the current file.
The rollups summarize modeled coverage and leave the parent requirement’s own status independent. [1,3]

## Acceptance journeys

Use the inspection drone to move between structure, requirements, source and a future mission sequence
without changing model meaning. Use the inverted pendulum to follow sensing, controller and actuator
connections while preserving the cart/rail boundary and signal directions. Use a disposable model
with nested boundaries to exercise dense diagrams and stable saved layouts.

Check Graphite Paper with populated automatic and saved diagrams, Grid, Requirements, Code, menus
and properties in both themes. Exercise a selected item's hover, filled-button hover/press/disabled
states and keyboard focus. `web/tests/theme.test.mjs` checks action and table contrast and preserves
the drawing when selecting an SVG download theme. `internal/views/theme_test.go` checks theme-aware
native paper and explicit dark/light project overrides through automatic and saved drawing paths;
the existing scene and project-palette tests check export parity and source preservation.

For every delivered interaction, check keyboard access, readable labels, correct model selection,
project export/reimport and the corresponding offline shared rendering. Removing an element from a
view must leave its source bytes intact. Diagram frames are presentation annotations unless an actual
model element owns the represented boundary. A dependency is not automatically a signal flow.

## References

1. OMG, [SysML 2.0 Part 1](https://www.omg.org/spec/SysML/2.0/Language/PDF), §7.21, §7.26, §8.2.3 and §9.2.20.
2. Systems Modeling Community, [official 2026-04 examples](https://github.com/Systems-Modeling/SysML-v2-Release/tree/2026-04/sysml/src/examples).
3. OMG, [KerML 1.0](https://www.omg.org/spec/KerML/1.0/PDF), §8.3.2.2.
