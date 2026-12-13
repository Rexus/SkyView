#!/usr/bin/env python3
"""Measure SkyView indexing and workbench operations on disposable projects."""

import argparse
from contextlib import contextmanager
from datetime import datetime, timezone
import gzip
import hashlib
import json
import math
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

try:
    import resource
except ImportError:
    resource = None


ROOT = Path(__file__).resolve().parents[1]
PROJECT = "/api/projects/local-benchmark"
FIXTURES = {
    "inspection-drone": ("models/InspectionDrone.sysml", None),
    "inverted-pendulum": ("models/InvertedPendulum.sysml", "models/control/PendulumControl.sysml"),
}
HTTP = build_opener(ProxyHandler({}))
INDEX_WAIT_SECONDS = 120
NAVIGATION_FIXTURE = "synthetic-warm-navigation"
PROJECTION_REVISION_HEADER = "SkyView-Projection-Revision"
SCENE_REVISION_HEADER = "SkyView-Scene-Revision"


def request(base, path, method="GET", body=None, headers=None, timeout=130, timings=None, metadata=None):
    data = None if body is None else json.dumps(body, ensure_ascii=False).encode("utf-8")
    req = Request(base + path, data=data, method=method, headers={"Content-Type": "application/json", **(headers or {})})
    try:
        response = HTTP.open(req, timeout=timeout)
    except HTTPError as error:
        # urllib reports a successful conditional GET as an exception.
        if error.code != 304 or metadata is None:
            detail = error.read(1000).decode("utf-8", errors="replace")
            raise RuntimeError(f"{method} {path}: HTTP {error.code}: {detail}") from error
        response = error
    with response:
        if metadata is not None:
            metadata.update(status=response.status, headers=response.headers)
        if timings is not None:
            for line in response.headers.get_all("Server-Timing", []):
                for metric in line.split(","):
                    name, separator, value = metric.strip().partition(";dur=")
                    if separator:
                        duration = float(value.split(";", 1)[0])
                        if not math.isfinite(duration) or duration < 0:
                            raise ValueError(f"{path}: invalid duration for {name}")
                        timings[name] = duration
        return response.read()


@contextmanager
def serve(binary, project, workspace, secondary=None):
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        address = f"127.0.0.1:{probe.getsockname()[1]}"
    base = f"http://{address}"
    command = [str(binary), "-addr", address, "-workspace", str(workspace), "-mode", "single-user",
               "-base-path=", "-project", f"benchmark={project}"]
    if secondary is not None:
        command.extend(("-project", f"inactive={secondary}"))
    with tempfile.TemporaryFile(mode="w+b") as log:
        with subprocess.Popen(
            command, env={**os.environ, "SKYVIEW_TRANSPORT": "http"},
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
                yield base, process.pid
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


def peak_rss(pid):
    status = Path(f"/proc/{pid}/status")
    if status.is_file():
        for line in status.read_text().splitlines():
            if line.startswith("VmHWM:"):
                return int(line.split()[1])
    return None


def workbench(base, rows, fixture, active, project):
    # A shipped view with named ports and real routing constraints.
    if fixture == "inverted-pendulum":
        active = FIXTURES[fixture][1]
    saved = json.loads(request(base, file_path(active), timeout=15))
    if not saved["model"]["elements"]:
        raise RuntimeError(f"{active}: projection returned no elements")
    timings = {}
    draft = saved["content"] + "\n// Benchmark draft, uncached by the saved model projection.\n"
    checked = json.loads(request(base, file_path(active) + "/validate", "POST",
                                 {"content": draft}, timeout=15, timings=timings))
    if checked["revision"] != hashlib.sha256(draft.encode("utf-8")).hexdigest()[:16]:
        raise RuntimeError(f"{active}: projection did not validate the supplied source revision")
    rows["project_parse"] = {"file": active, "ms": timings["model"], "elements": len(saved["model"]["elements"])}
    if fixture != "inverted-pendulum":
        return None

    source_path = project / active
    view_path = source_path.with_name("." + source_path.stem + ".views.json")
    view_bytes = view_path.read_bytes()
    view_config = json.loads(view_bytes)
    view = next(candidate for candidate in view_config["views"] if candidate["id"] == "control-loop")
    preview = file_path(active) + "/views/preview?view=control-loop"
    headers = {"If-Match": saved["revision"]}

    started = time.perf_counter_ns()
    svg = request(base, preview, "POST", view_config, headers, timeout=15)
    svg_ms = (time.perf_counter_ns() - started) / 1_000_000
    if not svg.startswith(b"<svg") or svg.count(b'data-relation=') != len(view["edges"]):
        raise RuntimeError("The saved SVG dropped a required relationship")
    rows["svg_render"] = {"file": active, "ms": round(svg_ms, 3), "responseBytes": len(svg)}

    timings.clear()
    data = request(base, preview + "&format=scene", "POST", view_config, headers, timeout=15, timings=timings)
    scene = json.loads(data)
    expected_edges = {edge["element"] for edge in view["edges"]}
    if not expected_edges or {edge["key"] for edge in scene["edges"]} != expected_edges:
        raise RuntimeError("The routed scene and the saved view contain different relationships")
    if any(edge.get("unrouted") or len(edge["points"]) < 2 for edge in scene["edges"]):
        raise RuntimeError("A control-loop connector could not be routed")
    if len(scene["nodes"]) != len(view["nodes"]) + len(view.get("boundaries", [])):
        raise RuntimeError("The rendered scene lost diagram nodes")
    if timings["routing"] > timings["scene"] + 0.001:
        raise RuntimeError("The routing duration exceeds the containing scene duration")
    rows["scene_render"] = {"file": active, "ms": timings["scene"], "responseBytes": len(data),
                            "nodes": len(scene["nodes"])}
    rows["connector_route"] = {"file": active, "ms": timings["routing"], "edges": len(expected_edges),
                               "points": sum(len(edge["points"]) for edge in scene["edges"])}
    return {"path": view_path.relative_to(project).as_posix(), "id": view["id"],
            "sha256": hashlib.sha256(view_bytes).hexdigest()}


def measure(base, rows, scenario, name, content, expected_symbol=None):
    started = time.perf_counter_ns()
    deadline = time.monotonic() + INDEX_WAIT_SECONDS
    retries = 0
    while True:
        try:
            payload = request(base, file_path(name) + "/source-index", "POST", {"content": content})
            break
        except RuntimeError as error:
            response = error.__cause__
            if not isinstance(response, HTTPError) or response.code != 429 or time.monotonic() >= deadline:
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
    directory = project / ".skyview/cache/source-index"
    return {path.name: path.stat().st_mtime_ns
            for pattern in ("*.json", "*.json.gz") for path in directory.glob(pattern)}


def index_manifest(project):
    path = project / ".skyview/cache/source-index/incremental.json.gz"
    if not path.is_file():
        return None
    with gzip.open(path, "rt", encoding="utf-8") as source:
        return json.load(source)["index"]


def wait_for_background(project, previous, count, started=None):
    if started is None:
        started = time.monotonic()
    while time.monotonic() - started < INDEX_WAIT_SECONDS:
        current = cache_records(project)
        manifest = index_manifest(project)
        if manifest is not None:
            if current.get("incremental.json.gz") != previous.get("incremental.json.gz") and len(manifest["files"]) == count:
                return round((time.monotonic() - started) * 1000, 3)
        elif len(current.keys() - previous.keys()) >= count:
            return round((time.monotonic() - started) * 1000, 3)
        time.sleep(0.05)
    raise RuntimeError("The server did not prepare the changed snapshot in the background")


def index_status(base, project_url=PROJECT):
    return json.loads(request(base, project_url + "/files")).get("sourceIndex", {})


def wait_for_index_status(base, complete, project_url=PROJECT, timeout=INDEX_WAIT_SECONDS):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        status = index_status(base, project_url)
        if status.get("state") == "ready" and status.get("completed") == complete:
            return status
        time.sleep(0.1)
    raise RuntimeError(f"Background status did not become ready for {project_url}")


def verify_external_changes(base, rows, project, active, source, count):
    definition = project / "IndexBenchmarkExternal.sysml"
    renamed = definition.with_name("IndexBenchmarkRenamed.sysml")
    qualified = "IndexBenchmarkExternal::ExternalModel"
    dependent = source + (
        "\npackage IndexBenchmarkDependencies { "
        "private import IndexBenchmarkExternal::*; part subject : ExternalModel; }\n"
    )
    previous = cache_records(project)
    definition.write_text("package IndexBenchmarkExternal { part def ExternalModel; }\n", encoding="utf-8")
    (project / active).write_text(dependent, encoding="utf-8")
    rows["background_external_create"] = {"ms": wait_for_background(project, previous, count + 1)}
    payload = measure(base, rows, "open_after_external_create", active, dependent)
    assert_external_reference(payload, active, qualified, definition.name)

    previous = cache_records(project)
    definition.rename(renamed)
    rows["background_external_rename"] = {"ms": wait_for_background(project, previous, count + 1)}
    payload = measure(base, rows, "open_after_external_rename", active, dependent)
    assert_external_reference(payload, active, qualified, renamed.name)

    previous = cache_records(project)
    renamed.unlink()
    rows["background_external_delete"] = {"ms": wait_for_background(project, previous, count)}
    payload = measure(base, rows, "open_after_external_delete", active, dependent)
    if any(symbol.get("qualifiedName") == qualified for symbol in json.loads(payload)["symbols"]):
        raise RuntimeError("Deleting the definition left a stale reference in the index")


def assert_external_reference(payload, active, qualified, file):
    index = json.loads(payload)
    target = next((symbol for symbol in index["symbols"] if symbol.get("qualifiedName") == qualified), None)
    if not target or (target.get("location") or {}).get("file") != file or not any(
        site["file"] == active and site["symbol"] == target["id"] and not site["declaration"]
        for site in index["sites"]
    ):
        raise RuntimeError(f"The dependent reference did not resolve to {file}")


def verify_large_project(binary):
    with tempfile.TemporaryDirectory(prefix="skyview-index-large-") as directory:
        root = Path(directory).resolve()
        project, secondary, workspace = (root / name for name in ("project", "inactive", "workspace"))
        for folder in (project, secondary, workspace):
            folder.mkdir()
        sources = {f"Part{i:02}.sysml": f"package Part{i:02} {{ part def Example; }}\n" for i in range(40)}
        for name, body in sources.items():
            (project / name).write_text(body, encoding="utf-8")
        (secondary / "Independent.sysml").write_text("package Independent;\n", encoding="utf-8")
        (project / "README.md").write_text("Supporting project documentation.\n", encoding="utf-8")
        (project / ".env").write_text("DUMMY_TEST_VALUE=excluded\n", encoding="utf-8")
        rows = {"files": len(sources), "inactiveProjectFiles": 1}
        usage_before = resource.getrusage(resource.RUSAGE_CHILDREN) if resource else None
        started = time.monotonic()
        with serve(binary, project, workspace, secondary) as (base, _):
            rows["inactive_ready_ms"] = wait_for_background(secondary, {}, 1, started)
            rows["background_ready_ms"] = wait_for_background(project, {}, len(sources), started)
            ready = wait_for_index_status(base, len(sources))
            rows["cold_native_runs"] = ready["nativeRuns"]
            rows["cold_indexed_files"] = ready["indexedFiles"]
            inventory = json.loads(request(base, PROJECT + "/source-index/inventory"))
            paths = {entry["name"]: entry["kind"] for entry in inventory["files"]}
            if inventory["state"] != "ready" or paths.get("README.md") != "supporting" or ".env" in paths:
                raise RuntimeError("The background project inventory has the wrong scope")
            records = cache_records(project)
            name, content = next(reversed(sources.items()))
            document = json.loads(request(base, file_path(name)))
            request(base, file_path(name) + "/diagram/nodes", headers={"If-Match": document["revision"]})
            measure(base, rows, "open_last_file", name, content)
            measure(base, rows, "open_first_file", next(iter(sources)), next(iter(sources.values())))
            if cache_records(project) != records or index_status(base)["nativeRuns"] != ready["nativeRuns"]:
                raise RuntimeError("Opening prewarmed files rebuilt the large-project index")
            rows["navigation_native_runs"] = 0
            measure(base, rows, "draft_edit", name, content.replace("Example", "DraftExample"), "DraftExample")
            draft = index_status(base)
            rows["draft_indexed_files"] = draft["indexedFiles"] - ready["indexedFiles"]
            if rows["draft_indexed_files"] != 1 or cache_records(project) != records:
                raise RuntimeError("Draft indexing rebuilt an unrelated file or changed the saved cache")
            created = json.loads(request(base, "/api/projects", "POST", {"name": "Background index test"}))
            created_at = time.monotonic()
            wait_for_index_status(base, 1, f"/api/projects/{created['id']}")
            rows["new_project_ready_ms"] = round((time.monotonic() - created_at) * 1000, 3)
        started = time.monotonic()
        with serve(binary, project, workspace, secondary) as (base, _):
            ready = wait_for_index_status(base, len(sources))
            rows["warm_native_runs"] = ready["nativeRuns"]
            rows["warm_indexed_files"] = ready["indexedFiles"]
            measure(base, rows, "restart_last_file", name, content)
            rows["warm_start_and_open_ms"] = round((time.monotonic() - started) * 1000, 3)
            if cache_records(project) != records or ready["nativeRuns"] != 0:
                raise RuntimeError("Warm startup rebuilt the large-project index")
            manifest = index_manifest(project)
            cache = project / ".skyview/cache/source-index"
            record = cache / (manifest["files"][name]["chunk"] + ".chunk.gz")
            record.write_bytes(b"corrupt disposable benchmark cache")
            recheck_at = time.monotonic()
            request(base, PROJECT + "/source-index/retry", "POST")
            recovered = wait_for_index_status(base, len(sources))
            if recovered["nativeRuns"] == 0 or record.read_bytes() == b"corrupt disposable benchmark cache":
                raise RuntimeError("Manual recheck did not repair the cache")
            rows["cache_recovery_ms"] = round((time.monotonic() - recheck_at) * 1000, 3)
            rows["cache_recovery_indexed_files"] = recovered["indexedFiles"] - ready["indexedFiles"]
            if rows["cache_recovery_indexed_files"] != 1:
                raise RuntimeError("Index repair regenerated an unrelated file")

            replacement = project / ".editor-replacement"
            replacement.write_text(content.replace("Example", "Revised"), encoding="utf-8")
            repaired_records = cache_records(project)
            edited_at = time.monotonic()
            replacement.replace(project / name)
            rows["incremental_edit_ms"] = wait_for_background(project, repaired_records, len(sources), edited_at)
            edited = wait_for_index_status(base, len(sources))
            rows["incremental_indexed_files"] = edited["indexedFiles"] - recovered["indexedFiles"]
            rows["edit_watch_events"] = edited["watchEvents"] - recovered["watchEvents"]
            if rows["incremental_indexed_files"] != 1:
                raise RuntimeError("An independent edit regenerated an unrelated file")
        cache = project / ".skyview/cache/source-index"
        rows["cache_bytes"] = sum(path.stat().st_size for path in cache.glob("*.gz"))
        if usage_before and resource:
            usage = resource.getrusage(resource.RUSAGE_CHILDREN)
            rows["child_cpu_seconds"] = round(usage.ru_utime + usage.ru_stime - usage_before.ru_utime - usage_before.ru_stime, 3)
            rows["child_peak_rss_kib"] = usage.ru_maxrss // 1024 if sys.platform == "darwin" else usage.ru_maxrss
        return rows


def write_navigation_models(project):
    models = project / "models"
    models.mkdir(parents=True)
    # Keep the source above 4 MiB without creating thousands of extra model elements.
    comments = "// Public synthetic project documentation for navigation measurements.\n" * 1600
    files = []
    for number in range(40):
        package = f"Navigation{number:02}"
        path = models / f"{package}.sysml"
        source = f"""package {package} {{
    part def Component;
    part def Assembly {{
        part sender : Navigation39::Component;
        part receiver : Component;
        dependency transferPath from sender to receiver;
    }}
}}
{comments}""".encode("utf-8")
        path.write_bytes(source)
        files.append({"path": path.relative_to(project).as_posix(), "bytes": len(source),
                      "sha256": hashlib.sha256(source).hexdigest()})
    return files


def write_navigation_support_files(project, count):
    paths = []
    fingerprint = hashlib.sha256()
    for number in range(count):
        relative = f"support/group-{number // 50:04d}/note-{number:05d}.md"
        file = project / relative
        if number % 50 == 0:
            file.parent.mkdir(parents=True)
        data = f"# Supporting note {number}\n".encode("utf-8")
        file.write_bytes(data)
        paths.append(relative)
        fingerprint.update(relative.encode("utf-8") + b"\0" + data + b"\0")
    return paths, fingerprint.hexdigest()


def write_navigation_views(project, first):
    subject = Path(first).stem + "::Assembly"
    sender, receiver = subject + "::sender", subject + "::receiver"
    left = {"element": sender, "x": 40, "y": 60, "width": 180, "height": 110}
    right = {**left, "element": receiver, "x": 380}
    route = {"element": subject + "::transferPath", "from": sender, "to": receiver, "points": [[220, 115], [380, 115]],
             "label": [300, 103]}
    common = {"owner": ".", "subject": subject, "width": 650, "height": 330, "presentation": True}
    config = {"version": 2, "views": [
        {**common, "id": "overview", "title": "Assembly overview", "nodes": [left, right], "edges": [route]},
        {**common, "id": "detail", "title": "Sender detail", "nodes": [left], "edges": []},
    ]}
    path = (project / first).with_name(f".{Path(first).stem}.views.json")
    path.write_text(json.dumps(config) + "\n", encoding="utf-8", newline="\n")
    return config, {"path": path.relative_to(project).as_posix(), "sha256": hashlib.sha256(path.read_bytes()).hexdigest()}


def navigation_request(base, measurements, operation, path, *, file=None, view=None, method="GET", body=None,
                       headers=None, cache=None):
    timings = {}
    metadata = {}
    previous = cache.get(path) if cache is not None else None
    validator = "ETag" if method == "GET" else SCENE_REVISION_HEADER
    if previous:
        condition = "If-None-Match" if method == "GET" else SCENE_REVISION_HEADER
        headers = {**(headers or {}), condition: previous[0]}
    measurement = {"operation": operation, "serverTimingMs": timings}
    if file:
        measurement["file"] = file
    if view:
        measurement["view"] = view
    if headers and PROJECTION_REVISION_HEADER in headers:
        measurement["projectionRevisionSent"] = True
    measurements.append(measurement)
    started = time.perf_counter_ns()
    try:
        payload = request(base, path, method, body, headers, timings=timings, metadata=metadata)
    except RuntimeError as error:
        if isinstance(error.__cause__, HTTPError):
            measurement["httpStatus"] = error.__cause__.code
        raise
    finally:
        measurement["ms"] = round((time.perf_counter_ns() - started) / 1_000_000, 3)
    measurement["responseBytes"] = len(payload)
    measurement["httpStatus"] = metadata["status"]
    tag = metadata["headers"].get(validator)
    if metadata["status"] in (204, 304):
        if not previous or previous[0] != tag or payload or metadata["status"] != (304 if method == "GET" else 204):
            raise RuntimeError(f"{path}: invalid confirmation of cached response")
        return previous[1]
    value = json.loads(payload)
    if cache is not None and tag:
        cache[path] = (tag, value)
    return value


def open_navigation_model(base, requests, file, projection_revision, cache):
    name = file["path"]
    path = file_path(name)
    subject = Path(name).stem + "::Assembly"
    headers = {PROJECTION_REVISION_HEADER: projection_revision or "observed"}
    document = navigation_request(base, requests, "model_file", path, file=name, headers=headers, cache=cache)
    source = document["content"]
    fingerprint = hashlib.sha256(source.encode("utf-8")).hexdigest()
    projected = {element["id"]: element for element in document["model"]["elements"]}
    if (document["name"] != name or fingerprint != file["sha256"] or document["revision"] != fingerprint[:16] or
            projected.get(subject + "::sender", {}).get("typeId") != "Navigation39::Component"):
        raise RuntimeError(f"{name}: incorrect model revision or sibling type projection")
    revision = document.get("projectionRevision")
    headers = {"If-Match": document["revision"]}
    if revision:
        headers[PROJECTION_REVISION_HEADER] = revision
    nodes = navigation_request(base, requests, "automatic_nodes", path + "/diagram/nodes", file=name, headers=headers)
    if not all(subject + "::" + item in nodes for item in ("sender", "receiver")):
        raise RuntimeError(f"{name}: automatic view dropped a model node")
    index = navigation_request(base, requests, "source_index", path + "/source-index",
                               file=name, method="POST", body={"content": source})
    if not any(site["file"] == name and site["declaration"] for site in index["sites"]):
        raise RuntimeError(f"{name}: cached index is missing the active declarations")
    return revision


def navigation_index_observation(reply):
    status = reply["sourceIndex"]
    keys = ("state", "completed", "total", "nativeRuns", "indexedFiles", "watchEvents", "watching")
    return {"revision": reply.get("sourceRevision"), **{key: status.get(key) for key in keys}}


def warm_navigation(binary, sample, support_count=0):
    with tempfile.TemporaryDirectory(prefix="skyview-warm-navigation-") as temporary:
        root = Path(temporary).resolve()
        project, workspace = root / "project", root / "workspace"
        workspace.mkdir()
        files = write_navigation_models(project)
        supporting, support_hash = write_navigation_support_files(project, support_count)
        active = files[:4]
        first = active[0]["path"]
        config, view_file = write_navigation_views(project, first)
        requests = []
        sample.update(files=files, view=view_file, bytes=sum(file["bytes"] for file in files), requests=requests)
        if supporting:
            sample["supportingFiles"] = {"count": len(supporting), "sha256": support_hash}
        started = time.monotonic()
        with serve(binary, project, workspace) as (base, pid):
            build = json.loads(request(base, "/api/about"))["build"]
            sample["build"] = {key: build.get(key) for key in (
                "version", "tag", "revision", "sourceState", "official", "goVersion", "executableSHA256")}
            identity = json.loads(request(base, f"{PROJECT}/standards"))
            if identity["state"] != "verified":
                raise RuntimeError(identity.get("error") or "The installed native checker could not be verified")
            sample["standards"] = {key: identity[key] for key in ("bundle", "lockSHA256", "adapterSHA256", "runtimeSHA256")}
            wait_for_index_status(base, len(files))
            sample["backgroundReadyMs"] = round((time.monotonic() - started) * 1000, 3)
            file_list = f"{PROJECT}/files?observed=1"
            before = navigation_request(base, requests, "model_list", file_list)
            sample["indexBefore"] = navigation_index_observation(before)
            tree = navigation_request(base, requests, "project_tree", f"{PROJECT}/tree?observed=1")
            if supporting:
                listed = [entry["name"] for entry in tree["entries"]
                          if entry["kind"] == "file" and entry["name"].startswith("support/")]
                if sorted(listed) != supporting:
                    raise RuntimeError("The project tree did not preserve the synthetic supporting files")
            cache = {}
            projection_revision = None
            for file in [*active, *active, active[0]]:
                projection_revision = open_navigation_model(base, requests, file, projection_revision, cache)
            path = file_path(first) + "/views"
            if navigation_request(base, requests, "saved_views", path, file=first) != config:
                raise RuntimeError(f"{first}: saved layouts differ from the fixture")
            headers = {"If-Match": active[0]["sha256"][:16]}
            if projection_revision:
                headers[PROJECTION_REVISION_HEADER] = projection_revision
            for view in (config["views"][0], config["views"][1], config["views"][0]):
                preview = path + "/preview?format=scene&view=" + view["id"]
                scene = navigation_request(base, requests, "saved_scene", preview, file=first, view=view["id"],
                                           method="POST", body=config, headers=headers, cache=cache)
                if ({node["key"] for node in scene["nodes"]} != {node["element"] for node in view["nodes"]} or
                    {edge["key"] for edge in scene["edges"]} != {edge["element"] for edge in view["edges"]}):
                    raise RuntimeError(f"{first}: saved scene {view['id']} differs from its selected layout")
            after = navigation_request(base, requests, "model_list", file_list)
            sample["indexAfter"] = navigation_index_observation(after)
            sample["workbenchPeakRSSKiB"] = peak_rss(pid)

    initial, final = sample["indexBefore"], sample["indexAfter"]
    sample["navigationNativeRuns"] = final["nativeRuns"] - initial["nativeRuns"]
    sample["navigationIndexedFiles"] = final["indexedFiles"] - initial["indexedFiles"]
    sample["projectionRevisionRequests"] = sum(row.get("projectionRevisionSent", False) for row in requests)
    durations = {}
    for row in requests:
        durations.setdefault(row["operation"], []).append(row["ms"])
    sample["samples"] = {operation: {"ms": round(statistics.median(values), 3)} for operation, values in durations.items()}


def verify_warm_navigation(sample):
    requests = sample["requests"]
    model_statuses = [row["httpStatus"] for row in requests if row["operation"] == "model_file"]
    scene_statuses = [row["httpStatus"] for row in requests if row["operation"] == "saved_scene"]
    confirmed_bytes = sum(row["responseBytes"] for row in requests if row["httpStatus"] in (204, 304))
    before, after = sample["indexBefore"], sample["indexAfter"]
    passed = (model_statuses == [200] * 4 + [304] * 5 and scene_statuses == [200, 200, 204]
              and confirmed_bytes == 0 and sample["navigationNativeRuns"] == 0
              and sample["navigationIndexedFiles"] == 0 and before["state"] == after["state"] == "ready"
              and bool(before["revision"]) and before["revision"] == after["revision"])
    sample["reuseVerification"] = {
        "passed": passed, "modelHTTPStatuses": model_statuses, "sceneHTTPStatuses": scene_statuses,
        "confirmedResponseBytes": confirmed_bytes,
    }
    if not passed:
        raise RuntimeError(
            "Warm navigation requires five cached model visits (304), one cached scene (204), "
            "empty conditional response bodies and no native indexing on an unchanged, ready snapshot"
        )


def benchmark(binary, fixture, verify_background, workload):
    active, alternate = FIXTURES[fixture]
    bundled = ROOT / "examples" / fixture
    with tempfile.TemporaryDirectory(prefix="skyview-index-bench-") as temporary:
        root = Path(temporary).resolve()
        project, workspace = root / "project", root / "workspace"
        workspace.mkdir()
        ignore = shutil.ignore_patterns(".skyview") if workload != "index" else shutil.ignore_patterns(".*", "*.json")
        shutil.copytree(bundled / "models", project / "models", ignore=ignore)
        files = sorted(path for path in project.rglob("*") if path.suffix in {".sysml", ".kerml"})
        inventory = [{"path": path.relative_to(project).as_posix(), "bytes": path.stat().st_size,
                      "sha256": hashlib.sha256(path.read_bytes()).hexdigest()} for path in files]
        sample = {"files": inventory, "samples": {}}
        rows = sample["samples"]
        with serve(binary, project, workspace) as (base, pid):
            build = json.loads(request(base, "/api/about"))["build"]
            sample["build"] = {key: build.get(key) for key in
                               ("version", "tag", "revision", "sourceState", "official", "goVersion", "executableSHA256")}
            if workload != "index":
                view = workbench(base, rows, fixture, active, project)
                if view:
                    sample["view"] = view
                sample["workbenchPeakRSSKiB"] = peak_rss(pid)
            if workload == "workbench":
                return sample
            identity = json.loads(request(base, f"{PROJECT}/standards"))
            if identity["state"] != "verified":
                raise RuntimeError(identity.get("error") or "The installed native checker could not be verified")
            sample["standards"] = {key: identity[key] for key in
                                   ("bundle", "lockSHA256", "adapterSHA256", "runtimeSHA256")}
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
            manifest = index_manifest(project)
            cached_files = len(manifest["files"]) if manifest else len(records)
            if cached_files < (2 if alternate else 1):
                raise RuntimeError("Expected a persisted index for each saved file that was opened")
            draft = source + "\npackage IndexBenchmarkDraft { part def DraftMarker; }\n"
            measure(base, rows, "draft_edit", active, draft, "DraftMarker")
            if cache_records(project) != records or json.loads(request(base, file_path(active)))["revision"] != saved["revision"]:
                raise RuntimeError("Indexing the draft modified the saved source or persisted cache")
            sample["indexPeakRSSKiB"] = peak_rss(pid)

        with serve(binary, project, workspace) as (base, pid):
            if measure(base, rows, "restart_saved", active, source) != cold or cache_records(project) != records:
                raise RuntimeError("The restarted server did not reuse the original persisted index")
            edited = source + "\npackage IndexBenchmarkSaved { part def SavedMarker; }\n"
            request(base, file_path(active), "PUT", {"content": edited}, {"If-Match": saved["revision"]})
            measure(base, rows, "saved_edit", active, edited, "SavedMarker")
            if cache_records(project) == records:
                raise RuntimeError("The saved edit did not create an index for its new snapshot")
            sample["restartPeakRSSKiB"] = peak_rss(pid)
        if verify_background:
            # Start without persisted records and wait for every model index before
            # sending any source-index request. Neither loading a file nor polling
            # an index endpoint should be needed to prepare the project.
            fresh = root / "background-project"
            shutil.copytree(bundled / "models", fresh / "models", ignore=shutil.ignore_patterns(".*", "*.json"))
            started = time.monotonic()
            with serve(binary, fresh, workspace) as (base, pid):
                rows["background_ready"] = {"ms": wait_for_background(fresh, {}, len(inventory), started)}
                records = cache_records(fresh)
                if measure(base, rows, "first_open_after_background", active, source) != cold:
                    raise RuntimeError("The background index differed from the first-open index")
                if cache_records(fresh) != records:
                    raise RuntimeError("Opening the prepared file rewrote the persisted index")
                verify_external_changes(base, rows, fresh, active, source, len(inventory))
                sample["backgroundPeakRSSKiB"] = peak_rss(pid)
        return sample


def summarize(runs):
    summary = {}
    for scenario in runs[0]["samples"]:
        values = [run["samples"][scenario]["ms"] for run in runs]
        summary[scenario] = {"minMs": min(values), "medianMs": round(statistics.median(values), 3), "maxMs": max(values)}
    return summary


def host_identity(include_java):
    cpu = platform.processor() or platform.machine()
    if Path("/proc/cpuinfo").is_file():
        for line in Path("/proc/cpuinfo").read_text().splitlines():
            if line.startswith("model name"):
                cpu = line.split(":", 1)[1].strip()
                break
    host = {"platform": platform.platform(), "cpu": cpu, "logicalCPUs": os.cpu_count(),
            "python": platform.python_version()}
    meminfo = Path("/proc/meminfo")
    if meminfo.is_file():
        host["memoryKiB"] = int(meminfo.read_text().splitlines()[0].split()[1])
    if include_java:
        java = os.environ.get("SKYVIEW_SYSML_JAVA") or (str(Path(os.environ["JAVA_HOME"]) / "bin" / "java") if os.environ.get("JAVA_HOME") else "java")
        version = subprocess.run([java, "-version"], capture_output=True, text=True, check=True, timeout=10)
        host["java"] = (version.stderr or version.stdout).splitlines()[0]
    return host


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path, help="built SkyView executable or released native binary")
    parser.add_argument("--fixture", choices=tuple(FIXTURES), action="append", help="repeat to select multiple fixtures (default: both)")
    parser.add_argument("--samples", type=int, default=3, help="fresh workspaces per fixture")
    parser.add_argument("--verify-background", action="store_true",
                        help="also measure background indexing at startup and after external file changes")
    parser.add_argument("--verify-large-project", action="store_true",
                        help="also verify a 40-file project and an inactive second project")
    parser.add_argument("--verify-warm-navigation", action="store_true",
                        help="require unchanged model and scene reuse without additional native indexing")
    parser.add_argument("--navigation-support-files", type=int, default=0,
                        help="number of synthetic supporting files for the warm navigation fixture")
    workload = parser.add_mutually_exclusive_group()
    workload.add_argument("--workbench", dest="workload", action="store_const", const="all",
                          help="also sample model parsing, saved views and process memory")
    workload.add_argument("--workbench-only", dest="workload", action="store_const", const="workbench",
                          help="run the parse, render and routing smoke checks without a native toolchain")
    workload.add_argument("--warm-navigation-only", dest="workload", action="store_const", const="warm-navigation",
                          help="measure repeated model and diagram requests after indexing a synthetic project")
    parser.set_defaults(workload="index")
    parser.add_argument("--output", type=Path, default=Path("bin/source-index-benchmark.json"))
    args = parser.parse_args()
    binary = args.binary.resolve()
    if not binary.is_file() or args.samples < 1:
        parser.error("provide an existing executable and at least one sample")
    if args.workload == "workbench" and (args.verify_background or args.verify_large_project):
        parser.error("background and large-project checks require native indexing")
    if args.workload == "workbench" and args.verify_warm_navigation:
        parser.error("strict warm navigation requires native indexing")
    if args.workload == "warm-navigation" and (args.fixture or args.verify_background or args.verify_large_project):
        parser.error("warm navigation uses its own synthetic fixture and prepares its index before measuring")
    if args.navigation_support_files < 0 or (args.navigation_support_files and
            args.workload != "warm-navigation" and not args.verify_warm_navigation):
        parser.error("--navigation-support-files needs a nonnegative count and a warm navigation fixture")
    args.output.parent.mkdir(parents=True, exist_ok=True)
    scope = "Disposable bundled projects and their saved views on an isolated loopback server"
    if args.workload == "warm-navigation":
        scope = "Warm model and view HTTP navigation on an isolated synthetic project"
    report = {"schemaVersion": 1, "startedAt": datetime.now(timezone.utc).isoformat(), "status": "running",
              "scope": scope,
              "configuration": {"workload": args.workload, "samplesPerFixture": args.samples,
                                "background": args.verify_background, "largeProject": args.verify_large_project,
                                "fixtureStorage": tempfile.gettempdir()}, "fixtures": {}}
    if args.workload == "warm-navigation" or args.verify_warm_navigation:
        report["configuration"].update(verifyWarmNavigation=args.verify_warm_navigation,
                                       navigationSupportFiles=args.navigation_support_files)

    def write_report():
        args.output.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")

    write_report()
    try:
        report["host"] = host_identity(args.workload != "workbench")
        fixtures = (NAVIGATION_FIXTURE,) if args.workload == "warm-navigation" else tuple(args.fixture or FIXTURES)
        if args.verify_warm_navigation and NAVIGATION_FIXTURE not in fixtures:
            fixtures += (NAVIGATION_FIXTURE,)
        for fixture in fixtures:
            runs = []
            report["fixtures"][fixture] = {"runs": runs}
            for attempt in range(args.samples):
                print(f"{fixture}: sample {attempt + 1}/{args.samples}", flush=True)
                if fixture == NAVIGATION_FIXTURE:
                    sample = {}
                    runs.append(sample)  # Keep completed measurements in the report if a request fails.
                    warm_navigation(binary, sample, args.navigation_support_files)
                    if args.verify_warm_navigation:
                        verify_warm_navigation(sample)
                else:
                    runs.append(benchmark(binary, fixture, args.verify_background, args.workload))
            report["fixtures"][fixture]["summary"] = summarize(runs)
        if args.verify_large_project:
            print("40-file project and inactive project", flush=True)
            report["largeProject"] = verify_large_project(binary)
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
