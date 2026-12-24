"""Isolated Kaiju inverse-square copy and sparse linear readback. Never run for timing."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess

HERE = Path(__file__).resolve().parent
GAME = HERE.parents[2]
ROOT = GAME.parents[1]


def author(editor, source, project):
    def validate(p):
        result = json.loads(subprocess.check_output([editor, "validate", "--project", p], cwd=ROOT))
        if not result["valid"] or result["editableMaterials"] != 5 or result["materials"] != 5:
            raise ValueError(result)
        print(result)

    validate(source)
    project.mkdir(parents=True)
    for folder in ("Content", "database", "Imports", "kaiju", "src", ".kaiju"):
        shutil.copytree(source / folder, project / folder, ignore=shutil.ignore_patterns("authoring.lock"))
    for file in ("engine.json", "go.work"):
        shutil.copyfile(source / file, project / file)
    validate(project)
    for original in (False, True, False):
        for action in ("edit", "lighting", "check"):
            cmd = [editor, "run", HERE / "light.lua", "--project", project]
            if action != "check":
                cmd.append("--allow-save")
            cmd.extend(["--params", json.dumps({"original": original, action: True})])
            result = json.loads(subprocess.check_output(cmd, cwd=ROOT))["value"]
            if action == "check":
                settings = result["lighting"]["effective"]
                if settings["atmosphere"]["strength"] != int(original):
                    raise ValueError("Unexpected saved lighting")
                print(result["light"], settings["atmosphere"]["strength"])
    validate(project)


def build(project, overlay, contacts=False, star=False, local=False):
    # Instrument only a verified scratch SDK. Do not change the solver, the
    # frame clock, the camera, mesh topology, material program or draw order.
    shader = project / "kaiju/rendering/surface_gi_lattice.go"
    expected = (GAME / "testdata/triangle_lattice.go.txt").read_bytes()
    if contacts or star:
        import sys
        sys.path.insert(0, str(GAME))
        import contact_cook
        expected = subprocess.run(["gofmt"], input=contact_cook.lattice(star), stdout=subprocess.PIPE, check=True).stdout
    if local:
        import sys
        sys.path.insert(0, str(GAME))
        import local_cook
        expected = subprocess.check_output(["gofmt"], input=local_cook.lattice())
    if shader.read_bytes() != expected:
        raise ValueError("Expected original-triangle SDK")
    if (project / "build/game.dat").exists() or (project / "build/game.exe").exists():
        raise ValueError("Use an unbuilt, separate calibration project")
    dst = project / "kaiju/rendering/gallery_linear.go"
    with dst.open("xb") as f:
        f.write((HERE / "linear.go.txt").read_bytes())
    capture = project / "src/gameplay/capture.go"
    src = capture.read_text(encoding="utf8")
    sample = "pixels, err = g.ScreenshotRGBA()"
    if src.count(sample) != 1 or src.count("var pixels []byte") != 1 or src.count("if digests {") != 2:
        raise ValueError("Unexpected capture API")
    src = src.replace("var pixels []byte", "var pixels, hdr []byte")
    src = src.replace(sample, sample + """
                if err == nil {
                    switch tick {
                    case 10, 40, 41, 44, 60, 80, 81, 84, 120, 121, 160, 221, 325, 328, 360, 361, 372:
                        hdr, err = g.ComparisonHDR(pixels)
                    }
                }""")
    src = src.replace("if digests {\n\t\t\t\tvar sum uint64", """if hdr != nil {
                if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%03d.rgba16", tick)), hdr, 0600); err != nil {
                    panic(err)
                }
            }
            if digests {
                var sum uint64""")
    if src.count("03d.rgba16") != 1:
        raise ValueError("Unexpected digest boundary")
    capture.write_text(src, encoding="utf8")
    subprocess.run(["gofmt", "-w", capture, dst], check=True)
    (project / "build").mkdir(exist_ok=True)
    subprocess.run(["go", "run", "-overlay", overlay, "-tags=debug,editor,filedrop,rawsrc,uniformmaps",
                    GAME / "android/archive.go", project, "surfacegi", "uniformmaps"], cwd=ROOT / "src", check=True)


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("project", type=Path)
    ap.add_argument("--overlay", required=True, type=Path)
    ap.add_argument("--editor", type=Path)
    ap.add_argument("--source", type=Path)
    ap.add_argument("--star", action="store_true", help="Require the continuous contact SDK")
    ap.add_argument("--contacts", action="store_true", help="Require the contact mask SDK")
    ap.add_argument("--local", action="store_true", help="Require the private constrained local SDK")
    args = ap.parse_args()
    if args.local and (args.contacts or args.star):
        ap.error("Select a single receiver")
    if args.source and args.editor:
        author(args.editor.resolve(), args.source.resolve(), args.project.resolve())
    elif args.source or args.editor:
        ap.error("Supply both --editor and --source to create the copy")
    build(args.project.resolve(), args.overlay.resolve(), args.contacts, args.star, args.local)
