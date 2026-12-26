"""Upgrade a separate copy of the Low Bistro tour after rebuilding Studio programs."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess

here = Path(__file__).resolve().parent


def install(editor, root):
    def cli(*args, **params):
        cmd = [editor, *args, "--project", root]
        if params:
            cmd.extend(["--params", json.dumps(params, separators=(",", ":"))])
        return json.loads(subprocess.check_output(cmd, env=dict(os.environ, CGO_ENABLED="0")))

    def record(name, obj):
        (root / "Provenance" / (name + ".json")).write_text(json.dumps(obj, indent=2))
        return obj

    def replace(path, key, value):
        source = path.read_text(encoding="utf-8")
        assert source.count(key) == 1, (path, key)
        path.write_text(source.replace(key, value), encoding="utf-8", newline="\n")

    assert record("quality-before", cli("validate"))["valid"]
    db = root / "database" / "project.json"
    project = json.loads(db.read_text())
    stage = project["Name"]
    assert stage in ("BistroInterior", "BistroExterior", "BistroShared")
    project["EditorSettings"]["LatestOpenStage"] = project["EntryPointStage"]
    db.write_text(json.dumps(project, separators=(",", ":")))
    src = root / "src"
    play = src / "gameplay"
    settings = play / "settings.go"
    assert not settings.exists()
    shutil.copyfile(here / "settings.go.txt", settings)
    tour = play / "tour.go"
    replace(tour, "type CameraRoute struct {", "type CameraRoute struct {\n" + (here / "fields.go.txt").read_text())
    replace(tour, "func patchSettings(c *CameraRoute) rendering.SurfaceGISettings {\n\treturn rendering.SurfaceCacheLow()\n}", "")
    # Reserve query features at device creation, independently of quality.
    replace(src / "game.go", "type Game struct{}", """type Game struct{}

func (Game) RayTracingPreview() bool {
    return os.Getenv("SCGI_BACKEND") != "fallback" && os.Getenv("SCGI_BACKEND") != "software"
}""")
    replace(play / "route.go", 'options{Mode: "off",', 'options{Mode: "on",')
    subprocess.run(["gofmt", "-w", tour, settings, src / "game.go", play / "route.go"], check=True)
    lua = here / "quality.lua"
    record("quality-save", cli("run", lua, "--stage", stage, "--allow-save", save=True, stage=stage))
    live = record("quality-open", cli("run", lua, "--stage", stage))["value"]
    assert live["validation"]["valid"]
    final = record("quality-final", cli("validate"))
    assert final["valid"] and final["editableMaterials"] == final["materials"]
    print(stage, live["fields"], final)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("editor", type=Path)
    parser.add_argument("project", type=Path)
    args = parser.parse_args()
    install(args.editor.resolve(), args.project.resolve())
