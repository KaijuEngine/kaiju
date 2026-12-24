"""Unreal 5.9 pre-tone lighting diagnostics. No camera or light retiming."""
import argparse
from hashlib import sha256
import json
from pathlib import Path
import re
import subprocess
import sys
import zipfile

import numpy as np
import audit

sys.path.insert(0,str(Path(__file__).resolve().parent.parent/"unity"))
import linear

KAIJU = audit.ROOT / "docs/research/gi/p1/local-finite-linear.zip"
ARMS = ("light","noshadow","noquery")
SCENE = "566c9a5c0d0f8bde8f68a92c5b75d08f75460aa24a18d625b6eb599f227e345d"
MARKER = re.compile(r"Afterlight linear tick=(\d+) method=([01]) exposure=(\d+\.\d+) "
                    r"eye=(-?\d+\.\d+,-?\d+\.\d+,-?\d+\.\d+)")
RHI = "LogRHI: RHI D3D12 with Feature Level SM6 is supported and will be used."
CONFIG = ("LogConfig: Set CVar [[r.Lumen.HardwareRayTracing:0]]",
          "LogConfig: Set CVar [[r.Lumen.DiffuseIndirect.Allow:1]]")
check = audit.require


def ticks(route):
    return [x for x in linear.TICKS if x <= audit.FULL[route][-1]]


def inspect_log(lines, scene, arm, route, mode, *, raw=False):
    """Accept complete ordered events. Keep only the diagnostic lines in the archive."""
    check(arm in (*ARMS, "shadow_noquery") and route in audit.FULL and mode in audit.MODES, "unknown calibration mode")
    keep, events, setup = [], [], set()
    for line in lines.splitlines():
        text = re.sub(r"^\[[0-9.:-]+\]\[\s*\d+\]", "", line)
        if text in (*CONFIG, RHI, "LogRHI: Checking if RHI D3D12 with Feature Level SM6 is supported by your system."):
            check(not events, "late calibration setting")
            setup.add(text)
        elif text.startswith("LogTemp: Display: Afterlight "):
            events.append(text.removeprefix("LogTemp: Display: "))
        elif text.startswith("r.AllowOcclusionQueries = "):
            events.append(text)
        else:
            check(raw and not re.search(r": (Fatal|Error):|Afterlight (linear|calibrated|start|complete)\b|"
                                        r"r\.Lumen\.(HardwareRayTracing|DiffuseIndirect\.Allow):|"
                                        r"^LogRHI: RHI .* with Feature Level|^r\.AllowOcclusionQueries =", text),
                  "unexpected calibration log entry")
            continue
        keep.append(line)
    check({RHI, *CONFIG} <= setup, "missing SM6 or Lumen configuration")
    header = [f"Afterlight calibrated shadows={int(arm in ('light','shadow_noquery'))}",
              f"Afterlight start route={route} lumen={int(mode == 'shared')} poses=360"]
    if arm in ("noquery", "shadow_noquery"):
        header.append('r.AllowOcclusionQueries = "false"')
    check(events[:len(header)] == header and events[-1] == f"Afterlight complete tick={audit.FULL[route][-1]}",
          "wrong launch, query mode or completion")
    for expected, text in zip(ticks(route), events[len(header):-1], strict=True):
        row = MARKER.fullmatch(text)
        check(row is not None and row[1] == str(expected), "missing or repeated tick")
        tick,method,exposure,eye = row.groups()
        check(int(method)==int(mode=="shared") and float(exposure)==1, "camera method or exposure")
        x,y,z = [5.7,1.55,2.6] if route == "door" else scene["frames"][(int(tick)-1)%360]["position"]
        check(np.max(abs(np.array(eye.split(","),float)-np.array([-z,x,y])*100)) < .001,"eye")
    return "\n".join(keep)


def launch(game, cache, arms=ARMS):
    for arm in arms:
        out = cache/("gi-ue-"+arm)
        out.mkdir(parents=True)
        for route in ("tour","door"):
            for mode in audit.MODES:
                cmd = [game,"-unattended","-nosplash","-nosound","-NoVSync","-windowed",
                       "-ResX=1280","-ResY=720","-ForceRes","-RenderOffscreen","-d3d12",
                       "-GalleryRoute="+route,"-abslog="+str(out/(route+"-"+mode+".log")),
                       "-GalleryCapture="+str(out/route/mode),"-GalleryLinear"]
                if mode=="off":
                    cmd.append("-GalleryOff")
                if arm not in ("light", "shadow_noquery"):
                    cmd.append("-GalleryNoShadow")
                if arm in ("noquery", "shadow_noquery"):
                    cmd.append("-ExecCmds=r.AllowOcclusionQueries 0")
                subprocess.run(cmd,timeout=300,check=True)


def disk_samples(cache, source, arms=ARMS):
    data = {"Gallery.json":source.read_bytes()}
    check(sha256(data["Gallery.json"]).hexdigest() == SCENE, "scene digest")
    scene = json.loads(data["Gallery.json"])
    manifest = {}
    for arm in arms:
        d = cache/("gi-ue-"+arm)
        for route in ("tour","door"):
            for mode in audit.MODES:
                log = (d/(route+"-"+mode+".log")).read_text(errors="replace")
                clean = inspect_log(log, scene, arm, route, mode, raw=True)
                data[f"{arm}/{route}/{mode}.log"] = clean.encode()
                check({p.name for p in (d/route/mode).iterdir()} == {f"{t:03}.rgba16" for t in ticks(route)},
                      "unexpected capture inventory")
                for t in ticks(route):
                    key = f"{route}/{mode}/{t:03}.rgba16"
                    raw = (d/key).read_bytes()
                    im = np.frombuffer(raw,"<f2").reshape(720,1280,4)[:,:,:3]
                    check(np.isfinite(im).all() and im.min()>=0, "invalid camera color")
                    name = arm+"/"+key
                    data[name] = im[4::8,4::8].tobytes()
                    manifest[name] = dict(full=sha256(raw).hexdigest(),grid=sha256(data[name]).hexdigest(),
                                          peak=float(im.max()))
    data["manifest.json"] = json.dumps(manifest,indent=2).encode()
    return data


def collect(path, cache, source, arms=ARMS):
    data = disk_samples(cache, source, arms)
    with zipfile.ZipFile(path,"x",compression=zipfile.ZIP_DEFLATED,compresslevel=9) as z:
        for name,value in data.items():
            z.writestr(name,value)


def replay(path, disk=None, arms=ARMS):
    check(sha256(KAIJU.read_bytes()).hexdigest()=="3119cc82b041d333989c9a86386aa14b99c05d16a3bea7979434f68ae6cade13","Kaiju control changed")
    with zipfile.ZipFile(path) as z, zipfile.ZipFile(KAIJU) as k:
        planes = {f"{a}/{r}/{m}/{t:03}.rgba16" for a in arms for r in audit.FULL
                  for m in audit.MODES for t in ticks(r)}
        logs = {f"{a}/{r}/{m}.log" for a in arms for r in audit.FULL for m in audit.MODES}
        members = planes | logs | {"Gallery.json", "manifest.json"}
        check(set(z.namelist()) == members and len(z.namelist()) == len(members), "archive completeness")
        if disk is not None:
            check(disk.keys() == members and all(z.read(k) == v for k,v in disk.items()), "raw capture mismatch")
        meta = json.loads(z.read("manifest.json"))
        check(meta.keys() == planes, "manifest inventory")
        scene = json.loads(z.read("Gallery.json"))
        check(sha256(z.read("Gallery.json")).hexdigest()==SCENE,"scene digest")
        for arm in arms:
            gaps, dark, added = {}, {}, {}
            for route in ("tour","door"):
                for mode in audit.MODES:
                    inspect_log(z.read(f"{arm}/{route}/{mode}.log").decode(),scene,arm,route,mode)
                for t in ticks(route):
                    keep,ref=linear.matte(scene,route,t)
                    samples=[]
                    for mode in audit.MODES:
                        key=f"{route}/{mode}/{t:03}.rgba16"
                        name=arm+"/"+key
                        raw=z.read(name)
                        val=np.frombuffer(raw,"<f2").reshape(14400,3)
                        check(sha256(raw).hexdigest()==meta[name]["grid"] and
                              re.fullmatch("[0-9a-f]{64}",meta[name]["full"]) and
                              0<=val.min()<=val.max()<=meta[name]["peak"]<=65504, "metadata")
                        original=np.frombuffer(k.read(key),"<f2").reshape(14400,4)[:,:3]
                        samples.append((original[keep]@linear.Y,val[keep]@linear.Y))
                    (a,b),(c,d)=samples
                    label=f"{route}/{t:03}"
                    added[label]=[float((c-a).mean()),float((d-b).mean())]
                    if ref.any():
                        gaps[label]=float(abs(a-b).sum()/ref.sum())
                    else:
                        check(not a.any() and not b.any() and meta[f"{arm}/{route}/off/{t:03}.rgba16"]["peak"]==0,"blackout")
                        dark[label]=added[label]
            check(len(gaps)==25 and len(dark)==3,"missing pose")
            print(json.dumps(dict(arm=arm,passes=max(gaps.values())<=.05,gaps=gaps,added_y=added)))


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive",type=Path)
    parser.add_argument("--cache",type=Path,default=audit.ROOT/".cache")
    sources=parser.add_mutually_exclusive_group()
    sources.add_argument("--collect",type=Path,help="Gallery.txt from the U2 source")
    sources.add_argument("--verify-source",type=Path,help="Recheck archive against raw captures and Gallery.txt")
    parser.add_argument("--launch",type=Path,help="Run the separate linear player first in a new cache")
    parser.add_argument("--shadow-noquery", action="store_true", help="Separate U3 shadowed control without queries")
    args=parser.parse_args()
    arms = ("shadow_noquery",) if args.shadow_noquery else ARMS
    if args.launch and not args.collect:
        parser.error("--launch requires --collect and a fresh cache")
    if args.launch:
        launch(args.launch.resolve(),args.cache.resolve(),arms)
    if args.collect:
        collect(args.archive,args.cache,args.collect,arms)
    replay(args.archive, disk_samples(args.cache, args.verify_source,arms) if args.verify_source else None,arms)
