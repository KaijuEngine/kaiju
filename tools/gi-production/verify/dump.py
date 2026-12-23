"""Capture the fixed Gallery triangle order without changing the release renderer."""
import argparse
import os
from pathlib import Path
import subprocess
import json
import tempfile

HOOK = """
    type factors struct {
        UV [3]matrix.Vec2
        Tint matrix.Vec3
        Metal matrix.Float
    }
    var rows []factors
    for _, d := range donors {
        rows = append(rows, factors{d.uv, d.material.tint, d.material.metal})
    }
    save := func(name string, data any) {
        b, err := json.Marshal(data)
        if err != nil { panic(err) }
        if err := os.WriteFile(os.Getenv("AFTERLIGHT_DUMP")+"-"+name+".json", b, 0600); err != nil {panic(err)}
    }
    save("faces",faces)
    save("materials",rows)
"""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", type=Path)
    parser.add_argument("prefix", type=Path)
    args = parser.parse_args()
    project, prefix = args.project.resolve(), args.prefix.resolve()
    src = project / "kaiju/rendering/surface_gi_vulkan.go"
    code = src.read_text()
    marker = "s.stats.Faces = len(faces)"
    if code.count(marker) != 1 or code.count("import (") != 1:
        raise ValueError("Expected the matching fixed-surface SDK")
    code = code.replace("import (", 'import (\n"os"\n"encoding/json"')
    with tempfile.TemporaryDirectory() as tmp:
        overlay, replacement = Path(tmp)/"overlay.json", Path(tmp)/"capture.go"
        replacement.write_text(code.replace(marker, HOOK + marker))
        overlay.write_text(json.dumps({"Replace": {str(src): str(replacement)}}))
        exe = project / "build/dump-geometry.exe"
        subprocess.run(["go", "build", "-overlay="+str(overlay), "-tags=surfacegi",
                        "-o", exe, "./"], cwd=project/"src", check=True)
        env = {k:v for k,v in os.environ.items() if not k.startswith("AFTERLIGHT_")}
        env.update(AFTERLIGHT_ROUTE="idle", AFTERLIGHT_RECEIVER="adaptive", AFTERLIGHT_MODE="shared",
                   AFTERLIGHT_DUMP=str(prefix), AFTERLIGHT_CAPTURE=str(prefix)+"-check")
        subprocess.run([exe], cwd=exe.parent, env=env, check=True, timeout=60)
    for name in ("faces", "materials"):
        if len(json.loads(Path(f"{prefix}-{name}.json").read_text())) != 276:
            raise ValueError("Not a complete Gallery capture")


if __name__ == "__main__":
    main()
