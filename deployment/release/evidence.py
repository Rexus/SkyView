#!/usr/bin/env python3
"""Verify release report provenance before publishing evidence."""

import argparse
import json
import math
from pathlib import Path
import re
from xml.sax.saxutils import escape

from version import version_key


FIXTURES = ("inspection-drone", "inverted-pendulum")
INDEX_CASES = {
    "cold_saved", "repeat_saved", "restart_saved", "saved_edit", "background_ready",
    "first_open_after_background", "background_external_create",
    "background_external_rename", "background_external_delete", "project_parse",
}
TESTED_SCOPE = {"SY-TEXT", "KE-TEXT", "STATIC-MODEL", "PILOT-CORPUS", "EDIT-EXCHANGE"}


def standards_evidence(report, revision, version):
    if (report["schemaVersion"] < 2 or report["sourceRevision"] != revision
            or report["applicationVersion"] != version or report["status"] != "passed"
            or not report["javaVersion"] or not report["finished"]
            or not re.fullmatch(r"[0-9a-f]{64}", report["lockSHA256"])):
        raise ValueError("Standards evidence must record a passing run for this revision and version.")

    checks = {check["name"]: check["passed"] for check in report["checks"]}
    coverage = {item["id"]: item for item in report["coverage"]}
    if (not checks or not all(check is True for check in checks.values())
            or not TESTED_SCOPE.issubset(coverage)
            or not any(item["verdict"] in {"unsupported", "not-evaluated"} for item in coverage.values())):
        raise ValueError("Standards evidence lacks passing checks or declared scope limits.")
    for requirement in TESTED_SCOPE:
        item = coverage[requirement]
        if (item["verdict"] != "tested" or not item["checks"]
                or not all(checks.get(name) is True for name in item["checks"])):
            raise ValueError(f"{requirement} is missing one or more verified checks.")
    return report["lockSHA256"], {
        "schemaVersion": 1, "label": "Standards evidence",
        "message": "tested scope passed", "color": "green",
    }


def stable_badge(report, revision, version):
    if not re.fullmatch(r"[0-9a-f]{40}", revision):
        raise ValueError("A stable badge requires a full lowercase release commit SHA.")
    _, _, _, is_stable, _ = version_key(version)
    if not is_stable:
        raise ValueError("A stable badge requires a stable release version.")
    _, badge = standards_evidence(report, revision, version)
    label = badge["label"]
    message = f'{badge["message"]} · {version}'
    label_width = 119
    width = label_width + 7 * len(message) + 16
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="{width}" height="20"
     viewBox="0 0 {width} 20" role="img" aria-labelledby="badge-title">
  <title id="badge-title">{escape(label)} — {escape(message)}</title>
  <rect width="{width}" height="20" fill="#166534"/>
  <rect width="{label_width}" height="20" fill="#1f2937"/>
  <g fill="#fff" font-family="Verdana, sans-serif" font-size="11">
    <text x="8" y="14">{escape(label)}</text>
    <text x="{label_width + 8}" y="14">{escape(message)}</text>
  </g>
</svg>
"""


def performance_evidence(report, build):
    configuration = report["configuration"]
    host = report["host"]
    if (report["status"] != "passed" or configuration["workload"] != "all"
            or configuration["samplesPerFixture"] < 3 or not configuration["background"]
            or not configuration["largeProject"] or report["largeProject"]["files"] != 40
            or report["largeProject"]["inactiveProjectFiles"] != 1
            or not host["platform"] or not host["cpu"] or not host["java"]):
        raise ValueError("Release performance evidence must include the complete baseline.")

    for fixture in FIXTURES:
        runs = report["fixtures"][fixture]["runs"]
        if len(runs) != configuration["samplesPerFixture"]:
            raise ValueError(f"{fixture} has incomplete performance samples.")
        cases = set(INDEX_CASES)
        if fixture == "inverted-pendulum":
            cases.update(("switch_file", "return_to_file", "svg_render", "scene_render", "connector_route"))
        for sample in runs:
            identity = sample["build"]
            if (not identity["official"] or not build["official"]
                    or any(identity[key] != build[key] for key in ("tag", "revision", "executableSHA256"))
                    or sample["standards"]["lockSHA256"] != build["validationLockSHA256"]
                    or not sample["files"] or not cases.issubset(sample["samples"])
                    or any(not math.isfinite(sample["samples"][case]["ms"])
                           or sample["samples"][case]["ms"] < 0 for case in cases)
                    or not sample["workbenchPeakRSSKiB"] or not sample["indexPeakRSSKiB"]):
                raise ValueError(f"{fixture} does not match the official binary, checker or workload.")


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    modes = parser.add_subparsers(dest="mode", required=True)
    standards = modes.add_parser("standards")
    standards.add_argument("report", type=Path)
    standards.add_argument("revision")
    standards.add_argument("version")
    standards.add_argument("badge", type=Path)
    stable = modes.add_parser("stable-badge")
    stable.add_argument("report", type=Path)
    stable.add_argument("revision")
    stable.add_argument("version")
    stable.add_argument("svg", type=Path)
    performance = modes.add_parser("performance")
    performance.add_argument("report", type=Path)
    performance.add_argument("build", type=Path)
    args = parser.parse_args()
    try:
        report = read(args.report)
        if args.mode == "standards":
            lock, badge = standards_evidence(report, args.revision, args.version)
            args.badge.write_text(json.dumps(badge) + "\n", encoding="utf-8")
            print(lock)
        elif args.mode == "stable-badge":
            svg = stable_badge(report, args.revision, args.version)
            args.svg.write_text(svg, encoding="utf-8", newline="\n")
        else:
            performance_evidence(report, read(args.build))
    except (OSError, ValueError, KeyError, TypeError) as error:
        parser.exit(1, f"Could not verify release evidence: {error}\n")


if __name__ == "__main__":
    main()
