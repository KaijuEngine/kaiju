"""Audit a matched GI-off ablation against the native unmodified route."""
from pathlib import Path
import argparse
from statistics import median, mean, quantiles
import json
import regression


def summary(folder, reference):
    regression.check(reference, folder)
    r = json.loads((folder / "report.json").read_text())
    assert r["Raster"] == r["Output"] == [1920, 1080]
    assert r["Run"]["Mode"] == "off" and r["Run"]["Action"] == "measure"
    probe = r["Run"]["Diagnostic"]
    frames = r["Samples"]
    rows = []
    for t in frames:
        assert t["PatchesNS"] == 0 and t["Stats"]["Updates"] == 0
        c = t["CPU"]
        assert c["OtherDraws"] == 0
        if probe != "shell":
            assert c["VisibilityGPUNS"] > 0 and c["OpaqueTriangles"] > 0
        passes = {}
        for item in t["Passes"]:
            name = item["Name"]
            if name.startswith("light_offscreen"):
                name = "shadow"
            passes[name] = passes.get(name, 0) + item["Duration"]
        assert t["OpaqueNS"] == passes["opaque"]
        row = dict(wall=t["IntervalNS"], gpu=t["GPUNS"], opaque=t["OpaqueNS"],
                   transparent=passes.get("transparent", 0),
                   shadow=passes.get("shadow", 0), combine=passes["combine"],
                   blit=passes.get("blit", 0), vis=c["VisibilityGPUNS"],
                   wait=c["VisibilityNS"], load=c["LoadNS"], decode=c["DecodeNS"],
                   setup=c["SetupTextureNS"], record=c["Record"], between=c["Between"],
                   rest=c["Record"]-c["VisibilityNS"]-c["LoadNS"])
        row = {key: value/1e6 for key, value in row.items()}
        row.update({key: value for key, value in c.items()
                    if not key.endswith("NS") and key not in ("Fence","Between","Acquire","Setup","Record","Submit","Present","Pacing")})
        row["Sent"] = c["OpaqueTriangles"]-c["OmittedTriangles"]
        rows.append(row)

    def stats(values):
        return dict(mean=mean(values), median=median(values),
                    p95=quantiles(values, n=100, method="inclusive")[94],
                    lo=min(values), hi=max(values))

    result = dict(probe=probe, fps=1000/mean(f["wall"] for f in rows),
                  late30=sum(f["wall"]>1000/30 for f in rows),
                  late60=sum(f["wall"]>1000/60 for f in rows),
                  costs={k:stats([row[k] for row in rows]) for k in rows[0]},
                  frames=rows)
    print(probe,round(result["fps"],3),"FPS",
          "mean", {k:round(v["mean"],3) for k,v in result["costs"].items()})
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("reference", type=Path)
    parser.add_argument("folders", nargs="+", type=Path)
    args = parser.parse_args()
    for folder in args.folders:
        result = summary(folder,args.reference)
        folder.with_suffix(".costs.json").write_text(json.dumps(result, indent=2))
