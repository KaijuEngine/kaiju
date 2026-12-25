"""Price the three in-game Gallery edits separately from continuous motion.

Use --project DIR --output NEW or --replay DIR. Each separate off/live
launch uses the same Windows submission collector as desktop_visible_cost.
Check stationary reuse and geometry changes on the completed GPU slots.
Host update timestamps can be displaced from those slots, so retain the
entire 40-submission window for each change, including the stalls.
"""
import argparse
import json
from pathlib import Path
import re

import desktop_visible_cost as cost
import visible_door as door


def check(path, m, mode):
    lines = path.with_suffix(".log").read_text().splitlines()
    csv = path.read_text().splitlines()
    cost.visible.check_prepared(lines, m, mode)
    rows = cost.win.cost.stationary_csv(csv)
    if not csv[0].startswith(f"# mode={mode} route=door size=1280x720 raster=1280x720 ") or not csv[0].endswith(
            "timestamp_ns=1 bits=64 gpu="+cost.CONFIG["model"]):
        raise ValueError("Wrong window, device or timestamps")
    records = [s for s in lines if s.startswith("AFTERLIGHT_WINDOWS ")]
    if len(records) != 1 or not re.fullmatch("AFTERLIGHT_WINDOWS [0-9a-f]{16} "+m["exe_sha256"]+" "+m["archive"], records[0]):
        raise ValueError("Missing run identity")
    token = records[0].split()[1]
    if ([s for s in lines if s.startswith("AFTERLIGHT_DONE ")] !=
            [f"AFTERLIGHT_DONE {token} submitted=120 selection_free=" + "1"*120]
            or [s for s in lines if s.startswith("AFTERLIGHT_BASE ")] !=
            [f"AFTERLIGHT_BASE {token} 32 opaque=0,0,0"]):
        raise ValueError("Incomplete run")
    poses, controls = [], []
    for line in lines:
        if line.startswith("AFTERLIGHT_COST "):
            p = cost.win.cost.PROBE.fullmatch(line)
            if not p or p.groups()[:6] != (token, str(20+140*len(poses)), mode, "door", m["archive"], "276"):
                raise ValueError("Missing pose")
            if p[8] != "0" or p.groups()[12:16] != ("3145728", "false", "64", "0"):
                raise ValueError("Unexpected material mirror or shadows")
            poses.append(p.groups()[5:20])
            controls.append(p[22])
    if len(poses) != 2 or poses[0] != poses[1]:
        raise ValueError("Camera or lamp changed")
    sites = [s for s in lines if s.startswith("AFTERLIGHT_SITES ")]
    frames = [s for s in lines if s.startswith("AFTERLIGHT_FRAME ")]
    allocations, batches, decisions, states = {}, {}, [], []
    for seq, line in enumerate(sites, 32):
        key = f"AFTERLIGHT_SITES {token} {seq} rays=32 transfer=27 stationary=reuse:"
        decision, sep, proof = line.removeprefix(key).partition(" GI=")
        if not line.startswith(key) or not sep:
            raise ValueError("Invalid timing boundary")
        door.check_door_decision(seq, decision, batches)
        decisions.append(decision)
        fields, _ = cost.visible.parse_state(proof, cache_lookup=False, transfer=mode == "live")
        states.append(proof)
        if mode == "off":
            cost.visible.receiver_pixels.chart_sites(proof, mode, "gallery")
        else:
            cost.visible.check_transfer(fields, "gallery", mode, True, m["transfer"], rebuild=seq in door.SWITCH)
            resident = fields[1:5]
            if fields[6] != 1 or bool(fields[5]) != (seq in door.SWITCH) or allocations.setdefault(
                    door.opened(seq), resident) != resident:
                raise ValueError("Unexpected publication")
    if len(sites) != 121 or len(frames) != 120 or mode == "live" and len(set(allocations.values())) != 2:
        raise ValueError("Missing timing slots or unchanged geometry")
    if controls != [states[0], states[-1]]:
        raise ValueError("Probe state differs from the stationary endpoints")
    for r, line in zip(rows, frames, strict=True):
        expected = " ".join(str(r[k]) for k in ("sequence", "gpu_ns", "record_ns", "present_ns", "pacing_ns"))
        if not line.startswith(f"AFTERLIGHT_FRAME {token} {expected} opaque=0,0,0 "):
            raise ValueError("Timing CSV does not match retired slots")
        decision = decisions[r["sequence"]-32]
        passes = json.loads(line.split(" opaque=0,0,0 ", 1)[1])
        names = (["sky_visibility"] if decision == "reject_batch" else []) + ["point_shadow"]*6
        names += ["stationary-inputs" if decision == "reused" else "opaque", "combine", "blit"]
        if ([p["Name"] for p in passes] != names
                or any(type(p["Duration"]) is not int or not 0 <= p["Duration"] <= r["gpu_ns"] for p in passes)
                or sum(p["Duration"] for p in passes if p["Name"] == "opaque") != r["opaque_ns"]):
            raise ValueError("Unexpected submission passes or opaque duration")
    return token, (poses, decisions), rows, states


def run(folder, project=None, transfer="balance"):
    manifest = folder/"manifest.json"
    if project:
        folder.mkdir(parents=True)
        m = dict(archive=cost.win.digest(project/"build/game.dat"), exe_sha256=cost.win.digest(project/"build/game.exe"),
                 format="afterlight-door-cost-1", rays=32, material_texels=False, transfer=transfer, stationary="reuse")
        manifest.write_text(json.dumps(m, indent=2))
    m = json.loads(manifest.read_bytes())
    if any(not re.fullmatch(r"[0-9a-f]{64}", m.get(key, "")) for key in ("archive", "exe_sha256")):
        raise ValueError("Invalid build or archive digest")
    if (m.get("format") != "afterlight-door-cost-1" or m["transfer"] not in ("balance", "cubature", "pool", "stable") or m["rays"] != 32
            or m["material_texels"] is not False or m["stationary"] != "reuse"):
        raise ValueError("Invalid measurement settings")
    order = ("off", "live", "live", "off")
    paths = [folder/f"{i}-{mode}.csv" for i, mode in enumerate(order)]
    tags = []
    if project:
        for mode, path in zip(order, paths):
            tags.append(cost.launch(path, project, m, mode, "door"))
    blocks = [check(path, m, mode) for path, mode in zip(paths, order)]
    tokens = [b[0] for b in blocks]
    if len(set(tokens)) != 4 or tags and tags != tokens or any(b[1] != blocks[0][1] for b in blocks):
        raise ValueError("Unmatched door runs")
    if blocks[0][3] != blocks[3][3] or blocks[1][3] != blocks[2][3]:
        raise ValueError("Resource or upload change between repeated launches")
    result = []
    for tick in door.SWITCH:
        # Use sequence, not the host CSV tick. This interval also includes
        # the preceding eight submissions for pipeline overlap.
        start = tick-8-33
        arms = [b[2][start:start+40] for b in blocks]
        for live, off in ((1, 0), (2, 3)):
            a, b = arms[live], arms[off]
            record = dict(change=tick, live=live)
            for col in ("ns", "gpu_ns", "record_ns"):
                inc = (sum(r[col] for r in a)-sum(r[col] for r in b))/1e6
                peak = max(a, key=lambda r: r[col])
                record[col] = dict(total_delta_ms=inc, max_live_ms=peak[col]/1e6, sequence=peak["sequence"])
            result.append(record)
    return result


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--project", type=Path)
    p.add_argument("--transfer", choices=("balance", "cubature", "pool", "stable"))
    g = p.add_mutually_exclusive_group(required=True)
    g.add_argument("--output", type=Path)
    g.add_argument("--replay", type=Path)
    args = p.parse_args()
    if bool(args.project) != bool(args.output):
        p.error("Use --project with --output only")
    print(json.dumps(run((args.output or args.replay).resolve(), args.project.resolve() if args.project else None, args.transfer or "balance"), indent=2))
