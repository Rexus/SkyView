#!/usr/bin/env python3
"""Measure SkyView's source-index HTTP path with disposable copies of bundled models."""

import argparse
from contextlib import contextmanager
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import platform
import shutil
import socket
import statistics
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.parse import quote
from urllib.request import ProxyHandler, Request, build_opener


ROOT = Path(__file__).resolve().parents[1]
PROJECT = "/api/projects/local-benchmark"
FIXTURES = {
    "inspection-drone": ("models/InspectionDrone.sysml", None),
    "inverted-pendulum": ("models/InvertedPendulum.sysml", "models/control/PendulumControl.sysml"),
}
HTTP = build_opener(ProxyHandler({}))


def request(base, path, method="GET", body=None, headers=None, timeout=130):
    data = None if body is None else json.dumps(body, ensure_ascii=False).encode("utf-8")
    req = Request(base + path, data=data, method=method, headers={"Content-Type": "application/json", **(headers or {})})
    try:
        with HTTP.open(req, timeout=timeout) as response:
            return response.read()
    except HTTPError as error:
        detail = error.read(1000).decode("utf-8", errors="replace")
        raise RuntimeError(f"{method} {path}: HTTP {error.code}: {detail}") from error


@contextmanager
def serve(binary, project, workspace):
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        address = f"127.0.0.1:{probe.getsockname()[1]}"
    base = f"http://{address}"
    with tempfile.TemporaryFile(mode="w+b") as log:
        with subprocess.Popen(
            [str(binary), "-addr", address, "-workspace", str(workspace), "-mode", "single-user",
             "-base-path=", "-project", f"benchmark={project}"],
            stdout=log, stderr=subprocess.STDOUT,
        ) as process:
            try:
                deadline = time.monotonic() + 20
                while process.poll() is None and time.monotonic() < deadline:
                    try:
                        health = json.loads(request(base, "/api/health", timeout=1))
                        if health["status"] == "ok" and Path(health["workspace"]).resolve() == workspace:
                            break
                    except (URLError, TimeoutError):
                        pass
                    time.sleep(0.1)
                else:
                    raise RuntimeError("The isolated SkyView server did not start")
                yield base
            except Exception:
                log.seek(0)
                print(log.read().decode("utf-8", errors="replace"), file=sys.stderr, end="")
                raise
            finally:
                if process.poll() is None:
                    process.terminate()
                    try:
                        process.wait(timeout=10)
                    except subprocess.TimeoutExpired:
                        process.kill()
                        process.wait()


def file_path(name):
    return f"{PROJECT}/files/{quote(name, safe='')}"


def measure(base, rows, scenario, name, content, expected_symbol=None):
    started = time.perf_counter_ns()
    retries = 0
    while True:
        try:
            payload = request(base, file_path(name) + "/source-index", "POST", {"content": content})
            break
        except RuntimeError as error:
            response = error.__cause__
            if not isinstance(response, HTTPError) or response.code != 429 or retries == 30:
                raise
            retries += 1
            time.sleep(1)
    elapsed = (time.perf_counter_ns() - started) / 1_000_000
    index = json.loads(payload)
    if not index["symbols"] or not any(site["file"] == name and site["declaration"] for site in index["sites"]):
        raise RuntimeError(f"{scenario}: no indexed declarations for {name}")
    if expected_symbol and not any(symbol["name"] == expected_symbol for symbol in index["symbols"]):
        raise RuntimeError(f"{scenario}: the modified source is missing from the index")
    rows[scenario] = {
        "file": name, "ms": round(elapsed, 3), "responseBytes": len(payload), "symbols": len(index["symbols"]),
        "sites": len(index["sites"]), "truncated": index["truncated"],
        "referencesIncomplete": index["referencesIncomplete"], "busyRetries": retries,
    }
    return payload


def cache_records(project):
    return {path.name: path.stat().st_mtime_ns for path in (project / ".skyview/cache/source-index").glob("*.json")}


def benchmark(binary, fixture, verify_background):
    active, alternate = FIXTURES[fixture]
    bundled = ROOT / "examples" / fixture
    with tempfile.TemporaryDirectory(prefix="skyview-index-bench-") as temporary:
        root = Path(temporary).resolve()
        project, workspace = root / "project", root / "workspace"
        workspace.mkdir()
        shutil.copytree(bundled / "models", project / "models", ignore=shutil.ignore_patterns(".*", "*.json"))
        files = sorted(path for path in project.rglob("*") if path.suffix in {".sysml", ".kerml"})
        inventory = [{"path": path.relative_to(project).as_posix(), "bytes": path.stat().st_size,
                      "sha256": hashlib.sha256(path.read_bytes()).hexdigest()} for path in files]
        rows = {}
        with serve(binary, project, workspace) as base:
            build = json.loads(request(base, "/api/about"))["build"]
            identity = json.loads(request(base, f"{PROJECT}/standards"))
            if identity["state"] != "verified":
                raise RuntimeError(identity.get("error") or "The installed native checker could not be verified")
            saved = json.loads(request(base, file_path(active)))
            source = saved["content"].replace("\r\n", "\n").replace("\r", "\n")
            cold = measure(base, rows, "cold_saved", active, source)
            if measure(base, rows, "repeat_saved", active, source) != cold:
                raise RuntimeError("The unchanged saved file returned a different index")
            if alternate:
                other = json.loads(request(base, file_path(alternate)))["content"].replace("\r\n", "\n").replace("\r", "\n")
                measure(base, rows, "switch_file", alternate, other)
                if measure(base, rows, "return_to_file", active, source) != cold:
                    raise RuntimeError("Returning to the original file changed its index")
            records = cache_records(project)
            if len(records) < (2 if alternate else 1):
                raise RuntimeError("Expected a persisted index for each saved file that was opened")
            draft = source + "\npackage IndexBenchmarkDraft { part def DraftMarker; }\n"
            measure(base, rows, "draft_edit", active, draft, "DraftMarker")
            if cache_records(project) != records or json.loads(request(base, file_path(active)))["revision"] != saved["revision"]:
                raise RuntimeError("Indexing the draft modified the saved source or persisted cache")

        with serve(binary, project, workspace) as base:
            if measure(base, rows, "restart_saved", active, source) != cold or cache_records(project) != records:
                raise RuntimeError("The restarted server did not reuse the original persisted index")
            edited = source + "\npackage IndexBenchmarkSaved { part def SavedMarker; }\n"
            request(base, file_path(active), "PUT", {"content": edited}, {"If-Match": saved["revision"]})
            measure(base, rows, "saved_edit", active, edited, "SavedMarker")
            if len(cache_records(project)) <= len(records):
                raise RuntimeError("The saved edit did not create an index for its new snapshot")
        if verify_background:
            # Start without persisted records and wait for every model index before
            # sending any source-index request. Neither loading a file nor polling
            # an index endpoint should be needed to prepare the project.
            fresh = root / "background-project"
            shutil.copytree(bundled / "models", fresh / "models", ignore=shutil.ignore_patterns(".*", "*.json"))
            started = time.perf_counter_ns()
            with serve(binary, fresh, workspace) as base:
                deadline = time.monotonic() + 120
                while len(cache_records(fresh)) < len(inventory):
                    if time.monotonic() >= deadline:
                        raise RuntimeError("The server did not prepare the project without a source-index request")
                    time.sleep(0.05)
                rows["background_ready"] = {"ms": round((time.perf_counter_ns() - started) / 1_000_000, 3)}
                if measure(base, rows, "first_open_after_background", active, source) != cold:
                    raise RuntimeError("The background index differed from the first-open index")
        return {"files": inventory, "samples": rows,
                "build": {key: build.get(key) for key in ("version", "revision", "sourceState", "official")},
                "standards": {key: identity[key] for key in ("bundle", "lockSHA256", "adapterSHA256")}}


def summarize(runs):
    summary = {}
    for scenario in runs[0]["samples"]:
        values = [run["samples"][scenario]["ms"] for run in runs]
        summary[scenario] = {"minMs": min(values), "medianMs": round(statistics.median(values), 3), "maxMs": max(values)}
    return summary


def host_identity():
    cpu = platform.processor() or platform.machine()
    if Path("/proc/cpuinfo").is_file():
        for line in Path("/proc/cpuinfo").read_text().splitlines():
            if line.startswith("model name"):
                cpu = line.split(":", 1)[1].strip()
                break
    java = os.environ.get("SKYVIEW_SYSML_JAVA") or (str(Path(os.environ["JAVA_HOME"]) / "bin" / "java") if os.environ.get("JAVA_HOME") else "java")
    version = subprocess.run([java, "-version"], capture_output=True, text=True, check=True, timeout=10)
    return {"platform": platform.platform(), "cpu": cpu, "logicalCPUs": os.cpu_count(),
            "java": (version.stderr or version.stdout).splitlines()[0]}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path, help="built SkyView executable or released native binary")
    parser.add_argument("--fixture", choices=tuple(FIXTURES), action="append", help="repeat to select multiple fixtures (default: both)")
    parser.add_argument("--samples", type=int, default=3, help="fresh workspaces per fixture")
    parser.add_argument("--verify-background", action="store_true", help="also measure startup preparation before opening files")
    parser.add_argument("--output", type=Path, default=Path("bin/source-index-benchmark.json"))
    args = parser.parse_args()
    binary = args.binary.resolve()
    if not binary.is_file() or args.samples < 1:
        parser.error("provide an existing executable and at least one sample")
    args.output.parent.mkdir(parents=True, exist_ok=True)
    report = {"schemaVersion": 1, "startedAt": datetime.now(timezone.utc).isoformat(), "status": "running",
              "scope": "Source-index HTTP responses, using fresh project copies and an installed native checker", "fixtures": {}}

    def write_report():
        args.output.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")

    write_report()
    try:
        report["host"] = host_identity()
        for fixture in args.fixture or FIXTURES:
            runs = []
            report["fixtures"][fixture] = {"runs": runs}
            for attempt in range(args.samples):
                print(f"{fixture}: sample {attempt + 1}/{args.samples}", flush=True)
                runs.append(benchmark(binary, fixture, args.verify_background))
            report["fixtures"][fixture]["summary"] = summarize(runs)
        report["status"] = "passed"
    except (Exception, KeyboardInterrupt) as error:
        report.update(status="failed", error=str(error) or type(error).__name__)
        raise
    finally:
        report["finishedAt"] = datetime.now(timezone.utc).isoformat()
        write_report()
    print(f"Report written to {args.output}")


if __name__ == "__main__":
    main()
