"""Check snapshot handles against successful Vulkan bindings for a memory.py run."""
import argparse
from collections import Counter
from pathlib import Path
import json
from statistics import median, quantiles


def check(folder):
    report = json.loads((folder/"report.json").read_text())
    frames = report["Samples"]
    assert report["CompleteTimestamps"] and report["Warmup"] == 48
    assert [f["Index"] for f in frames] == list(range(456))
    assert report["Run"]["Mode"] == "on" and report["Run"]["Action"] == "measure"
    assert all(f["GPUSequence"] == frames[0]["GPUSequence"]+i and not f["Dropped"]
               and f["IntervalNS"] > 0 and f["GPUNS"] > 0 for i, f in enumerate(frames))
    assert all(not any(f["Stats"][k] for k in ("Skipped","Fallback","PatchQueryFailure")) for f in frames)
    bindings, snapshots = {}, []
    for line in Path(str(folder)+".err").read_text().splitlines():
        if not line.startswith(("SCGI_BOUND ", "SCGI_SNAPSHOT ")):
            continue
        label, *parts = line.split()
        record = {k:int(v, 0) for k,v in (x.split("=") for x in parts)}
        key = record.pop("handle")
        if label == "SCGI_BOUND":
            assert record["bits"] & (1 << record["type"])
            assert record["size"] <= record["requirement"]
            bindings[key] = record
        else:
            bound = bindings[key]
            assert record["logical"] <= record["size"] == bound["size"]
            assert bound["flags"] & 6 == 6
            snapshots.append(bound)
    assert snapshots and snapshots[0]["size"] == report["FirstStats"]["GPUBytes"]
    assert set(f["Stats"]["GPUBytes"] for f in frames) <= {b["size"] for b in snapshots}
    print(folder, report["Device"], "snapshots", len(snapshots))
    for row,n in Counter(tuple(sorted(b.items())) for b in snapshots).items():
        print(n,dict(row))
    print("Scope, frames, elapsed ms, median / p95 ms, CPU prepare ms, GPU ms, uploaded bytes")
    def scope(f):
        s = f["Stats"]
        if s["PatchHistoryCopies"]:
            return "shift"
        if s["PatchRebuilt"] or s["PatchRefits"]:
            return "geometry"
        return "ordinary"
    for name in ["all","ordinary","shift","geometry"]:
        rows = [f for f in frames if name=="all" or scope(f)==name]
        if not rows:
            continue
        dt = [f["IntervalNS"]/1e6 for f in rows]
        p95 = quantiles(dt, n=100, method="inclusive")[94] if len(dt)>1 else dt[0]
        print(name,len(rows),round(sum(dt),3),round(median(dt),3),round(p95,3),
              round(sum(f["Stats"]["PatchPrepareNS"] for f in rows)/1e6,3),
              round(sum(f["GPUNS"] for f in rows)/1e6,3),
              sum(f["Stats"]["UploadedBytes"] for f in rows))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("runs", type=Path, nargs="+")
    for folder in parser.parse_args().runs:
        check(folder)
