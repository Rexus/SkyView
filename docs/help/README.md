# SkyView user guide

## Getting started

A SkyView project is a collection of model files. A package groups related ideas in a file.
A part represents something in the system, such as a sensor or controller.

1. Open **Examples → Inspection drone** to look around a finished model, or choose
   **Add project → New project → Blank project** to make your own editable project.
2. Open **Diagram** and select a box. **Properties** shows what it represents. Choose
   **Split** to see how the drawing and SysML text describe the same model.
3. In an editable project, choose **Add model element** to add to the model. Choose
   **New saved view** to arrange a diagram for a particular reader. Saving a view records its
   selection and layout. It does not create new model elements.
4. Save your changes and choose **Project actions → Validate project**. Review any messages
   before sharing the project.

### Practice lessons

Each lesson opens a practice project in a new tab. Start anywhere along the ventilation example.
Use the [guided tour](#use-the-guided-tour) to explore the workbench with a bundled example.

1. [Your first project](#your-first-project) builds a small model and saves its first diagram.
2. [System definition and requirements](#system-definition-and-requirements) adds measurable requirements.
3. [Use cases and system context](#use-cases-and-system-context) identifies who uses the system and what it does for them.
4. [System architecture and satisfaction](#system-architecture-and-satisfaction) assigns responsibilities to parts.
5. [Detailed design and connections](#detailed-design-and-connections) models the fan control wiring.
6. [Verification and traceability](#verification-and-traceability) links a verification case to its requirement.

## Your first project

Room ventilation supplies fresh air to people in a room. Model the fan that moves the air.
The lesson opens in a separate tab with its own blank practice project. You can return to
your original tab at any time.

### Open the practice project

1. Choose **Start blank-project lesson** in the user guide. In the new tab, find the
   **Your first project** panel and choose the blue **Create practice project** button.
2. The **Ventilation practice** project opens with a starter file named `System.sysml`.
   If the file is closed, use **Open lesson model** in the panel. Select **Diagram** at the top
   of the workbench to see the drawing. The `System` package groups the model elements in this file.

### Add the fan

1. Above the drawing, click the cube with a down arrow. This opens **Add model element**.
   Expand **Structure** and choose **Add part**. **Open Add element** in the lesson panel takes
   you straight to the same form.
2. In **Add element**, set **Parent container** to `System`, enter `fan` in **Name**, then
   choose **Create element** at the bottom of the form. A `fan` box appears in the drawing and
   SkyView saves the part to `System.sysml`. Choose **Split** to see both the box and its SysML text.

### Create and save a view

1. Click the **+** beside the **Diagram view** list at the top of the drawing. The button is
   called **New saved view**. In the row that opens, choose `System` in **Model scope**, then click
   **Create view**. A draft view opens with `fan` in it.
2. Choose **Open Diagram settings** in the lesson panel, or open **Diagram actions** (the three dots
   above the drawing) and choose **Layout properties**. In the sidebar, set **Layout target** to
   **Whole view** and replace **View title** with `Room ventilation`.
3. Click the disk icon above the drawing, labeled **Save views**. The unsaved marker disappears
   from the view. Saving the view keeps what appears in the drawing and where it is placed.

### Reopen and check the saved model

1. Choose **Reopen saved view** in the lesson panel. When the tab reloads, **Diagram view** shows
   **Room ventilation** and the `fan` box is still in the drawing.
2. Choose **Validate saved project** in the panel. In the **Validate project** dialog, click
   **Validate** at the bottom. When **Project validation passed** appears, close the dialog.
   The lesson shows **Lesson complete** after checking that the result matches the saved SysML you reopened.

### Pause or finish

Use **Pause lesson** and **Resume lesson** to take a break in the practice tab. You can leave
at any point once your edits are saved.

- After **Lesson complete**, choose the **Next lesson** link to open the next checkpoint in a
  separate practice tab. For example, choose **Next lesson: System definition and requirements**
  after **Your first project**. The completed lesson stays open in its tab.
- Choose **Restart lesson** to open a fresh start in a new tab. Then choose **Create practice project**.
  Your current practice project and any draft stay in their original tab.
- Choose the blue **Close guide** button to keep the practice project open for later.
- Choose the red **Close and remove project** button, then confirm **Remove practice project**.
  The guide closes and the practice project leaves the project list. Its saved files stay on disk.

See [Validate the model](#validate-the-model) if validation reports an error or the project's
standards bundle is unavailable.

## System definition and requirements

`RoomVentilation` is a reusable system definition that owns a fan. The part
`roomVentilation` uses that definition to represent the equipment for the room. Occupants
and the room are outside the equipment boundary. For each requirement, name the system and
the quantity to measure, give a limit with units, and say when or where to check it.

1. Choose **Start requirements lesson** in the user guide and **Create practice project**
   in the new tab. `System.sysml` starts with the ventilation model. You can start here
   without completing [Your first project](#your-first-project).
2. Select **Requirements** at the top, then click the plus icon **Add requirement**
   on the left of the Requirements toolbar. The **Add element** form opens in `System`
   with **Kind** set to **requirement** and **Declaration** set to **Definition**.
3. Enter `MinimumAirflow` in **Name**. In **Documentation**, enter “The ventilation system
   shall supply at least 30 litres of fresh air per second while occupied.” Click **Create
   element** to save it to SysML. This states what to measure and when.
4. Choose **Add requirement** again and enter `MaximumSoundLevel`. Set **Documentation**
   to “The ventilation system shall stay at or below 35 dBA measured one metre away during
   normal operation.” Click **Create element**.
5. Open **Diagram**. Use **New saved view** beside **Diagram view** and choose `System`
   for the **Model scope**. Open **Layout properties**, choose **Whole view**, set **View
   title** to `Ventilation requirements`, and click **Save views**.
6. Click **Reopen saved view** and check that both requirements appear. Choose **Validate
   saved project**, then **Validate** in the dialog. After the check passes, close the
   dialog. This checks the saved SysML. Measuring airflow and sound would require a
   separate verification activity.

See **Pause or finish** in [Your first project](#your-first-project) to restart the lesson,
keep the practice project, or confirm removal from the project list. To model who uses the system,
continue with [Use cases and system context](#use-cases-and-system-context).

## Use cases and system context

A room occupant asks the ventilation system for fresh air. The `requestFreshAir` use case records
this interaction. An actor names the occupant’s role in that use case. The subject identifies the
installation that responds to the request.

### Set the subject and add the actor

1. Choose **Start system context lesson** and then **Create practice project**. Open **Diagram**
   at the top and choose **Open Add element** in the lesson panel. In the `System` parent container,
   choose **use case** for **Kind** and **Usage** for **Declaration**. Enter `requestFreshAir`
   in **Name** and click **Create element**.
2. Right-click the new `requestFreshAir` box and choose **Properties**. Click **Set subject**.
   Enter `installation` in **Subject name (optional)**, select `System::roomVentilation` in
   **System part**, and click **Set subject**.
3. In **Properties**, click **Add actor**. Enter `occupant` in **Actor role name** and select
   `System::Occupant` in **Actor type**. Click **Add actor**. The subject and the actor belong to
   `requestFreshAir` in the saved SysML.

### Save and check the context

1. Use **New saved view** beside **Diagram view** and choose `System` for **Model scope**. Open
   **Diagram actions → Layout properties**, choose **Whole view**, set **View title** to
   `Ventilation system context`, and click **Save views**.
2. Choose **Reopen saved view**. Select `requestFreshAir` to check that `occupant` and
   `installation` are still listed in **Properties**. Open **Validate saved project**, then click
   **Validate**. Close the dialog once **Project validation passed** appears.

See **Pause or finish** in [Your first project](#your-first-project) to restart, keep the project,
or remove it from the list. Continue with [System architecture and satisfaction](#system-architecture-and-satisfaction).

## System architecture and satisfaction

Split the ventilation equipment by responsibility. The fan moves air and the controller
decides when the fan should run. A satisfaction link records which design is intended to
meet a requirement. A passing model check still leaves the airflow measurement to do.

1. Choose **Start architecture lesson** and **Create practice project**. The checkpoint
   includes the ventilation requirements and the use case for requesting fresh air.
2. In **Diagram**, open **Add model element → Structure → Add part**. Choose
   `System::RoomVentilation` as **Parent container**, and create the part usage `controller`
   alongside `fan`.
3. Open **Requirements** and select **Add requirement**. Set **Declaration** to **Usage**,
   **Name** to `airflowTarget`, and **Type** to `MinimumAirflow`. The usage applies the
   reusable requirement to this design.
4. Return to the **System** Model diagram. Right-click `roomVentilation` and choose
   **Relationships → Satisfies requirement…**. Select `airflowTarget` and create the link.
5. Create a saved view in the `System` scope. Set the title to `Ventilation architecture`
   in **Layout properties → Whole view**, and select **Save views**. Use **Reopen saved view**
   to check the link, then **Validate saved project** to check the saved model.

See **Pause or finish** in [Your first project](#your-first-project) to restart, keep the project,
or remove it from the list. Continue with [Detailed design and connections](#detailed-design-and-connections)
to show how the parts connect.

## Detailed design and connections

The controller tells the fan when to run. Add a port to each part to name where the control link
attaches. Both ports use the same `ControlCommandPort` type. Name the connection so you can find it
in the model later.

### Add the control ports

1. Choose **Start detailed design lesson** and then **Create practice project**. The checkpoint
   already contains `controller` and `fan` inside `System::RoomVentilation`.
2. Select **Diagram** at the top and **Model diagram** in **Diagram view**. In the scope picker
   to its right, choose `System::RoomVentilation` to see both parts.
3. Use **Open Add element** in the lesson panel. In the form, check that **Parent container** is
   `System::RoomVentilation::controller`, **Kind** is **port**, and **Declaration** is **Usage**.
   Enter `commandOut` in **Name** and `System::ControlCommandPort` in **Type**. Click
   **Create element** to save the port.
4. Open **Add element** again from the lesson panel. For `System::RoomVentilation::fan`, create the
   port usage `commandIn` with the same type. Check that the diagram shows a port on each part.

### Connect the ports and save the view

1. Right-click the `controller` box and choose **Relationships → Connect ports…**. You can also
   focus the box and press **Shift+F10** to open its menu.
2. In **Add connection**, check that **Container** is `System::RoomVentilation`. Enter `fanCommand`
   in **Name (optional)**, select `controller.commandOut` in **Source feature** and `fan.commandIn`
   in **Target feature**, then click **Create connection**. A line joins the two ports.
3. Click **New saved view** beside **Diagram view**, set **Model scope** to `System::RoomVentilation`,
   and click **Create view**. Open **Diagram actions → Layout properties**, choose **Whole view**
   in **Layout target**, and enter `Fan control wiring` in **View title**. Click **Save views**.
4. Choose **Reopen saved view** in the lesson panel and check that `fanCommand` still joins the two
   ports. Choose **Validate saved project**, then click **Validate**. Close the dialog once
   **Project validation passed** appears.

See **Pause or finish** in [Your first project](#your-first-project) to restart, keep the project,
or remove it from the list. Continue with [Verification and traceability](#verification-and-traceability)
to link a planned check to its requirement.

## Verification and traceability

The ventilation system is expected to meet `airflowTarget`. A verification objective records
which requirement `checkAirflow` will check. Measured airflow provides the evidence for its outcome.

### Check the requirement and link the objective

1. Choose **Start verification lesson** and then **Create practice project**. Open **Diagram** at
   the top and choose **Open Add element** in the lesson panel. In the `System` parent container,
   choose **verification** for **Kind** and **Usage** for **Declaration**. Enter `checkAirflow`
   in **Name** and click **Create element**.
2. Open **Requirements** at the top and find the `airflowTarget` row. If **Planned verification**
   is hidden, enable it from **Columns** in the Requirements toolbar. Check that the row says
   **No linked case**, then choose **Confirm no linked case** in the lesson panel.
3. Return to **Diagram**, right-click the `checkAirflow` box, and choose **Properties**. Click
   **Add verification objective**, select `System::airflowTarget` in **Requirement**, then click
   **Add objective** to save the verification relationship.
4. Open **Requirements** again and check that **Planned verification** now lists `checkAirflow`
   beside `airflowTarget`. Choose **Confirm planned case** in the lesson panel. The link shows
   which case will check the requirement. Measure the airflow to determine the outcome.

### Save and check the trace

1. Return to **Diagram**. Use **New saved view** beside **Diagram view** and choose `System` for
   **Model scope**. Open **Diagram actions → Layout properties**, choose **Whole view**, set **View title** to
   `Airflow verification`, and click **Save views**.
2. Choose **Reopen saved view** and check that `checkAirflow` links to `airflowTarget`. Select the
   case to see its objective in **Properties**. Choose **Validate saved project**, then **Validate**.
   **Project validation passed** confirms that SkyView checked the saved SysML.

See **Pause or finish** in [Your first project](#your-first-project) to restart, keep the project,
or remove it from the list.

## Use the guided tour

Open **Help → Guided tour** to start a tour of the workbench. The switch beside **Guided tour**
controls whether it appears in each new SkyView window. Your account remembers the switch across
sign-ins. Turning it back on starts the tour from the first step.

**Skip** and **Finish** turn off automatic onboarding when the tour opens automatically.
**Close** dismisses the tour in the current window. You can reopen it from Help or this guide
without changing the account switch. The tour uses a read-only example and lets you make an
editable practice copy.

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
its declaration in saved Code. As you edit, Split previews the current Code draft in the
diagram. A saved view keeps its selected elements and layout.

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
Use the Code toolbar’s **Undo** and **Redo** to revise an unsaved draft before choosing **Save**.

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
`controller.command` and `actuator.command`. For a directed relationship or flow,
choose the sender as the source. An ordinary connection links its endpoints without
assigning a flow direction.

### Connect ports

- **Connect ports** preselects the part's owning container and its first available port.
  Drag between existing port handles to identify both ends at once.
- If the picker shows no matches, check that the ports are available in the selected container.
  A port declared by a part's type can appear as a feature of that usage.
- Enter `part.port` for a composed feature path and `Package::Name` for a qualified SysML name.

### Create a relationship

Point to a declaration and drag its link icon at the upper-right edge. The icon stays
in place while it highlights. Drop on a highlighted declaration to choose a relationship
kind available for the pair, or press **Escape** to cancel.

In the keyboard-accessible **Relationships** menu, choose a connection between parts, dependency,
allocation, attribute binding, or satisfaction link. Search for the other end by name or qualified
name and choose it from the picker.

- **Satisfies requirement…** on a part sets that part as the satisfier.
- On a verification case with an existing objective, link the objective to a requirement.

On an action, original requirement or verification case with one explicit objective,
the creation menu can add a sibling declaration and its allocation, derivation or
verification relationship in one undoable edit.

### Choose the ends by relationship type

- **Add typed flow** transfers an item from an output to a compatible input. The picker shows
  each feature's path and payload type. After you choose the source, only inputs that accept
  that payload appear as targets. The arrow runs from sender to receiver.
- **Add message** transfers an item between explicit events on sibling participants. Use
  **Behavior → Add event occurrence** on each part to create the events. Then choose the item
  definition, sender event and receiver event. A saved diagram retains the links to those events.
- **Add requirement derivation** links two requirement usages in the same package. Assign the
  original and derived roles. The diagram follows that direction.
- **Add interface between ports** connects sibling parts through conjugate ports with the same
  resolved port definition.
- **Add linear succession** orders two sibling actions in an action scope. Choose a pair that
  keeps the sequence linear. The **Action Flow** projection shows the resulting order.

### Show the relationship in a saved view

- If both ends are in a compatible view and their group is editable, the new link appears in
  the view's draft. Save the view to keep its presentation.
- When creating a compatible relationship, select **Show missing endpoints in this view** to
  place its ends and connector together.
- Use **Add existing relationship** to display a link already in the model.

## Edit relationship endpoints

Select an editable relationship and choose **Edit endpoints** in Properties or its diagram
context menu. For a relationship outside the current diagram, select its row in **Grid**
and open Properties there.

1. Pick compatible ends in the searchable fields. SkyView checks the roles against the current source revision.
2. Choose **Apply endpoints** to save. Choose **Cancel** to close the draft.

SkyView updates each affected saved view and keeps moved labels relative to the route.
Undo and redo restore the source and saved diagrams together.

### Resolve a blocked edit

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
Documentation where available. Saving updates the SysML declaration. The **Model** sidebar's
element details describe model metadata. See [type references](#choose-a-sysml-type) for
qualified names and suggestions.

### Set multiplicity

For a structural usage, enter simple bounds such as `1`, `1..3` or `0..*` without brackets.
Leave the field empty to clear the explicit bounds. Use Code to edit symbolic bounds.

### Rename a declaration

1. Choose **Rename symbol** beside its name in Properties, from its diagram menu, or from the
   Code context menu.
2. Enter the new name. Quote a name with spaces, for example `'Intake controller'`.
3. Choose **Preview changes** and review the affected files. Save or discard open diagram edits
   before applying the rename.

Workbench Undo and Redo replay source and saved-view changes while the file stays open and
the project remains compatible with the change.

### Remove an element

- Use the diagram toolbar for placement, locks and connector routing. Removing an element from
  a saved view changes that view.
- Choose **Delete from model** in Diagram or **Delete element** in Properties to preview the
  declarations the edit would remove, including owned declarations. Resolve inbound references
  and remove active selections from the listed saved views or layout drafts before confirming.
  Deleting a relationship also clears its saved omissions. Undo restores the omissions with the source.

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
Additions and changes appear on the live diagram when they belong to the current scope or view.
The diagram keeps the last valid preview while you fix errors in the draft. Choose **Save** in
Code to publish the source. Ordinary SVG export uses the saved model, and layout changes have
their own view history.

## Arrange and save views

Use the arrow by **Auto layout** to choose Automatic, a connection direction such as
**Left to right**, a single row or column, or a grid. Auto layout arranges movable boxes in
the current scope or saved view. A locked box keeps its placement. Choose **Auto layout help**
at the bottom of the dropdown to return to this topic.

### Position and resize

- In an editable saved view, select a box and drag its right, bottom, or corner handle to resize it.
  Press **Esc** during a drag to cancel. Right-click the box and choose **Layout properties** to set
  **X**, **Y**, **Width**, or **Height**. X and Y use the saved canvas coordinates. Unlock the box or
  its containing group if needed. Read-only views allow inspection and export.
- Both resize controls leave clearance around displayed inner boxes and their connectors.
  To restore a part's default box size and the layout of its displayed inner boxes, right-click
  the part and choose **Reset layout**. The part stays in place. Use **Undo** to recover the
  previous layout or **Save views** to publish the reset after checking the preview.
- In **Layout properties**, choose **Whole view** to set **Canvas width**, **Canvas height**, or
  **Fit canvas to contents**. These set the saved SVG bounds. Use **Fit diagram to window** to
  adjust screen zoom. Select a boundary to set its presentation kind.
- Select a connector to adjust permitted route segments or drag its label. Use **Save views**
  to keep layout edits. Yellow dots mark unsaved changes. Save Code edits through the Code toolbar.
- To return one manual route to automatic routing in a saved view, right-click the connector and
  choose **Reset connector route**. If both ends are inside a locked group, unlock that group first.
  The reset keeps its native endpoints, including named ports, and preserves box positions and
  other saved routes. Check the preview and use **Undo** or **Redo** if needed, then select **Save views**.

### Set compartments and labels

- In **Layout properties → Compartments**, choose **Automatic**, **Show**, or **Hide** for
  documentation, attributes, and ports. **Whole view** sets the defaults. Select a model element
  to override a default or choose **Inherit view setting** to restore it. Automatic uses the
  available space. If an explicit choice needs more room, enlarge the card or adjust the selection
  before saving. A hidden port keeps its connection and is named on the connector at the card boundary.
- Use **Presentation labels** to annotate a card at a position measured from its top-left corner.
  Open the connector's **Layout properties** to add a **Presentation caption**. Native names and
  relationship markers remain visible.
- Imported cylinder and hexagon outlines show a diagnostic and use the native card outline.
  Choose **Use native outline** to clear an imported shape.

### Choose what appears in the view

- **View content → Add existing element** finds elements across project files. On a typed usage,
  choose **Browse members** to select a member in context. Right-click the member and choose
  **Show in Code** to open its declaration.
- **View content → Add existing relationship** displays a native connector, including an allocation.
  If a box is missing, **Add endpoints and relationship** places the existing ends and connector
  in one edit.
- Right-click a connector and choose **Omit from this view**, or right-click a box and choose
  **Remove from this view**. Move or remove contained boxes before removing their container.
  Undo and redo are available. These edits leave the SysML and other views intact. Choose
  **Save views** to keep the selection.

### Save or export an action flow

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
