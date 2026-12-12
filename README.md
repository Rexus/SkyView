<div align="center">

<img src="web/public/skyview.svg" alt="SkyView logo — model nodes joined by right-angled connectors" width="112" height="112" />

<h1>SkyView</h1>

<p><strong>An open-source graphical design tool for SysML v2</strong></p>
<p>Create, visualize, edit and validate system models in your browser.</p>

[![Check and build](https://img.shields.io/github/actions/workflow/status/Rexus/SkyView/check.yml?branch=main&label=checks&logo=github)](https://github.com/Rexus/SkyView/actions/workflows/check.yml)
[![Latest release](https://img.shields.io/github/v/release/Rexus/SkyView?label=release&logo=github)](https://github.com/Rexus/SkyView/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-0891b2?logo=opensourceinitiative&logoColor=white)](LICENSE)
[![Go 1.25+](https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![React 19](https://img.shields.io/badge/React-19-149eca?logo=react&logoColor=white)](web/package.json)
[![JDK 21+ for native SysML tools](https://img.shields.io/badge/native%20SysML-JDK%2021%2B-3b6978)](docs/standards.md#run-locally)

**[Quick start](#quick-start) · [Examples](examples/) · [Documentation](#documentation) · [Roadmap](https://github.com/Rexus/SkyView/milestones) · [Contribute](#contributing) · [Issues](https://github.com/Rexus/SkyView/issues)**

</div>

SkyView is a browser-based workbench with a Go backend and a React frontend written in TypeScript.
Explore and edit systems through diagrams, tables, requirements and source code, with models
stored as plain `.sysml` files.

[![SkyView Split view in light mode showing the inspection drone’s source and interconnection diagram](https://raw.githubusercontent.com/Rexus/SkyView/screenshots/skyview-workbench.jpg)](https://raw.githubusercontent.com/Rexus/SkyView/screenshots/skyview-workbench.jpg)

[![Standards evidence for the latest stable release](https://img.shields.io/endpoint?url=https%3A%2F%2Fgithub.com%2FRexus%2FSkyView%2Freleases%2Flatest%2Fdownload%2Fstandards-badge.json)](https://github.com/Rexus/SkyView/releases/latest/download/sysml-validation.json)

SkyView implements a subset of SysML v2. See the [standards evidence and scope limits](docs/standards.md#release-evidence)
and the [performance benchmark](docs/local-development.md#release-performance-baseline) for the tested workloads.

Explore the [inspection drone example](examples/inspection-drone/): connected subsystems, four requirements,
mission behavior and planned verification checks. The native-valid model loads without diagnostics.
The guide includes a generated sequence preview and the current behavior-view limitations.

Try the [inverted pendulum example](examples/inverted-pendulum/) for a cart-on-a-rail control problem:
physical parts, a Simulink-style signal loop, swing-up and automatic balance, requirements,
and an optional runnable scientific simulation.

**Contents:** [Features](#features) · [Quick start](#quick-start) · [Development](#development) ·
[Documentation](#documentation) · [Language support](#language-support) ·
[Project layout](#project-layout) · [Contributing](#contributing) · [License](#license)

## Features

- **Visual modeling:** interconnection and containment diagrams, automatic layout, port connections,
  saved node positions and diagram notes.
- **Grid editing:** edit element names, types, values and documentation; add or remove elements.
- Review **requirements** in a configurable table, filter for model gaps, and edit Markdown
  documentation. Export the current table as CSV. [Requirements guide](docs/viewer-design.md#review-requirements)
- **Native validation:** project-wide checks against the pinned SysML 2.0 and KerML 1.0 pilot tooling,
  including unsaved drafts, with source hashes and per-file diagnostics. [Standards and checker setup](docs/standards.md).
- **Code editor:** syntax highlighting, [inline diagnostics and suggested fixes](docs/local-development.md#source-validation), and direct access to the model text.
- **File workflows:** import and download `.sysml` files, undo and redo visual model edits,
  and restore saved model snapshots.
- **Custom diagram views:** import/export native model bundles and render selected views consistently in the
  browser or CLI. Add nested boundary annotations, local layout patterns and locked groups through
  [shared presentation controls](docs/shared-presentation.md). See [model exchange](docs/model-exchange.md).
- **Workspaces and projects:** choose a workspace in the header and a project in the left panel.
  Projects support nested models and views, bundled examples, ZIP upload/export,
  public GitHub/GitLab snapshots and configured local folders. See the [project guide](docs/projects.md).
- **Workspace UI:** diagram-first navigation with Projects, Model and Settings on the left,
  dockable element properties, portable role palettes, a command palette, and light and dark themes.

Structured edits modify the source text and reparse the model. Diagram positions and notes are stored
separately. Reliable preservation of arbitrary SysML models across edits remains to be verified.

## Quick start

Install Podman and run the [official SkyView image](https://github.com/Rexus/SkyView/pkgs/container/skyview).
Use the version from the [release you want to install](https://github.com/Rexus/SkyView/releases).
The published Linux AMD64 OCI image includes the pinned native SysML checker and JDK 21.

```sh
TAG=v0.15.0
podman run -d --name skyview \
  --userns=keep-id:uid=65532,gid=65532 --user 65532:65532 \
  -p 127.0.0.1:8081:8080 -v skyview-workspace:/data:U \
  "ghcr.io/rexus/skyview:$TAG"
```

Verify and trust your instance's [local certificate](deployment/docker/#trust-the-local-certificate),
then open [SkyView](https://127.0.0.1:8081). Select the **Examples** workspace to browse the inspection
drone, inverted pendulum, [SkyView architecture](architecture/), or starter system.
Use **Project actions → Duplicate project** to create an editable copy in a workspace of your choice.
The named volume keeps workspaces across container replacement. See the [standalone deployment guide](deployment/docker/)
for host projects, backups, upgrades, image verification, Docker and Compose.
The [official native archives](deployment/go/README.md#official-native-binaries) support Linux and Windows AMD64.
They include the built web interface. Install JDK 21 or later and run `skyview standards-setup` to enable native checks and source indexing.

For hosted multi-user access, use the [hosted Kubernetes deployment](deployment/caas/).
Browse [all deployment options](deployment/) or [all example projects](examples/).

## Development

Install Go 1.25 or later and run `go run ./cmd/skyview -addr 127.0.0.1:8081` from the repository root
to use the checked-in interface. See the [Go development guide](deployment/go/).

To rebuild the interface, use Node.js 22 and npm in addition to Go. From the repository root:

```sh
npm --prefix web ci
npm --prefix web run build
```

The frontend build writes to `internal/server/dist/`, which Go embeds in the application.
Restart the Go server after rebuilding to serve the updated interface.

For live frontend development, start the Go server with `-transport http -addr 127.0.0.1:8080` and start a second terminal
at the repository root:

```sh
npm --prefix web run dev -- --host 127.0.0.1
```

Open [the development interface](http://127.0.0.1:5173). Its API requests are forwarded to the Go server.

Run the existing Go checks from the repository root:

```sh
go test . ./cmd/... ./internal/... ./examples/...
go vet . ./cmd/... ./internal/... ./examples/...
```

Run the [native repository gate](docs/standards.md#repository-gate) with JDK 21+ in addition to Go:

```sh
go run ./cmd/skyview standards-setup
go run ./cmd/skyview lint -repository -timeout 5m -report bin/sysml-validation/latest.json
```

The tests cover the bundled models, scoped reference resolution, behavior and constraint parsing,
source edits, quoted identifiers and model exchange. They are not a SysML conformance suite.

To build a standalone executable after building the interface, use
`go build -o bin/skyview.exe ./cmd/skyview` on Windows or
`go build -o bin/skyview ./cmd/skyview` on Linux and macOS.

The footer shows the current app version and SysML release. Open the version menu to see build and
deployment details, copy a build report, or read the project credits in the workbench.
See [contributing and releases](CONTRIBUTING.md) for the version and release workflow.

A Nix development environment is also provided in [flake.nix](flake.nix). On a host with Nix flakes
enabled, run `nix develop`, install the frontend dependencies with `npm --prefix web ci`,
then use `make build`, `make dev-api`, `make dev-web`, `make test` or `make vet`.

Build a complete local bundle with `bash deployment/go/build.sh` (Go, Node.js and JDK 21+), then run
`bin/local/skyview`. `SYSML_CHANNEL=latest` permits preview standards; `SYSML_CHANNEL=locked` reproduces
the recorded version. Downloaded upstream artifacts remain in ignored build/cache directories.
See [build channels](docs/standards.md#build-channels).

## Documentation

| I want to… | Start here |
| --- | --- |
| Run SkyView locally or host it | [Deployment options](deployment/README.md) |
| Explore a complete example | [Inspection drone](docs/drone-example.md) · [Inverted pendulum](docs/pendulum-example.md) |
| Import a project or move my models | [Projects and workspaces](docs/projects.md) · [Model exchange](docs/model-exchange.md) |
| Arrange and share a diagram | [Custom diagram views](docs/shared-presentation.md) |
| Understand the checker and language limits | [Standards and validation](docs/standards.md) |
| Understand the workbench design | [SkyView design language](docs/viewer-design.md) |
| Measure source-index performance | [Indexing benchmark](docs/local-development.md#source-index-benchmark) |
| Work on the code | [Contributing](CONTRIBUTING.md) · [Repository map](docs/repository-layout.md) · [Architecture](architecture/README.md) · [HTTP API](docs/api.md) |

## Language support

[OMG specifications and the pinned official release](docs/standards.md) govern language meaning and
native validation. Builds use published standards by default; an explicit `latest` option permits
previews. The footer identifies the running release and local checker integrity.

The custom Go parser supports selected declarations, types, values, documentation, connections,
dependencies and satisfaction links. It also projects the drone example's use case, constraints,
ordered actions, event occurrences, typed messages, state ordering and verification references.
Diagnostics include unresolved references, malformed supported expressions and duplicate names.

Known boundaries include:

- The workbench resolves supported references across a project's SysML files. Offline rendering uses
  the supplied source file, including combined model bundles. Native checking loads the pinned official
  libraries and all project sources separately. The renderer recognizes a finite subset of library names:
  scalar types and selected SI mechanical quantities. The exact catalogue is in
  [quantities.go](internal/sysml/quantities.go); unit conversion and dimensional analysis are not implemented.
- Some constructs, including native `view`, `rendering`, `concern`, `alias` and `metadata`, remain
  unprojected; their source is preserved and the projection gaps are reported.
- [Linear Action flow](docs/shared-presentation.md#linear-action-flow) supports saved layouts and SVG
  for explicitly modeled sequences. Sequence and state views, advanced activity constructs,
  constraint evaluation, and verification execution remain open. The grid and inspector expose supported expressions.
- Successful parsing or display does not establish full language validity or semantic correctness.
- Satisfaction links express model relationships; their presence does not establish that a
  requirement has passed verification.

Conformance work should be assessed against the OMG SysML 2.0 and KerML 1.0 specifications [1][2].
The [HTTP API](docs/api.md) is specific to SkyView; conformance to the separate OMG Systems Modeling
API and Services specification has not been established [3].

## Project layout

The [repository map](docs/repository-layout.md) identifies the owning code, tests, deployment
files, and generated assets.

## Contributing

Bug reports, small example models, documentation improvements and code contributions are welcome.
If a model does not behave as expected, a minimal `.sysml` example and the app's **Copy build report**
help us reproduce it. See [how to report a bug](CONTRIBUTING.md#track-bugs-and-ideas) before sharing project data.

[Open an issue](https://github.com/Rexus/SkyView/issues/new/choose) to report a problem or suggest an improvement,
or follow the [contributor guide](CONTRIBUTING.md) to open a pull request against `main`.
See the [security policy](SECURITY.md) for private vulnerability reporting.

SkyView uses AI assistance in development and documentation. The [contributor and agent guide](AGENTS.md)
defines the project’s engineering guardrails. Maintainers review changes and run project checks before release.

## License

SkyView is available under the [MIT License](LICENSE). See the [project credits](CREDITS.md)
and [third-party notices](THIRD_PARTY_NOTICES.md).

## References

1. OMG, [SysML 2.0](https://www.omg.org/spec/SysML/2.0).
2. OMG, [KerML 1.0](https://www.omg.org/spec/KerML/1.0).
3. OMG, [Systems Modeling API and Services 1.0](https://www.omg.org/spec/SystemsModelingAPI/1.0).
