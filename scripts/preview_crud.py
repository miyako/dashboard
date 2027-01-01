#!/usr/bin/env python3
"""Run bounded synthetic CRUD in a fresh, isolated 4D database and serve its dashboard."""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import time
import uuid

from support_components import stage as stage_support
from test_4d import _no_symlinks, _read_json, _stage_tool4d_runtime


ENGINE = {
    "encrypted": ("boolean", "", "static", "available", False),
    "encryptionKeyProvided": ("boolean", "", "static", "unsupported", None),
    "encryptableTables": ("number", "tables", "static", "available", 0),
    "encryptedTables": ("number", "tables", "static", "available", 0),
    "locked": ("boolean", "", "gauge", "available", False),
    "adminProtected": ("boolean", "", "gauge", "available", False),
}


def verify(report):
    if report.get("success") is not True or report.get("finished") is not True:
        raise ValueError("CRUD host did not finish successfully")
    counts = report.get("counts", {})
    cycles = counts.get("cycles")
    if type(cycles) is not int or cycles < 1 or type(report.get("rows")) is not int or report["rows"] != 0:
        raise ValueError("CRUD requires completed cycles and an empty final table")
    for operation in ("create", "read", "update", "delete"):
        if type(counts.get(operation)) is not int or counts[operation] != cycles * 128:
            raise ValueError("CRUD operation count mismatch: " + operation)
    if report.get("service", {}).get("status") != "stopped":
        raise ValueError("Dashboard did not stop cleanly")
    metadata = report.get("datastore", {})
    expected = {"type": "4D", "networked": False, "classes": 1, "exposed": 0, "unexposed": 1}
    if set(metadata) != {"datastore." + field for field in (*expected, *ENGINE)}:
        raise ValueError("Datastore metric inventory mismatch")
    # A plain, unencrypted local data host: real reads, not normalizer fixtures.
    for field, (kind, unit, cadence, availability, value) in ENGINE.items():
        metric = metadata["datastore." + field]
        keys = {"id", "label", "type", "unit", "kind", "availability"}
        keys.add("value" if availability == "available" else "reason")
        if (set(metric) != keys or metric["id"] != "datastore." + field
                or metric["type"] != kind or metric["unit"] != unit
                or metric["kind"] != cadence or metric["availability"] != availability
                or (availability == "available"
                    and (type(metric["value"]) is not type(value) or metric["value"] != value))):
            raise ValueError("Invalid or private datastore engine posture: " + field)
    for field, value in expected.items():
        metric = metadata["datastore." + field]
        unit = "" if field in ("type", "networked") else "dataclasses"
        kind = "text" if field == "type" else "boolean" if field == "networked" else "number"
        if (set(metric) != {"id", "label", "type", "unit", "kind", "availability", "value"}
                or metric["id"] != "datastore." + field or metric["type"] != kind
                or metric["unit"] != unit or metric["kind"] != "static"
                or metric["availability"] != "available"
                or type(metric["value"]) is not type(value) or metric["value"] != value):
            raise ValueError("Invalid or private datastore metadata: " + field)
    # Real structure counts of the one-table fixture (catalog.4DCatalog): 1 table, 5 fields, 2 active indexes.
    schema = report.get("schema", {})
    if set(schema) != {"schema.tables", "schema.fields", "schema.indexedFields"}:
        raise ValueError("Structure metric inventory mismatch")
    for field, unit, value in (("tables", "tables", 1), ("fields", "fields", 5), ("indexedFields", "fields", 2)):
        metric = schema["schema." + field]
        if (set(metric) != {"id", "label", "type", "unit", "kind", "availability", "value"}
                or metric["id"] != "schema." + field or metric["type"] != "number"
                or metric["unit"] != unit or metric["kind"] != "static"
                or metric["availability"] != "available"
                or type(metric["value"]) is not int or metric["value"] != value):
            raise ValueError("Invalid or private structure count: " + field)
    backup = report.get("backup", {})
    fields = ("lastAt", "nextAt", "statusCode", "duration", "beginUTC", "observedAt")
    if set(backup) != {"backup." + field for field in fields}:
        raise ValueError("Backup metric inventory mismatch")
    for field in fields:
        metric = backup["backup." + field]
        if (metric.get("kind") != "static" or metric.get("id") != "backup." + field
                or metric.get("type") != ("number" if field in ("statusCode", "duration") else "text")
                or metric.get("unit") != ("ms" if field == "duration" else "")):
            raise ValueError("Invalid backup metadata: " + field)
        if field == "observedAt":
            if (metric.get("availability") != "available"
                    or set(metric) != {"id", "label", "type", "unit", "kind", "availability", "value"}
                    or not isinstance(metric.get("value"), str)
                    or re.fullmatch(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z", metric["value"]) is None):
                raise ValueError("Missing backup observation time")
        elif (metric.get("availability") != "unsupported" or "value" in metric
              or metric.get("reason") != "BACKUP INFO component-to-host data-file scope is unverified; host backup metadata unsupported"
              or set(metric) != {"id", "label", "type", "unit", "kind", "availability", "reason"}):
            raise ValueError("Fresh no-backup host invented backup history or leaked metadata: " + field)
    host_backup = report.get("backupHostNative", {})
    if (set(host_backup) != {"lastLocal", "nextLocal", "statusCode", "duration", "beginUTC"}
            or any(host_backup[field] != "" for field in ("lastLocal", "nextLocal", "beginUTC"))
            or any(type(host_backup[field]) is not int or not -2147483648 <= host_backup[field] <= 2147483647
                   for field in ("statusCode", "duration"))):
        raise ValueError("Invalid fresh direct-host backup observation")
    component_backup = report.get("backupComponentNative", {})
    if set(component_backup) != {"last", "next", "status", "information"}:
        raise ValueError("Invalid component-context backup observation")
    for field, keys in (("last", {"local"}), ("next", {"local"}),
                        ("status", {"code"}), ("information", {"duration", "begin"})):
        reading = component_backup[field]
        if (not isinstance(reading, dict) or set(reading) != {"ok", "data"} or reading["ok"] is not True
                or not isinstance(reading["data"], dict) or set(reading["data"]) != keys):
            raise ValueError("Invalid native backup read: " + field)
        for key, value in reading["data"].items():
            if key in ("local", "begin"):
                if value != "":
                    raise ValueError("Unexpected backup history in fresh component-context fixture")
            elif type(value) is not int or not -2147483648 <= value <= 2147483647:
                raise ValueError("Invalid native backup numeric observation")
    measures = [report.get("baseline"), *[
        sample.get("measures") for sample in report.get("samples", [])
    ], report.get("final")]
    deltas = {}
    for field in ("diskReadBytes", "diskWriteBytes", "cacheReadBytes",
                  "diskReadCount", "diskWriteCount", "cacheReadCount"):
        values = []
        for measure in measures:
            descriptor = (measure or {}).get("DB", {}).get(field, {})
            value = descriptor.get("value")
            if type(value) in (int, float) and math.isfinite(value) and value >= 0:
                values.append(value)
        final = (report.get("final") or {}).get("DB", {}).get(field, {}).get("value")
        if type(final) not in (int, float) or not math.isfinite(final) or final < 0:
            raise ValueError("Invalid final database counter: " + field)
        if len(values) < 2 or any(b < a for a, b in zip(values, values[1:])):
            raise ValueError("Missing or reset database counter: " + field)
        delta = values[-1] - values[0]
        if delta <= 0:
            raise ValueError("No measured database activity: " + field)
        deltas[field] = delta
    return {"counts": counts, "rows": report["rows"], "counterDeltas": deltas,
            "datastore": metadata, "backup": backup, "backupHostNative": host_backup,
            "backupComponentNative": component_backup,
            "componentCompiled": report.get("componentCompiled")}


def stage(root, component):
    root = Path(root).resolve()
    component = Path(component).absolute()
    _no_symlinks(root, recursive=False)
    _no_symlinks(root / "samples/crud")
    _no_symlinks(component)
    _no_symlinks(root / "build", recursive=False)
    host = root / "build" / ("crud-preview-" + uuid.uuid4().hex)
    ignored = shutil.ignore_patterns("DerivedData", "userPreferences.*", "Data", "Logs")
    shutil.copytree(root / "samples/crud", host, ignore=ignored)
    host.chmod(0o700)
    component_ignored = ["userPreferences.*", "Data", "Logs"]
    if (component / "Project/Sources/Classes/Dashboard.4dm").is_file():
        component_ignored.append("DerivedData")
    shutil.copytree(component, host / "Components/dashboard.4dbase",
                    ignore=shutil.ignore_patterns(*component_ignored))
    _stage_tool4d_runtime(host / "Components/dashboard.4dbase", "dashboard")
    # The component's pinned helpers are deployed separately, exactly as for the host test.
    stage_support(root, host / "Components")
    (host / "Data").mkdir()
    return host


def run(root, tool4d, component, seconds):
    root = Path(root).resolve()
    tool4d = Path(tool4d).resolve()
    host = stage(root, component)
    status = host / "preview-status.json"
    request = host / "preview-request.json"
    stop = host / "stop"
    request.write_text(json.dumps({"seconds": seconds, "target":
                                  "Windows-x64" if os.name == "nt" else "macOS-universal"}) + "\n")
    source_hash = hashlib.sha256()
    for path in sorted((host / "Project").rglob("*")):
        if path.is_file():
            source_hash.update(("samples/crud/" + path.relative_to(host).as_posix()).encode() + b"\0")
            source_hash.update(path.read_bytes() + b"\0")
    command = [str(tool4d), str(host / "Project/CrudSample.4DProject"),
               "--data=" + str(host / "Data/CrudSample.4DD"), "--create-data",
               "--skip-onstartup", "--startup-method=CrudPreview",
               "--user-param=" + str(request)]
    log = host / "tool4d.log"
    print(json.dumps({"host": str(host), "status": str(status), "stop": str(stop)}), flush=True)
    with log.open("w", encoding="utf-8") as output:
        child = subprocess.Popen(command, stdout=output, stderr=subprocess.STDOUT)
        try:
            deadline = time.monotonic() + 45
            while child.poll() is None and time.monotonic() < deadline:
                if status.exists():
                    try:
                        report = _read_json(status)
                    except json.JSONDecodeError:
                        time.sleep(0.1)
                        continue
                    service = report.get("service", {})
                    if report.get("errors") or report.get("error") or service.get("status") == "failed":
                        raise ValueError("CRUD startup failed; inspect " + str(status))
                    if service.get("status") == "running" and service.get("url"):
                        # Keep the private bootstrap token out of console/log output.
                        print(json.dumps({"ready": True, "url": service["url"].split("#")[0],
                                          "status": str(status)}), flush=True)
                        break
                time.sleep(0.1)
            else:
                raise ValueError("CRUD preview not ready; inspect " + str(log))
            child.wait(timeout=seconds + 30)
            if child.returncode != 0:
                raise ValueError("tool4d failed; inspect " + str(log))
            checked = verify(_read_json(status))
            evidence = {**checked, "success": True, "finished": True,
                        "host": str(host), "seconds": seconds,
                        "sample_sha256": source_hash.hexdigest(),
                        "tool4d_sha256": hashlib.sha256(tool4d.read_bytes()).hexdigest()}
            (host / "verification.json").write_text(json.dumps(evidence, indent=2) + "\n")
            print(json.dumps(evidence), flush=True)
            return host
        finally:
            if child.poll() is None:
                stop.touch()
                try:
                    child.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    child.terminate()
                    child.wait(timeout=5)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[1])
    parser.add_argument("--tool4d", type=Path, required=True)
    parser.add_argument("--component", type=Path,
                        help="Existing source or unpacked compiled dashboard.4dbase (copied, never edited)")
    parser.add_argument("--seconds", type=int, default=120, help="30..43200 seconds; default 120")
    args = parser.parse_args()
    if not 30 <= args.seconds <= 43200:
        parser.error("--seconds must be between 30 and 43200")
    component = args.component or args.root / "component/dashboard"
    try:
        run(args.root, args.tool4d, component, args.seconds)
    except (ValueError, OSError, subprocess.SubprocessError) as error:
        print("CRUD verification failed: " + str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
