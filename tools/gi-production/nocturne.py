"""Author Nocturne in a fresh embedded Kaiju project and exercise the saved scene."""
import argparse
import json
import math
import os
from pathlib import Path
import shutil
import struct
import subprocess

HERE = Path(__file__).resolve().parent
KIT = HERE.parents[1] / "docs/examples/velvet/Content/models/Nocturne.glb"
FALLBACK = "Content/Nocturne_Bullion_mat.material"

# Same mesh names, order and offsets as src/integration_testing/gilab/meshgi/demo.go.
# Names are unique in Stage. Repeated placements still address one imported mesh.
LAYOUT = [
    ("Gallery", 0, 0), ("Marble", 0, 0),
    ("Plinth", -2.5, -1.4), ("Opal", -2.5, -1.4),
    ("Plinth", 0, -1.4), ("Ruby", 0, -1.4),
    ("Plinth", 2.5, -1.4), ("Key", 2.5, -1.4),
    ("Palm", -3.6, -2.5), ("Palm", 3.6, -2.5),
    ("Sentry", 1.55, -.2), ("Bullion", -1.3, -3.8),
    ("Velvet", -2.55, .6), ("Velvet", 2.55, .6),
]


def placements():
    data = KIT.read_bytes()
    magic, version, size, length, kind = struct.unpack_from("<4sIII4s", data)
    if (magic, version, size, kind) != (b"glTF", 2, len(data), b"JSON"):
        raise ValueError("unexpected Nocturne GLB header")
    scene = json.loads(data[20:20 + length])
    meshes = {m["name"]: m for m in scene["meshes"]}
    parts, triangles = [], 0
    for index, (key, x, z) in enumerate(LAYOUT, 1):
        primitive, = meshes[key]["primitives"]
        if "COLOR_0" not in primitive["attributes"] or primitive.get("mode", 4) != 4:
            raise ValueError(f"{key} needs painted triangles")
        count = scene["accessors"][primitive["indices"]]["count"]
        if count % 3:
            raise ValueError(f"partial triangle in {key}")
        triangles += count // 3
        parts.append(dict(name=f"{index:02} {key}", key=key.lower(), position=[x, 0, z]))
    if triangles != 36308:
        raise ValueError(f"source geometry changed: {triangles} triangles")
    return parts, triangles


def install_replay(root, triangles):
    src = root / "src"
    entry = src / "game.go"
    template = entry.read_text(encoding="utf-8")
    setup = "startStage := engine.LaunchParams.StartStage"
    if template.count(setup) != 1 or '"game/game_host"' not in template:
        raise ValueError("Unexpected game template")
    shutil.copyfile(HERE / "window_windows.go.txt", src / "afterlight_window_windows.go")
    gameplay = src / "gameplay"
    shutil.copytree(HERE / "gameplay", gameplay, ignore=shutil.ignore_patterns("door.go"))
    (gameplay / "nocturne.go").write_text(
        f"//go:build surfacegi\n\npackage gameplay\n\nfunc init() {{ ExpectedFaces = {triangles} }}\n",
        encoding="utf-8")
    template = template.replace('"game/game_host"', '"game/game_host"\n\t"game/gameplay"')
    entry.write_text(template.replace(setup, "gameplay.Prepare(host)\n\t" + setup), encoding="utf-8")
    subprocess.run(["gofmt", "-w", entry], check=True)


def author(editor, root, verify=False):
    def command(*args, **params):
        cli = [editor, *args, "--project", root]
        if params:
            cli.extend(["--params", json.dumps(params, separators=(",", ":"))])
        result = subprocess.run(cli, cwd=editor.parent, capture_output=True)
        if result.returncode:
            raise RuntimeError((result.stderr + result.stdout).decode(errors="replace"))
        return json.loads(result.stdout)

    parts, triangles = placements()
    initial = command("validate")
    print("Before", initial, flush=True)
    script = HERE / "nocturne.lua"
    if verify:
        if any(os.getenv(name) for name in ("AFTERLIGHT_CAPTURE", "AFTERLIGHT_MEASURE",
                                             "AFTERLIGHT_SUSTAIN")):
            raise ValueError("Clear capture and timing overrides before running Play")
        output = root / "build/nocturne-checks"
        output.mkdir(parents=True, exist_ok=False)

        def readback(changed):
            result = command("run", script, action="check", path=FALLBACK,
                             parts=parts, changed=changed)["value"]
            print(result, flush=True)

        def edit(changed):
            for action in ("material", "input", "stage"):
                command("run", script, "--allow-save", action=action, changed=changed)
            readback(changed)

        def play(name):
            env = dict(os.environ, AFTERLIGHT_MODE="off", AFTERLIGHT_ROUTE="tour")
            subprocess.run([editor, "test", HERE / "nocturne_play.lua", "--project", root,
                            "--launch", "--checkpoints", output / name, "--update-checkpoints"],
                           cwd=editor.parent, env=env, check=True)

        readback(False)
        try:
            edit(True)
            play("edited")
        finally:
            edit(False)
            print("Restored", command("validate"), flush=True)
        play("restored")
        subprocess.run([editor, "render", "--project", root, "--target", "production",
                        "--width", "1280", "--height", "720", "--camera", "Visitor",
                        "--out", output / "stage.png"], cwd=editor.parent, check=True)
        return
    if (not initial["valid"] or initial["stages"] or initial["materials"]
            or (root / "src/gameplay").exists() or (root / "Imports/Nocturne.glb").exists()):
        raise ValueError("Supply a fresh empty project")
    folder = root / "Imports"
    folder.mkdir(exist_ok=True)
    shutil.copyfile(KIT, folder / KIT.name)
    plan = command("eval", "return kaiju.assets.plan_import(kaiju.params())",
                   source="Imports/Nocturne.glb")["value"]
    if plan["dependencies"] or plan["path"] != "Content/Nocturne.glb":
        raise ValueError(plan)
    command("eval", "return kaiju.assets.import(kaiju.params())", "--allow-save",
            source=plan["source"], revision=plan["revision"])
    native = command("eval", "return kaiju.assets.get(kaiju.params().path)", path=FALLBACK)["value"]
    if native["material"]["Shader"] != "basic.shader" or native["material"]["Textures"]:
        raise ValueError(native)
    command("eval", 'return kaiju.material.open{preset="pbr"}')
    command("eval", "return {kaiju.material.library(),kaiju.material.operations()}")
    command("run", script, "--allow-save", action="paint")

    # As in author.py, preserve the importer's material ID while giving its
    # native fallback a Studio source. Reopen and save it with its own settings.
    paint = (root / "Content/NocturnePaint.material").read_text(encoding="utf-8")
    (root / FALLBACK).write_text(paint.replace(json.loads(paint)["ContentID"], native["id"]),
                                 encoding="utf-8")
    command("run", script, "--allow-save", action="convert", path=FALLBACK, id=native["id"])
    install_replay(root, triangles)
    command("run", HERE / "input.lua", "--allow-save")
    pitch = -math.degrees(math.atan2(1.65 - .35, 4.9 + 1.5))
    print(command("run", script, "--allow-save", action="create", path=FALLBACK,
                  parts=parts, pitch=pitch)["value"], flush=True)
    print(command("run", script, action="check", path=FALLBACK, parts=parts)["value"])
    print("After", command("validate"))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("editor", type=Path)
    parser.add_argument("project", type=Path)
    parser.add_argument("--verify", action="store_true",
                        help="Exercise Studio, input, Stage and Play on a disposable authored copy")
    args = parser.parse_args()
    author(args.editor.resolve(), args.project.resolve(), args.verify)
