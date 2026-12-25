"""Replay Windows Gallery door --off OFF.log --live LIVE.log at all 151 ticks.

Use AFTERLIGHT_ROUTE=door, AFTERLIGHT_DIGESTS=1 and the same visible settings
as the moving tour. This reads the submitted image hashes and raw counters.
The logs alone do not bind executable identity or prove sub-code light levels.
"""
import argparse
import hashlib
import json
from pathlib import Path

import visible_pixels as visible

TICKS = range(10, 161)
SWITCH = (41, 81, 121)


def opened(tick):
    return 41 <= tick <= 80 or 121 <= tick <= 160


def check_door_decision(tick, decision, batches):
    # Each actual change requires an immediate redraw. Allow a bounded
    # run of conservative redraws, then exactly one cold key and reuse.
    if tick in SWITCH:
        batches[tick] = 0
    expected = "reused"
    if batches:
        start = max(batches)
        n = batches[start]
        if tick-start == n:
            if decision == "reject_batch" and n < 5:
                batches[start] += 1
                return
            expected = "cold" if n else "reject_batch"
    if decision != expected:
        raise ValueError(f"Invalid stationary decision at door {tick}: {decision}")


def read(lines, mode, rays, texels, data):
    poses, colors = {}, {}
    previous = (0, 0, 0)
    counters, allocations, uploads, pose = {}, {}, {}, None
    latency = {t: 0 for t in SWITCH}
    transfer = data.get("transfer") in visible.LIVE_TRANSFERS
    batches = {}
    reserved = set()
    for tick, proof, rgb, total in visible.samples(data, mode, lines, "door", TICKS, batches=batches):
        poses[tick], stats = visible.probe(proof, "door", tick, "gallery", mode, rays, texels, previous,
                                          transfer=data.get("transfer"))
        previous = poses[tick][-1][4:]
        view = poses[tick][:5] + poses[tick][-1][:4]
        if pose is None:
            pose = view
        if view != pose or not 0 < total < 1280*720*3*255:
            raise ValueError(f"Unstable view or invalid output at {tick}")
        colors[tick] = (rgb, total)
        if mode == "off":
            continue
        cpu, gpu, uploaded, update, count, donors = stats
        name = "open" if opened(tick) else "closed"
        start = 1 + 40*((tick-1)//40)
        # Every rigid transform recaptures the surface. The update is current
        # even while the new feedback slots have no retired GPU submission.
        expected = 1 if transfer else tick-start+1
        if update != expected or allocations.setdefault(name, (cpu, gpu, donors)) != (cpu, gpu, donors):
            raise ValueError(f"Incorrect rebuild or skipped publication at {tick}")
        if transfer and bool(uploaded) != (tick in SWITCH):
            raise ValueError(f"Unexpected sparse upload at {tick}")
        # A geometry change also posts the initial atlas and geometry buffer.
        if data.get("transfer") == "device" and tick in SWITCH and uploaded <= visible.LAMP_UPLOAD+visible.DEVICE_PUSH:
            raise ValueError(f"Missing device rebuild upload at {tick}")
        if data.get("transfer") in visible.INTERVAL_TRANSFERS and tick in SWITCH:
            reserved.add(gpu-uploaded)
            if len(reserved) != 1:
                raise ValueError(f"Inconsistent staging and header reservations at {tick}")
        elif data.get("transfer") in visible.PIECE_LIVE and tick in SWITCH and uploaded < visible.DEVICE_PUSH:
            raise ValueError(f"Missing device push during patch rebuild at {tick}")
        if uploads.setdefault((name, tick in SWITCH), uploaded) != uploaded:
            raise ValueError(f"Changing upload at {tick}")
        if not count:
            if start not in latency or update > visible.MAX_IN_FLIGHT or update != latency[start]+1:
                raise ValueError(f"Missing returned receivers outside rebuild at {tick}")
            latency[start] += 1
        elif counters.setdefault(name, count) != count:
            raise ValueError(f"Inconsistent retired receiver count at {tick}")
    if mode == "live":
        if len(set(latency.values())) != 1 or (latency[41] == 0) != transfer or len(counters) != 2:
            raise ValueError("Incorrect frame-slot retirement after a switch")
        for name in counters:
            if uploads[name, True] <= uploads[name, False]:
                raise ValueError("Missing replacement upload")
    stats = dict(retired_sites=counters, feedback_delay_ticks=latency[41],
                 switch_upload_bytes={k: uploads[k, True] for k in counters})
    if data.get("transfer") == "quadrature":
        stats["stored_hits"] = {k: allocations[k][2] for k in counters}
    if data.get("transfer") == "shared":
        stats["shared_donors"] = {k: allocations[k][2] for k in counters}
    if data.get("transfer") in visible.PIECE_LIVE:
        stats["donors"] = {k: allocations[k][2] for k in counters}
    if "stationary" in data:
        stats.update(reject_batch_frames=batches, cold_frames=len(batches),
                     reused_frames=len(TICKS)-sum(batches.values())-len(batches))
    return poses, colors, stats


def verify(off_lines, live_lines, rays=32, texels=False, *, data=None):
    if data is None:
        data = {"platform": "windows"}
    if not 1 <= rays <= 64:
        raise ValueError("Unsupported rays")
    poses, off, disabled = read(off_lines, "off", rays, texels, data)
    other, live, stats = read(live_lines, "live", rays, texels, data)
    if disabled.get("reject_batch_frames") != stats.get("reject_batch_frames"):
        raise ValueError("Unmatched door redraw schedule")
    gains = {t: live[t][1]-off[t][1] for t in TICKS if opened(t)}
    errors = dict(unmatched=[t for t in TICKS if poses[t] != other[t]],
                  sealed=[t for t in TICKS if not opened(t) and off[t] != live[t]],
                  open=[t for t in gains if gains[t] <= 0 or off[t][0] == live[t][0]],
                  unstable=[(i, t) for i, arm in enumerate((off, live)) for t in TICKS
                            if arm[t] != arm[41 if opened(t) else 10]],
                  no_switch=[i for i, arm in enumerate((off, live)) if arm[10][0] == arm[41][0]])
    if any(errors.values()):
        raise ValueError("Partition mismatches "+json.dumps(errors))
    return dict(samples_per_arm=len(TICKS), sealed_equal=len(TICKS)-len(gains), open_positive=len(gains),
                switches=SWITCH, open_rgb_gain=gains[41], **stats)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--off", type=Path, required=True)
    parser.add_argument("--live", type=Path, required=True)
    parser.add_argument("--rays", type=int, default=32)
    parser.add_argument("--material-texels", action="store_true")
    parser.add_argument("--transfer", choices=visible.LIVE_TRANSFERS)
    args = parser.parse_args(argv)
    raw = [args.off.read_bytes(), args.live.read_bytes()]
    data = {"platform": "windows"}
    if args.transfer:
        if args.rays != 32:
            parser.error("Sparse transfer requires --rays 32")
        data["transfer"] = args.transfer
    result = verify(*(b.decode().splitlines() for b in raw), args.rays, args.material_texels, data=data)
    result["log_sha256"] = {m: hashlib.sha256(b).hexdigest() for m, b in zip(visible.MODES, raw)}
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
