"""Phone Unity U5 response on the original Windows U5 sample grid."""
import argparse
import hashlib
import json
from pathlib import Path
import zipfile

import numpy as np

import android
from android import require
import linear

P1 = Path(__file__).resolve().parents[5] / "docs/research/gi/p1"
CONTROL = P1 / "unity-linear.zip"


def extract(folder, dest):
    results = android.replay(folder, captures_only=True)
    with zipfile.ZipFile(dest, "x", compression=zipfile.ZIP_DEFLATED) as out:
        for name in ("Gallery.json", "plan.json", "host.jsonl", "results.json"):
            out.write(folder/name, name)
        for route in ("tour", "door"):
            for mode in ("off", "on"):
                arm = f"linear-{route}-{mode}"
                for name in ("done.json", "started.txt", "frames.csv"):
                    out.write(folder/arm/name, f"{arm}/{name}")
                for tick in results[arm]:
                    file = folder/arm/f"{tick:03}.rgba16"
                    rgba = np.fromfile(file, "<f2").reshape(720, 1280, 4)[::-1]
                    grid = rgba[linear.ROWS, linear.COLS]
                    out.writestr(f"{arm}/{tick:03}.rgba16", grid.tobytes())


def replay(path):
    require(android.digest(CONTROL) == "355842971d48248cf74ade128c640c14a8e23532fc425e3272c6951807a03160",
            "Changed desktop calibration")
    gaps, portability, rows = [], [], []
    with zipfile.ZipFile(CONTROL) as control, zipfile.ZipFile(path) as phone:
        require(phone.testzip() is None and len(phone.namelist()) == len(set(phone.namelist())), "Invalid zip")
        scene = json.loads(control.read("Gallery.json"))
        require(scene == json.loads(phone.read("Gallery.json")), "Different scene")
        plan = json.loads(phone.read("plan.json"))
        require(plan["linear"] and plan["scene_sha256"] == hashlib.sha256(phone.read("Gallery.json")).hexdigest(),
                "Plan mismatch")
        sessions = {s["name"]: s for s in plan["sessions"]}
        host = {s["name"]: s for s in map(json.loads, phone.read("host.jsonl").splitlines())}
        builds = set()
        for route in ("tour", "door"):
            for mode in ("off", "on"):
                arm = f"linear-{route}-{mode}"
                meta = json.loads(phone.read(arm+"/done.json"))
                builds.add(meta["build"])
                expected = f"linear:{route}:{mode}:{meta['token']}"
                require(sessions[arm]["intent"] == expected and
                        (meta["width"], meta["height"], meta["format"], meta["graphics"], meta["version"]) ==
                        (1280, 720, "R16G16B16A16_SFloat", "Vulkan", "6000.7.1f1"), "Camera mismatch")
                require(phone.read(arm+"/started.txt").decode() == host[arm]["pid"]+" "+host[arm]["events"][0],
                        "Changed process marker")
            for tick in linear.TICKS:
                if route == "door" and tick > 160:
                    continue
                keep, truth = linear.matte(scene, route, tick)

                def sample(archive, stem):
                    raw = archive.read(f"{stem}/{tick:03}.rgba16")
                    rgb = np.frombuffer(raw, "<f2").reshape(14400, 4)[:, :3].astype(float)
                    require(np.isfinite(rgb).all() and rgb.min() >= 0, "Invalid sample")
                    return rgb[keep] @ linear.Y

                a, b = (sample(phone, f"linear-{route}-{m}") for m in ("off", "on"))
                c, d = (sample(control, f"samples/unity/{route}/{m}") for m in ("off", "on"))
                k = sample(control, f"samples/kaiju/{route}/off")
                _, gap = linear.direct(truth, k, a)
                _, port = linear.direct(truth, c, a)
                if gap != "":
                    gaps.append(gap)
                    portability.append(port)
                rows.append(dict(route=route, tick=tick, direct_gap=gap, unity_off_gap=port,
                                 phone_added=float((b-a).mean()), desktop_added=float((d-c).mean())))
    require(len(builds) == 1 and len(rows) == 28 and len(gaps) == 25, "Mixed or missing captures")
    result = dict(max_direct_gap=max(gaps), max_unity_off_gap=max(portability), views=rows)
    print(json.dumps(result, indent=2))
    linear.check(gaps)
    linear.check(portability)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("archive", type=Path)
    cli.add_argument("--from-folder", type=Path)
    args = cli.parse_args()
    if args.from_folder:
        extract(args.from_folder, args.archive)
    replay(args.archive)
