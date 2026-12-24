"""Charge ordinary point shadows separately from diffuse GI on native Windows."""
import argparse
import csv
import hashlib
import json
import math
import os
from pathlib import Path
import re
import statistics
import subprocess
import zipfile

from compare import block, require

ARMS = {"r8": "off", "plain": "off", "off": "off", "lookup": "lookup", "shared": "shared"}


def layout():
    for route in ("idle", "tour"):
        for repeat in range(3):
            seq = list(ARMS)
            if repeat % 2:
                seq.reverse()
            for i, arm in enumerate(seq + seq[::-1]):
                yield route, repeat, arm, f"{route}-{repeat}-{i}-{arm}"


def identities(inputs):
    require(isinstance(inputs, dict) and set(inputs) == {"r8", "trial"}, "missing builds")
    for build in inputs.values():
        require(isinstance(build, dict) and set(build) == {"game.exe", "game.dat"} and
                all(isinstance(s, str) and re.fullmatch("[a-f0-9]{64}", s) for s in build.values()),
                "invalid build identity")
    require(len({s for build in inputs.values() for s in build.values()}) == 4, "duplicate build identity")
    return inputs


def unique_keys(items):
    fields = dict(items)
    require(len(fields) == len(items), "duplicate identity key")
    return fields


def snapshot(line, tick, route, arm):
    mode = ARMS[arm]
    header = f"Afterlight tick={tick} mode={mode} route={route} receiver=adaptive GI={{"
    trailer = " Applied:{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false}}"
    require(line.startswith(header) and line.endswith(trailer), "wrong launch state")
    parts = line[len(header):-len(trailer)].split()
    require(all(s.count(":") == 1 for s in parts), "malformed state")
    actual = dict(s.split(":") for s in parts)
    require(len(actual) == len(parts), "repeated state field")
    moving = route == "tour"
    active = arm not in ("plain", "r8")
    enabled = mode != "off"
    # Host snapshots can see the previous or current render publication.
    # The fence-slot witnesses below, in contrast, are tied to exact GPU sequences.
    allowed = {tick-1, tick} if moving else {1}
    updates = int(actual.get("Updates", "-1"))
    require(updates in (allowed if moving and mode == "shared" else {int(enabled)}), "GI update count")
    expected = dict(
        Faces=276 if enabled else 0, Sites=6228 if enabled else 0, Lights=int(enabled),
        CPUBytes={"off": 0, "lookup": 7923774, "shared": 7967990}[mode],
        GPUBytes=320304 if enabled else 0, UploadedBytes=74736 if moving and mode == "shared" else 0,
        Skipped=0, Updates=updates, Fallback="", Donors=10048 if enabled else 0,
        RelativeError=0, Orders=16 if enabled else 0, FeedbackAge=max(0, updates-1), Restored="false")
    raster_ns = 0
    if arm != "r8":
        count = int(actual.get("PointUpdates", "-1"))
        require(count in (allowed if active else {0}), "point update count")
        if moving and mode == "shared":
            # The render thread publishes point state before the diffuse ledger.
            require(updates <= count, "point state older than diffuse publication")
        raster_ns = int(actual.get("PointRasterNS", "-1"))
        require(raster_ns >= 0 and (active or raster_ns == 0), "point timer")
        expected.update(
            PointUpdates=count, PointFaces=276 if active else 0, PointCPUBytes=20256 if active else 0,
            PointGPUBytes=6912 if active else 0, PointRingBytes=(24576 if moving else 8192) if active else 0,
            PointUploadedBytes=6912 if active and moving else 0, PointRasterNS=raster_ns,
            PointActive=str(active).lower())
    require(actual == {k: str(v) for k, v in expected.items()}, f"state mismatch at {tick}: {line}")
    return raster_ns


def inspect(lines, text, route, arm, *, raw=False):
    mode = ARMS[arm]
    require(route in ("idle", "tour"), "unexpected route")
    sig, rows = block(text, mode, route)
    require(sig[:2] == ("1280x720",)*2 and len(rows) == 120 and rows[0]["tick"] == 34 and
            rows[0]["sequence"] == 33, "invalid block")
    reader = csv.DictReader(text.splitlines()[1:])
    require(reader.fieldnames == "tick ns sequence gpu_ns dropped record_ns present_ns pacing_ns opaque_ns".split(),
            "wrong timing columns")
    for row in reader:
        require(None not in row and all(s and s.isdecimal() for s in row.values()) and
                int(row["pacing_ns"]) == 0 and 0 < int(row["opaque_ns"]) <= int(row["gpu_ns"]),
                "invalid, paced or missing opaque sample")
    # Early filtered archives did not keep the sampler line. Always check it
    # during collection, or when comparing with the unfiltered logs.
    if lines and lines[0] == "temporal16 directions=168":
        require(mode != "off", "instrumented off control")
        lines = lines[1:]
    else:
        require(not raw or mode == "off", "missing temporal16 declaration")
    require(len(lines) == (3 if arm == "r8" else 123) and
            lines[-1] == "AFTERLIGHT_SCENES frames=120 selection_free=120", "state or selection proof")
    start, end = (snapshot(line, tick, route, arm) for line, tick in zip(lines[:2], (10, 60), strict=True))
    require(end >= start and (route == "tour" or start == end), "inconsistent point raster timer")
    if arm != "r8":
        for entry, row in zip(lines[2:-1], rows, strict=True):
            seq = row["sequence"]
            count = 0 if arm == "plain" else 1 if route == "idle" else seq
            require(entry == f"AFTERLIGHT_POINT {seq} {count}", f"wrong shadow count or sequence at {seq}")
    return sig, rows


def collect(out, original, current):
    games = {"r8":original.resolve(), "trial":current.resolve()}

    def ids():
        return {k:{f.name:hashlib.sha256(f.read_bytes()).hexdigest()
                   for f in (p,p.with_name("game.dat"))} for k,p in games.items()}

    before = identities(ids())
    out.mkdir(parents=True)
    env = {k:v for k,v in os.environ.items() if not k.upper().startswith("AFTERLIGHT_")}
    env.update(AFTERLIGHT_RECEIVER="adaptive",AFTERLIGHT_RESOLUTION="1280x720",AFTERLIGHT_SAMPLER="temporal16")
    with zipfile.ZipFile(out/"blocks.zip","x",compression=zipfile.ZIP_DEFLATED) as z:
        for route, trial, arm, name in layout():
            game = games["r8" if arm=="r8" else "trial"]
            table = (out/(name+".csv")).resolve()
            env.update(AFTERLIGHT_MODE=ARMS[arm],AFTERLIGHT_ROUTE=route,
                       AFTERLIGHT_BOX_SHADOW="off" if arm=="plain" else "on",AFTERLIGHT_MEASURE=str(table))
            log = table.with_suffix(".log")
            with log.open("x") as f:
                subprocess.run([game],cwd=game.parent,env=env,stdout=f,stderr=subprocess.STDOUT,check=True,timeout=120)
            lines = log.read_text().splitlines()
            inspect(lines,table.read_text(),route,arm,raw=True)
            z.writestr(log.name,"\n".join(s for s in lines if s.startswith(("Afterlight tick=", "AFTERLIGHT_", "temporal16 ")))+"\n")
            z.write(table,table.name)
        require(before==ids(),"binary changed")
        z.writestr("inputs.json",json.dumps(before))
    return out/"blocks.zip"


def replay(path, raw_dir=None):
    signatures = set()
    data = {}
    with zipfile.ZipFile(path) as z:
        names = {"inputs.json"} | {name + ext for _, _, _, name in layout() for ext in (".csv", ".log")}
        require(len(z.namelist()) == len(names) and set(z.namelist()) == names and
                sum(entry.file_size for entry in z.infolist()) <= 64*1024*1024 and not z.testzip(),
                "block archive")
        ids = identities(json.loads(z.read("inputs.json"), object_pairs_hook=unique_keys))
        for route, _, arm, name in layout():
            lines = z.read(name+".log").decode().splitlines()
            table = z.read(name+".csv")
            sig, rows = inspect(lines, table.decode(), route, arm)
            if raw_dir is not None:
                original = (raw_dir/(name+".log")).read_text().splitlines()
                require((raw_dir/(name+".csv")).read_bytes() == table, f"CSV mismatch: {name}")
                inspect(original, table.decode(), route, arm, raw=True)
                require(original == lines or original == ["temporal16 directions=168", *lines],
                        f"log mismatch: {name}")
            signatures.add(sig)
            data.setdefault((route,arm),[]).extend(rows)
    require(len(signatures)==1, "hardware mismatch")
    print(json.dumps(ids))
    for route in ("idle","tour"):
        for arm,ref in (("r8",None),("plain","r8"),("off","r8"),("off","plain"),("lookup","off"),("shared","off")):
            row = dict(route=route,arm=arm,ref=ref)
            for col in ("ns","gpu_ns"):
                ms = [r[col]/1e6 for r in data[route,arm]]
                if ref:
                    ms = [x-y[col]/1e6 for x,y in zip(ms,data[route,ref],strict=True)]
                row[col] = dict(mean=statistics.mean(ms),p95=sorted(ms)[math.ceil(.95*len(ms))-1],
                                trials=[statistics.mean(ms[i:i+240]) for i in range(0,len(ms),240)])
            print(json.dumps(row))


if __name__=="__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("path",type=Path)
    parser.add_argument("--collect",type=Path,nargs=2,metavar=("R8","TRIAL"))
    parser.add_argument("--raw-dir", type=Path, help="Check the original unfiltered logs and CSVs against the ZIP")
    args = parser.parse_args()
    replay(collect(args.path,*args.collect) if args.collect else args.path, args.raw_dir)
