"""Create the M4 game in a fresh directory with a matching rawsrc editor."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("editor", type=Path)
    parser.add_argument("project", type=Path)
    args = parser.parse_args()
    editor, root = args.editor.resolve(), args.project.resolve()
    if root.exists() and any(root.iterdir()):
        parser.error(f"{root} already contains files. Use an empty directory.")
    env = dict(os.environ, CGO_ENABLED="0")

    def execute(*command):
        return subprocess.check_output(command, cwd=ROOT, env=env, text=True)

    def cli(*arguments, **params):
        cmd = [editor, *arguments, "--project", root]
        if params:
            cmd.extend(["--params", json.dumps(params, separators=(",", ":"))])
        return json.loads(execute(*cmd))

    execute(editor, f"-newproject={root}", "-projectname=Alcove", "-enginemode=custom",
            "-enginepath=" + os.path.relpath(ROOT / "src", root))
    print(cli("validate"))
    cli("eval", 'return kaiju.material.open{preset="pbr"}')
    cli("eval", "return {kaiju.material.library(),kaiju.material.operations()}")
    for name in ("Floor", "White", "Black"):
        cli("run", HERE / "material.lua", "--allow-save", name=name, create=True)

    src = root / "src"
    shutil.copytree(HERE / "gameplay", src / "gameplay")
    shutil.copyfile(HERE / "window_windows.go.txt", src / "window_windows.go")
    entry = src / "game.go"
    code = entry.read_text(encoding="utf-8")
    start = "startStage := engine.LaunchParams.StartStage"
    if code.count(start) != 1 or code.count('"game/game_host"') != 1:
        raise RuntimeError("Unexpected game template")
    code = code.replace('"game/game_host"', '"game/game_host"\n\t"game/gameplay"')
    entry.write_text(code.replace(start, "gameplay.Prepare(host)\n\t" + start), encoding="utf-8")
    execute("gofmt", "-w", entry)
    print(cli("run", HERE / "stage.lua", "--allow-save")["value"])
    cli("run", HERE.parent / "scgi-doorway" / "lighting.lua", "--allow-save", "--stage", "Alcove")
    # A new project has no last-opened scene. Start the editor on the
    # same Stage as the player so the inspector controls are discoverable.
    config = root / "database" / "project.json"
    project = json.loads(config.read_text(encoding="utf-8"))
    project["EditorSettings"]["LatestOpenStage"] = project["EntryPointStage"]
    config.write_text(json.dumps(project, separators=(",", ":")), encoding="utf-8")
    print(cli("validate"))
    print(cli("run", HERE / "verify.lua", "--stage", "Alcove")["value"])


if __name__ == "__main__":
    main()
