"""Summarize the depth visibility trace in uncaptured Shared Radeon runs.

Compare runs only after the matched route checks in radeon_intervals.py.
CPU spans overlap GPU execution. Adjacent GPU timestamps share a queue clock.
"""
import json
from pathlib import Path
from statistics import mean
import sys


def summarize(folder):
    run = json.loads((folder / "report.json").read_bytes())
    samples = run["Samples"]
    assert run["Device"] == "AMD Radeon(TM) Graphics"
    assert run["Run"]["Action"] == "measure" and run["Run"]["Mode"] == "off"
    assert run["CompleteTimestamps"] and run["Raster"] == run["Output"] == [1920, 1080]
    assert len(samples) == 456
    rows = []
    for i, f in enumerate(samples):
        assert f["Index"] == i and f["GPUSequence"] == samples[0]["GPUSequence"] + i
        assert not f["Dropped"] and not f["Stats"]["Sites"] and f["DepthFrames"] > 0
        c = f["CPU"]
        tick = c["TickNS"]
        assert c["ValidBits"] == 64 and c["VisBegin"] < c["VisEnd"] <= c["MainBegin"]
        assert abs((c["MainEnd"] - c["MainBegin"]) * tick - f["GPUNS"]) <= 1
        if not i:
            continue
        prior = samples[i-1]
        rows.append(dict(wall=f["IntervalNS"], prior=prior["GPUNS"],
                         before=(c["VisBegin"] - prior["CPU"]["MainEnd"]) * tick,
                         visibility=(c["VisEnd"] - c["VisBegin"]) * tick,
                         after=(c["MainBegin"] - c["VisEnd"]) * tick,
                         record=c["Record"], fence=c["VisDoneAt"] - c["VisWaitAt"],
                         query_record=c["VisSubmitAt"] - c["QueryAt"],
                         query_submit=c["VisWaitAt"] - c["VisSubmitAt"],
                         result=c["ResultsAt"] - c["VisDoneAt"],
                         setup=c["Upload"], submit=c["Submit"], present=c["Present"]))
    print(folder.name, "mean ms across adjacent frames")
    for label, selected in [("all", rows), ("edits", rows[95:]),
                            ("uploads", [r for r in rows if r["setup"]])]:
        if selected:
            print(label, len(selected), " ".join(
                f"{k}={mean(x[k] for x in selected)/1e6:.3f}" for k in selected[0]))
    cpus = [f["CPU"] for f in samples]
    print("texture setups", [(i, c["UploadCount"]) for i,c in enumerate(cpus) if c["UploadCount"]])
    if "VisCalls" in cpus[0]:
        print("visibility across all 456 frames")
        for phase in range(2):
            print(phase, sum(c["VisCalls"][phase] for c in cpus), "draws",
                  sum(c["VisIndices"][phase] for c in cpus)//3, "triangles")
        print("position stream triangles per phase", sum(c.get("CompactIndices", 0) for c in cpus)//3)
    if "DecodedBytes" in run:
        print("decoded source bytes admitted", run["DecodedBytes"],
              "hits", run["DecodedHits"]-run["StartHits"],
              "misses", run["DecodedMisses"]-run["StartMisses"])


if __name__ == "__main__":
    for name in sys.argv[1:]:
        summarize(Path(name))
