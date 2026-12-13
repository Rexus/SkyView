"""Verify that the security gates reject findings and incomplete evidence."""

import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest


HERE = Path(__file__).resolve().parent


class DependencyReview(unittest.TestCase):
    def check_review(self, mode, evidence):
        run = subprocess.run(
            [sys.executable, "-B", HERE / "check-dependency-review.py", mode],
            input=evidence, text=True, capture_output=True, check=False,
        )
        return run.returncode == 0

    def test_requires_an_explicitly_clean_snapshot(self):
        header = "X-Github-Dependency-Graph-Snapshot-Warnings:"
        for headers, body, expected in (
            (f"{header}\r\n", "[]", True),
            (f"{header} snapshot unavailable\r\n", "[]", False),
            ("Content-Type: application/json\r\n", "[]", False),
            (f"{header}\r\n", "null", False),
            (f"{header}\r\n", "", False),
        ):
            with self.subTest(headers=headers, body=body):
                self.assertEqual(self.check_review("snapshot", f"HTTP/2 200\r\n{headers}\r\n{body}"), expected)

    def test_rejects_unknown_incompatible_and_missing_licenses(self):
        categories = ("forbidden", "unresolved", "unlicensed")
        known = {category: [] for category in categories}
        self.assertTrue(self.check_review("licenses", json.dumps(known)))
        for category in categories:
            with self.subTest(category=category):
                self.assertFalse(self.check_review("licenses", json.dumps({**known, category: [{"name": "fixture"}]})))
                self.assertFalse(self.check_review("licenses", json.dumps({k: v for k, v in known.items() if k != category})))
        self.assertFalse(self.check_review("licenses", ""))


class ContainerReview(unittest.TestCase):
    def check_report(self, results, native=True):
        report = {"SchemaVersion": 2, "ArtifactType": "container_image", "ArtifactName": "fixture",
                  "Results": results}
        run = subprocess.run(
            ["jq", "-e", "--argjson", "native_runtime", json.dumps(native), "-f", HERE / "container-report.jq"],
            input=json.dumps(report), text=True, capture_output=True, check=False,
        )
        return run.returncode == 0

    def test_native_image_requires_os_binary_and_jar_coverage(self):
        targets = [{"Target": "fixture", "Class": kind, "Type": scanner}
                   for kind, scanner in (("os-pkgs", "ubuntu"), ("lang-pkgs", "gobinary"), ("lang-pkgs", "jar"))]
        self.assertTrue(self.check_report(targets))
        self.assertTrue(self.check_report(targets[:2], native=False))
        self.assertFalse(self.check_report(targets[:2]))
        self.assertFalse(self.check_report([{}]))
        self.assertFalse(self.check_report(None))
        for finding in ([{"VulnerabilityID": "fixture-high"}], "unreadable"):
            self.assertFalse(self.check_report([*targets[:2], {**targets[2], "Vulnerabilities": finding}]))


class JavaQualification(unittest.TestCase):
    def test_only_complete_traced_java_results_are_ready_to_publish(self):
        path = "src/Fixture.java"
        category = "/language:java-kotlin"
        diagnostics = [{"message": {"text": "Retain extractor diagnostics"}}]
        rules = [{"id": "java/fixture", "properties": {"security-severity": "8.0"}}]
        finding = {
            "ruleId": "java/fixture",
            "message": {"text": "Fixture finding"},
            "locations": [{"physicalLocation": {
                "artifactLocation": {"uri": path, "uriBaseId": "%SRCROOT%"}, "region": {"startLine": 1},
            }}],
            "partialFingerprints": {"primaryLocationLineHash": "example:1"},
        }
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            security = root / "deployment/security"
            security.mkdir(parents=True)
            for name in ("qualify-java.sh", "prepare-java-sarif.py"):
                shutil.copyfile(HERE / name, security / name)
            (root / "src").mkdir()
            (root / path).touch()
            (root / "kernel.jar").touch()
            scripts = {
                "go": "printf '{\"runtimeSHA256\":\"%s\"}\\n' \"$(sha256sum kernel.jar | cut -d ' ' -f 1)\"",
                "git": "if [[ $1 == ls-files ]]; then printf '%s\\0' src/Fixture.java; else printf 'fixture\\n'; fi",
                "javac": "printf 'javac 21\\n'",
                "codeql": '''
case "$1 ${2:-}" in
  'bqrs decode') printf '%s\\n' "$FIXTURE_COVERAGE" ;;
  'database analyze') cp "$FIXTURE_SARIF" "${@: -1}" ;;
  'version --format=terse') printf '2.27.6\\n' ;;
esac
''',
            }
            for name, script in scripts.items():
                command = root / name
                command.write_text("#!/usr/bin/env bash\nset -euo pipefail\n" + script, encoding="utf-8")
                command.chmod(0o755)
            raw = root / "fixture.sarif"
            output = root / "reports"
            output.mkdir()
            ready = output / "java-publish.sarif"
            coverage = [path, 100, 100, 100, 100]
            for name, row, completed, findings, publish, passed in (
                ("clean", coverage, True, [], True, True),
                ("high", coverage, True, [finding], True, False),
                ("missing fingerprint", coverage, True, [{**finding, "partialFingerprints": {}}], False, False),
                ("unknown rule", coverage, True, [{**finding, "ruleId": "java/unknown"}], False, False),
                ("low coverage", [path, 100, 84, 100, 100], True, [], False, False),
                ("missing source", ["src/Omitted.java", 100, 100, 100, 100], True, [], False, False),
                ("failed analysis", coverage, False, [], False, False),
            ):
                with self.subTest(case=name):
                    run = {
                        "tool": {"driver": {"name": "CodeQL", "rules": rules}},
                        "automationDetails": {"id": category + "/"},
                        "invocations": [{"executionSuccessful": completed, "toolExecutionNotifications": diagnostics}],
                        "results": findings,
                    }
                    report = {"version": "2.1.0", "runs": [run]}
                    raw.write_text(json.dumps(report), encoding="utf-8")
                    ready.write_text("stale SARIF", encoding="utf-8")
                    process = subprocess.run(
                        ["bash", security / "qualify-java.sh", root / "codeql", root, output],
                        env={**os.environ, "PATH": f"{root}:{os.environ['PATH']}",
                             "SKYVIEW_CODEQL_SARIF_CATEGORY": category, "FIXTURE_SARIF": str(raw),
                             "FIXTURE_COVERAGE": json.dumps({"#select": {"tuples": [row]}})},
                        text=True, capture_output=True, check=False,
                    )
                    self.assertEqual((process.returncode == 0, ready.is_file()), (passed, publish), process.stderr)
                    if publish:
                        published = json.loads(ready.read_text(encoding="utf-8"))
                        checkout = published["runs"][0].pop("originalUriBaseIds")["%SRCROOT%"]
                        self.assertEqual(checkout["uri"], root.resolve().as_uri() + "/")
                        self.assertEqual(published, report)


class PublishedImage(unittest.TestCase):
    def test_rescan_requires_a_stable_tag_exact_digest_and_matching_attestation(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            shutil.copyfile(HERE / "rescan-stable-image.sh", root / "rescan-stable-image.sh")
            scripts = {
                "gh": """
if [[ $1 == release ]]; then
  printf '%s\n' "$FIXTURE_TAG"
else
  [[ "$*" == "attestation verify oci://ghcr.io/rexus/skyview@$FIXTURE_DIGEST --repo Rexus/SkyView --signer-workflow Rexus/SkyView/.github/workflows/release.yml --source-ref refs/tags/$FIXTURE_TAG" ]]
  [[ "$FIXTURE_VERIFIED" == yes ]]
fi
""",
                "docker": """
[[ "$*" == "buildx imagetools inspect ghcr.io/rexus/skyview:$FIXTURE_TAG --format {{json .Manifest}}" ]]
printf '{"digest":"%s"}\n' "$FIXTURE_DIGEST"
""",
                "scan-container.sh": """
[[ "$*" == "image ghcr.io/rexus/skyview@$FIXTURE_DIGEST $FIXTURE_REPORT --native-runtime" ]]
[[ -z "${GH_TOKEN:-}" && -z "${GITHUB_TOKEN:-}" ]]
printf '%s\n' 'scan ran' > "$FIXTURE_REPORT"
exit "$FIXTURE_SCAN_EXIT"
""",
            }
            for name, script in scripts.items():
                command = root / name
                command.write_text("#!/usr/bin/env bash\nset -euo pipefail\n" + script, encoding="utf-8")
                command.chmod(0o755)
            report = root / "report.json"
            environment = {**os.environ, "PATH": f"{root}:{os.environ['PATH']}",
                           "FIXTURE_REPORT": str(report), "GH_TOKEN": "fixture",
                           "GITHUB_TOKEN": "fixture", "GITHUB_STEP_SUMMARY": str(root / "summary.md")}
            digest = "sha256:" + "a" * 64
            for tag, resolved, verified, scan_exit, expected in (
                ("v1.0.0-beta.1", digest, "yes", "0", (False, False)),
                ("v1.0.0", "latest", "yes", "0", (False, False)),
                ("v1.0.0", digest, "no", "0", (False, False)),
                ("v1.0.0", digest, "yes", "1", (False, True)),
                ("v1.0.0", digest, "yes", "0", (True, True)),
            ):
                with self.subTest(tag=tag, resolved=resolved, verified=verified, scan_exit=scan_exit):
                    report.unlink(missing_ok=True)
                    run = subprocess.run(
                        ["bash", root / "rescan-stable-image.sh", report],
                        env={**environment, "FIXTURE_TAG": tag, "FIXTURE_DIGEST": resolved,
                             "FIXTURE_VERIFIED": verified, "FIXTURE_SCAN_EXIT": scan_exit},
                        capture_output=True, text=True, check=False,
                    )
                    self.assertEqual((run.returncode == 0, report.is_file()), expected, run.stderr)


if __name__ == "__main__":
    unittest.main()
