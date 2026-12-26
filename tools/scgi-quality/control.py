"""Build a diagnostic player against an existing, validated desktop tour.

Only the game component's settings selector is overlaid. The player uses
the very same packed scene, renderer, poses and frames. SCGI_CONTROL is
only interpreted in this build. Never overwrite an earlier control.
"""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("editor", type=Path)
parser.add_argument("project", type=Path)
parser.add_argument("output", type=Path)
args = parser.parse_args()
project = args.project.resolve()
out = args.output.resolve()
check = json.loads(subprocess.check_output([args.editor.resolve(), "validate", "--project", project]))
if not check["valid"] or check["editableMaterials"] != check["materials"]:
    raise ValueError(check)
out.mkdir()
(out / "validation.json").write_text(json.dumps(check, indent=2))
src = project / "src"
original = src / "gameplay/settings.go"
text = original.read_text()
assert text.count("return s\n") == 1
control = out / "settings.go"
control.write_text(text.replace("return s\n", """
    switch os.Getenv("SCGI_CONTROL") {
    case "baseline":
    case "local":
        s.DistanceFallback = false
    case "narrow":
        s.Cascades = 2
    case "narrowLocal":
        s.Cascades = 2
        s.DistanceFallback = false
    case "raw":
        s.DenoisePasses = 0
    default:
        panic("missing or invalid SCGI_CONTROL")
    }
    return s
"""))
overlay = out / "control.json"
overlay.write_text(json.dumps({"Replace": {str(original):str(control)}}, indent=2))
build = out / "build"
build.mkdir()
subprocess.run(["go", "build", "-overlay=" + str(overlay), "-o", build / "game.exe", "."],
               cwd=src, env=dict(os.environ, CGO_ENABLED="0"), check=True)
shutil.copyfile(project / "build/game.dat", build / "game.dat")
print(check)
