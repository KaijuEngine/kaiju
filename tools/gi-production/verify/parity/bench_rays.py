"""Predict the two nearest faces in the complete changing rectangle at tick 319."""
from collections import Counter
import math
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from gallery import parts


def faces(x, y):
    # Fixed Visitor pose and vertical field of view from stage.lua. The ray
    # uses axial distance, so the intersection parameter is camera depth.
    focal = 360 / math.tan(math.radians(30))
    u, v = (x + .5 - 640) / focal, (360 - y - .5) / focal
    s, c = math.sin(math.radians(8)), math.cos(math.radians(8))
    direction = (u, v*c - s, -v*s - c)
    hits = []
    for name, _, center, size in parts:
        spans = [sorted(((p - w/2 - a) / d, (p + w/2 - a) / d))
                 for p, w, a, d in zip(center, size, (0, 1.55, 3.5), direction)]
        near, axis = max((span[0], i) for i, span in enumerate(spans))
        if 0 < near < min(span[1] for span in spans):
            hits.append((near, name, "XYZ"[axis]))
    return sorted(hits)


def rectangle():
    rays = [faces(x, y) for x in range(848, 856) for y in range(449, 456)]
    pairs = Counter(tuple(hit[1:] for hit in ray[:2]) for ray in rays)
    return pairs, min(ray[1][0] - ray[0][0] for ray in rays)


if __name__ == "__main__":
    print(rectangle())
