"""Small independent FP64 checks on the new display edges, untimed."""
import argparse
from pathlib import Path
import tempfile

import borrow
import walks as w
from walks import np
from localmesh_score import sample, SEEDS
from walks_check import limestone

PATCHES = {
    ("door", 41): [(63, 579), (63, 580), (523, 621), (523, 622), (523, 635), (524, 635)],
    ("tour", 149): [(467, 2), (468, 2), (743, 112), (744, 112)],
    ("tour", 324): [(558, 136), (559, 136)],
}

# Keep the original contact check unchanged. The extra probes are
# instrumented with per-seed means for the later connectivity comparison.
EDGES = {
    ("door", 41): [(82, 583), (82, 584), (84, 580), (84, 581), (175, 520), (175, 521)],
    ("tour", 10): [(762, 0), (763, 0)],
    ("tour", 49): [(1009, 529), (1009, 530)],
    ("tour", 59): [(719, 491), (719, 492)],
    ("tour", 69): [(711, 497), (711, 498)],
    ("tour", 101): [(691, 150), (692, 150)],
}

SEAMS = {
    ("tour", 10): [(489, 72), (490, 72)],
    ("tour", 294): [(938, 2), (939, 2)],
}


def run(folder, out=None, archive=None, seams=False):
    scene = w.verify(folder)
    if archive is None:
        w.compile_and_check(folder)
    extra = out is not None or archive is not None
    evidence = {"seeds": np.array(SEEDS), "orders": np.array([16])}
    tex = np.fromfile(folder/"stone.bin", np.uint8).reshape(128, 128)
    for (route, tick), pixels in (SEAMS if seams else EDGES if extra else PATCHES).items():
        key, pose = w.primary(scene, route, tick)
        boxes = borrow.geometry(scene, route == "door")
        xyz, obj, axis, sign = borrow.project(scene, boxes, route, tick, pixels)
        # Start each pair from the same RNG stream. Paths stopping at
        # different orders can desynchronize later direction samples.
        # Keep the extra seam stream disjoint from the earlier tour 10 pair.
        rows = [(i//2+(100 if seams else 0), obj[i], axis[i], int(sign[i]), *p) for i, p in enumerate(xyz)]
        if seams or extra and (route, tick) == ("tour", 10):
            owners = ["WestPier", "Lintel"] if seams and tick == 10 else ["Lintel", "EastPier"]
            w.require([scene["objects"][o]["name"] for o in obj] == owners
                      and all(scene["objects"][o]["finish"] == "Plaster" for o in obj)
                      and np.allclose(xyz[:, 2], -2.325, rtol=0, atol=1e-12)
                      and (axis == 2).all() and (sign == 1).all(),
                      "unexpected seam")
        else:
            w.require(np.array_equal(obj[::2], obj[1::2]), "pair crossed object")
        w.require(np.array_equal(axis[::2], axis[1::2])
                  and np.array_equal(sign[::2], sign[1::2]) and np.isfinite(xyz).all(), "pair crossed surface")
        label = f"{route}_{tick}_"
        if archive is None:
            results, jobs = [], []
            for rep in range(16):
                counts, pair = sample(folder, 20000+key*16+rep, pose[-1], rows)
                results.append(pair)
                jobs.append(counts)
            means, counts = np.stack(results, axis=1), np.array(jobs)
        else:
            means, counts = archive[label+"rgb"], archive[label+"counts"]
        w.require(means.shape == (len(pixels), 16, 2, 3) and np.isfinite(means).all() and means.min() >= 0
                  and counts.shape == (16, 5) and (counts[:, 0] == 2*len(pixels)).all()
                  and not counts[:, -1].any(), "missing or invalid paired samples")
        values = (means @ w.Y).reshape(len(pixels), 32)
        # Divide out just the base-level receiver texture. Keep its full
        # variation in the main reference and on all secondary hits.
        rho = np.ones(len(pixels))
        for i, o in enumerate(obj):
            if scene["objects"][o]["finish"] == "Limestone":
                u, v = (axis[i]+1)%3, (axis[i]+2)%3
                x = xyz[i, u]-boxes[o, 0, u] if sign[i] > 0 else boxes[o, 1, u]-xyz[i, u]
                rho[i] = limestone(tex, x, xyz[i, v]-boxes[o, 0, v])
        for name, data in dict(pixels=pixels, rows=rows, texture=rho, rgb=means, counts=counts).items():
            evidence[label+name] = np.asarray(data)
        for j in range(0, len(pixels), 2):
            delta = values[j+1]-values[j]
            print(route, tick, pixels[j:j+2], scene["objects"][obj[j]]["name"],
                  "Y", values[j:j+2].mean(axis=1), "difference", delta.mean(),
                  "SE", delta.std(ddof=1)/np.sqrt(delta.size), flush=True)
            if extra:
                a, b = values[j:j+2]/rho[j:j+2, None]
                diff = b-a
                print("receiver texture", rho[j:j+2], "constant-texture Y", a.mean(), b.mean(),
                      "difference", diff.mean(), "SE", diff.std(ddof=1)/np.sqrt(diff.size),
                      "seed deltas", delta.reshape(16, 2).mean(axis=0), flush=True)
            if seams:
                blue = means[j:j+2, :, :, 2].reshape(2, 32)
                change = blue[1]-blue[0]
                print("blue", blue.mean(axis=1), "difference", change.mean(),
                      "SE", change.std(ddof=1)/np.sqrt(change.size),
                      "seed deltas", change.reshape(16, 2).mean(axis=0), flush=True)
    if archive is not None:
        w.require(set(archive.files) == set(evidence), "changed paired archive members")
        for k, value in evidence.items():
            np.testing.assert_allclose(archive[k], value, atol=1e-12, rtol=1e-12)
    if out is not None:
        with out.open("xb") as f:
            np.savez_compressed(f, **evidence)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--edges", type=Path, help="Generate edge comparison archive")
    group.add_argument("--seams", type=Path, help="Generate the separate finite footprint seam controls")
    group.add_argument("--replay", type=Path, help="Read saved edge means without compiling the tracer")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(dir=w.HERE) as temp:
        if args.replay:
            with np.load(args.replay, allow_pickle=False) as archive:
                run(Path(temp), archive=archive, seams="tour_294_rgb" in archive)
        else:
            run(Path(temp), out=args.edges or args.seams, seams=bool(args.seams))
