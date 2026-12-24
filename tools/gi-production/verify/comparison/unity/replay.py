"""Audit the Unity player RGB sequences, two controls per route, without scoring other engines."""
import argparse
import csv
from hashlib import sha256
from pathlib import Path

import numpy as np
from PIL import Image


def evidence(root, prefix, out):
    with out.open("x", newline="", encoding="utf8") as stream:
        writer = csv.writer(stream)
        writer.writerow(("route", "tick", "off_rgb_sha256", "on_rgb_sha256", "off_mean",
                         "on_mean", "mean_absolute_delta", "changed_pixels", "peak"))
        for route, end in (("idle", 90), ("tour", 372), ("door", 160)):
            ticks = range(10, end + 1)
            sources = []
            for mode in ("off", "on"):
                path = root / (prefix + route + "-" + mode)
                log = path.with_suffix(".log").read_text(encoding="utf8", errors="replace")
                enabled = mode == "on"
                if (f"Afterlight {route.title()} Vulkan 1280x720 GI={enabled} multi=True patches=True" not in log
                        or f"Afterlight capture complete ticks={end} GI={enabled} route={route.title()}" not in log
                        or "target=window" not in log or "Exception:" in log or "Afterlight invalid" in log
                        or "Afterlight created Gallery pass observer" not in log):
                    raise ValueError("Incomplete native run " + path.name)
                if {p.name for p in path.glob("*.png")} != {f"{t:03}.png" for t in ticks}:
                    raise ValueError("Unexpected frames in " + path.name)
                sources.append(path)
            hashes = {}
            lit = 0
            for tick in ticks:
                images, ids = [], []
                for path in sources:
                    with Image.open(path / f"{tick:03}.png") as image:
                        if image.size != (1280, 720) or image.mode != "RGB":
                            raise ValueError("Unexpected capture format")
                        ids.append(sha256(image.tobytes()).hexdigest())
                        images.append(np.array(image, dtype=np.int16))
                off, on = images
                hashes[tick] = ids[0]
                delta = np.abs(on - off)
                count = np.any(delta != 0, axis=2).sum()
                writer.writerow((route, tick, *ids, off.mean(), on.mean(), delta.mean(), count, delta.max()))
                if route == "tour" and 325 <= tick <= 360 and off.any():
                    raise ValueError("Nonblack unlit control")
                if on.mean() > off.mean():
                    lit += 1
            if route == "tour" and (len(set(hashes.values())) < 320 or
                                    any(hashes[i] != hashes[i+360] for i in range(10, 13))):
                raise ValueError("Unexpected motion or wraparound")
            if route == "idle" and len(set(hashes.values())) != 1:
                raise ValueError("Stationary baseline changed")
            if route == "door" and len(set(hashes.values())) != 2:
                raise ValueError("Unexpected door state")
            if not lit:
                raise ValueError("No visible response")
            print(route, len(hashes), "frames,", len(set(hashes.values())), "off images,", lit, "brighter")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path)
    parser.add_argument("csv", type=Path)
    parser.add_argument("--prefix", default="")
    args = parser.parse_args()
    evidence(args.root, args.prefix, args.csv)
