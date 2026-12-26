"""Build the Dynamic fixture from a fresh copy of a verified M1 game."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess

from install import HERE, install

ROOT = HERE.parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("editor", type=Path)
    parser.add_argument("doorway", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    editor, source, root = (p.resolve() for p in (args.editor, args.doorway, args.output))
    if root.exists() or root.parent != source.parent:
        parser.error("Choose an unused sibling directory so the relative engine path remains valid.")
    shutil.copytree(source, root)

    def cli(*command, **params):
        args = [editor, *command, "--project", root]
        if params:
            args.extend(["--params", json.dumps(params)])
        return json.loads(subprocess.check_output(args, cwd=ROOT, env=dict(os.environ, CGO_ENABLED="0")))

    print(cli("validate"))
    imports = root / "Imports"
    imports.mkdir(exist_ok=True)
    shutil.copyfile(HERE / "debris.obj.txt", imports / "Debris.obj")
    plan = cli("eval", "return kaiju.assets.plan_import(kaiju.params())", source="Imports/Debris.obj")["value"]
    if plan["dependencies"] or plan["path"] != "Content/Debris.obj":
        raise ValueError(plan)
    imported = cli("eval", "return kaiju.assets.import(kaiju.params())", "--allow-save",
                   source=plan["source"], revision=plan["revision"])["action"]
    filename = root / "Content/Debris_mat.material"
    native = cli("eval", 'return kaiju.assets.get("Debris_mat.material")')["value"]
    if (native["id"] != imported["mesh"]["Submeshes"][0]["Material"] or
            native["material"]["Shader"] != "basic.shader" or native["material"]["Textures"]):
        raise ValueError(native)
    cli("eval", 'return kaiju.material.open{path="Content/White.material"}')
    cli("eval", "return {kaiju.material.library(),kaiju.material.operations()}")
    # Retain the model's material ID, seeding the unlit import fallback
    # with an editable graph. Studio then generates fresh programs for it.
    white = (root / "Content/White.material").read_text(encoding="utf-8")
    filename.write_text(white.replace(json.loads(white)["ContentID"], native["id"]), encoding="utf-8")
    cli("run", HERE / "stone.lua", "--allow-save")
    install(root)
    print(cli("run", HERE / "stage.lua", "--allow-save", "--stage", "Doorway"))
    print(cli("validate"))
    print(cli("run", HERE / "verify.lua", "--stage", "Doorway")["value"])


if __name__ == "__main__":
    main()
