"""Validate simultaneous renderer attachment captures from a disabled diagnostic."""
import re
import struct
import receiver_pixels
import session

FIELDS = ("hdr", "alpha", "xyz", "flags", "normal_xyz", "response")
FORMATS = dict(rgb="<3B", color="<4e", position="<4f", normal="<4e")


def pair(value, fmt):
    items = value.split(",")
    if len(items) != 2 or any(len(v) != 2*struct.calcsize(fmt) for v in items):
        raise ValueError("Bad plane texel pair")
    return [struct.unpack(fmt, bytes.fromhex(v)) for v in items]


def analyze(log, spec, version, archive):
    token = spec.split(":")[-1]
    if spec != session.request("play", "off", "idle", "published", "6", token):
        raise ValueError("Expected published idle off play")
    regular = receiver_pixels.renderer_samples(log, spec, version)
    lines = log.partition("AFTERLIGHT_SESSION " + spec)[2].splitlines()
    readings = [line.split() for line in lines if line.startswith("AFTERLIGHT_PLANES ")]
    ticks = range(41, 229, 17)
    if len(readings) != len(ticks):
        raise ValueError("Expected 12 attachment samples")
    hashes = {name: [] for name in FORMATS}
    total = {name: [0, 0] for name in FIELDS}
    changes = []
    prev = 0
    for tick, (_, run, *fields) in zip(ticks, readings):
        values = dict(item.split("=", 1) for item in fields)
        passes = int(values["passes"])
        if run != token or int(values["tick"]) != tick or passes <= prev or len(values) != len(fields):
            raise ValueError("Mismatched token, tick, pass count or duplicate field")
        prev = passes
        changed, peak = int(values["changed"]), int(values["peak"])
        if not 0 <= changed <= 1280*720 or not 0 <= peak <= 255 or bool(changed) != bool(peak):
            raise ValueError("Invalid RGB delta")
        counts = {}
        for name in FIELDS:
            count, intersect = map(int, values[name].split(","))
            if not 0 <= intersect <= min(count, changed) or count > 1280*720:
                raise ValueError(f"Invalid {name} difference count")
            counts[name] = count
            total[name][0] += count
            total[name][1] += intersect
        planes = dict(rgb=changed, color=counts["hdr"]+counts["alpha"],
                      position=counts["xyz"]+counts["flags"], normal=counts["normal_xyz"]+counts["response"])
        texels = {}
        for name, fmt in FORMATS.items():
            digest = values[name]
            hashes[name].append(digest)
            if not re.fullmatch("[0-9a-f]{64}", digest) or bool(planes[name]) != (digest != hashes[name][0]):
                raise ValueError(f"Inconsistent {name} plane digest")
            texels[name] = pair(values[name+"_pair"], fmt)
        if max(abs(a-b) for a,b in zip(*texels["rgb"])) != peak:
            raise ValueError("Incorrect peak pixel")
        if changed:
            changes.append(dict(tick=tick, affected=changed, peak=peak, at=values["at"],
                                bounds=values["bounds"], texels=texels))
    import gather
    import inline
    result = dict(spec=spec, version=version, archive=archive, regular=regular,
                unique={key: len(set(v)) for key, v in hashes.items()},
                total_changed=sum(item["affected"] for item in changes),
                total_by_channel_and_intersection=total, changes=changes)
    result = gather.summarize(result, lines, token)
    return inline.summarize(result, lines, token, hashes["rgb"][0])
