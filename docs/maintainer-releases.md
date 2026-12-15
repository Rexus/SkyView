# Maintain SkyView releases

[Contribution workflow](../CONTRIBUTING.md#version-and-release-workflow) · [Public roadmap](https://github.com/Rexus/SkyView/milestones) · [GitHub Actions](https://github.com/Rexus/SkyView/actions) · [Releases](https://github.com/Rexus/SkyView/releases)

## Choose release issues

1. Review [open issues](https://github.com/Rexus/SkyView/issues) and put the work intended for the
   release in its milestone. Prioritize regressions in startup, opening projects and preserving work.
2. Link every selected fix to its PR and check the reported scenario on the release branch.
   Use [the issue-linking convention](../CONTRIBUTING.md#track-bugs-and-ideas) so GitHub closes fixed issues on merge.
3. Keep deferred issues open and record known limitations in the PR. Before squashing, check that
   the PR's [Release notes](../CONTRIBUTING.md#track-bugs-and-ideas) cover each user-visible change.

GitHub Issues owns issue status, labels, and parent links. Public milestones own release targets
and dates. Open the repository's **Projects** tab with project access to triage by parent in
**Backlog**, see native statuses in **Execution**, or compare milestone dates in **Roadmap**.
When status sync is enabled, moving a card can change the issue's status, close it, or reopen it.
Use the [issue lifecycle](../AGENTS.md#issue-lifecycle) to decide when to change status.
[Repository Projects](https://github.com/Rexus/SkyView/projects)

## Move the backlog with a repository transfer

Repository listing and native issue-status sync require a project and repository to share an
owner. Include planning projects in the approved CodeOOf transfer plan.
[SkyView transfer issue](https://github.com/Rexus/SkyView/issues/93) ·
[Repository linking](https://docs.github.com/en/issues/planning-and-tracking-with-projects/managing-your-project/adding-your-project-to-a-repository) ·
[Native status sync](https://docs.github.com/en/issues/tracking-your-work-with-issues/learning-about-issues/about-issue-statuses#syncing-statuses-with-projects)

1. Before the approved cutover, record the project identity, approved access, saved views,
   workflows, item membership and any project-only field values or drafts. Record issue and PR
   links, native statuses, milestone due dates and parent links for comparison after the move.
   Keep this inventory private.
2. Check whether **Move work to an organization** can move both the repository and its planning
   project to CodeOOf. If the repository moves separately, plan the project move for the same
   cutover. If the project is ineligible, copy its view and field configuration into a private
   CodeOOf project. Add the transferred issues, including closed issues, and restore project-only
   values, approved access and repository links from the inventory. [Move work to an organization](https://docs.github.com/en/account-and-profile/how-tos/account-management/moving-your-work-to-an-organization) ·
   [Copying a GitHub project](https://docs.github.com/en/issues/planning-and-tracking-with-projects/creating-projects/copying-an-existing-project)
3. Verify private visibility and the `CodeOOf/SkyView` repository link and default. Compare board
   status values with the native issue statuses before enabling sync on the destination. Check
   the auto-close and automatic status workflows against the signed-push and PR-based review
   workflow. Verify the three saved views, milestone date markers and item counts against the
   inventory.
4. Update the repository's public issue, milestone and Projects links, and share the verified
   project and view URLs with approved maintainers. If using the fallback copy, keep the original
   board available until the destination passes these checks.

## What goes into release notes

The tag workflow collects **Release notes** bullets from the main-branch PRs included in the tag.
It groups them by Added, Fixed and Improved, links issues and PRs, and appends the comparison and
container digest. Earlier PRs without notes use their change summary or reformatted title. Stable
and beta releases both compare against the previous published stable release, so the final release includes all
changes tested during beta. Version-only promotion PRs are omitted.

## Enable automatic releases once

1. **Create the release App.** In GitHub **Settings → Developer settings → GitHub Apps**,
   register a private App such as **SkyView Release**. Disable its webhook, give it repository
   **Contents: Read and write**, and install it only on `Rexus/SkyView`. Copy the **Client ID**
   and generate a private key for the App.
2. **Choose who creates release tags.** For automatic tagging, add the App with **Always allow**
   to **SkyView release tag creation**. For manual tagging, keep this permission with repository
   administrators. Keep the PR requirements on `main` and both history rules active for the App.
   See [repository safeguards](#repository-safeguards) for the full rules.
3. **Configure the release environment.** Open `release-versioning` in **Settings → Environments**.
   Confirm its deployment policy allows only the `main` branch. Add
   `SKYVIEW_RELEASE_APP_CLIENT_ID` as an environment variable and `SKYVIEW_RELEASE_APP_PRIVATE_KEY` as an environment
   secret. Use the Client ID and private key from step 1.
4. **Register the signing key.** Generate a dedicated OpenPGP signing key for an email verified by
   the signing GitHub account. Register the armored public key under **SSH and GPG keys** on
   that account. Add the matching email as the `SKYVIEW_RELEASE_SIGNING_EMAIL` environment variable and
   the armored private key as the `SKYVIEW_RELEASE_GPG_KEY` environment secret. The workflow
   imports a key reserved for unattended signing into a temporary keyring.
   For example, in a trusted shell with GnuPG, create a dedicated signing-only key using your
   verified email in place of `release@example.org`:

   ```sh
   gpg --batch --pinentry-mode loopback --passphrase '' --quick-generate-key \
     'SkyView Release <release@example.org>' ed25519 sign 1y
   ```

   Run `gpg --list-secret-keys --keyid-format long release@example.org` to find its full fingerprint. Use
   `gpg --armor --export FINGERPRINT` for GitHub's public key field. Export the matching
   private key with `gpg --armor --export-secret-keys FINGERPRINT` from a trusted shell and upload it
   directly to the environment secret. Keep the key out of the repository and chat.
5. **Verify the first release.** Before merging the PR that installs the workflow, include the
   version calculated against `main` in that PR. After checks pass, squash-merge it. In **Actions**,
   check that **Prepare and tag SkyView versions** tagged the squash commit, then check that
   **SkyView release** published the same tag. If the tag job needs a retry, run **Prepare and tag
   SkyView versions** on `main` with the merged PR number. Confirm **Immutable releases** is enabled
   and that the linked `skyview` package is public for anonymous container pulls.

## Repository safeguards

Use **Settings → Rules → Rulesets** to confirm these rules or restore them from the checked-in
definitions. Import both history rules before authorizing automatic tag creation.

| Ruleset | Protection |
| --- | --- |
| [SkyView main history](../.github/main-history-ruleset.json) | Blocks force pushes and deletion on `main` for all actors. |
| [SkyView main pull requests](../.github/main-ruleset.json) | Squash PRs, resolved conversations and the three GitHub Actions checks on an up-to-date branch, including for changes proposed by the App. |
| [SkyView release tag history](../.github/release-tag-history-ruleset.json) | Blocks moving and deleting `v*` tags, including for the release App. |
| [SkyView release tag creation](../.github/release-tag-creation-ruleset.json) | Allows repository admins and, after setup, the release App to create `v*` tags. |

If `release-versioning` needs to be recreated, choose **Selected branches and tags** and add
one deployment rule with **Ref type** set to **Branch** and **Name pattern** set to `main`.

Under **Settings → Actions → General**, keep the default workflow token read-only and
require approval for first-time fork workflows. The allowlist accepts GitHub-owned actions
and Docker Buildx. Keep `docker/setup-buildx-action@v4` for the historical release workflow
and `docker/setup-buildx-action@f87e5991a6d7451dcb8d9637bfbc97413f497069` for the current one.
When updating Buildx, review the new commit and add its exact ref to the allowlist.

Under **Settings → Advanced Security**, keep private vulnerability reporting, Dependabot alerts
and security updates, secret scanning, and push protection enabled. Rexus/SkyView publishes
[Advanced CodeQL](#move-codeql-to-advanced-setup) with `SKYVIEW_CODEQL_ADVANCED_PUBLISH=true`.
The [security policy](../SECURITY.md) links to the private report form.

The version job reads the root `.version` at the current tip of `main` and appends a signed
version commit to the PR branch. Required checks compare the proposed version with the PR's base.
If another release lands first, bring the branch up to date so the job can recalculate it.
After squash merge, the tag job checks the version against the squash commit's first parent and
signs a tag pointing to that exact squash commit.
Every release runs the regular Go, web, simulation and native SysML checks on that exact revision.
Published releases include Linux and Windows amd64 archives, checksums, and a Linux amd64
container built with the committed SysML lock. Publishing requires the successful native
validation report from the same commit, and binds its runtime lock to the release builds.
The downloadable `sysml-validation.json` records the tested scope. About shows its passing
badge when the active bundle matches that lock. The workflow attests the archives, report and
image digest using GitHub's signing identity, verifies the image attestation, and links the
digest from the release notes.

The [stable standards badge workflow](../.github/workflows/publish-standards-badge.yml) reads
GitHub's latest published stable release, verifies its signed tag and validation-report
attestation, and publishes the SVG and its provenance to the `screenshots` branch. It runs after
release publication and when its inputs change on `main`. To repair a missing badge, rerun
**Publish stable standards badge** on `main` and check the SVG version and provenance against
the stable release. Beta evidence is available on its own release page.

Official native builds use the `toolchain` version in `go.mod`. Update the Go builder in
[the Dockerfile](../deployment/docker/Dockerfile) in the same change. The image build checks that
the installed compiler matches that pin. Scan the candidate image by digest and record the
disposition of high or critical findings as part of the release security review.

### Maintain continuous security gates

The existing required **check** job runs GitHub dependency review for pull requests to `main`.
It blocks high and critical advisories in runtime, development, and unknown dependency scopes,
and checks added versions against the job's SPDX license allowlist. It requires a complete
comparison of the PR base and head and blocks incompatible, unresolved, or missing license evidence.
When GitHub omits an action's license, review its license at the exact pinned commit before adding
an exception for that package and version. The current reviewed exceptions are
[setup-java](https://github.com/actions/setup-java/blob/b6effb05e454b25005698d916606bdc6ffcbf961/LICENSE) and
[dependency-review-action](https://github.com/actions/dependency-review-action/blob/bbc44d14a204704ccc493733616cd1e93a0321ec/LICENSE),
both MIT. The dependency comparison covers the ecosystems present in GitHub's graph. The locked
SysML bundle and its notices are checked separately by the native setup and container scan.

The required build runs `govulncheck ./...` with the Go toolchain pin and
`npm audit --audit-level=high` against the frontend lockfile. A failed scan or an
unavailable advisory service fails the check. Reproduce locally for details and
record security findings through the private reporting route.

The build also runs the pinned GoSec scanner. Reproduce the high-severity gate
with `gosec -severity high ./...`. Run `gosec ./...` during release
qualification to review medium and low findings. Keep scanner reports in the
private qualification record.

The same build checks the reachable commit history with redacted Gitleaks output.
Pull requests to main scan the locked-bundle container. Publishing scans the signed
candidate's exact image digest before creating the release or promoting the tag.
Reproduce the check from the repository root with
`bash deployment/security/scan-container.sh image IMAGE /absolute/report.json --native-runtime`,
or use `archive` and an absolute Docker archive path. The checksum-pinned scanner must report
operating-system packages, the Go binary and Java archives for the native image. A high or
critical result or incomplete evidence blocks publication.
The installed 2026-04 runtime replaces the affected bundled Java dependencies after
verifying the publisher's kernel. The [runtime package and checksum pins](../internal/standards/pilot_runtime.go)
identify the assembled JAR scanned by this gate.

**Check and build** rechecks the default branch daily at 04:23 UTC and runs a separate read-only
job for the latest stable OCI image. The job resolves the released tag to its digest, verifies
the release workflow attestation for that tag, and invokes the same container scan by digest.
The summary records the tag, digest and outcome. To recheck on demand, run **Check and build**
on `main` from Actions. On Linux with GitHub CLI, Docker Buildx and jq, maintainers can also run
`bash deployment/security/rescan-stable-image.sh /absolute/report.json`. Keep full scanner reports
private. Update base-image digests deliberately when upstream images change, then rebuild and
scan the candidate through the same gate.

#### Repository controls and workflow review

Repository controls were verified on 5 December 2026 for
[Rexus/SkyView](https://github.com/Rexus/SkyView). The advanced CodeQL setup was verified on
13 December 2026.

| Control | Verified configuration |
| --- | --- |
| Dependency graph and alerts | Dependency graph and comparison API available. Dependabot alerts and security updates enabled. The required PR job owns dependency-review enforcement. |
| Secret and source scanning | Secret scanning, push protection and private reporting are enabled. Advanced CodeQL publishes analyses for Actions, Go, traced Java, JavaScript/TypeScript and Python. |
| `main` | Active rules require squash PRs, resolved review threads and up-to-date `check`, `pendulum`, and `sysml` results. History and deletion protections apply. Signed developer commits follow the maintainer policy. |
| Release tags | Active rules restrict release-tag creation to repository admins and the release App, with a separate rule protecting existing tags against updates and deletes. Publishing requires a verified signed tag. |
| Actions | Read-only default token, first-time contributor approval, and an allowlist limited to GitHub-owned actions and approved Docker Buildx refs. Workflow and image pins are maintained in source. |

GoSec complements CodeQL for the Go source. An offline [zizmor](https://github.com/zizmorcore/zizmor)
review identified package-manager caching in workflows that produce release evidence. Those jobs
now install from the lockfile with the shared cache disabled. Review the two privileged triggers
when they change. Version preparation runs trusted `main` code and checks the same-repository PR
and its exact head before writing. Screenshot publishing uses only a successful `main` push and
checks the artifact's provenance and current revision before publication. CodeQL remains the
continuous workflow analysis.

### Qualify the release candidate

The PR and release checks run the pinned ZAP passive scan against anonymous and authenticated
HTTPS responses. To reproduce it, run
`bash deployment/security/verify-web.sh bin/skyview /absolute/report-directory` on Linux
with Node.js, OpenSSL, jq and Podman (or set `CONTAINER_ENGINE=docker`). The script uses an
isolated loopback server, a disposable test account and a temporary certificate. Keep the reports
private. Operators verify their deployed ingress certificate and HTTPS configuration separately.

1. Record the signed candidate commit, image digest, standards lock and scanner versions in
   the private qualification report.
2. Record the reachability, remediation and verification for each high or critical result.
   Keep false-positive evidence and its maintainer approval with the report. Record unresolved
   lower-severity findings with their follow-up issue or private report.
3. Rerun the affected checks on the signed candidate after each remediation and have the
   maintainer approve that exact candidate before marking security qualification complete.

### Qualify Java scanning

The [Java workflow](../.github/workflows/java-codeql.yml) traces JDK 21 compiling the tracked Java
sources against the checksum-pinned SysML pilot. It runs on Java and toolchain changes, and can
also run on demand for the exact release candidate. Publishing requires the traced scan on the
signed release commit. Its report requires at least 85% resolved call
targets and known expression types across SkyView's Java sources, coverage for every tracked Java
file, and zero high or critical results from the standard Java CodeQL suite. Download the
`java-codeql-qualification` artifact for the commit being qualified.

To reproduce the check on Linux, use the CodeQL Java bundle version pinned in the workflow and
install the native pilot using `skyview standards-setup`. From the repository root, pass the CodeQL
executable and directory containing the verified `kernel.jar`:

```sh
bash deployment/security/qualify-java.sh /path/to/codeql /path/to/pilot bin/security/java
```

`qualification.json` contains aggregate results and per-file coverage. The Java qualification
verifies the installed bundle and records the checksum of the JAR used to compile. Keep the detailed
`java.sarif` in the local report directory and handle findings through the private reporting route.
The signed release workflow publishes the qualification summary as an Actions artifact.

### Move CodeQL to advanced setup

[Advanced CodeQL](../.github/workflows/codeql-advanced.yml) rehearses Java, Go,
JavaScript/TypeScript, Python and GitHub Actions on PRs before the cutover. It uses the same pinned
traced Java qualification as the release workflow. The rehearsal grants repository read access
and keeps raw SARIF on the runner. A passing rehearsal establishes that all five analyses complete
on the candidate. Validate publishing and alert continuity separately.

1. Keep default setup active while rehearsing. Review the five analyses on the signed PR head,
   the Java call and type coverage, the tracked source list, existing alerts and required checks.
   Record the active configurations and alert baseline in the maintainer's security evidence.
2. Coordinate the settings change with the repository owner. GitHub rejects advanced CodeQL
   uploads while default setup is active. After the owner switches to advanced setup, set the
   repository Actions variable `SKYVIEW_CODEQL_ADVANCED_PUBLISH` to `true`. Keep the existing
   protection and release gates active.
3. Dispatch **Advanced CodeQL** on the signed `main` revision used for cutover. Confirm that GitHub
   processed all five language categories. Verify that the Java qualification report covers every
   tracked Java source and meets both 85% thresholds, and that the processed Java analysis is free
   of warnings. Compare the existing alerts by ID, state, category and source instance. A change of
   workflow origin is expected when GitHub moves an alert to the advanced configuration.
4. Verify all five publications again on the final signed same-repository PR before merging.
   Resolve release blockers through the existing security process. Verify fresh scans on `main`
   after merge.
5. If the replacement fails, turn off the publication variable and have the owner restore the
   previous default setup before resuming the release. Preserve the traced Java gate and
   qualification evidence during recovery.

Published CodeQL scans run on same-repository PRs, pushes to `main`, the schedule and manual
runs on `main`. Fork PRs use read-only rehearsal. The publication jobs grant
`security-events: write` to submit results. The Java job keeps raw SARIF on its runner and
submits completed, sufficiently covered analysis directly to Code Scanning. High or critical
findings still fail the traced gate. The Go job uses Linux autobuild and excludes Go test files
and incompatible build-tag variants in that invocation. [GitHub configuration guidance](https://docs.github.com/en/code-security/how-tos/find-and-fix-code-vulnerabilities/configure-code-scanning/configuring-advanced-setup-for-code-scanning) ·
[Default setup upload restriction](https://docs.github.com/en/code-security/reference/code-scanning/sarif-files/troubleshoot-sarif-uploads/default-setup-enabled) ·
[SkyView #149](https://github.com/Rexus/SkyView/issues/149).

On 13 December 2026, GitHub processed all five advanced analyses on signed `main` commit
`0c3e574`. The two setups scanned the same number of files in every language category. The default
Java job warned at 69% resolved call targets and 75% known expression types. The traced Java
qualification reported 100% for both metrics across both tracked Java files and zero high or
critical findings. GitHub recorded no warning on the processed analysis. All 16 fixed CodeQL
alerts retained their IDs, states and source instances on `main`. There were no open alerts.
[Default Java job](https://github.com/Rexus/SkyView/actions/runs/49152514737/job/151202435433) ·
[Cutover workflow run](https://github.com/Rexus/SkyView/actions/runs/49160276594)

## Promote a beta

The v0.x public beta series keeps its existing release numbering. A branch named `v1.0` or
`release/v1.0.0` opens the first major beta when it merges. Later major releases follow the same
path. For a stable v1.x baseline, a feature starts the next minor beta.

```mermaid
flowchart TD
    MERGE["Squash PR into protected main"] --> RELEASE["Sign tag, run release checks, attest and publish"]
    RELEASE -->|Stable| DOWNLOAD["Stable download"]
    RELEASE -->|Numbered beta| WINDOW["Test latest beta<br/>72h minor · 168h major"]
    WINDOW -->|Window elapsed and promotion enabled| PROMOTE["Signed version-only promotion PR"]
    PROMOTE -->|Required checks pass| MERGE
```

The [version workflow](../.github/workflows/version-main.yml) signs the tags, the
[promotion workflow](../.github/workflows/promote-beta.yml) drives the protected PR, and the
[release workflow](../.github/workflows/release.yml) publishes the artifacts.

1. In the **SkyView Release** App's **Permissions & events**, grant **Pull requests: Read and
   write**. Save and approve the permission update for the installation on **Rexus/SkyView**.
   The existing version workflow still requests a contents-only token. The promotion workflow
   uses a separate short-lived token to open and squash-merge its version PR through the main rules.
2. Leave the default test windows or set the repository Actions variables
   `SKYVIEW_BETA_WINDOW_HOURS` (72 hours for minor betas) and
   `SKYVIEW_MAJOR_BETA_WINDOW_HOURS` (168 hours for major betas) to positive whole numbers. Set
   `SKYVIEW_BETA_PROMOTION_PAUSED=true` to pause automatic promotion while investigating a regression.
   Clear the variable when promotion can continue.
3. Merge the major release PR or a feature PR from a stable v1.x release. A major merge from v0.x
   starts `v1.0.0-beta.1`. A feature merge from `v1.0.0` starts `v1.1.0-beta.1`.
   Further compatible features and fixes advance the active beta sequence, including from
   `beta.9` to `beta.10`. Each newly published beta restarts its test window.
4. After the test window, **Promote SkyView beta** opens or updates the signed
   `release/promote/v1.1.0` PR with only the version change. It checks twice an hour and
   squash-merges through the protected branch rules when the checks pass. The usual release job
   signs and publishes `v1.1.0` from the squash commit. The next fix starts at `v1.1.1`.
   Run **Promote SkyView beta** on `main` to check sooner without shortening the test window.

Beta builds use their versioned container tags and GitHub's prerelease flag. The latest stable
release stays the default download during the test window.

## Verify the published evidence

1. Open the tagged GitHub release. Check that `sysml-validation.json`, `performance-baseline.json`,
   and `standards-badge.json` are published with `SHA256SUMS`. After downloading the assets, run
   `sha256sum -c SHA256SUMS`. Verify the report with
   `gh attestation verify sysml-validation.json --repo Rexus/SkyView`. Repeat for the other evidence files.
2. Compare the standards report's source revision, application version and checker lock with
   `build-info.json`. Check the tested scope and the recorded limitations. The release generates
   the badge only after the gate verifies that the referenced cases ran and passed.
3. Check that the performance runs report the same official Linux executable hash and checker
   lock. Compare timings on the same host and fixture revisions. Follow the [benchmark
   instructions](local-development.md#release-performance-baseline) and [standards
   replay](standards.md#release-evidence) to reproduce them.

## Publish the README screenshot

1. Open a successful **Check and build** run for `main` and check its `workbench-screenshot-<attempt>` artifact.
   It contains the bundled inspection drone in light-mode Split and a `provenance.json` record.
   Capture waits for the Code viewport to finish parsing after diagram selection and verifies
   token colours across the visible source. The browser check also exercises reload and scrolling.
2. Check **Publish workbench screenshot** in Actions. The first successful run creates the
   `screenshots` branch. Later runs update the same image URL. The publisher only accepts a successful
   `main` push from this repository and verifies that the captured revision is still the tip of `main`.
3. If capture fails, rerun **Check and build** for the current `main` revision. If publishing fails,
   rerun **Publish workbench screenshot** while its artifact is available. If it has expired, rerun
   **Check and build** to capture it again.

To reproduce the capture, build the web interface and `bin/skyview` using the
[development setup](../README.md#development). With the pinned standards installed, run from the
repository root on Linux:

```sh
(cd web && npx --no-install playwright install --only-shell chromium)
node web/scripts/capture-workbench.mjs bin/skyview bin/workbench-screenshot
```

## Recover a failed release

1. If preparation or tagging failed, fix the error and rerun **Prepare and tag SkyView versions**
   on `main` with the PR number. It prepares the branch for an open PR and tags the squash commit
   for a merged PR. With manual tagging, use `git tag -s VERSION SQUASH_SHA` and push that tag.
2. If a signed tag already exists, rerun **SkyView release** from its Actions run. It can
   resume an unpublished draft and leaves published releases intact. For tags created after
   automatic versioning was added, you can also start it from the tag with GitHub CLI:

   ```sh
   gh workflow run release.yml --repo Rexus/SkyView --ref v0.3.0
   ```

   Substitute the tag to retry. Running on the tag ties the attestation to that source revision.
   If a build fails because of the source itself, fix it in a new PR and publish a new version.
3. Use the digest in the release notes to verify or deploy the image. With GitHub CLI installed,
   substitute the release digest for `sha256:DIGEST`:

   ```sh
   gh attestation verify "oci://ghcr.io/rexus/skyview@sha256:DIGEST" --repo Rexus/SkyView
   ```

   For an archive, pass its local filename in place of the OCI reference. The app's **Official**
   label shows its embedded build identity. The attestation verifies the publisher.

## Backfill the missing v0.2.0 tag

1. Fetch `main` and tags from the upstream repository. Confirm the original
   [v0.2.0 merge](https://github.com/Rexus/SkyView/commit/f56ac483f89d) contains `v0.2.0` in
   `.version` and that the tag name is free:

   ```sh
   git fetch origin main --tags
   git show f56ac483f89d:.version
   git ls-remote --tags origin refs/tags/v0.2.0
   ```

2. From the SkyView checkout, sign the tag with your registered GitHub signing key and push
   only that tag. This labels the original release commit without changing `main`:

   ```sh
   git tag -s v0.2.0 f56ac483f89d -m "SkyView v0.2.0"
   git push origin refs/tags/v0.2.0
   ```

3. Check **SkyView release** for `v0.2.0` in Actions. If a check or publication step fails, fix
   the cause and rerun that tag's workflow.
