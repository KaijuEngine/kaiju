"""Hard-shadow diagnostic on measured off samples, outside all runtime scores."""
from hashlib import sha256
import argparse
import json
from pathlib import Path
import zipfile
import numpy as np
from calibrate import KAIJU, check, linear, ticks

UNREAL = KAIJU.with_name("unreal-linear.zip")


def visible(lamp, rays, boxes, epsilon):
    """Any solid on the open segment from the lamp to the camera hit blocks it."""
    limit = 1 - epsilon / np.linalg.norm(rays, axis=1)
    clear = np.ones(len(rays), dtype=bool)
    for low, high in boxes:
        with np.errstate(divide="ignore", invalid="ignore"):
            t0, t1 = (low-lamp)/rays, (high-lamp)/rays
        parallel = rays == 0
        inside = (low <= lamp) & (lamp <= high)
        near = np.where(parallel, -np.inf, np.minimum(t0,t1)).max(axis=1)
        far = np.where(parallel, np.inf, np.maximum(t0,t1)).min(axis=1)
        clear &= ((parallel & ~inside).any(axis=1) | (near >= limit) |
                  (far <= 0) | (near > far))
    return clear


def ceiling(controls=None):
    check(sha256(UNREAL.read_bytes()).hexdigest() == "4614817e5415be6d73782b881cadd0ba6942390414b0586fd64b9abbed39377c", "UE digest")
    check(sha256(KAIJU.read_bytes()).hexdigest() == "3119cc82b041d333989c9a86386aa14b99c05d16a3bea7979434f68ae6cade13", "Kaiju digest")
    with zipfile.ZipFile(UNREAL) as ue, zipfile.ZipFile(KAIJU) as k:
        scene = json.loads(ue.read("Gallery.json"))
        for route in ("tour", "door"):
            for t in ticks(route):
                boxes = []
                for obj in scene["objects"]:
                    p = np.array([v["p"] for v in obj["vertices"]], float) + obj["position"]
                    if route == "door" and obj["name"] == "Partition" and ((t-1)//40)%2:
                        p[:,1] += 10
                    boxes.append((p.min(axis=0),p.max(axis=0)))
                check(len(boxes)==23, "geometry")
                keep,ref,lamp,back = linear.matte(scene,route,t,geometry=True)
                v0, v1 = [visible(lamp,-back,boxes,e) for e in (1.e-7,1.e-4)]
                key = f"{route}/off/{t:03}.rgba16"
                a = np.frombuffer(k.read(key),"<f2").reshape(-1,4)[keep,:3] @ linear.Y
                raw = ue.read("light/"+key) if controls is None else controls.read("shadow_noquery/"+key)
                b = np.frombuffer(raw,"<f2").reshape(-1,3)[keep] @ linear.Y
                row = dict(pose=f"{route}/{t:03}", samples=len(a), ambiguous=int((v0!=v1).sum()),
                           lit=int(v0.sum()), kaiju=float((a*v0).mean()), ue=float(b.mean()))
                for name,v in (("strict",v0),("loose",v1)):
                    error = np.abs(a*v-b).sum()
                    row[name] = float(error/ref.sum()) if ref.any() else None
                    if name=="strict":
                        row["shadowed"] = float(error/ref[v].sum()) if ref[v].any() else None
                yield row


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--shadow-noquery", type=Path)
    args = parser.parse_args()
    if args.shadow_noquery:
        import calibrate
        calibrate.replay(args.shadow_noquery, arms=("shadow_noquery",))
        with zipfile.ZipFile(args.shadow_noquery) as archive:
            rows = list(ceiling(archive))
    else:
        rows = list(ceiling())
    for row in rows:
        print(json.dumps(row))
