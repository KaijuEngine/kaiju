"""Host-only short trial scoring. Never infer a production verdict from these scores."""
import argparse
import csv
import hashlib
import io
import itertools
import json
import math
from pathlib import Path
import re
import statistics
import zipfile

P1 = Path(__file__).resolve().parents[4] / "docs/research/gi/p1"
CONTROLS = {
    "desktop": "8c182a09f44522354aa8f6a0b37e29a3fa72aab5991b0b1017b2cc986c45196f",
    "duo": "de5bdcea422497ba757f02d64dbcbb7d12766e0c89e92b9007738b725d858703",
}
LIMITS = {"desktop": (1, 1.5, .1), "duo": (3, 5, .3)}
METRICS = ("ns", "gpu_ns")
META = re.compile(r"# mode=(\w+) route=(\w+) size=(\d+x\d+) raster=(\d+x\d+) elapsed_ns=(\d+) "
                  r"timestamp_ns=([0-9.]+) bits=(\d+) gpu=(.+)")
BLOCK = re.compile(r"(\w+)-(\d+)-(\d+)-(original|off|lookup|shared|glossy)(-published)?\.csv")
HASH = re.compile("[0-9a-f]{64}")


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def file_bytes(path, digest):
    raw = path.read_bytes()
    require(hashlib.sha256(raw).hexdigest() == digest, f"Digest mismatch for {path.name}")
    return raw


def stats(ns):
    values = sorted(ns)
    n = len(values)
    return {k: round(value / 1e6, 6) for k, value in (
        ("mean", statistics.mean(values)), ("median", statistics.median(values)),
        ("p95", values[(95*n-1)//100]), ("p99", values[(99*n-1)//100]), ("max", values[-1]))}


def block(text, mode, route):
    f = io.StringIO(text)
    info = META.fullmatch(f.readline().rstrip())
    require(info and info.groups()[:2] == (mode, route), "Header did not match capture")
    size, raster, elapsed, period, bits, gpu = info.groups()[2:]
    require(math.isfinite(float(period)) and float(period) > 0 and 1 <= int(bits) <= 64,
            "Invalid timestamp metadata")
    w, h = map(int, size.split("x"))
    require(w >= 1280 and h >= 720 and min(map(int, raster.split("x"))) > 0, "Invalid display or raster")
    reader = csv.DictReader(f)
    require(reader.fieldnames and len(set(reader.fieldnames)) == len(reader.fieldnames), "Duplicate CSV column")
    rows = [{key: int(row[key]) for key in (*METRICS, "tick", "sequence", "dropped")} for row in reader]
    require(len(rows) >= 120 and sum(r["ns"] for r in rows) == int(elapsed), "Incomplete measured block")
    for i, row in enumerate(rows):
        require(row["tick"] == rows[0]["tick"] + i and row["sequence"] == rows[0]["sequence"] + i
                and not row["dropped"] and min(row[m] for m in METRICS) > 0, "Dropped/missing tick or timestamp")
    return (size, raster, gpu, float(period), int(bits)), rows


def timing(raw):
    blocks, signatures, modes, trials, routes = {}, set(), set(), set(), set()
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        items = [info for info in archive.infolist() if info.filename.endswith(".csv")]
        require(sum(x.file_size for x in items) <= 64*1024*1024, "Expected a short-trial ZIP")
        for item in items:
            match = BLOCK.fullmatch(item.filename)
            require(match, "Unexpected timing CSV name")
            route, trial, slot, mode, _ = match.groups()
            trial, slot = int(trial), int(slot)
            key = (route, trial, slot)
            require(key not in blocks, "Repeated block")
            meta, rows = block(archive.read(item).decode("utf8"), mode, route)
            signatures.add((meta, rows[0]["tick"], rows[0]["sequence"], len(rows)))
            blocks[key] = (mode, rows)
            modes.add(mode)
            trials.add(trial)
            routes.add(route)
    require(len(signatures) == 1 and {"idle", "tour"} <= routes, "Mismatched hardware/ticks or missing route")
    require(len(trials) >= 3 and trials == set(range(len(trials))), "Expected at least three consecutive trials")
    order = [m for m in ("original", "off", "lookup", "shared", "glossy") if m in modes]
    require({"off", "shared"} <= modes and len(blocks) == len(routes)*len(trials)*len(order)*2,
            "Missing mirrored blocks")
    (size, raster, gpu, period, bits), tick, sequence, length = signatures.pop()
    result = dict(display=size, raster=raster, gpu=gpu, period_ns=period, bits=bits, first_tick=tick,
                  first_sequence=sequence, measured=length, trials=len(trials), routes={})
    for route in sorted(routes):
        frames = {m: [] for m in order}
        for trial in sorted(trials):
            first = order[::-1] if trial % 2 else order
            for slot, mode in enumerate(first+first[::-1]):
                actual, rows = blocks.get((route, trial, slot), (None, []))
                require(actual == mode, "Wrong mirrored order")
                frames[mode].extend(rows)
        absolute = {m: {k: stats([r[k] for r in rows]) for k in METRICS} for m, rows in frames.items()}
        contrasts = {}
        pairs = [(m, "off") for m in order if m not in ("original", "off")]
        if "original" in modes:
            pairs += [(m, "original") for m in order if m != "original"]
        if "glossy" in modes:
            pairs.append(("glossy", "shared"))
        for arm, ref in pairs:
            deltas = {k: [a[k]-b[k] for a,b in zip(frames[arm], frames[ref])] for k in METRICS}
            means = [statistics.mean(deltas["ns"][i:i+2*length])/1e6
                     for i in range(0, len(deltas["ns"]), 2*length)]
            # Exact enumeration for the default three-trial design. Resample
            # complete trials, never frames within a run.
            interval = None
            if len(means) <= 5:
                samples = sorted(map(statistics.mean, itertools.product(means, repeat=len(means))))
                n = len(samples)
                interval = [round(samples[int(n*.025)], 6), round(samples[int(n*.975)], 6)]
            contrasts[f"{arm}-{ref}"] = dict(
                paired_ms={k: stats(v) for k,v in deltas.items()},
                trial_means_ms=[round(v, 6) for v in means], bootstrap95_mean_ms=interval,
                difference_of_p95_ms=round(absolute[arm]["ns"]["p95"]-absolute[ref]["ns"]["p95"], 6))
        result["routes"][route] = dict(absolute_ms=absolute, contrasts=contrasts)
    return result


def screen(data, platform):
    def cost(route):
        return data["routes"][route]["contrasts"]["shared-off"]["paired_ms"]["ns"]
    values = [cost("tour")["mean"], cost("tour")["p95"], cost("idle")["mean"]]
    return {k: {"ms": v, "limit_ms": limit, "status": "pass" if v <= limit else "miss"}
            for k,v,limit in zip(("motion_mean", "motion_p95", "idle_mean"), values, LIMITS[platform])}


def controls():
    result = {}
    for platform, digest in CONTROLS.items():
        data = timing(file_bytes(P1 / f"stable-{platform}.zip", digest))
        result[platform] = dict(archive_sha256=digest, timing=data, diffuse_short_screen=screen(data, platform),
                                sustained="unmeasured", quality="unmeasured", qualification="unmeasured",
                                Unity="unsupported", Unreal="unsupported",
                                reason="No matched external build or held-out comparison supplied")
    return result



def quality(raw):
    """Inverse-probability weighted linear radiance errors by held-out view."""
    reader = csv.DictReader(io.StringIO(raw.decode("utf8")))
    require(reader.fieldnames == "tick,view,region,sample,weight,rr,rg,rb,er,eg,eb,supported".split(","),
            "Wrong linear reference CSV header")
    reference = hashlib.sha256()
    seen, groups = set(), {}
    for row in reader:
        identity = (int(row["tick"]), row["view"], row["region"], row["sample"])
        require(identity not in seen and all(identity[1:]) and row["supported"] in ("0", "1"), "Invalid sample")
        seen.add(identity)
        weight = float(row["weight"])
        ref = [float(row[c]) for c in ("rr", "rg", "rb")]
        est = [float(row[c]) for c in ("er", "eg", "eb")]
        require(all(math.isfinite(x) and x >= 0 for x in [weight]+ref+est) and weight > 0,
                "Invalid linear RGB or sample weight")
        missing = row["supported"] == "0"
        if missing:
            est = [0.0]*3
        reference.update(json.dumps([identity, weight, ref], separators=(",", ":")).encode())
        def y(rgb):
            return sum(a*b for a,b in zip(rgb, (.2126, .7152, .0722)))
        r, e = y(ref), y(est)
        for group in (identity[:2], identity[:3]):
            acc = groups.setdefault(group, dict(weight=0, ref=0, est=0, deficit=0, excess=0, missing=0, rgb=0, worst=0))
            acc["weight"] += weight
            acc["ref"] += weight*r
            acc["est"] += weight*e
            acc["missing"] += weight*missing
            acc["deficit"] += weight*max(r-e, 0)
            acc["excess"] += weight*max(e-r, 0)
            acc["rgb"] += weight*sum(abs(a-b) for a,b in zip(ref, est))/3
            acc["worst"] = max(acc["worst"], abs(e-r))
    require(seen, "No quality samples")
    metrics = []
    for key, g in sorted(groups.items()):
        total, w = g["ref"], g["weight"]
        err = g["deficit"] + g["excess"]
        metrics.append(dict(group=key, relative_error=err/total if total else None,
                            brightness=g["est"]/total if total else None, absolute_error=err/w,
                            missing_fraction=g["missing"]/w, rgb_mae=g["rgb"]/w, worst=g["worst"],
                            deficit=g["deficit"]/w, excess=g["excess"]/w))
    bright = [m for m in metrics if len(m["group"]) == 2 and m["brightness"] is not None]
    return dict(reference_sha256=reference.hexdigest(), samples=len(seen), groups=metrics,
                max_view_error=max((m["relative_error"] for m in bright), default=None),
                brightness_screen=bool(bright) and all(.95 <= m["brightness"] <= 1.05 for m in bright),
                max_black_error=max((m["worst"] for m in metrics if m["brightness"] is None), default=0),
                complete=all(m["missing_fraction"] == 0 for m in metrics))


MATCH = ("platform", "device", "cpu", "gpu", "os", "driver", "display", "raster", "display_mode",
         "timing_boundary", "feature", "preparation", "seed", "exposure", "aa", "upscaling", "warmup",
         "scene_sha256", "assets_sha256", "trajectory_sha256", "lighting_sha256", "shadows_sha256",
         "material_response_sha256", "post_sha256", "streaming_sha256", "reference_protocol_sha256")


def load_point(path):
    manifest = json.loads(path.read_text(encoding="utf8"))
    require(manifest["engine"] in ("Kaiju", "Unity", "Unreal"), "Unsupported engine")
    context = manifest["workload"]
    for k in MATCH:
        require(isinstance(context[k], (str, int)) and not isinstance(context[k], bool)
                and str(context[k]).strip(), f"Missing workload field {k}")
        if k.endswith("_sha256"):
            require(isinstance(context[k], str) and HASH.fullmatch(context[k]), f"Invalid {k}")
    require(type(context["black_tolerance"]) in (float, int) and math.isfinite(context["black_tolerance"])
            and context["black_tolerance"] >= 0, "Invalid declared black-level tolerance")
    require(context["platform"] in LIMITS and context["feature"] in ("diffuse", "combined")
            and int(context["warmup"]) >= 32, "Unknown platform/feature or short warmup")
    if context["platform"] == "duo":
        require(context["device"] == "Surface Duo 2", "Wrong mobile device")
    for k in ("id", "version", "renderer", "trace_mode", "tier", "compiler", "build_tags",
              "off_policy", "baseline_changes", "coupled_costs"):
        require(isinstance(manifest[k], str) and manifest[k].strip(), f"Missing configuration {k}")
    for k in ("build_sha256", "project_sha256", "settings_sha256"):
        require(HASH.fullmatch(manifest[k]), f"Invalid {k}")
    for k in ("off_verified", "held_out", "supported_on_device", "independent_reference", "full_frame_boundary"):
        require(manifest[k] is True, f"Missing evidence for {k}")
    def artifact(key):
        item = manifest[key]
        return file_bytes(path.parent / item["file"], item["sha256"])
    data = timing(artifact("timing"))
    for k in ("display", "raster", "gpu"):
        require(data[k] == context[k], f"Capture and workload disagree on {k}")
    arm = "shared" if context["feature"] == "diffuse" else "glossy"
    route = data["routes"]["tour"]
    require("original" in route["absolute_ms"] and arm in route["absolute_ms"],
            "Need unchanged original, disabled and requested updating modes")
    error = quality(artifact("quality"))
    require(all(data["first_tick"] <= m["group"][0] < data["first_tick"]+data["measured"]
                for m in error["groups"]), "Quality outside measured trajectory")
    return dict(manifest=manifest, timing=data, quality=error, total=route["absolute_ms"][arm]["ns"]["mean"],
                delta=route["contrasts"][arm+"-original"]["paired_ms"]["ns"]["mean"],
                diffuse_short_screen=screen(data, context["platform"]))


def compatible(a, b):
    def identity(p):
        t = p["timing"]
        return (p["manifest"]["workload"], p["quality"]["reference_sha256"],
                t["first_tick"], t["measured"], sorted(t["routes"]))
    return identity(a) == identity(b)


def curves(points):
    # No interpolation across unmeasured settings. Include the baseline tax
    # in incremental cost, and report a separate whole-game cost frontier.
    scores = []
    for cost in ("delta", "total"):
        rows = [(p[cost], p["quality"]["max_view_error"], p["manifest"]["id"]) for p in points
                if p["quality"]["brightness_screen"] and p["quality"]["complete"]
                and p["quality"]["max_black_error"] <= p["manifest"]["workload"]["black_tolerance"]]
        scores.append(dict(cost=cost, points=sorted(rows)))
    return scores


def compare(points, external):
    kaiju = [p for p in points if p["manifest"]["engine"] == "Kaiju"]
    other = [p for p in points if p["manifest"]["engine"] == external]
    if not other or not kaiju:
        return dict(status="unsupported", reason="Missing matched playable configuration")
    cases = []
    for a in kaiju:
        left = [p for p in kaiju if compatible(a,p)]
        right = [p for p in other if compatible(a,p)]
        if not right or left[0] is not a:
            continue
        case = dict(kaiju=[p["manifest"]["id"] for p in left],
                    external=[p["manifest"]["id"] for p in right], curves=[])
        for k, e in zip(curves(left), curves(right)):
            def best(rows, bound, axis):
                return min(((row[1-axis], row[2]) for row in rows if row[axis] <= bound), default=None)
            rows = k["points"] + e["points"]
            series = {"cost_axis_ms": k["cost"]}
            for axis, name in enumerate(("max_error_at_ms", "ms_at_max_error")):
                series[name] = [{"bound": bound, "Kaiju": best(k["points"], bound, axis),
                                 external: best(e["points"], bound, axis)}
                                for bound in sorted({r[axis] for r in rows})]
            case["curves"].append(series)
        cases.append(case)
    if not cases:
        return dict(status="unsupported", reason="No identical workload and reference sample set")
    return dict(status="short diagnostics", cases=cases, qualification="unmeasured")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("points", type=Path, nargs="*", help="One JSON manifest per measured quality setting")
    args = p.parse_args()
    if args.points:
        points, unavailable = [], []
        for path in args.points:
            try:
                points.append(load_point(path))
            except FileNotFoundError as e:
                unavailable.append(dict(point=path.name, status="unsupported", reason="Missing " + Path(e.filename).name))
            except (KeyError, TypeError, ValueError, zipfile.BadZipFile) as e:
                unavailable.append(dict(point=path.name, status="unsupported", reason=str(e)))
        require(len(set(p["manifest"]["id"] for p in points)) == len(points), "Duplicate point identity")
        require(len({p["manifest"]["timing"]["sha256"] for p in points}) == len(points),
                "Repeated timing archive cannot serve as another configuration")
        result = dict(points=points, unavailable=unavailable, comparisons={e: compare(points,e) for e in ("Unity", "Unreal")})
    else:
        result = controls()
    print(json.dumps(result, indent=2, allow_nan=False))


if __name__ == "__main__":
    main()
