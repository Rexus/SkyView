# Repository layout

[Project overview](../README.md) · [Contributing](../CONTRIBUTING.md) · [Contributor and agent guide](../AGENTS.md)

## Source and tests

| Path | Responsibility |
| --- | --- |
| [`cmd/skyview/`](../cmd/skyview/) | Go executable entry point. Command dispatch and terminal workflows live in [`internal/cli/`](../internal/cli/). |
| [`internal/server/`](../internal/server/) | HTTP routes, local and hosted workspaces, file history, and the embedded web interface. See the [HTTP API](api.md). |
| [`internal/projects/`](../internal/projects/) | Portable project storage, archives, and Git snapshot imports. |
| [`internal/repository/`](../internal/repository/) | Shared repository scaffold and project-local realization-library checks. |
| [`internal/sysml/`](../internal/sysml/) | Partial model projection, diagnostics, and supported source edits. |
| [`internal/standards/`](../internal/standards/) | Native checker adapter, release lock, installed bundle verification, and source indexing. |
| [`internal/views/`](../internal/views/) | Portable saved views, shared drawing definitions, and SVG rendering. |
| [`web/src/`](../web/src/) · [`web/public/`](../web/public/) | React and TypeScript workbench, theme and layout styles, and original browser assets. |
| Go `*_test.go` · [`web/tests/`](../web/tests/) | Go tests sit beside their code. The browser component and workbench checks live under `web/tests/`. |
| [`examples/`](../examples/) · [`scripts/`](../scripts/) | Bundled model templates and helper tooling for native model exports. |
| [`libraries/skyview-aac/`](../libraries/skyview-aac/) | Optional native SysML v2 realization metadata with its own source pin and license. |

## Design, deployment, and releases

| Path | Responsibility |
| --- | --- |
| [`architecture/`](../architecture/) | Native SysML design contracts and their implementation and verification map. |
| [`docs/`](./) | User and development guides, [workbench design](viewer-design.md), [model exchange](model-exchange.md), and [standards policy](standards.md). |
| [`deployment/`](../deployment/) | Local Go bundles, container images, hosted Kubernetes, and release tooling. |
| [`.github/`](../.github/) · [`.gitlab-ci.yml`](../.gitlab-ci.yml) | CI and release workflows, issue templates, and repository rule definitions. |
| [`.version`](../.version) · [`version.go`](../version.go) | Portable app version input and runtime build identity. See [build identity](../CONTRIBUTING.md#build-identity). |

## Files produced by tools

- [`internal/server/dist/`](../internal/server/dist/) contains the built frontend embedded in the Go
  executable. Regenerate it from `web/` with `npm --prefix web run build` when frontend changes need
  to be reflected in the Go build.
- `bin/`, `workspace/`, and `web/node_modules/` hold local builds, runtime workspaces, and frontend
  dependencies. They are ignored. Keep downloaded standards and native check reports in build/cache
  directories outside version control.
- Keep optional private contributor notes in an ignored `AGENTS.local.md` or in your own tooling
  configuration. The public [`AGENTS.md`](../AGENTS.md) defines project-wide guidance.
