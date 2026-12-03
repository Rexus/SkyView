# SkyView user guide

## Open a project

Choose a workspace in the header and a project in **Projects**. Start in **Examples** to
explore a bundled model. Use **Project actions → Duplicate project** to make an editable copy.
Import a ZIP archive or open a project configured by your deployment from the same panel.

## Work with a model

Use **Diagram** for the model and saved views, **Code** for SysML source, or **Split** for both.
Select a diagram element to locate its declaration in Code. Use the context menu on a symbol to
jump to its definition or find references. **Model** lists elements that can be added to a view.

In **Grid**, select an editable **Type / link** cell and start typing to filter type suggestions.
Choose a match with the mouse or arrow keys and Enter. Press Enter to save a typed reference or
Escape to cancel the edit.

In an editable project, right-click open space in a diagram to add a part, a part
definition, or both. Drag the **Add or drag a part** control onto the canvas to
create a part at that position. Right-click a part definition to create a usage of
that type, or a part to add a child part or port. Use **Connect ports** or drag
between port handles on sibling parts.

A part with an empty Type uses the standard SysML base type. Choose **Definition**
to author a reusable part type, or **Part and new definition** to author both in
one edit. Generated names use the first available number in the native owning
scope, including elements hidden in the current diagram. Code declaration
snippets use the same naming rules. For example, type `part def`, select the
declaration snippet, and press Tab to complete its name.

Use **Auto layout** to arrange movable boxes and choose a direction from its arrow menu.
Select a connector to adjust its permitted segments and label. Toggle a box’s lock to pin it.
A saved view records diagram placement. Save Code and view changes using their own toolbars.
Yellow dots mark areas with unsaved edits.

## Review the build and diagnostics

Open **Issues** to review model findings. The **Requirements** view shows requirement coverage.
Select the standards badge at the bottom left to inspect the active bundle and native checker in
**Project settings**. Hover over the badge for the version and release status.

If a file you have open in **Code** changes on disk, select **Reload file** to read the new version.
SkyView keeps any unsaved edits open. Copy edits you want to keep before reverting and reloading.

Open **Help → About SkyView** or select the footer version to view release identity, runtime
details and any available validation evidence. **Copy diagnostic report** provides those details
for an issue report.
