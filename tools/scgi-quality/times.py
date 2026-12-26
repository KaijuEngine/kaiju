"""Build compact timing tables after running the Bistro or quality audit."""
import argparse
import json
from pathlib import Path
from statistics import median, quantiles


def pacing(frames, fps):
    """Keep whole-frame misses separate from GPU intervals and summed latency."""
    late = [f for f in frames if f["IntervalNS"] * fps > 1_000_000_000]
    worst = max(frames, key=lambda f: f["IntervalNS"])
    return dict(late=len(late), gpuLate=sum(f["GPUNS"] * fps > 1_000_000_000 for f in frames),
                worstIndex=worst["Index"], worstMS=worst["IntervalNS"]/1e6,
                lateIndices=[f["Index"] for f in late])


def row(path, targets=()):
    r = json.loads((path / "report.json").read_text())
    assert r["Run"]["Action"] == "measure" and r["CompleteTimestamps"]
    s = r["Samples"]
    assert len(s) == 456 and r["Warmup"] == 48
    assert all(f["Index"] == i and f["GPUSequence"] == s[0]["GPUSequence"] + i
               for i, f in enumerate(s))
    assert all(f["IntervalNS"] > 0 and f["GPUNS"] > 0 and not f["Dropped"] for f in s)
    stats = [f["Stats"] for f in s]
    assert all(not g["Fallback"] and not g["Skipped"] and not g["PatchQueryFailure"] for g in stats)
    hw = stats[0]["PatchHardware"]
    assert all(g["PatchHardware"] == hw for g in stats)
    mode = r["Run"]["Mode"]
    if mode == "off":
        assert all(f["PatchesNS"] == 0 and f["Stats"]["Updates"] == 0 for f in s)
        traversal = "off"
    else:
        assert all(f["PatchesNS"] > 0 for f in s)
        traversal = "native" if hw else "software"

    def pair(values):
        values = [v/1e6 for v in values]
        if not values:
            return "—"
        p95 = quantiles(values, n=100, method="inclusive")[94] if len(values)>1 else values[0]
        return f"{median(values):.3f}/{p95:.3f}"

    whole = [f["IntervalNS"] for f in s]
    rate = 1e9 * len(whole) / sum(whole)
    print("|",path.name,"|",traversal,"|",pair(whole),"|",f"{rate:.2f}",
          "|",pair(f["GPUNS"] for f in s),"|",pair(f["PatchesNS"] for f in s),
          "|",pair(f["OpaqueNS"] for f in s),"|")
    details = {}
    for label, frames in [
        ("all", s),
        ("rebuild", [f for f in s if f["Stats"]["PatchRebuilt"]]),
        ("refit", [f for f in s if f["Stats"]["PatchRefits"]]),
        ("shift", [f for f in s if f["Stats"]["PatchHistoryCopies"]]),
        ("ordinary", [f for f in s if not any(f["Stats"][k] for k in
                     ("PatchHistoryCopies","PatchRefits","PatchRebuilt"))]),
    ]:
        if not frames:
            continue
        fields = {k:pair(f[k] for f in frames) for k in
                  ("IntervalNS","GPUNS","OpaqueNS","PatchesNS","PrepareNS")}
        fields.update({k:pair(f["Stats"][k] for f in frames) for k in
                       ("PatchBuildNS","PatchNativeBuildNS")})
        fields.update({"CPU."+k:pair(f["CPU"][k] for f in frames) for k in frames[0]["CPU"]})
        details[label] = dict(frames=len(frames),ms=fields)
        if targets:
            details[label]["pacing"] = {fps:pacing(frames, fps) for fps in targets}
    peak = {k:max(g[k] for g in [r["FirstStats"], *stats]) for k in
            ("Sites","PatchBVHBytes","PatchScratchBytes","PatchNativeBytes","PatchNativeScratchBytes",
             "CPUBytes","GPUBytes","UploadedBytes")}
    return dict(device=r["Device"],driver=r["Driver"],raster=r["Raster"],output=r["Output"],
                controls=r["Settings"],traversal=traversal,meanFPS=rate,peak=peak,
                first=r["FirstStats"],details=details)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("runs", nargs="+", type=Path)
    parser.add_argument("--fps", type=int, action="append", default=[],
                        help="Report intervals over this frame budget. Repeat for multiple targets.")
    args = parser.parse_args()
    if any(fps <= 0 for fps in args.fps):
        parser.error("FPS must be positive")
    print("All times in ms, median/p95 inclusive. FPS uses elapsed time. GPU scopes can overlap.\n")
    print("| Run | Path | Frame | FPS | GPU | Patches | Opaque |")
    print("| --- | --- | ---: | ---: | ---: | ---: | ---: |")
    results = {p.name:row(p, args.fps) for p in args.runs}
    assert len(results) == len(args.runs)
    args.output.write_text(json.dumps(results,indent=2))
    for fps in args.fps:
        print(f"\nIntervals over 1/{fps} second, including all scene changes.\n")
        print("| Run | Frames | Late | GPU late | Worst frame | Worst ms |")
        print("| --- | ---: | ---: | ---: | ---: | ---: |")
        for name, result in results.items():
            group = result["details"]["all"]
            p = group["pacing"][fps]
            print("|",name,"|",group["frames"],"|",p["late"],"|",p["gpuLate"],
                  "|",p["worstIndex"],"|",f'{p["worstMS"]:.3f}',"|")
    print("\nPeak counts and allocated or reported bytes, including initialization.\n")
    print("| Run | Sites | Packed GPU | Native AS | Native scratch | BVH | Build scratch | Upload |")
    print("| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
    for name, result in results.items():
        print("|",name,"|"," | ".join(str(result["peak"][k]) for k in
              ("Sites","GPUBytes","PatchNativeBytes","PatchNativeScratchBytes","PatchBVHBytes",
               "PatchScratchBytes","UploadedBytes")),"|")
