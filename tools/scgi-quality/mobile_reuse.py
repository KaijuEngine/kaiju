"""Compare Android camera readbacks to local lossless captures without a second device copy."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess

from PIL import Image


def mode(folder):
    data = json.loads((folder / "report.json").read_text())
    assert data["Run"]["Action"] == "capture"
    assert data["Raster"] == data["Output"] == [1920, 1080]
    assert [s["Index"] for s in data["Samples"]] == list(range(456))
    return data["Run"]["Mode"]


def digest(path):
    with Image.open(path) as im:
        assert im.size == (1920, 1080)
        rgba = im.convert("RGBA")
        # Non-opaque images could lose information on PNG decoding.
        assert rgba.getextrema()[3] == (255, 255)
        return hashlib.sha256(rgba.tobytes()).hexdigest()


def instrument(overlay, off, on):
    # Operate only on budget.py's temporary source, never on the game itself.
    path = (overlay / "report.go").resolve()
    config = json.loads((overlay / "memory.json").read_text())
    assert any(Path(k).name == "report.go" and Path(k).resolve() != path and Path(v).resolve() == path
               for k, v in config["Replace"].items())
    text = path.read_text()
    anchor = 'file, err := os.Create(filepath.Join(run.Output, fmt.Sprintf("%03d.png", i)))'
    assert text.count(anchor) == 1 and "sampleHeap(i)" in text and "crypto/sha256" not in text
    text = text.replace("import (", 'import (\n"crypto/sha256"', 1)
    text = text.replace(anchor, r'''digest:=fmt.Sprintf("%x",sha256.Sum256(rgba))
    f,err:=os.OpenFile(filepath.Join(run.Output,"actual.sha256"),os.O_APPEND|os.O_WRONLY|os.O_CREATE,0644)
    if err!=nil { panic(err) }
    if _,err:=fmt.Fprintf(f,"%03d %s\n",i,digest);err!=nil {panic(err)}
    if err:=f.Close();err!=nil {panic(err)}
    if digest==reference[run.Mode][i] {return}
    ''' + anchor)
    text += "\nvar reference = map[string][]string{\n"
    for arm, base in (("on", on), ("off", off)):
        assert mode(base) == arm
        hashes = [digest(base / f"{i:03}.png") for i in range(456)]
        text += json.dumps(arm) + ":{" + ",".join(map(json.dumps, hashes)) + "},\n"
    text += "}\n"
    path.write_bytes(subprocess.check_output(["gofmt"], input=text.encode()))


def recover(base, replay):
    assert base.resolve() != replay.resolve() and mode(base) == mode(replay)
    actual = (replay / "actual.sha256").read_text().splitlines()
    assert len(actual) == 456
    exact = 0
    for i, record in enumerate(actual):
        name = f"{i:03}.png"
        source, target = base / name, replay / name
        expected = f"{i:03} {digest(source)}"
        if target.exists():
            if record != f"{i:03} {digest(target)}":
                raise ValueError(f"Capture digest mismatch at {target}")
        elif record == expected:
            os.link(source, target)
        else:
            raise ValueError(f"Missing changed frame {target}")
        exact += int(record == expected)
    print(exact, "of 456 unchanged raw frames")
    if exact != 456:
        raise ValueError("Review the changed PNGs before accepting the build")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    for name, args in (("instrument", ["overlay", "off", "on"]), ("recover", ["base", "replay"])):
        cmd = commands.add_parser(name)
        for arg in args:
            cmd.add_argument(arg, type=Path)
    options = parser.parse_args()
    if options.action == "instrument":
        instrument(options.overlay, options.off, options.on)
    else:
        recover(options.base, options.replay)
