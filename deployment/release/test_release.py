"""Exercise signed PR version commits and release tags against a disposable remote."""

from datetime import datetime, timedelta, timezone
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
from xml.etree import ElementTree

from version import beta_ready, next_version, promotion_target, release_intent
from notes import entries, previous_stable, release_notes
from evidence import FIXTURES, INDEX_CASES, TESTED_SCOPE, performance_evidence, stable_badge, standards_evidence


def passing_standards_report(revision, version):
    return {"schemaVersion": 2, "sourceRevision": revision, "applicationVersion": version,
            "status": "passed", "javaVersion": "openjdk 21", "finished": "2026-12-05T00:00:00Z",
            "lockSHA256": "b" * 64, "checks": [{"name": "sample", "passed": True}],
            "coverage": [{"id": name, "verdict": "tested", "checks": ["sample"]}
                         for name in sorted(TESTED_SCOPE)] + [{"id": "KPAR", "verdict": "unsupported"}]}


class ReleaseEvidence(unittest.TestCase):
    def test_badge_requires_matching_revision_and_executed_checks(self):
        revision = "a" * 40
        report = passing_standards_report(revision, "v1.0.0")
        self.assertEqual(standards_evidence(report, revision, "v1.0.0")[0], "b" * 64)
        with self.assertRaises(ValueError):
            standards_evidence(report, "c" * 40, "v1.0.0")
        report["coverage"][0]["checks"] = ["missing"]
        with self.assertRaises(ValueError):
            standards_evidence(report, revision, "v1.0.0")

    def test_stable_badge_requires_a_stable_tag_and_full_revision(self):
        revision = "a" * 40
        for rejected in ("v1.0.0-beta.2", "v01.0.0", "v1.0.0+build", "v1.0.0<script>"):
            with self.subTest(version=rejected), self.assertRaises(ValueError):
                stable_badge(passing_standards_report(revision, rejected), revision, rejected)
        for rejected in (revision[:39], revision.upper(), "g" * 40):
            with self.subTest(revision=rejected), self.assertRaises(ValueError):
                stable_badge(passing_standards_report(rejected, "v0.16.0"), rejected, "v0.16.0")

    def test_stable_badge_requires_matching_successful_standards_evidence(self):
        revision = "a" * 40
        version = "v0.16.0"
        report = passing_standards_report(revision, version)
        for override in (
            {"sourceRevision": "c" * 40},
            {"applicationVersion": "v0.15.0"},
            {"status": "failed"},
            {"checks": [{"name": "sample", "passed": False}]},
            {"coverage": report["coverage"][:-1]},
        ):
            with self.subTest(override=override), self.assertRaises(ValueError):
                stable_badge({**report, **override}, revision, version)

    def test_stable_badge_cli_writes_deterministic_accessible_svg(self):
        revision = "a" * 40
        version = "v0.16.0"
        report = passing_standards_report(revision, version)
        script = Path(__file__).with_name("evidence.py")
        with tempfile.TemporaryDirectory() as output:
            directory = Path(output)
            source = directory / "report.json"
            source.write_text(json.dumps(report), encoding="utf-8")
            svg_command = [sys.executable, "-B", str(script), "stable-badge", str(source), revision, version]
            paths = [directory / "first.svg", directory / "second.svg"]
            for path in paths:
                subprocess.run([*svg_command, str(path)], check=True, capture_output=True)
            data = paths[0].read_bytes()
            self.assertEqual(data, paths[1].read_bytes())

            ns = "{http://www.w3.org/2000/svg}"
            root = ElementTree.fromstring(data)
            self.assertEqual(root.tag, ns + "svg")
            self.assertEqual(root.get("role"), "img")
            title = root.find(ns + "title")
            self.assertEqual(title.get("id"), root.get("aria-labelledby"))
            self.assertIn(version, title.text)
            visible_text = " ".join(element.text for element in root.iter(ns + "text"))
            self.assertIn("Standards evidence", visible_text)
            self.assertIn("tested scope passed", visible_text)
            self.assertIn(version, visible_text)

            source.write_text(json.dumps({**report, "status": "failed"}), encoding="utf-8")
            result = subprocess.run([*svg_command, str(paths[0])], capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("Could not verify release evidence", result.stderr)
            self.assertEqual(paths[0].read_bytes(), data)

    def test_performance_requires_full_workloads_and_matches_the_binary(self):
        build = {"official": True, "tag": "v1.0.0", "revision": "a" * 40, "executableSHA256": "b" * 64,
                 "validationLockSHA256": "c" * 64}
        cases = INDEX_CASES | {"switch_file", "return_to_file", "svg_render", "scene_render", "connector_route"}
        sample = {"build": build.copy(), "standards": {"lockSHA256": build["validationLockSHA256"]},
                  "files": [{"path": "Model.sysml"}], "samples": dict.fromkeys(cases, {"ms": 1}),
                  "workbenchPeakRSSKiB": 32, "indexPeakRSSKiB": 64}
        report = {"status": "passed", "configuration": {"workload": "all", "background": True,
                  "largeProject": True, "samplesPerFixture": 3},
                  "host": {"platform": "linux", "cpu": "test CPU", "java": "openjdk 21"},
                  "largeProject": {"files": 40, "inactiveProjectFiles": 1},
                  "fixtures": {fixture: {"runs": [sample] * 3} for fixture in FIXTURES}}
        performance_evidence(report, build)
        with self.assertRaises(ValueError):
            performance_evidence(report, {**build, "executableSHA256": "d" * 64})
        del sample["samples"]["connector_route"]
        with self.assertRaises(ValueError):
            performance_evidence(report, build)



class StableBadgePublisher(unittest.TestCase):
    def test_publisher_requires_stable_verified_evidence_and_retries_compare_and_swap(self):
        script = Path(__file__).with_name("publish-standards-badge.sh")
        stable = "v0.16.0"
        revision = "a" * 40
        fake_gh = """#!/usr/bin/env python3
import hashlib
import json
import os
from pathlib import Path
import shutil
import sys

args = sys.argv[1:]
work = Path(os.environ["BADGE_TEST_DIR"])
mode = os.environ["BADGE_TEST_MODE"]
tag, revision = "v0.16.0", "a" * 40
report = work / "report.json"
mutations = work / "mutations"
attempts = len(mutations.read_text().splitlines()) if mutations.exists() else 0
endpoint = args[1].removeprefix("repos/Rexus/SkyView/") if args[0] == "api" else ""
assert endpoint != args[1] or endpoint == "graphql" or args[0] != "api"
if endpoint == "releases/latest":
    counter = work / "reads"
    reads = int(counter.read_text()) + 1 if counter.exists() else 1
    counter.write_text(str(reads))
    print("v1.0.0-beta.2" if mode == "beta" else
          "v1.0.0" if mode == "superseded" and reads > 1 else tag)
elif endpoint == f"git/ref/tags/{tag}":
    print(json.dumps({"ref": f"refs/tags/{tag}", "object": {"type": "tag", "sha": "b" * 40}}))
elif endpoint == "git/tags/" + "b" * 40:
    print(json.dumps({"tag": tag, "object": {"type": "commit", "sha": revision},
                      "verification": {"verified": True, "reason": "valid"}}))
elif endpoint == f"releases/tags/{tag}":
    digest = hashlib.sha256(report.read_bytes()).hexdigest()
    print(json.dumps({"tag_name": tag, "draft": False, "prerelease": False,
                      "published_at": "2026-12-13T21:00:00Z",
                      "assets": [{"name": "sysml-validation.json", "state": "uploaded",
                                  "digest": "sha256:" + digest}]}))
elif args[:3] == ["release", "download", tag]:
    assert args[args.index("--pattern") + 1] == "sysml-validation.json"
    shutil.copyfile(report, Path(args[args.index("--dir") + 1]) / "sysml-validation.json")
elif args[:2] == ["attestation", "verify"]:
    assert args[args.index("--source-ref") + 1] == f"refs/tags/{tag}"
    assert args[args.index("--source-digest") + 1] == revision
    assert args[args.index("--signer-workflow") + 1] == "Rexus/SkyView/.github/workflows/release.yml"
    sys.exit(1 if mode == "unattested" else 0)
elif endpoint == "git/ref/heads/screenshots":
    print(("c" if attempts == 0 else "d") * 40)
elif endpoint.startswith("contents/standards-badge"):
    sys.exit(1)
elif endpoint == "graphql":
    request = json.load(sys.stdin)
    with mutations.open("a") as log:
        print(json.dumps(request["variables"]["input"]), file=log)
    sys.exit(1 if attempts == 0 else 0)
else:
    raise SystemExit(f"Unexpected test request: {args}")
"""
        for mode, expected_code, count in (
            ("stable", 0, 2), ("beta", 1, 0), ("unattested", 1, 0), ("superseded", 0, 0),
        ):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as output:
                work = Path(output)
                fixture = passing_standards_report(revision, stable)
                (work / "report.json").write_text(json.dumps(fixture), encoding="utf-8")
                gh = work / "gh"
                gh.write_text(fake_gh, encoding="utf-8")
                gh.chmod(0o700)
                env = {**os.environ, "PATH": str(work) + os.pathsep + os.environ["PATH"],
                       "GH_REPO": "Rexus/SkyView", "BADGE_TEST_DIR": str(work), "BADGE_TEST_MODE": mode}
                result = subprocess.run(["bash", str(script)], env=env, capture_output=True, text=True)
                self.assertEqual(result.returncode, expected_code, result.stderr)
                path = work / "mutations"
                writes = [json.loads(line) for line in path.read_text().splitlines()] if path.exists() else []
                self.assertEqual(len(writes), count, result.stderr)
                if writes:
                    self.assertEqual([write["expectedHeadOid"] for write in writes], ["c" * 40, "d" * 40])
                    for write in writes:
                        self.assertEqual(write["branch"]["branchName"], "screenshots")
                        files = {item["path"] for item in write["fileChanges"]["additions"]}
                        self.assertEqual(files, {"standards-badge.svg", "standards-badge-provenance.json"})

class ReleaseNotes(unittest.TestCase):
    def test_explicit_notes_replace_one_line_title_with_individual_changes(self):
        body = (
            "## Change\r\nFixes #47\r\nRefs #6\r\n\r\n## Release notes\r\n"
            "<!-- - Added template text -->\r\n"
            "- Added a local folder picker (#8)\r\n- Fixed #47\r\n"
            "- Improved connector clearance (#6)\r\n\r\n## Verification\r\n- Added a test\r\n"
        )
        self.assertEqual(entries("feat: prepare v0.8.0", body), [
            ("Added", "Added a local folder picker (#8)"),
            ("Fixed", "Fixed #47"),
            ("Improved", "Improved connector clearance (#6)"),
        ])
        self.assertEqual(entries("fix(canvas): fix zoom", "Fixes #47 and closes #51; Refs #6"),
                         [("Fixed", "Fixed #47, #51")])
        self.assertEqual(entries("feat(editor): add folding controls", ""), [("Added", "Added folding controls")])

    def test_existing_change_summaries_keep_the_separate_bullets(self):
        body = (
            "## Change\n- Add background indexing (#48).\n"
            "- Open approved standalone folders in place.\n- Fix import navigation (#47).\n"
            "## Issues\n- Fixes #47\n- Fixes #26\n- Refs #8\n"
            "## Verification\n- Ran browser tests.\n"
        )
        self.assertEqual(entries("feat: prepare SkyView v0.7.0", body), [
            ("Added", "Add background indexing (#48)."),
            ("Added", "Open approved standalone folders in place."),
            ("Fixed", "Fix import navigation (#47)."),
            ("Fixed", "Fixed #26"),
        ])

    def test_stable_and_beta_keep_all_changes_since_published_stable(self):
        tags = ["v1.0.0", "v1.0.1", "v1.1.0-beta.1", "v1.1.0-beta.2", "v2.0.0"]
        releases = [
            {"tag_name": tag, "draft": tag == "v1.0.1", "prerelease": "-beta." in tag}
            for tag in [*tags, "v1.0.2"]
        ]
        for target in ("v1.1.0-beta.2", "v1.1.0"):
            self.assertEqual(previous_stable(target, tags, releases), "v1.0.0")
        notes = release_notes("Rexus/SkyView", "v1.1.0", "v1.0.0", [
            ("rev1", "feat: fallback", {"number": 56, "title": "feat: fallback", "head": {"ref": "feat/tabs"},
                                       "body": "## Release notes\n- Added diagram tabs (#42)"}),
            ("rev2", "fix: fallback", {"number": 58, "title": "fix: fallback", "head": {"ref": "fix/reopen"},
                                      "body": "Fixes #47"}),
            ("rev3", "chore: promote", {"number": 60, "title": "chore: promote", "head": {"ref": "release/promote/v1.1.0"}}),
        ])
        self.assertIn("Added diagram tabs ([#42](https://github.com/Rexus/SkyView/issues/42))", notes)
        self.assertIn("Fixed [#47](https://github.com/Rexus/SkyView/issues/47)", notes)
        self.assertIn("compare/v1.0.0...v1.1.0", notes)
        self.assertNotIn("promote", notes)


class VersionRules(unittest.TestCase):
    def test_release_intent_and_next_version(self):
        for branch, title, expected in [
            ("feature/diagram", "fix: title loses to branch", "v0.3.0"),
            ("feat/diagram", "", "v0.3.0"),
            ("codex/feat/diagram", "", "v0.3.0"),
            ("bug/zoom", "", "v0.2.1"),
            ("codex/fix/zoom", "", "v0.2.1"),
            ("hotfix/zoom", "", "v0.2.1"),
            ("v1.0", "", "v1.0.0-beta.1"),
            ("codex/release/v1.0.0-beta.1", "", "v1.0.0-beta.1"),
            ("codex/v0.3-workbench", "feat(ui): workbench updates", "v0.3.0"),
            ("docs/contributing", "docs: update guide", None),
        ]:
            with self.subTest(branch=branch):
                intent = release_intent(branch, title)
                self.assertEqual(next_version("v0.2.0", intent) if intent else None, expected)

    def test_version_must_advance_in_semver_order(self):
        self.assertEqual(next_version("v0.2.0", ""), "v0.2.0")
        self.assertEqual(next_version("v1.0.0-rc.9", "v1.0.0-rc.10"), "v1.0.0-rc.10")
        self.assertEqual(next_version("v1.0.0-rc.10", "v1.0.0"), "v1.0.0")
        for target in ["v1.0.0", "v0.9.9", "v1.0.0-rc.1", "v1.1.0-beta.01", "v01.0.0"]:
            with self.subTest(target=target), self.assertRaises(ValueError):
                next_version("v1.0.0", target)

    def test_feature_beta_stable_and_patch_sequence(self):
        version = "v1.0.0"
        for branch, expected in [
            ("feat/diagram", "v1.1.0-beta.1"),
            ("fix/diagram-fit", "v1.1.0-beta.2"),
            ("feat/diagram-tabs", "v1.1.0-beta.3"),
            ("docs/guide", "v1.1.0-beta.3"),
            ("release/promote/v1.1.0", "v1.1.0"),
            ("fix/zoom", "v1.1.1"),
            ("fix/layout", "v1.1.2"),
        ]:
            with self.subTest(branch=branch):
                version = next_version(version, release_intent(branch, ""))
                self.assertEqual(version, expected)
        with self.assertRaises(ValueError):
            next_version("v1.0.0", "promote/v1.1.0")
        with self.assertRaises(ValueError):
            next_version("v1.1.0-beta.2", "promote/v1.2.0")

    def test_exact_major_starts_a_beta_and_beta_numbers_keep_advancing(self):
        self.assertEqual(next_version("v0.9.3", release_intent("v1.0", "")), "v1.0.0-beta.1")
        self.assertEqual(next_version("v1.5.2", release_intent("release/v2.0.0", "")), "v2.0.0-beta.1")
        self.assertEqual(next_version("v2.0.0-beta.9", "patch"), "v2.0.0-beta.10")
        self.assertEqual(next_version("v2.0.0-beta.10", "v2.0.0"), "v2.0.0-beta.11")
        self.assertEqual(next_version("v2.0.0-beta.11", "promote/v2.0.0"), "v2.0.0")
        self.assertEqual(next_version("v2.0.9", "patch"), "v2.0.10")

    def test_promotion_waits_for_the_latest_beta(self):
        now = datetime(2026, 12, 12, 12, tzinfo=timezone.utc)
        self.assertEqual(beta_ready("v1.1.0-beta.1", "2026-12-09T12:00:00Z", 72, 168, now), "v1.1.0")
        self.assertEqual(beta_ready("v1.1.0-beta.2", "2026-12-12T11:00:00Z", 72, 168, now), "")
        self.assertEqual(beta_ready("v1.0.0-beta.1", "2026-12-09T12:00:00Z", 72, 168, now), "")
        self.assertEqual(beta_ready("v1.0.0-beta.1", "2026-12-05T12:00:00Z", 72, 168, now), "v1.0.0")
        for version in ("v0.9.0", "v0.9.0-beta.1", "v1.0.0-rc.1", "v1.1.0"):
            self.assertEqual(promotion_target(version), "")
        with self.assertRaises(ValueError):
            beta_ready("v1.1.0-beta.1", "2026-12-09T12:00:00Z", 0, 168, now)


class SignedRelease(unittest.TestCase):
    def test_prepare_branch_and_tag_squash_commit(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.exercise(Path(tmp))

    def exercise(self, tmp):
        remote, work, keyring = [tmp / name for name in ("remote.git", "work", "keyring")]
        keyring.mkdir(mode=0o700)
        work.mkdir()
        env = {
            **os.environ, "GNUPGHOME": str(keyring), "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1",
            "GIT_AUTHOR_NAME": "SkyView test", "GIT_AUTHOR_EMAIL": "release@example.org",
            "GIT_COMMITTER_NAME": "SkyView test", "GIT_COMMITTER_EMAIL": "release@example.org",
        }

        def run(*args, check=True):
            result = subprocess.run(args, cwd=work, env=env, text=True, capture_output=True)
            if check and result.returncode:
                self.fail(f"{args[0]} {args[1]} failed: {result.stderr}")
            return result

        def git(*args):
            return run("git", *args).stdout.strip()

        def version_ref(*args, check=True):
            return run("bash", "deployment/release/version-ref.sh", *args, check=check)

        run("gpg", "--batch", "--pinentry-mode", "loopback", "--passphrase", "",
            "--quick-generate-key", "SkyView test <release@example.org>", "ed25519", "sign", "1d")
        keys = run("gpg", "--batch", "--with-colons", "--list-secret-keys").stdout
        env["SKYVIEW_RELEASE_FINGERPRINT"] = next(line.split(":")[9] for line in keys.splitlines()
                                                   if line.startswith("fpr:"))
        try:
            git("init", "--bare", "--initial-branch=main", str(remote))
            git("init", "--initial-branch=main")
            scripts = work / "deployment/release"
            scripts.mkdir(parents=True)
            for script in ("promote-beta.sh", "version-ref.sh", "version.py"):
                shutil.copyfile(Path(__file__).parent / script, scripts / script)
            (work / ".version").write_text("v0.2.0\n", encoding="ascii")
            git("add", ".")
            git("commit", "-m", "Existing main with missing v0.2.0 tag")
            baseline = git("rev-parse", "HEAD")
            git("remote", "add", "origin", str(remote))
            git("push", "origin", "main")
            branch = "feature/diagram"
            git("switch", "-c", branch)
            (work / "feature.txt").write_text("workbench\n", encoding="ascii")
            git("add", "feature.txt")
            git("commit", "-m", "Add workbench feature")
            proposed = git("rev-parse", "HEAD")
            git("push", "origin", branch)

            def remote_ref(ref):
                return git("-C", str(remote), "rev-parse", ref)

            self.assertNotEqual(version_ref("prepare", baseline, "minor", "main", check=False).returncode, 0)
            version_ref("prepare", proposed, "minor", branch)
            version_commit = remote_ref(branch)
            self.assertEqual(git("show", f"{version_commit}:.version"), "v0.3.0")
            self.assertEqual(git("diff", "--name-only", proposed, version_commit), ".version")
            git("verify-commit", version_commit)
            self.assertEqual(remote_ref("main"), baseline)
            self.assertEqual(git("rev-parse", "HEAD"), proposed, "the trusted checkout was never switched")
            self.assertEqual(git("ls-remote", "origin", "refs/tags/v0.3.0"), "")
            version_ref("prepare", proposed, "patch", branch)
            version_ref("prepare", version_commit, "minor", branch)
            self.assertEqual(remote_ref(branch), version_commit, "stale and repeat runs do not add commits")
            self.assertNotEqual(version_ref("tag", version_commit, "minor", check=False).returncode, 0)

            git("switch", "main")
            git("merge", "--squash", version_commit)
            git("commit", "-m", "feat: add workbench feature (#2)")
            merged = git("rev-parse", "HEAD")
            self.assertNotEqual(merged, version_commit)
            git("push", "origin", "main")
            self.assertNotEqual(version_ref("tag", merged, "patch", check=False).returncode, 0)
            hook = remote / "hooks/pre-receive"
            hook.write_text("#!/bin/sh\nwhile read -r old new ref; do\n"
                            '  if [ "$ref" = refs/tags/v0.3.0 ]; then exit 1; fi\n'
                            "done\n", encoding="ascii")
            hook.chmod(0o755)
            self.assertNotEqual(version_ref("tag", merged, "minor", check=False).returncode, 0)
            self.assertEqual(remote_ref("main"), merged)
            self.assertEqual(git("ls-remote", "origin", "refs/tags/v0.3.0"), "")
            hook.unlink()
            version_ref("tag", merged, "minor")
            version_ref("tag", merged, "minor")
            self.assertEqual(remote_ref("refs/tags/v0.3.0^{commit}"), merged)
            self.assertEqual(remote_ref("main"), merged)
            git("verify-tag", "v0.3.0")

            def push_beta(version):
                (work / ".version").write_text(f"{version}\n", encoding="ascii")
                git("commit", "-am", f"Test {version}")
                git("push", "origin", "main")
                return remote_ref("main")

            first_beta = push_beta("v1.1.0-beta.1")
            promotion = "promote/v1.1.0"
            branch_ref = "refs/heads/release/" + promotion
            version_ref("tag", first_beta, "v1.1.0-beta.1")

            commands = tmp / "commands"
            commands.mkdir()
            fake_gh = commands / "gh"
            fake_gh.write_text(
                "#!/bin/sh\n"
                "case \"$1 $2 $3\" in\n"
                "  'api --paginate '*) printf '%s\\n' \"$TEST_PUBLISHED\" ;;\n"
                "  'api --method GET') cat \"$TEST_PULL\" ;;\n"
                "  'api --method POST') printf '%s\\n' \"$@\" >> \"$TEST_REQUESTS\" ;;\n"
                "  'api --method PUT') printf '%s\\n' \"$@\" >> \"$TEST_REQUESTS\"; echo '{\"merged\":true}' ;;\n"
                "  'pr view '*) printf '%s\\n' \"$TEST_MERGE_STATE\" ;;\n"
                "  *) exit 1 ;;\n"
                "esac\n",
                encoding="ascii",
            )
            fake_gh.chmod(0o755)
            output, summary, pull, requests = (tmp / name for name in ("output", "summary", "pull", "requests"))
            pull.touch()
            env.update({
                "PATH": str(commands) + os.pathsep + env["PATH"],
                "GITHUB_REPOSITORY": "Rexus/SkyView",
                "GITHUB_OUTPUT": str(output), "GITHUB_STEP_SUMMARY": str(summary),
                "BETA_WINDOW_HOURS": "72", "MAJOR_BETA_WINDOW_HOURS": "168",
                "BETA": "v1.1.0-beta.1", "TARGET": "v1.1.0", "REVISION": first_beta,
                "APP_SLUG": "skyview-release", "TEST_PULL": str(pull), "TEST_REQUESTS": str(requests),
                "TEST_PUBLISHED": datetime.now(timezone.utc).isoformat(),
            })
            run("bash", "deployment/release/promote-beta.sh", "plan")
            self.assertFalse(output.exists(), "a fresh beta must wait before promotion")
            env["TEST_PUBLISHED"] = (datetime.now(timezone.utc) - timedelta(days=4)).isoformat()
            env["BETA_PROMOTION_PAUSED"] = "true"
            run("bash", "deployment/release/promote-beta.sh", "plan")
            self.assertFalse(output.exists(), "a paused beta must wait before promotion")
            env["BETA_PROMOTION_PAUSED"] = "false"
            run("bash", "deployment/release/promote-beta.sh", "plan")
            self.assertIn(f"target=v1.1.0\nrevision={first_beta}\n", output.read_text(encoding="ascii"))
            run("bash", "deployment/release/promote-beta.sh", "apply")
            self.assertIn("POST\nrepos/Rexus/SkyView/pulls\n", requests.read_text(encoding="ascii"))

            first_tip = version_ref("promote", first_beta, promotion).stdout.strip()
            self.assertEqual(remote_ref(branch_ref), first_tip)
            self.assertEqual(remote_ref("main"), first_beta)
            self.assertEqual(git("diff", "--name-only", first_beta, first_tip), ".version")
            git("verify-commit", first_tip)
            self.assertEqual(version_ref("promote", first_beta, promotion).stdout.strip(), first_tip)

            second_beta = push_beta("v1.1.0-beta.2")
            self.assertNotEqual(version_ref("promote", first_beta, promotion, check=False).returncode, 0)
            next_tip = version_ref("promote", second_beta, promotion).stdout.strip()
            self.assertEqual(remote_ref(branch_ref), next_tip)
            self.assertEqual(remote_ref("main"), second_beta)
            self.assertEqual(git("rev-parse", f"{next_tip}^1"), second_beta)
            self.assertEqual(git("rev-parse", f"{next_tip}^2"), first_tip)
            self.assertEqual(git("diff", "--name-only", second_beta, next_tip), ".version")
            self.assertEqual(git("show", f"{next_tip}:.version"), "v1.1.0")
            git("verify-commit", next_tip)
            env.update({"BETA": "v1.1.0-beta.2", "REVISION": second_beta, "TEST_MERGE_STATE": "BLOCKED"})
            pull.write_text(json.dumps({
                "number": 3, "user": {"login": "skyview-release[bot]"}, "draft": False,
                "head": {"repo": {"full_name": "Rexus/SkyView"}, "ref": "release/" + promotion, "sha": next_tip},
            }), encoding="ascii")
            requests.unlink()
            run("bash", "deployment/release/promote-beta.sh", "apply")
            self.assertFalse(requests.exists(), "a promotion with blocked checks must wait")
            env["TEST_MERGE_STATE"] = "CLEAN"
            run("bash", "deployment/release/promote-beta.sh", "apply")
            self.assertIn(f"PUT\nrepos/Rexus/SkyView/pulls/3/merge\n-f\nmerge_method=squash\n-f\nsha={next_tip}\n",
                          requests.read_text(encoding="ascii"))

            git("merge", "--squash", next_tip)
            git("commit", "-m", "chore(release): promote v1.1.0 (#3)")
            stable_revision = git("rev-parse", "HEAD")
            git("push", "origin", "main")
            version_ref("tag", stable_revision, promotion)
            self.assertEqual(remote_ref("refs/tags/v1.1.0^{commit}"), stable_revision)
            git("verify-tag", "v1.1.0")
        finally:
            run("gpgconf", "--kill", "gpg-agent")


if __name__ == "__main__":
    unittest.main()
