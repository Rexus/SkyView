#!/usr/bin/env python3
"""Require complete GitHub dependency review evidence before accepting a PR."""

import argparse
import json
import sys


def snapshot_complete(response):
    headers, separator, body = response.replace("\r\n", "\n").partition("\n\n")
    warning_header = "x-github-dependency-graph-snapshot-warnings:"
    snapshot_warnings = [
        line.partition(":")[2].strip()
        for line in headers.splitlines()
        if line.lower().startswith(warning_header)
    ]
    return bool(separator) and snapshot_warnings == [""] and isinstance(json.loads(body), list)


def licenses_approved(report):
    return isinstance(report, dict) and all(
        report.get(category) == [] for category in ("forbidden", "unresolved", "unlicensed")
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("evidence", choices=("snapshot", "licenses"))
    args = parser.parse_args()
    try:
        evidence = sys.stdin.read()
        if args.evidence == "snapshot" and snapshot_complete(evidence):
            return
        if args.evidence == "licenses" and licenses_approved(json.loads(evidence)):
            return
    except (ValueError, UnicodeError):
        pass
    if args.evidence == "snapshot":
        parser.exit(1, "Dependency graph evidence is missing or incomplete. Check the comparison and rerun.\n")
    parser.exit(1, "Dependency license evidence is missing or unapproved. Review the dependency results.\n")


if __name__ == "__main__":
    main()
