#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail

tests_dir=$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
exec python3 -B - "$tests_dir" "$@" <<'PY'
import argparse
import copy
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import time


OLD_PATH = "/order-status"
NEW_PATH = "/orders/status-v2"
SUBJECT = "Storefront::Gateway::statusAPI"
CONNECTION = "Storefront::StorefrontSystem::statusToCustomer"
MODEL = "models/Storefront.sysml"
INPUTS = (".skyview.methodology.json", "skyview.standards.json", "models", "src", "licenses", "LICENSE")


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def sha256(file):
    return hashlib.sha256(file.read_bytes()).hexdigest()


def fileset(directory, paths):
    hashes = {}
    for path in paths:
        entry = directory / path
        require(entry.exists() and not entry.is_symlink(), f"expected local input: {entry}")
        for file in entry.rglob("*") if entry.is_dir() else (entry,):
            require(not file.is_symlink() and (file.is_dir() or file.is_file()), f"unexpected input: {file}")
            if file.is_file():
                hashes[file.relative_to(directory).as_posix()] = sha256(file)
    return hashes


def read_json(path):
    return json.loads(path.read_bytes())


def write_json(path, value):
    path.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n", encoding="utf-8")


def group_exists(pgid):
    try:
        os.killpg(pgid, 0)
    except ProcessLookupError:
        return False
    return True


def run_cli(artifact, project, binaries, timeout, commands, label, action, *options, status=0):
    binary, toolchain, java = binaries
    args = [str(binary), "repo", action, "-project-dir", str(project), "-timeout", f"{timeout}s", *options]
    env = dict(os.environ, SKYVIEW_SYSML_HOME=str(toolchain), SKYVIEW_SYSML_JAVA=str(java),
               SKYVIEW_SYSML_PROFILES="", SKYVIEW_OFFLINE="1")
    stdout = artifact / (label + ".json")
    stderr = artifact / (label + ".stderr")
    receipt = {"label": label, "argv": args, "expectedExit": status, "timeoutSeconds": timeout + 15}
    commands.append(receipt)
    with stdout.open("wb") as out, stderr.open("wb") as err:
        process = subprocess.Popen(args, cwd=project, stdout=out, stderr=err, env=env, start_new_session=True)
        try:
            process.wait(timeout=timeout + 15)
        finally:
            alive = group_exists(process.pid)
            if alive:
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                process.wait(timeout=5)
                deadline = time.monotonic() + 2
                while group_exists(process.pid) and time.monotonic() < deadline:
                    time.sleep(0.05)
            receipt.update(exit=process.returncode, requiredGroupCleanup=alive, groupGone=not group_exists(process.pid))
    require(not alive and receipt["groupGone"], f"{label}: owned child group survived the CLI")
    require(process.returncode == status, f"{label}: expected exit {status}, received {process.returncode}; see {stderr}")
    return read_json(stdout)


def binding(contract):
    matches = [
        mapping for mapping in contract["mappings"]
        if mapping["kind"] == "SkyViewAaC::Core::InterfaceBinding" and mapping["subject"]["qualifiedName"] == SUBJECT
    ]
    require(len(matches) == 1, f"expected one native InterfaceBinding for {SUBJECT}")
    return matches[0]


def status_provider(topology):
    matches = [entry for entry in topology["connections"] if entry["relationship"]["qualifiedName"] == CONNECTION]
    require(len(matches) == 1, f"expected one native connector {CONNECTION}")
    return matches[0]["provider"]


def require_verified(report, label):
    require(report["passed"] and report["nativeValidation"] == "passed" and
            report["artifactState"]["state"] == "current" and not report["openAPIFindings"] and
            not report.get("topologyFinding"), f"{label} did not verify")


def observed_operation(document, path):
    operation = document["paths"][path]["get"]
    require(operation["operationId"] == "observeOrder", "regeneration changed operation identity")
    require(operation["parameters"] == [
        {"name": "orderKey", "in": "query", "required": True, "schema": {"type": "string"}}
    ], "regeneration changed the required orderKey query")
    schema = operation["responses"]["200"]["content"]["application/json"]["schema"]
    fields = {"orderKey": "string", "receiptId": "string", "sku": "string", "quantity": "integer"}
    require(schema["type"] == "object" and schema["additionalProperties"] is False
            and schema["properties"] == {name: {"type": kind} for name, kind in fields.items()}
            and set(schema["required"]) == set(fields), "regeneration changed the structured 200 response")


def rehearse(reference, evidence, binaries, timeout, result, read_routes):
    inputs = fileset(reference, INPUTS)
    project = evidence / "storefront"
    project.mkdir()
    for path in INPUTS:
        source = reference / path
        if source.is_dir():
            shutil.copytree(source, project / path)
        else:
            shutil.copy2(source, project / path)
    require(fileset(project, INPUTS) == inputs, "scratch copy differs from the public fixture")
    write_json(evidence / "original-inputs.json", inputs)

    def cli(label, action, *options, status=0):
        return run_cli(evidence, project, binaries, timeout, result["commands"], label, action, *options, status=status)

    model = project / MODEL
    generated = project / "generated/aac"
    openapi = generated / "gateway/openapi.json"
    topology = generated / "http-topology.json"
    baseline = cli("baseline-contract", "contract")
    require(baseline["standardsLockSHA256"] == read_json(project / "skyview.standards.json")["lockSHA256"],
            "native contract did not use the project pin")
    require(binding(baseline)["properties"]["endpoint"] == {"kind": "string", "value": OLD_PATH},
            "fixture no longer uses the expected baseline endpoint")
    initial = cli("baseline-generate", "generate", "-apply")
    require(initial["state"] == "current" and initial["applied"], "baseline was not freshly published")
    require_verified(cli("baseline-verify", "verify"), "baseline")
    initial_files = fileset(generated, (".",))
    initial_openapi, initial_topology = read_json(openapi), read_json(topology)
    observed_operation(initial_openapi, OLD_PATH)
    require(read_routes(topology, openapi)["statusToCustomer"] == OLD_PATH, "baseline connector selected the wrong route")

    before_model = model.read_bytes()
    old_binding = f'endpoint = "{OLD_PATH}";'.encode()
    new_binding = f'endpoint = "{NEW_PATH}";'.encode()
    require(before_model.count(old_binding) == 1, "expected one source anchor for the endpoint edit")
    model.write_bytes(before_model.replace(old_binding, new_binding))
    changed = cli("changed-contract", "contract")
    expected = copy.deepcopy(baseline)
    expected["sourceSHA256"] = changed["sourceSHA256"]
    binding(expected)["properties"]["endpoint"]["value"] = NEW_PATH
    require(changed["sourceSHA256"] != baseline["sourceSHA256"] and changed == expected,
            "native contract changed outside the selected endpoint")
    result["nativeIdentity"] = {key: baseline[key] for key in ("standardsLockSHA256", "checkerSHA256",
                                                                 "adapterSHA256", "libraryVersion", "librarySHA256")}
    result["sourceSHA256"] = {"baseline": baseline["sourceSHA256"], "changed": changed["sourceSHA256"]}

    stale = cli("refuse-stale-verify", "verify", status=1)
    require(stale["nativeValidation"] == "passed" and not stale["passed"] and stale["artifactState"]["state"] == "drift"
            and stale.get("topologyFinding", "").startswith("Published HTTP connections or allocations differ")
            and any(item["rule"] == "openapi-path-missing" and item["subject"] == SUBJECT and item["path"] == NEW_PATH
                    for item in stale["openAPIFindings"]), "stale output was not refused for the changed route")
    refused = cli("refuse-first-publication", "generate", "-apply", status=1)
    require(refused["state"] == "drift" and not refused["canPublish"] and not refused["applied"],
            "first publication unexpectedly replaced an existing tree")
    preview = cli("sync-preview", "sync")
    require(preview["state"] == "drift" and preview["canSync"] and not preview["applied"]
            and preview["inputSHA256"] != initial["inputSHA256"]
            and preview["publishedInputSHA256"] == initial["inputSHA256"]
            and fileset(generated, (".",)) == initial_files,
            "sync preview did not preserve the old, verified publication")
    synced = cli("sync-apply", "sync", "-apply")
    require(synced["state"] == "current" and synced["applied"] and synced["inputSHA256"] == preview["inputSHA256"]
            and not synced.get("recoveryPath"), "sync did not publish the reviewed candidate")
    backup_rel = Path(synced["backupPath"])
    require(len(backup_rel.parts) == 3 and backup_rel.parts[0] == "generated" and
            backup_rel.parts[1].startswith(".skyview-aac-") and backup_rel.name == "previous", "unexpected backup path")
    backup = project / backup_rel
    require(backup.resolve().is_relative_to((project / "generated").resolve()) and
            fileset(backup, (".",)) == initial_files, "backup did not preserve the complete prior publication")

    require_verified(cli("changed-verify", "verify"), "regenerated publication")
    regenerated_files = fileset(generated, (".",))
    repeat = cli("repeat-sync", "sync", "-apply")
    require(repeat["state"] == "current" and not repeat["applied"] and not repeat.get("backupPath")
            and fileset(generated, (".",)) == regenerated_files, "repeat sync was not a byte-identical no-op")
    observed_operation(read_json(openapi), NEW_PATH)
    require(read_routes(topology, openapi)["statusToCustomer"] == NEW_PATH, "regenerated connector selected the wrong route")
    expected_openapi = copy.deepcopy(initial_openapi)
    expected_openapi["paths"][NEW_PATH] = expected_openapi["paths"].pop(OLD_PATH)
    expected_topology = copy.deepcopy(initial_topology)
    status_provider(expected_topology)["path"] = NEW_PATH
    require(read_json(openapi) == expected_openapi and read_json(topology) == expected_topology,
            "published OpenAPI or topology changed outside the selected route")
    changed_inputs = {**inputs, MODEL: sha256(model)}
    require(fileset(project, INPUTS) == changed_inputs, "generation modified developer-owned or unrelated project files")

    original_openapi = openapi.read_bytes()
    try:
        tampered = read_json(openapi)
        tampered["paths"][NEW_PATH]["get"]["parameters"][0]["required"] = False
        input_file = evidence / "tampered-openapi.json"
        write_json(input_file, tampered)
        shutil.copyfile(input_file, openapi)
        report = cli("refuse-openapi-drift", "verify", status=1)
        require(report["nativeValidation"] == "passed" and not report["passed"]
                and report["artifactState"]["state"] == "blocked" and not report.get("topologyFinding")
                and len(report["openAPIFindings"]) == 1
                and any(item["rule"] == "openapi-query" and item["subject"] == SUBJECT and item["path"] == NEW_PATH
                        and item["operationId"] == "observeOrder" for item in report["openAPIFindings"]),
                "CLI did not independently detect the optional query parameter")
    finally:
        openapi.write_bytes(original_openapi)

    original_topology = topology.read_bytes()
    try:
        tampered = read_json(topology)
        status_provider(tampered)["path"] = OLD_PATH
        input_file = evidence / "tampered-topology.json"
        write_json(input_file, tampered)
        shutil.copyfile(input_file, topology)
        report = cli("refuse-topology-drift", "verify", status=1)
        require(report["nativeValidation"] == "passed" and not report["passed"]
                and report["artifactState"]["state"] == "blocked" and not report["openAPIFindings"]
                and report.get("topologyFinding", "").startswith("Published HTTP connections or allocations differ"),
                "CLI did not independently detect the stale connector route")
    finally:
        topology.write_bytes(original_topology)
    require(fileset(generated, (".",)) == regenerated_files, "artifact drift controls did not restore the regenerated bytes")

    # Move the successor aside and restore the old bytes together with their original model.
    generated.rename(evidence / "regenerated-aac")
    backup.rename(generated)
    model.write_bytes(before_model)
    require_verified(cli("restored-verify", "verify"), "restored baseline")
    require(fileset(generated, (".",)) == initial_files and fileset(project, INPUTS) == inputs
            and fileset(reference, INPUTS) == inputs, "restored or original fixture differs from its initial bytes")
    result["generationInputSHA256"] = {"baseline": initial["inputSHA256"], "changed": synced["inputSHA256"]}
    result["verified"] = {"stableSubject": SUBJECT, "stableConnector": CONNECTION, "previousPath": OLD_PATH,
                          "regeneratedPath": NEW_PATH, "developerInputsPreserved": True,
                          "independentOpenAPIDrift": True, "independentTopologyDrift": True, "backupRestored": True}


def interrupted(signum, _frame):
    raise KeyboardInterrupt(f"signal {signum}")


tests_dir = Path(sys.argv[1])
parser = argparse.ArgumentParser(prog="regeneration.sh", description=(
    "Verify storefront regeneration and rollback in a new scratch directory. "
    "Set SKYVIEW_BIN, SKYVIEW_SYSML_HOME and SKYVIEW_SYSML_JAVA to the qualified local paths."
))
parser.add_argument("evidence", type=Path, help="new directory for the scratch workspace and JSON reports")
parser.add_argument("--timeout-seconds", type=int, default=120, help="native per-command timeout")
args = parser.parse_args(sys.argv[2:])
if args.timeout_seconds <= 0:
    parser.error("--timeout-seconds must be positive")
env_names = ("SKYVIEW_BIN", "SKYVIEW_SYSML_HOME", "SKYVIEW_SYSML_JAVA")
if any(not os.environ.get(name) for name in env_names):
    parser.error("set SKYVIEW_BIN, SKYVIEW_SYSML_HOME and SKYVIEW_SYSML_JAVA")
binary, toolchain, java = (Path(os.environ[name]).expanduser().resolve() for name in env_names)
if not binary.is_file() or not java.is_file() or not os.access(binary, os.X_OK) or not os.access(java, os.X_OK):
    parser.error("SKYVIEW_BIN and SKYVIEW_SYSML_JAVA must identify executable files")
if not (toolchain / "release.json").is_file():
    parser.error("SKYVIEW_SYSML_HOME must contain the installed release.json")
reference = tests_dir.parent
evidence = args.evidence.resolve()
if evidence.is_relative_to(reference) or evidence.is_relative_to(toolchain):
    parser.error("choose a new scratch directory outside the storefront and installed toolchain")
evidence.mkdir()

sys.path.insert(0, str(tests_dir))
from smoke import topology_routes

signal.signal(signal.SIGTERM, interrupted)
result = {"passed": False, "commands": [], "skyview": str(binary), "skyviewSHA256": sha256(binary),
          "toolchain": str(toolchain), "releaseSHA256": sha256(toolchain / "release.json"),
          "java": str(java), "javaSHA256": sha256(java)}
try:
    rehearse(reference, evidence, (binary, toolchain, java), args.timeout_seconds, result, topology_routes)
    require(sha256(binary) == result["skyviewSHA256"] and sha256(java) == result["javaSHA256"]
            and sha256(toolchain / "release.json") == result["releaseSHA256"], "tool identity changed during the test")
    result["passed"] = True
except (Exception, KeyboardInterrupt) as error:
    result["error"] = str(error)
    raise
finally:
    write_json(evidence / "result.json", result)

print(f"Verified the model change, artifact drift controls, and restored publication. Evidence: {evidence}")
PY
