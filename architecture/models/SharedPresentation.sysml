package SharedPresentation {
    private import ScalarValues::*;
    doc /* Shared presentation is separate from semantic model ownership. Native views and renderings
        define a language-level extension point; SkyView versioned JSON supplies its own bounded
        geometry, annotation and layout contract. See docs/shared-presentation.md. */
    part def Presentation {
        attribute sourceUnchanged : Boolean;
        attribute identitiesPreserved : Boolean;
        attribute geometryPreserved : Boolean;
        attribute lockedInteriorPreserved : Boolean;
        attribute pinnedPlacementPreserved : Boolean;
        attribute nativeMeaningPreserved : Boolean;
        attribute projectLanguageColoursShared : Boolean;
        attribute actionOrderPreserved : Boolean;
        attribute actionSourceNavigationResolves : Boolean;
    }
    part def ViewEditor {
        doc /* Select native parts/items and relationships across files in the project. Inherited
            occurrences retain their usage context and navigate to their owning declaration.
            Remove a selection or omit a relationship in one view without modifying the model.
            Resize a model card by dragging its handles or entering dimensions. Both paths
            preserve space for displayed descendants, compartments and interior routes.
            Reset a selected part's geometry using the canonical default card sizes and local
            arrangement rules. Keep its anchor, outside placements and native model intact.
            Refuse resets that conflict with locks or require replacing a protected route. Use numeric
            canvas coordinates for cards and groups, and edit SVG canvas bounds and boundary
            classifications without altering semantic ownership. Geometry edits share the
            saved-view validation and undo history. Set compartment visibility for a saved view
            with optional element overrides. Hidden compartments retain their native members and
            connector endpoints. Supplementary labels and captions preserve native identifiers,
            shapes and relationship notation. Review indicators compare semantic source projections
            against a saved review baseline or the current Code draft. Split projects the latest
            usable Code draft into the diagram while retaining authored placements and saved-view
            selections. Invalid or pending drafts retain the last usable drawing and disclose that
            it is out of date. Projection never writes model source or shared view configuration.
            The review display belongs to the browser. Stored view SVG uses persisted inputs.
            Named model comments and their annotated elements retain native identities when
            selected into a saved view. Presentation boundaries and layout notes belong to
            the view. Add annotation boundaries; drag groups,
            choose per-container Flow, Horizontal, Vertical or Grid; pin boxes relative to their
            containing layout, lock interiors; preview and save. Auto layout arranges unlocked
            interiors around pinned siblings before arranging enclosing groups. Independent
            connector attachments reserve separate positions and stay clear of visible port glyphs.
            Conflicts on manual or locked routes are reported in browser previews and SVG exports.
            Preview detours preserve the authored geometry. Moved relationship labels retain
            their placement and a leader shows which connector they identify.
            Inspect the selected file's native model coverage across saved views in the project.
            Resolve each relationship separately from its endpoints and disclose unavailable
            evidence. Use the owning file and view identity to navigate to a matching view.
            Coverage inspection leaves semantic source and shared view geometry unchanged. */
    }
    part def ViewStore {
        doc /* Versioned source-adjacent JSON owns selection, geometry and local arrangement settings.
            Model and view revision checks reject stale saves. Project bundles retain this file. */
    }
    part def Renderer {
        doc /* One renderer serves browser previews, saved views and offline SVG exports
            from the same project snapshot. Native allocations retain their typed relationship
            and contextual endpoints. Inherited connectors and nested dependencies resolve their
            selected occurrences along a native endpoint path. A containing card can summarize
            that path without changing the relationship's identity or direction.
            Annotation frames do not create parts.
            Automatic and saved layouts use the same canvas and project language colours.
            Saved layouts define selected elements, placement, grouping and compartment visibility.
            Colours belong to the project. */
    }
    part editor : ViewEditor;
    part store : ViewStore;
    part renderer : Renderer;
    dependency publish from editor to store;
    dependency preview from editor to renderer;
    dependency reopen from renderer to store;
    requirement preserveMeaning {
        subject presentation : Presentation;
        doc /* SP-01: Presentation editing shall leave SysML source unchanged and retain selected
            native identities, directed relationships and model-backed containment. */
        require constraint { presentation.sourceUnchanged and presentation.identitiesPreserved and presentation.nativeMeaningPreserved }
    }
    requirement portableGeometry {
        subject presentation : Presentation;
        doc /* SP-02: Exporting and reopening the same model/view files with the same renderer version
            shall preserve saved geometry/styles/settings and produce the same SVG bytes. */
        require constraint { presentation.geometryPreserved }
    }
    requirement lockedInteriors {
        subject presentation : Presentation;
        doc /* SP-03: Auto layout shall preserve a pinned box's placement relative to its container
            and arrange movable siblings around it. A boundary with only its interior locked may
            translate as a unit, preserving descendant relative coordinates, dimensions and internal routes. */
        require constraint { presentation.lockedInteriorPreserved and presentation.pinnedPlacementPreserved }
    }
    requirement commonLanguageColours {
        subject presentation : Presentation;
        doc /* SP-04: The same project language colours shall drive automatic views, saved views
            and SVG exports. Saved views shall not override native notation or project colours. */
        require constraint { presentation.projectLanguageColoursShared }
    }
    requirement linearActionOrder {
        subject presentation : Presentation;
        doc /* SP-05: Browser and SVG presentations shall derive the order of supported linear
            actions from resolved native successions. Code navigation shall reach their declarations. */
        require constraint { presentation.actionOrderPreserved and presentation.actionSourceNavigationResolves }
    }
    verification paletteRoundTrip { subject presentation : Presentation; objective { verify commonLanguageColours; } }
    verification roundTrip { subject presentation : Presentation; objective { verify preserveMeaning; verify portableGeometry; } }
    verification lockedGroupLayout { subject presentation : Presentation; objective { verify lockedInteriors; } }
    verification actionFlowRoundTrip { subject presentation : Presentation; objective { verify linearActionOrder; } }
}
