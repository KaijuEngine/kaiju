"""Separate color transfer from the two red panels in the U5 walk control."""
import argparse
import concurrent.futures
import contextlib
import json
from pathlib import Path
import subprocess
import tempfile
import zipfile

import walks as w
from walks import np, require
from walks_score import capture

PANELS = ("Vermilion", "Recess")
WALLS = ("EastPier", "North", "West", "South")


def neutral(text, names, panels):
    # Keep nonzero reflectance so that no path takes an early termination.
    lines = text.splitlines()
    for name in panels:
        index = 1 + names.index(name)
        row = lines[index].split()
        colour = np.array(row[6:9], float)
        require(len(row) == 10 and row[-1] == "0" and np.all(colour > 0)
                and colour[0] > 10 * colour[1], "unexpected panel")
        gray = float(colour @ w.Y)
        row[6:9] = [str(gray)] * 3
        lines[index] = " ".join(row)
    return "\n".join(lines) + "\n"


def simulate(folder, tick, text, count):
    (folder / "scene.txt").write_text(text, encoding="ascii")

    def stream(seed):
        out = folder / f"{seed}.bin"
        run = subprocess.run([folder / "walks.exe", "scene.txt", "stone.bin", out,
                              str(seed), str(tick)], cwd=folder, check=True,
                             stdout=subprocess.PIPE, timeout=150)
        counts = tuple(map(int, run.stdout.split()))
        data = np.fromfile(out, "<f8").reshape(count, 16, 4, 3)
        require(len(counts) == 5 and counts[0] == count and np.isfinite(data).all()
                and data.min() >= 0 and np.all(np.diff(data, axis=2) >= 0), "walk failed")
        return counts, data

    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        counts, batches = zip(*pool.map(stream, w.SEEDS))
    return counts, np.concatenate(batches, axis=1)


def red_green(rgb):
    return rgb[..., 0] - rgb[..., 1]


def report(folder, scene, archive, samples, tick):
    names = [obj["name"] for obj in scene["objects"]]
    key, (ids, obj, _, _, text) = w.primary(scene, "tour", tick)
    require(np.array_equal(ids, samples[f"{key}_ids"]), "different sample set")
    off, added = capture(archive, "kaiju", "tour", tick)
    display = w.P1 / "local-display-linear.zip"
    require(w.digest(display.read_bytes()) ==
            "0d1d73f8e8bfb6d744cd2e4d00b4b3de245f72ac658053310132cabab22529e5", "Display archive")
    with zipfile.ZipFile(display) as z:
        require(z.read(f"tour/off/{tick:03}.rgba16") ==
                archive.read(f"samples/kaiju/tour/off/{tick:03}.rgba16"), "Display off")
        shared = np.frombuffer(z.read(f"tour/shared/{tick:03}.rgba16"), "<f2").reshape(14400, 4)
        repair = shared[:, :3].astype(float) - off
    counts, base = simulate(folder, tick, text, len(ids))
    np.testing.assert_array_equal(counts, samples[f"{key}_counts"])
    np.testing.assert_allclose(base.mean(axis=1), samples[f"{key}_rgb"], rtol=1e-12, atol=1e-15)
    changed = {}
    for panels in ((PANELS[0],), (PANELS[1],), PANELS):
        other, rgb = simulate(folder, tick, neutral(text, names, panels), len(ids))
        require(other == counts, "different ray counts")
        changed["+".join(panels)] = red_green(base) - red_green(rgb)
    groups = {name: obj == names.index(name) for name in WALLS}
    if tick == 221:
        point = (ids == (92 // 8) * 160 + 940 // 8)
        require(point.sum() == 1 and np.all(groups["West"][point]), "wrong West point")
        groups["West (940,92)"] = point
    rows = {}
    for group, keep in groups.items():
        if not keep.any():
            continue
        row = dict(points=int(keep.sum()), off=off[ids[keep]].mean(axis=0).tolist(),
                   added=added[ids[keep]].mean(axis=0).tolist(),
                   repair=repair[ids[keep]].mean(axis=0).tolist(),
                   walk=base[keep, :, 2].mean(axis=(0, 1)).tolist())
        for label, differences in changed.items():
            rg = differences[keep].mean(axis=0)
            row[label] = dict(first=float(rg[:, 0].mean()), sixteen=float(rg[:, 2].mean()),
                              streams=rg[:, 2].reshape(2, 16).mean(axis=1).tolist())
        rows[group] = row
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    args = parser.parse_args()
    require(not args.out.exists(), "output exists")
    require(w.digest(w.REFERENCE.read_bytes()) ==
            "0572245001befadc8cae98ebec5050995fc7dc3d344bd33b8da7bfc7d8517216", "reference")
    with contextlib.ExitStack() as stack:
        folder = Path(stack.enter_context(tempfile.TemporaryDirectory())).resolve()
        scene = w.verify(folder)
        w.compile_and_check(folder)
        archive = stack.enter_context(zipfile.ZipFile(w.INPUT))
        samples = stack.enter_context(np.load(w.REFERENCE, allow_pickle=False))
        data = {tick: report(folder, scene, archive, samples, tick) for tick in (60, 221)}
    with args.out.open("x", encoding="utf8") as f:
        print(json.dumps(data, indent=2, allow_nan=False), file=f)


if __name__ == "__main__":
    main()
