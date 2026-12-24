"""Create a private SDK overlay for the ordered cold-construction checks."""
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import subprocess

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
INCIDENT = Path("rendering/gi/incident/cold.go")
SOURCE = "59b9cd253e2353b0ad35b63d6ee5984d0b615edd9148598a412388d79c597a69"


def cook(project, out, split):
    sdk = project/"kaiju"
    if hashlib.sha256((sdk/INCIDENT).read_bytes()).hexdigest() != SOURCE:
        raise ValueError("Unexpected construction pipeline")
    raw = (sdk/INCIDENT).read_text()
    source = raw.replace("lanes := min(3,", "lanes := min(8, len(f.hits)/(2*f.directions),")
    source = source.replace("[3]chan", "[8]chan")
    if split:
        source = source[:source.index("// Serial interning")]
        source = source.replace('import (', 'import (\n "errors"\n "kaijuengine.com/tinybvh"')
        source += (HERE/"testdata/cold_keys.go.txt").read_text()
    (out/"gallery/build").mkdir(parents=True)
    shutil.copyfile(project/"build/game.dat", out/"gallery/build/game.dat")
    new = out/"cold.go"
    new.write_text(source)
    subprocess.run(["gofmt", "-w", new], check=True)
    for base, name in ((sdk, "over"), (ROOT/"src", "bench")):
        if (base/INCIDENT).read_bytes() != (sdk/INCIDENT).read_bytes():
            raise ValueError("Mismatched CPU source")
        edits = {str(base/INCIDENT):str(new)}
        (out/(name+".json")).write_text(json.dumps({"Replace":edits}))
    test = HERE/"verify/truth/cold_test.go"
    original = test.read_text()
    if original.count("runtime.GOMAXPROCS(4)") != 1:
        raise ValueError("Expected a single parallel reference")
    target = out/"cold_test.go"
    target.write_text(original.replace("runtime.GOMAXPROCS(4)", "runtime.GOMAXPROCS(11)"))
    edits[str(test)] = str(target)
    (out/"eleven.json").write_text(json.dumps({"Replace":edits}))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("project", type=Path)
    cli.add_argument("out", type=Path)
    cli.add_argument("--split", action="store_true")
    args = cli.parse_args()
    cook(args.project.resolve(), args.out.resolve(), args.split)
