# Contributing to SkyView

[Project overview](README.md) · [Development setup](README.md#development) · [Deployment options](deployment/README.md)

Use the [repository map](docs/repository-layout.md) to find the code and tests for your change, and
the [contributor and agent guide](AGENTS.md) for project guardrails and verification commands.
These apply to all changes, including contributions made with AI assistance.

## Branch and pull request workflow

Start from the current upstream `main` and make changes on a branch.

- Repository collaborators with write access can create and push their branch in `Rexus/SkyView`.
- Other contributors should fork `Rexus/SkyView` and push their branch to their fork.

Open a pull request targeting `Rexus/SkyView:main`. Explain what changed and include the checks
and evidence that apply. Keep discussions constructive and focused on the work.
Update the [end-user guide](docs/help/README.md) when a user-facing workflow changes. Verify
the updated instructions through the app for the deployment modes that support the feature.
Before squash merging, verify that every issue taken on by the branch meets its acceptance
criteria. Follow the [issue lifecycle](AGENTS.md#issue-lifecycle), update the branch from `main`,
resolve review conversations and wait for all three **Check and build** jobs to pass
(`check`, `pendulum` and `sysml`).
GitHub blocks force pushes and deletion on `main`. A maintainer approves workflow runs for
first-time fork contributors.

Keep downloaded standards and generated local checker artifacts outside Git.

## Workbench screenshots

Pull requests targeting `main` get a light-mode Split screenshot in the **Check and build** run's
`workbench-screenshot-<attempt>` artifact. The artifact includes the build version, revision and capture time.
After the checks pass on `main`, CI publishes that build's image at the stable README link.
See [screenshot publication and recovery](docs/maintainer-releases.md#publish-the-readme-screenshot).

## Track bugs and ideas

Use the [security policy](SECURITY.md) for a suspected vulnerability.
Search [GitHub Issues](https://github.com/Rexus/SkyView/issues) before choosing **Report a bug** or
**Suggest an improvement** through the [issue chooser](https://github.com/Rexus/SkyView/issues/new/choose).

Select the app version in the footer and choose **Copy build report**. Include it with the steps to reproduce,
the expected result and a project ZIP or minimal model if you can share it. The report includes the build,
deployment mode, SysML checker identity and selected model revision. Review any project data separately
before attaching it. From a terminal use `skyview version -json` to identify the executable.

GitHub Issues records work, native status and parent links. Public milestones show planned releases
and their due dates. The releases page shows what has shipped.
[Public roadmap](https://github.com/Rexus/SkyView/milestones) · [Published releases](https://github.com/Rexus/SkyView/releases)

Maintainers and collaborators with access can browse work by parent issue, by status, or on the
release timeline from the repository's [Projects tab](https://github.com/Rexus/SkyView/projects).
Update the issue and milestone when the plan changes.

Follow the [issue lifecycle](AGENTS.md#issue-lifecycle). Set native Status to **In progress** before
starting and verify **In review** after the signed branch is pushed. In the ready PR targeting `main`,
include verification and a closing link such as `Closes #123` for each fully delivered issue. Use
`Refs #123` for related or partial work. Verify **Done** after the PR merges.

Under **Release notes** in the PR, write one short bullet per user-visible change. Start each
bullet with `Added`, `Fixed`, or `Improved` and include the relevant issue number when available.

- Added a folder picker for local projects (#8)
- Fixed #47
- Improved connector spacing in dense diagrams (#6)

Use the **Change** section for GitHub's closing keywords and the **Release notes** section for
what ships. Use `Improved` for enhancements to existing behavior.

## Version and release workflow

Use short branch names such as `feat/diagram-tabs`, `fix/zoom` or `docs/setup`. The release workflow
still recognizes existing branch names with a `codex/` prefix. **Check and build** runs on pushes to
`feat/*`, `fix/*`, `docs/*` and `release/*`, and on pull requests regardless of the branch name.

| Version on `main` | Branch example | Version after merge |
| --- | --- | --- |
| `v0.7.0` | `feat/split-view` | `v0.8.0` |
| `v0.7.0` | `fix/diagram-fit`, `bug/diagram-fit`, `bugfix/diagram-fit` or `hotfix/diagram-fit` | `v0.7.1` |
| `v0.9.0` | `v1.0` or `release/v1.0.0` | `v1.0.0-beta.1` |
| `v1.0.0` | `feat/diagram-tabs` | `v1.1.0-beta.1` |
| `v1.1.0-beta.9` | `fix/diagram-fit` or `feat/diagram-tabs` | `v1.1.0-beta.10` |
| `v1.1.0-beta.10` | Release App branch `release/promote/v1.1.0` | `v1.1.0` |
| `v1.1.0` | `fix/diagram-fit` | `v1.1.1` |

With other branch names, a PR title starting with `feat:` or `fix:` selects a minor
or patch release. Other PRs keep the version from `main`. Exact releases must advance it.
For branches in `Rexus/SkyView`, the version job reads `.version` from `main` and pushes
the calculated version to the PR branch. For a fork, include the calculated `.version` in
your PR yourself. The required CI check verifies the proposed version against the base revision.
For a dependency fix that should ship as a patch release, use a `fix:` pull request title.

Each tagged commit below is a squash commit on `main`. Topic branches contain the proposed changes,
and the promotion branch contains the signed version update.

```mermaid
gitGraph
    commit id: "Previous release" tag: "v0.9.0"
    branch v1.0
    commit id: "Major release PR"
    checkout main
    commit id: "Squash major release" tag: "v1.0.0-beta.1"
    branch beta-fix
    commit id: "Fix reported in beta"
    checkout main
    commit id: "Squash beta fix" tag: "v1.0.0-beta.2"
    branch promotion
    commit id: "Signed version update"
    checkout main
    commit id: "Squash after test window and checks" tag: "v1.0.0"
    branch stable-fix
    commit id: "Fix reported in stable"
    checkout main
    commit id: "Squash stable fix" tag: "v1.0.1"
```

See [the beta workflow](docs/maintainer-releases.md#promote-a-beta) for the major and minor test
windows and the promotion PR.

After a squash merge, GitHub Actions can sign a tag on the merged commit. Maintainers can also
push a signed tag manually. The tag starts the release checks and publication. See the
[release setup and recovery guide](docs/maintainer-releases.md).

## Build identity

`.version` is the portable base version, even in source archives or shallow checkouts. Native Go builds
read any available revision from Go's build metadata. The [container build script](deployment/docker/)
copies the available Git revision and source state into the binary and its OCI labels. Ordinary
checkout builds and rebuilds from a source archive display **Unofficial build**. The report explicitly
identifies an unknown revision when Git metadata is unavailable.

For a modified development build, retain the source archive or patch alongside the build report.
Its recorded commit and binary hash identify the build but cannot reconstruct uncommitted changes.
The model revision and the installed SysML standard have their own fields.
