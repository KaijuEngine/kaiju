"""Validate the paired path experiments. python -B compare_reuse.py desktop android"""
import math
from pathlib import Path
import statistics as stats
import sys

import compare27 as base
import compare_response as response
from compare_response import TERMS, VIEWS
import compare_split as split

MODES = ("solo", "swap", "knot", "solohq", "swaphq", "knothq", "bridge", "bridgehq")
MAIN = ("trial", "combo")
VERIFY = ("verify", "check")
DRAW = ("solo", "knot", "bridge", "knothq")
SCHEMAS = dict(response.SCHEMAS,
    PATHBUDGET="kind count run mean p95 p99 peak signal",
    PATHHIT="solver view samples term hits brightness error noise ref",
    PATHSPARSE="solver view term hits misses brightness error noise ref mae missing",
    PATHWORK="solver view hits fresh direct checks rejected",
    PATHCYCLE="solver view black repeat fresh linear",
    PATHDONOR="solver hits ref brightness error",
    PATHDIVIDER="solver kind step hits lit mean peak side",
    PATHCUT="solver phase ms retained allocated visible hidden camera fresh direct checks edges rejected rebuilt active",
    PATHMOTION="solver refills checks peak direct mallocs allocated signal",
    PATHTERMS="solver view hits misses checks first_ref tail_ref first_brightness first_error "
              "tail_brightness tail_error brightness error",
    PATHCEILING="kind scene view samples term hits misses brightness error noise ref mae missing "
                "slot_noise visible pins checks",
    PATHALLOC="view kind width height samples visible_paths hidden_paths hits misses brightness error missing ref",
    PATHGPURUN="solver phase trial mean p95 p99 peak solve upload wait first_warm",
    PATHGPUQUALITY="solver frame hits misses brightness error noise missing cpu_error parity_error rgb_mae read_ms",
    PATHGPUSETUP="solver load_ms gbuffer_ms pack_ms cold_ms init_ms teardown_ms retained_bytes "
                 "buffer_bytes upload_bytes submissions",
    ORBITPACK=response.SCHEMAS["SOLVEPACK"],
)


def read(folder, groups, tag):
    return response.read(folder, groups, tag, SCHEMAS, fifth_tolerance=1e-5)


def operators(folder):
    parts = read(folder, MAIN, "PATHTERMS")
    summary = split.device(folder, ("controls", *MAIN), ("indexed", "fine"), MODES, set(MODES[:6]), parts)
    aux, spec = base.read([folder / "recheck.txt"])
    speed, other = base.read([folder / "repeat.txt"])
    base.require(spec == other and {r["solver"] for r in aux["DRIVER27"]} == set(MODES[-2:]), spec)
    base.save(folder, "repeat27", [base.speed(speed if m in MODES[:6] else aux, m) for m in MODES])
    samples = read(folder, MAIN, "RESPONSEBLIND")
    table = base.unique(samples, "solver view step term", [(m, v, k, t) for m in MODES for v in VIEWS
                                                          for k in (1, 4, 64) for t in TERMS])
    for term in TERMS:
        split.check_pairs([r for r in samples if r["term"] == term], "hits ref noise")
    for mode in MODES:
        for view in VIEWS:
            for step in (1, 4, 64):
                first, tail, four, fifth, total = (table[mode, view, step, t] for t in TERMS)
                for a, b in ((first, tail), (four, fifth)):
                    for key in ("brightness", "unity"):
                        def energy(r):
                            base.require(r["ref"] > 0 and 0 <= r["misses"] <= r["hits"], r)
                            return r["ref"] * r.get(key, 1)
                        base.require(math.isclose(energy(a)+energy(b), energy(total), rel_tol=1e-5, abs_tol=1e-6), total)
    for row in summary:
        mode = row["solver"]
        failed = row["failed_checks"].split()
        for term in ("first", "tail", "total"):
            label = "new_" + term
            if mode in MODES:
                bright, spatial = split.limits(row, label, [table[mode, v, 64, term] for v in VIEWS])
                if not bright:
                    failed.append(label + "_brightness")
                if term == "total" and not spatial:
                    failed.append(label + "_error")
            else:
                for suffix in ("_min", "_max", "_worst"):
                    row[label + suffix] = ""
        row["failed_checks"] = " ".join(failed)
    base.save(folder, "reuse", summary)
    base.save(folder, "disjoint", samples)
    stream = read(folder, ["stream", "replace"], "STREAM")
    phases = ("cold", "pleats", "edit", "fresh_edit", "screen", "fresh_screen", "reload")
    base.unique(stream, "solver phase", [(m, p) for m in MODES for p in phases])
    for r in stream:
        base.require(r["max_diff"] <= 1e-5 and r["heap_after"] <= r["heap_upper"] and r["energy"] > 0, r)
    base.save(folder, "stream", stream)



def challenge(folder):
    def evidence(groups, tag, keys, expected):
        rows = read(folder, groups, "PATH"+tag)
        base.unique(rows, keys, expected)
        base.save(folder, tag.lower(), rows)
        return rows

    budget = [("camera", 448)] + [(p, n) for p in ("hemisphere", "shadow", "segment") for n in (512, 2048)]
    evidence(["budget"], "BUDGET", "kind count run", [(*b, j) for b in budget for j in range(3)])
    cuts = ("cold", "cut", "jump", "close", "open", "return")
    evidence(MAIN, "CUT", "solver phase", [(m, p) for m in MODES for p in cuts])
    evidence(MAIN, "MOTION", "solver", [(m,) for m in MODES])
    cases = [(m, v) for m in MODES for v in VIEWS]
    evidence(VERIFY, "WORK", "solver view", cases)
    for row in evidence(VERIFY, "CYCLE", "solver view", cases):
        base.require(max(row[k] for k in ("black", "repeat", "fresh", "linear")) < 1e-5, row)
    evidence(VERIFY, "DONOR", "solver", [(m,) for m in MODES])
    sides = [(m, k, s, side) for m in MODES for k in ("geometry", "screen")
             for s in range(1, 4) for side in ("blocked", "same")]
    for row in evidence(VERIFY, "DIVIDER", "solver kind step side", sides):
        base.require(row["hits"] == 60 and 0 <= row["lit"] <= 60, row)
        if row["side"] == "blocked":
            base.require(row["peak"] == row["lit"] == 0, row)
        else:
            base.require(row["mean"] > 0, row)
    targets = [(*c, t) for c in cases for t in TERMS]
    sparse = evidence(VERIFY, "SPARSE", "solver view term", targets)
    # Both independent sensitivity sweeps use the same random stream.
    exact = read(folder, VERIFY[:1], "PATHHIT")
    second = read(folder, VERIFY[1:], "PATHHIT")
    base.require([r for r in exact if r["solver"] == "iid"] ==
                 [r for r in second if r["solver"] == "iid"], "Independent controls changed")
    exact.extend(r for r in second if r["solver"] != "iid")
    base.unique(exact, "solver view term samples", [(*c, 0) for c in targets] +
                [("iid", v, t, n) for v in VIEWS[-2:] for t in TERMS for n in (1, 4, 16, 64, 256, 1024, 4096)])
    for term in TERMS:
        for data in (exact, sparse):
            split.check_pairs([r for r in data if r["term"] == term], "hits ref noise")
    base.save(folder, "hit", exact)
    if folder.name == "desktop":
        scenes = dict(gallery=VIEWS[-2:], pleats=VIEWS[:3], held=split.VIEWS, adversary=split.VIEWS)
        pairs = [(k, s, v, t) for k in ("exact", "sparse") for s in scenes for v in scenes[s] for t in TERMS]
        rows = evidence(["ceiling"], "CEILING", "kind scene view term", pairs)
        for r in rows:
            base.require(r["ref"] > 0 and 0 <= r["misses"] <= r["hits"], r)


        alloc = evidence(["allocation"], "ALLOC", "view kind width samples",
                         [(v, k, 28*i, n) for v in ("primary", "moved", "reverse")
                          for k in ("fast", "verified") for i in (1, 2, 4) for n in (16//(i*i), 1024)])
        split.check_pairs(alloc, "hits ref")
        for r in alloc:
            base.require(r["samples"] == 1024 or r["samples"]*r["width"]*r["height"] == 7168, r)


def gpu(folder):
    runs = read(folder, ["vk"], "PATHGPURUN")
    quality = read(folder, ["vk"], "PATHGPUQUALITY")
    setup = read(folder, ["vk"], "PATHGPUSETUP")
    base.unique(runs, "solver phase trial", [(m, p, i) for m in DRAW for p in ("live", "replay") for i in (1, 2, 3)])
    base.unique(quality, "solver frame", [(m, k) for m in DRAW for k in (29, 89)])
    base.unique(setup, "solver", [(m,) for m in DRAW])
    for r in runs:
        base.require(abs(r["mean"] - r["solve"] - r["upload"] - r["wait"]) < 1e-6, r)
    for r in setup:
        base.require(r["submissions"] == 914 and r["upload_bytes"] == 21520, r)
    for r in quality:
        base.require(r["hits"] > r["misses"] and r["brightness"] > 0, r)
    base.save(folder, "gpurun", runs)
    base.save(folder, "gpuquality", quality)
    base.save(folder, "gpusetup", setup)


def raster(folder):
    response.conditions_table(folder, ("budget", "controls", "trial", "verify", "stream", "combo", "check",
                                       "replace", "recheck", "repeat", "blind", *("draw-"+m for m in DRAW), "vk"))
    runs, quality, builds, parity = [], [], [], []
    for mode in DRAW:
        group = ["draw-" + mode]
        rows = read(folder, group, "RASTER")
        base.unique(rows, "run arm frame", [(r, a, i) for r in range(3) for a in range(4) for i in range(120)])
        times = {k: base.unique(read(folder, group, tag), "run frame", [(j, i) for j in range(3) for i in range(120)])
                 for k, tag in ((1, "SOLVEPACK"), (3, "ORBITPACK"))}
        quality += read(folder, group, "RASTERQUALITY")
        builds += read(folder, group, "RASTERBUILD")
        parity += read(folder, group, "RASTERPARITY")
        for j in range(3):
            for arm, name in enumerate(("direct", "live", "orbit", "rebuild")):
                frames = [r for r in rows if r["run"] == j and r["arm"] == arm]
                values = sorted(r["ns"]/1e6 for r in frames)
                cpu = 0
                if arm in times:
                    for r in frames:
                        x = times[arm][j, r["frame"]]
                        base.require(0 < x["cpu_ns"] <= x["transfer_ns"] == r["send_ns"] <= r["ns"], r)
                        cpu += x["cpu_ns"]/120e6
                transfer = stats.mean(r["send_ns"]/1e6 for r in frames)
                mean = stats.mean(values)
                if arm % 2 == 0:
                    control = mean
                runs.append(dict(solver=mode, run=j, phase=name, mean=mean, p95=values[113],
                                 p99=values[118], peak=values[-1], solve_pack=cpu, transfer_upload=transfer-cpu,
                                 draw_wait=mean-transfer, incremental=mean-control))
    base.unique(quality, "solver step", [(m, k) for m in DRAW for k in (29, 89, 59)])
    base.unique(builds, "solver", [(m,) for m in DRAW])
    base.unique(parity, "solver step", [(m, k) for m in DRAW for k in (29, 89, 59)])
    base.save(folder, "raster-parity", parity)
    base.save(folder, "raster", runs)
    base.save(folder, "raster-quality", quality)
    base.save(folder, "raster-build", builds)


if __name__ == "__main__":
    if not sys.argv[1:]:
        raise SystemExit(__doc__)
    for arg in sys.argv[1:]:
        folder = Path(arg)
        operators(folder)
        challenge(folder)
        gpu(folder)
        if folder.name == "android":
            raster(folder)
