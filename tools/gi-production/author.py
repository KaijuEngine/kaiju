"""Rebuild Afterlight from source with one matching editor, SDK and shader set."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess
import time

import gallery

HERE = Path(__file__).resolve().parent


def author(editor, root, door=False, joined=False):
    if root.exists() and any(root.iterdir()):
        raise SystemExit(f"Choose an unused project directory. Keeping {root} intact.")
    for attempt in range(3):
        created = subprocess.run([editor, f"-newproject={root}", "-projectname=Afterlight",
                                  "-enginemode=embedded"], cwd=editor.parent, stderr=subprocess.PIPE)
        if not created.returncode:
            break
        # A scanner can briefly prevent Windows from renaming the temporary SDK.
        # Never retry if the project has already acquired content.
        if (attempt == 2 or b"Access is denied" not in created.stderr
                or (root.exists() and any(root.iterdir()))):
            raise SystemExit(created.stderr.decode(errors="replace"))
        time.sleep(1)

    def command(*args, **params):
        cli = [editor, *args, "--project", root]
        if params:
            cli.extend(["--params", json.dumps(params, separators=(",", ":"))])
        # A fresh SDK may still be warming the Go cache. Only retry a
        # read-only validation on the editor's explicit deadline error.
        if args == ("validate",):
            for attempt in range(3):
                result = subprocess.run(cli, cwd=editor.parent, capture_output=True)
                if not result.returncode:
                    return json.loads(result.stdout)
                if attempt == 2 or result.stderr.strip() != b"context deadline exceeded":
                    raise RuntimeError((result.stderr + result.stdout).decode(errors="replace"))
        data = subprocess.check_output(cli, cwd=editor.parent)
        return json.loads(data)

    print(command("validate"))
    folder = root / "Imports"
    folder.mkdir(exist_ok=True)
    gallery.gallery(folder)
    gallery.limestone(folder)
    for name in ("Gallery.obj", "Stone.png"):
        plan = command("eval", "return kaiju.assets.plan_import(kaiju.params())",
                       source="Imports/" + name)["value"]
        if plan["dependencies"] or plan["path"] != "Content/" + name:
            raise ValueError(plan)
        command("eval", "return kaiju.assets.import(kaiju.params())", "--allow-save",
                source=plan["source"], revision=plan["revision"])

    # The OBJ importer writes one basic.shader fallback. Studio cannot open a
    # material without a graph. Seed only that new fallback with the Studio
    # plaster graph and preserve its ID, then reopen and cook it in Studio.
    filename = "Content/Gallery_Atrium_mat.material"
    native = command("eval", "return kaiju.assets.get(kaiju.params().path)", path=filename)["value"]
    if native["material"]["Shader"] != "basic.shader" or native["material"]["Textures"]:
        raise ValueError(native)
    command("eval", 'return kaiju.material.open{preset="pbr"}')
    command("eval", "return {kaiju.material.library(),kaiju.material.operations()}")
    for name in ("Limestone", "Plaster", "Vermilion", "Gunmetal"):
        command("run", HERE / "material.lua", "--allow-save", name=name)
    plaster = (root / "Content/Finishes/Plaster.material").read_text(encoding="utf-8")
    seeded = plaster.replace(json.loads(plaster)["ContentID"], native["id"])
    (root / filename).write_text(seeded, encoding="utf-8")
    command("eval", """
local m=kaiju.material
local d=m.open{path=kaiju.params().path}
local t=m.patch{revision=d.revision,edits={{op="settings",settings={name="Gallery default"}}}}
m.save{revision=t.revision}
""", "--allow-save", path=filename)

    src = root / "src"
    shutil.copyfile(HERE / "window_windows.go.txt", src / "afterlight_window_windows.go")
    shutil.copytree(HERE / "gameplay", src / "gameplay",
                    ignore=None if door else shutil.ignore_patterns("door.go"))
    entry = src / "game.go"
    template = entry.read_text(encoding="utf-8")
    setup = "startStage := engine.LaunchParams.StartStage"
    if setup not in template or '"game/game_host"' not in template:
        raise ValueError("Unexpected game template")
    template = template.replace('"game/game_host"', '"game/game_host"\n\t"game/gameplay"')
    entry.write_text(template.replace(setup, "gameplay.Prepare(host)\n\t" + setup), encoding="utf-8")
    subprocess.run(["gofmt", "-w", entry], check=True)
    command("run", HERE / "input.lua", "--allow-save")
    parts = [dict(name=n, finish=m, position=p) for n, m, p, _ in gallery.parts]
    print(command("run", HERE / "stage.lua", "--allow-save", parts=parts, door=door, joined=joined)["value"])
    print(command("validate"))
    check = command("eval", "return kaiju.project.validate()")["value"]
    if not check["valid"] or check["editableMaterials"] != check["materials"]:
        raise ValueError(check)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("editor", type=Path)
    parser.add_argument("project", type=Path)
    parser.add_argument("--door", action="store_true", help="Attach the editable vault partition to Gallery")
    parser.add_argument("--joined", action="store_true", help="Extend the vault slabs and jambs across the moving partition footprint")
    args = parser.parse_args()
    if args.joined and not args.door:
        parser.error("--joined requires --door")
    author(args.editor.resolve(), args.project.resolve(), args.door, args.joined)
