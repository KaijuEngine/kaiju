"""Bounded private experiment coalescing identical donor IDs within one row."""
import argparse
from pathlib import Path
import json
import os
import re
import runpy
import shutil
import subprocess

HERE = Path(__file__).resolve().parent
SRC = HERE.parents[1] / "src"
TRUTH = HERE / "verify/truth"


def rewrite(path):
    body = path.read_text(encoding="utf8")
    begin = body.index("// The completed trace window")
    end = body.index("// ShareDonors", begin)
    if body.count("type donorBuilder struct {") != 1:
        raise ValueError("Unexpected donor implementation")
    return (body[:begin] + (HERE / "testdata/group_rows.go.txt").read_text(encoding="utf8")
            + "\n" + body[begin:end].replace("storeRows(", "separateRows(") + body[end:]).replace("type donorBuilder struct {",
                                         "type donorBuilder struct {\n slots *[1<<16]uint8\n guided bool")


def setup(out, source, game):
    out.mkdir(parents=True)
    library = SRC
    if game:
        library = out/"gallery/kaiju"
        shutil.copytree(source, out/"gallery", ignore=shutil.ignore_patterns("*.exe", "authoring.lock"))
    donor = library / "rendering/gi/incident/donor.go"
    if donor.read_bytes() != (SRC / "rendering/gi/incident/donor.go").read_bytes():
        raise ValueError("SDK mismatch")
    edited = out/"donor.go"
    edited.write_text(rewrite(donor), encoding="utf8")
    subprocess.run(["gofmt", "-w", edited], check=True)
    original_field = donor.with_name("field.go")
    field = out/"field.go"
    trigger = "compact = newDonorBuilder(f, f.cache, cell)"
    contents = original_field.read_text()
    if contents.count(trigger) != 1:
        raise ValueError("Unexpected field constructor")
    field.write_text(contents.replace(trigger, trigger+"\n\t\tcompact.guided = guided"))
    if game:
        shutil.copyfile(field, original_field)
        shutil.copyfile(edited, donor)
        subprocess.run(["go", "build", "-tags=surfacegi,uniformmaps", "-o", "../build/game.exe", "./"],
                       cwd=out/"gallery/src", check=True)
        return
    overlay = out/"overlay.json"
    test = HERE / "testdata/group_rows_test.go.txt"
    overlay.write_text(json.dumps(dict(Replace={str(donor): str(edited), str(original_field): str(field),
                                               str(donor.with_name("group_rows_test.go")): str(test)})), encoding="utf8")
    args = ["-overlay", overlay]
    env = dict(os.environ, GOMAXPROCS="4", KAIJU_GALLERY_INPUT=str(out/"scene.json"))
    (out/"scene.json").write_text(runpy.run_path(str(TRUTH/"truth.py"))["scene"]())
    files = [TRUTH/(name+".go") for name in ("main", "candidate", "reference", "atlas", "floor",
                                             "packed_test", "cold_test", "census_test", "order_test")]
    subprocess.run(["go", "test", *args, "-count=1", "./rendering/gi/incident"], env=env, cwd=SRC, check=True)
    proofs = []
    for arm in ("base", "group"):
        folder = out/arm
        folder.mkdir()
        env["KAIJU_GALLERY_DUMP"] = str(folder)
        command = ["go", "test", *(args if arm == "group" else []), "-count=1", "-v",
                   "-run", "^TestGalleryLink(Order|Census)$", *files]
        log = subprocess.check_output(command, cwd=SRC, env=env, text=True)
        (out/(arm+".txt")).write_text(log, encoding="utf8")
        print(log, flush=True)
        proofs.append(re.findall(r"donors[+]taps=([0-9a-f]{64})", log))
    if len(proofs[0]) != 2 or proofs[0] != proofs[1]:
        raise ValueError("Changed donor or contraction")
    check(out)
    for i, arm in enumerate(("base", "group", "group", "base", "group", "base", "base", "group")):
        command = ["go", "test", *(args if arm == "group" else []), "-run", "^$",
                   "-bench", "^BenchmarkGallery(PackedAdvance|ColdConstruction)$", "-benchtime=300ms",
                   "-benchmem", *files]
        log = subprocess.check_output(command, cwd=SRC, env=env, text=True)
        (out/f"{i}-{arm}.txt").write_text(log, encoding="utf8")
        print(i, arm, log, flush=True)


def check(out):
    import numpy as np
    for name in ("true.bin", "false.bin"):
        raw = [np.fromfile(out/arm/name, dtype="<f4").reshape(363, 1+6228*3) for arm in ("base", "group")]
        a, b = [v[:, 1:] for v in raw]
        peak = np.abs(a-b).max()
        print(name, peak, np.abs(a-b).sum()/a.sum(), flush=True)
        if (not np.array_equal(raw[0][:, 0].view("<u4"), raw[1][:, 0].view("<u4")) or
                not np.isfinite(peak) or peak >= .0001 or b.min() < 0 or
                (b[324:360] != 0).any() or not np.array_equal(a == 0, b == 0)):
            raise ValueError("Radiance, support or age changed")


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("out", type=Path)
    ap.add_argument("--game", type=Path)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    if args.check:
        check(args.out.resolve())
    else:
        setup(args.out.resolve(), args.game, bool(args.game))
