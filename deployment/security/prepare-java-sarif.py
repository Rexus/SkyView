"""Verify tracked checkout locations and preserve CodeQL SARIF findings for upload."""

import json
from pathlib import Path
import sys
from urllib.parse import unquote, urlsplit


def prepare(report, tracked_paths, category):
    for run in report["runs"]:
        if run["automationDetails"]["id"] != category.rstrip("/") + "/":
            raise ValueError("unexpected CodeQL analysis category")
        # GitHub uses the checkout path for this relative URI base.
        run.setdefault("originalUriBaseIds", {})["%SRCROOT%"] = {
            "uri": Path.cwd().resolve().as_uri() + "/",
            "description": {"text": "Root of the repository checkout."},
        }
        for result in run["results"]:
            if result.get("baselineState") == "absent":
                continue
            location = result["locations"][0]["physicalLocation"]["artifactLocation"]
            uri = urlsplit(location["uri"])
            if (uri.scheme or uri.netloc or uri.query or uri.fragment
                    or location.get("uriBaseId", "%SRCROOT%") != "%SRCROOT%"
                    or unquote(uri.path, errors="strict") not in tracked_paths):
                raise ValueError("CodeQL finding is outside the tracked Java checkout")
            fingerprint = result.get("partialFingerprints", {}).get("primaryLocationLineHash")
            if not isinstance(fingerprint, str) or not fingerprint.strip():
                raise ValueError("CodeQL finding is missing its primary location fingerprint")
    return report


if __name__ == "__main__":
    sarif_file, tracked_file, analysis_category = sys.argv[1:]
    try:
        report = json.loads(Path(sarif_file).read_text(encoding="utf-8"))
        tracked = set(json.loads(Path(tracked_file).read_text(encoding="utf-8")))
        json.dump(prepare(report, tracked, analysis_category), sys.stdout)
        print()
    except (AttributeError, KeyError, IndexError, OSError, TypeError, ValueError) as error:
        sys.exit(f"Cannot prepare Java SARIF: {error}")
