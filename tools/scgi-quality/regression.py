"""Check a new player at exactly the poses, quality and ray path of its baseline."""
import argparse
import json
from pathlib import Path
from statistics import median,quantiles
from PIL import Image, ImageChops


def read(path):
    r=json.loads((path/"report.json").read_text())
    s=r["Samples"]
    assert r["Warmup"]==48
    if r["Run"]["Action"]=="still":
        assert [f["Index"] for f in s]==list(range(23,456,24))
    else:
        assert [f["Index"] for f in s]==list(range(456))
    if r["Run"]["Action"]=="measure":
        assert r["CompleteTimestamps"]
        assert all(f["GPUSequence"]==s[0]["GPUSequence"]+i and not f["Dropped"]
                   and f["IntervalNS"]>0 and f["GPUNS"]>0 for i,f in enumerate(s))
        intervals=[f["IntervalNS"]/1e6 for f in s]
        print(path, *[round(n,4) for n in [median(intervals),quantiles(intervals,n=100,method="inclusive")[94],
                      456000/sum(intervals)]], "ms median/p95, fps")
        stats=[f["Stats"] for f in s]
        print("Startup ms", r["FirstStats"]["PatchPrepareNS"]/1e6,
              "sum prepare ms", sum(g["PatchPrepareNS"] for g in stats)/1e6,
              "max CPU bytes",max(g["CPUBytes"] for g in stats),
              "uploaded MB",sum(g["UploadedBytes"] for g in stats)/1e6)
        for k in ("PatchRefits","PatchRebuilt","PatchHistoryCopies"):
            subset=[g for g in stats if g[k]]
            if subset:
                print(k,len(subset),"median prepare ms",median(g["PatchPrepareNS"] for g in subset)/1e6,
                      "median reused faces",median(g.get("PatchReusedFaces",0) for g in subset))
    return r


def check(base,new):
    a,b=read(base),read(new)
    for key in ("Raster","Output","Device","Driver","Lighting","Settings"):
        assert a[key]==b[key],key
    for key in ("Mode","Variant","FullShadows"):
        assert a["Run"][key]==b["Run"][key],key
    measure=b["Run"]["Action"]=="measure"
    assert (a["Run"]["Action"]=="measure")==measure
    exact=0
    for t in b["Samples"]:
        i=t["Index"]
        s=a["Samples"][i]
        for key in ("Index","Position","DoorYaw","SunPitch","Power","Phase","Step","Inserted","Wall","Stone","Chip"):
            assert s[key]==t[key],(i,key)
        for key in ("Faces","Sites","Lights","Orders","Updates","PatchHardware","PatchCenter","PatchFeedback",
                    "PatchDenoisePasses","PatchProbeRays","PatchFiltered","PatchHistoryCopies","PatchMeshes",
                    "PatchRefits","PatchRebuilt","PatchInstances"):
            assert s["Stats"][key]==t["Stats"][key],(i,key)
        assert not any(t["Stats"][k] for k in ("Skipped","Fallback","PatchQueryFailure"))
        if not measure:
            x,y=(root/f"{i:03}.png" for root in (base,new))
            if x.read_bytes()==y.read_bytes():
                exact+=1
            else:
                with Image.open(x) as first, Image.open(y) as second:
                    d=ImageChops.difference(first.convert("RGB"),second.convert("RGB"))
                    print("PNG difference",i,d.getbbox(),d.getextrema())
    print(len(b["Samples"]),"poses matched")
    if not measure:
        print(exact,"byte-identical",new)
        assert exact==len(b["Samples"]),new


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("base",type=Path)
    p.add_argument("new",type=Path)
    args=p.parse_args()
    check(args.base,args.new)
