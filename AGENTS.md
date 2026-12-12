# SkyView contributor and agent guide

SkyView is an open-source, diagram-first workbench for creating, editing, and validating native
SysML v2 models. Use this guide to find the owning component and the checks for a change.

## Start here

- Use a branch based on upstream `main` and open a pull request against it. Follow the
  [contributor workflow](CONTRIBUTING.md#branch-and-pull-request-workflow) for fork and collaborator branches.
- Use the [repository map](docs/repository-layout.md) to find source, tests, deployment files, and
  generated assets. The [architecture](architecture/README.md) describes subsystem boundaries.
- Update the affected documentation alongside the change. Put setup and release instructions in
  the [deployment guides](deployment/README.md) and [maintainer guide](docs/maintainer-releases.md).

## Issue lifecycle

- Use native GitHub issues and release milestones to plan and track work. For navigation see
  [the contributor guide](CONTRIBUTING.md#track-bugs-and-ideas).
- Before starting an issue, confirm its acceptance criteria and dependencies fit the branch.
  Define a smaller, independently verifiable issue before starting if the broader work needs
  more than one PR.
- Before making the first implementation change, set the issue's native GitHub status to
  **In progress**. Verify the status on GitHub.
- Finish and verify every issue in the PR for the branch that takes it on, including issues
  opened to track work on that branch. Keep the PR open until every in-scope issue meets all
  of its acceptance criteria and the PR records the verification.
- Once the completed fix is pushed to the remote branch, set the issue to **In review**.
  Verify the status after the push even if the PR has yet to open. Link the issue to its PR
  when available.
- If the GitHub client only exposes the open or closed state, update the native `status` with
  `PATCH /repos/{owner}/{repo}/issues/{issue_number}` and verify `status.name` on a fresh issue read.
- Use `Closes #123` in the PR description for each completed issue taken on by the branch.
  Reserve `Refs #123` for related issues outside the branch's implementation scope.
- After the verified fix merges into `main`, check that GitHub shows the issue as **Done**.
  Close it as completed if the merge missed the closing link.

## Model and standards

- Native `.sysml` and `.kerml` files own model meaning. Saved views own element selection,
  placement, and presentation grouping. Hiding an element in a view preserves the model source.
- Update the [canonical architecture project](architecture/README.md) in the same PR when a
  change affects a modeled responsibility, interface, data flow, deployment boundary, or verification
  obligation. Review the affected model elements and their evidence against the implementation.
- Use the [published OMG specifications and pinned release](docs/standards.md#authority-and-baseline)
  for language meaning, standard libraries, and examples. Preserve valid source through projection
  gaps and keep projection diagnostics separate from native validation.
- The [standards bundle lock](internal/standards/release.json) identifies the build default.
  `published` is the default build channel, `latest` opts in to previews, and `locked` reproduces
  the recorded release offline. Keep downloaded toolchains and libraries in ignored build/cache paths.
- Run native validation and source assistance with the project's effective bundle. Verify the
  installed checker and libraries against its lock and report missing or mismatched pins.
  Keep app build, model revision, and checker identity distinct in reports.
- For parser or semantic-edit changes, exercise a native-valid example and a meaningful negative
  control. Report unsupported projections and failed checks. See the
  [documented conformance coverage](docs/standards.md#coverage-and-remaining-gaps).

## Workbench and diagrams

- Keep Diagram as the primary work area. Use compact controls beside the project, view, or element
  they affect. Give the same action the same label, placement, and keyboard behavior across views.
- Use the [SkyView design language](docs/viewer-design.md), shared controls, and theme tokens.
  Keep the canvas prominent, use original project assets, and check both themes, keyboard focus,
  and selection. Pair status colours with readable labels or distinct marks.
- Render automatic and saved layouts on the same interactive canvas with the same model glyphs and
  project keyword palette. Derive SVG exports from the effective diagram and shared drawing definitions.
  Treat legacy appearance fields as compatibility data.
- Draw relationships from resolved native endpoints and retain named ports. Keep view grouping separate
  from native ownership. Maintain readable routes and labels, keep locked interiors intact during layout,
  and preserve manually placed geometry according to the [presentation guide](docs/shared-presentation.md).

## Projects, deployment, and builds

- Keep files and model operations within the selected project and account workspace. Preserve portable
  project paths and source when importing or exporting. Keep snapshot imports and authorized
  standalone Git working checkouts distinct.
- Keep the single-user Go and container paths and the authenticated hosted path usable. Store local
  workspaces, private overrides, and credentials outside version control.
- Follow the [version workflow](CONTRIBUTING.md#version-and-release-workflow) for `.version`,
  protected `main`, and signed release tags.

## Verify a change

Use the [development setup](README.md#development) for prerequisites. Run the checks that cover the
affected path and report the commands, results, and any verification gaps.

| Changed area | Check from the repository root |
| --- | --- |
| Go code | Format changed files with `gofmt`, then run `go test ./...` and `go vet ./...`. |
| Web workbench | Run `npm --prefix web test` and `npm --prefix web run build`. Use the build to refresh the embedded web assets. Exercise changed interactions in the browser. |
| Parser, semantic edits, or native validation | Run the relevant Go and web checks plus `go run ./cmd/skyview lint -repository -timeout 5m -report bin/sysml-validation.json`. Retain the report from the current run. |
| Release automation | Run `python3 -B deployment/release/test_release.py` and check the affected workflow and documented release steps. |
| Documentation or repository guidance | Check links and anchors, and verify the documented paths and commands against the repository. |
