"""Read measured route totals without adding overlapping CPU and GPU scopes."""
from argparse import ArgumentParser
import json
from pathlib import Path
from statistics import median


def summarize(folder):
    r = json.loads((folder / "report.json").read_text())
    frames = r["Samples"]
    assert r["Run"]["Action"] == "measure" and r["CompleteTimestamps"]
    assert r["Warmup"] == 48 and [s["Index"] for s in frames] == list(range(456))
    records = [f["Stats"] for f in frames]
    for i, frame in enumerate(frames):
        assert frame["GPUSequence"] == frames[0]["GPUSequence"] + i
        assert not frame["Dropped"] and frame["IntervalNS"] > 0 and frame["GPUNS"] > 0
        assert not any(records[i][k] for k in ("Skipped", "Fallback", "PatchQueryFailure"))
    native = [g for g in records if g["PatchNativeBuildNS"]]
    # The original single world BLAS had one 3xfloat3 vertex tuple per
    # triangle and one TLAS instance. M6b reports actual uploaded sizes.
    legacy = bool(native and "PatchNativeInputBytes" not in native[0])
    inputs = sum(36*g["Faces"]+64 if legacy else g["PatchNativeInputBytes"] for g in native)
    for g in native:
        rebuilt = g["Faces"] - g.get("PatchNativeReusedFaces", 0)
        assert 0 <= rebuilt <= g["Faces"] and g["PatchHardware"]
        if not legacy:
            instances, extra = divmod(g["PatchNativeInputBytes"] - rebuilt*36, 64)
            assert not extra and 1 <= instances <= g["PatchInstances"]
    ms = lambda seq: round(sum(seq)/1e6, 3)
    return {
        "route_ms": ms(f["IntervalNS"] for f in frames),
        "cpu_prepare_ms": ms(g["PatchPrepareNS"] for g in records),
        "including_bvh_ms": ms(g["PatchBuildNS"] for g in records),
        "including_native_ms": ms(g["PatchNativeBuildNS"] for g in native),
        "gpu_ms": ms(f["GPUNS"] for f in frames),
        "gpu_patches_ms": ms(f["PatchesNS"] for f in frames),
        "gpu_opaque_ms": ms(f["OpaqueNS"] for f in frames),
        "median_present_ms": round(median(f["CPU"]["Present"] for f in frames)/1e6, 3),
        "packed_upload_bytes": sum(g["UploadedBytes"] for g in records),
        "native_input_bytes": inputs,
        "native_inputs_inferred": legacy,
        "native_updates": len(native),
        "peak_update_scratch_bytes": max(g["PatchNativeScratchBytes"] for g in records),
        "peak_rigid_cache_bytes": max(g.get("PatchRigidBytes",0) for g in records),
        "startup_prepare_ms": r["FirstStats"]["PatchPrepareNS"]/1e6,
    }


if __name__ == "__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("output", type=Path)
    p.add_argument("runs", nargs="+", type=Path)
    args = p.parse_args()
    results = {path.name:summarize(path) for path in args.runs}
    assert len(results) == len(args.runs)
    args.output.write_text(json.dumps(results, indent=2))
    print(len(results), "measured routes", args.output)
