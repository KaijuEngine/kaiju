"""Replay the Gallery diagnostic change alongside gallery_replay.py."""
import argparse
from collections import Counter
import json
from pathlib import Path

import numpy as np
from PIL import Image


def rgb(p):
    with Image.open(p) as im:
        if im.size != (1280, 720):
            raise ValueError(f"unexpected size in {p}")
        return np.array(im.convert("RGB"))


def compare(old, new):
    counts = Counter()
    examples = []
    # Fixed door camera. The pre-change isolated view disables atmosphere.
    # Require the corresponding sky sample in both colour pipelines.
    isolated_sky = np.array([206, 202, 196], dtype=np.uint8)
    ordinary_sky = np.array([170, 196, 215], dtype=np.uint8)
    for route, end in (("door", 160), ("tour", 372)):
        for tick in range(10, end+1):
            name = f"{tick:03d}.png"
            for mode in ("off", "shared", "shared-indirect"):
                key = Path(route, mode, name)
                counts["frames"] += 1
                if (old/key).read_bytes() == (new/key).read_bytes():
                    continue
                if mode != "shared-indirect":
                    raise ValueError(f"ordinary image changed at {key}")
                a, b = rgb(old/key), rgb(new/key)
                combined = rgb(new/route/"shared"/name)
                changed = (a != b).any(2)
                cleared = ((a == isolated_sky).all(2) & (b == 0).all(2)
                           & (combined == ordinary_sky).all(2))
                bad = changed & ~cleared
                counts[route+"_sky"] += int(cleared.sum())
                counts["other"] += int(bad.sum())
                for y, x in np.argwhere(bad)[:max(0, 8-len(examples))]:
                    examples.append([route, tick, int(x), int(y), a[y,x].tolist(), b[y,x].tolist()])
    return dict(counts=counts, examples=examples)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("old", type=Path)
    parser.add_argument("new", type=Path)
    args = parser.parse_args()
    result = compare(args.old, args.new)
    print(json.dumps(result))
    raise SystemExit(int(result["counts"]["other"] != 0 or not result["counts"]["door_sky"]))
