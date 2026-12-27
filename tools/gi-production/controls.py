"""Prepare isolated Stage controls, then optionally capture them without timing."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess

from kaiju_cache import CACHE_ROOT

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
CASES = {"vault-off": ("vault", "off"), "vault-open": ("vault", "indirect"),
         "idle-black": ("idle", "indirect")}


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def entities(project):
    # Stage saves may reorder the asset tables. Compare resolved resources.
    scene = json.loads((project / "Content/Gallery.stage").read_text(encoding="utf-8"))
    for entity in scene["Entities"]:
        entity["Mat"] = scene["Materials"][entity["Mat"]]
        entity["Mesh"] = scene["Meshes"][entity["Mesh"]]
    return scene["Entities"]


def check_edit(source, project, name):
    expected = entities(source)
    by_name = {e["Name"]: e for e in expected}
    if name == "vault-open":
        by_name["Partition"]["P"] = [4.1, 12, 0]
    elif name == "idle-black":
        by_name["Vermilion"]["ShaderData"]["tint"] = dict(Name="tint", Index=-1, Value=[0, 0, 0, 1])
    if entities(project) != expected:
        raise ValueError(f"Unexpected Stage change for {name}")


def prepare(args):
    source = args.project.resolve()
    exe = source / ("build/game.exe" if args.visible_black else "build/measure.exe")
    if args.visible_black:
        validation = json.loads(subprocess.check_output([args.editor, "validate", "--project", source], cwd=ROOT))
        if not validation["valid"]:
            raise ValueError("Invalid source project")
    signature = digest(exe)
    manifest = {}
    args.work.mkdir(parents=True, exist_ok=False)
    cases = {"idle-black": ("tour", "live")} if args.visible_black else CASES
    for name, (route, mode) in cases.items():
        project = args.work / name
        for folder in ("src", "Content", "database", ".kaiju", "kaiju"):
            shutil.copytree(source / folder, project / folder)
        if (source / "Imports").is_dir():
            shutil.copytree(source / "Imports", project / "Imports")
        for file in ("engine.json", "go.work", "go.work.sum"):
            if (source / file).is_file():
                shutil.copy2(source / file, project / file)
        build = project / "build"
        build.mkdir()
        shutil.copy2(exe, build / exe.name)
        if signature != digest(build / exe.name):
            raise ValueError("The game executable changed during preparation")

        def editor(*cmd):
            raw = subprocess.check_output([args.editor, *cmd, "--project", project], cwd=ROOT)
            return json.loads(raw)

        def inspect(case):
            return editor("run", HERE / "controls.lua", "--params", json.dumps({"case": case}))["value"]

        if not editor("validate")["valid"]:
            raise ValueError(name)
        before = inspect("original")
        if name != "vault-off":
            update = editor("run", HERE / "controls.lua", "--allow-save",
                            "--params", json.dumps({"case": name, "edit": True}))
            if len(update["changes"]["modified"]) != 1:
                raise ValueError(update)
        after = inspect(name)
        check_edit(source, project, name)
        if not editor("validate")["valid"]:
            raise ValueError(name)
        print(name, before, after, flush=True)
        if name == "vault-off":
            shutil.copy2(source / "build/game.dat", build / "game.dat")
        else:
            subprocess.run(["go", "run", "-tags=editor,debug,rawsrc,filedrop",
                            HERE / "android/archive.go", project, "surfacegi"],
                           cwd=ROOT / "src", check=True)
        # BuildDesktopResult creates its own player. Run both archives
        # with the unmodified control binary and verify the copy.
        if args.visible_black:
            shutil.copy2(exe, build / exe.name)
        if digest(build / exe.name) != signature or digest(exe) != signature:
            raise ValueError("Control executable identity mismatch")
        manifest[name] = dict(route=route, mode=mode, before=before, after=after,
                              executable=signature, archive=digest(build / "game.dat"))
    (args.work / "manifest.json").write_text(json.dumps(manifest, indent=2), encoding="utf-8")


def capture(args):
    manifest = json.loads((args.work / "manifest.json").read_text(encoding="utf-8"))
    for name, (route, mode) in CASES.items():
        project = args.work / name
        exe = project / "build/measure.exe"
        output = args.output / name
        if (digest(exe) != manifest[name]["executable"]
                or digest(exe.with_name("game.dat")) != manifest[name]["archive"]):
            raise ValueError(f"Rebuild changed control {name}")
        output.mkdir(parents=True, exist_ok=False)
        env = dict(os.environ, AFTERLIGHT_CAPTURE=str(output), AFTERLIGHT_ROUTE=route, AFTERLIGHT_MODE=mode)
        env.pop("AFTERLIGHT_MEASURE", None)
        with (project / "build/capture.log").open("wb") as log:
            subprocess.run([exe], cwd=project, env=env, stdout=log, stderr=subprocess.STDOUT,
                           check=True, timeout=90)
        print(name, digest(output / "012.png"))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["prepare", "capture"])
    parser.add_argument("--project", type=Path, default=CACHE_ROOT / "gi-live")
    parser.add_argument("--work", type=Path, default=CACHE_ROOT / "gi-controls")
    parser.add_argument("--editor", type=Path, default=ROOT / "kaiju-gi-live.exe")
    parser.add_argument("--output", type=Path, default=CACHE_ROOT / "gi-images")
    parser.add_argument("--visible-black", action="store_true",
                        help="Prepare only the black instance for visible_pixels.py using the existing game.exe")
    args = parser.parse_args()
    if args.visible_black and args.action != "prepare":
        parser.error("Use visible_pixels.py for the visible tour")
    args.work = args.work.resolve()
    args.output = args.output.resolve()
    args.editor = args.editor.resolve()
    if args.action == "prepare":
        prepare(args)
    else:
        capture(args)
