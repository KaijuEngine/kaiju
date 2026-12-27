"""Check dedicated shader controls against the untouched, pre-P1 Studio cook."""

import argparse
import base64
import hashlib
import json
from pathlib import Path
import sys
import zipfile


sys.path.append(str(Path(__file__).resolve().parents[1]))
from kaiju_cache import CACHE_ROOT

def verify(project, original, apk=None):
    archive = (project / "build/game.dat").read_bytes()
    if apk is not None:
        with zipfile.ZipFile(apk) as package:
            if package.read("assets/game.dat") != archive:
                raise ValueError("Android and desktop archives differ")
    files = sorted((project / "Content").rglob("*.material"))
    if len(files) != 5:
        raise ValueError("Expected five authored Gallery materials")
    for file in files:
        prior = original / file.relative_to(project)
        ordinary = json.loads(prior.read_text(encoding="utf8"))["Program"]["Surface"]
        program = json.loads(file.read_text(encoding="utf8"))["Program"]
        if any(ordinary[k] != program["Surface"][k] for k in ("Vertex", "Fragment")):
            raise ValueError(f"{file}: disabled SPIR-V differs from pre-P1")
        if program["ProbeLookup"]["Vertex"] != program["ProbeRemap"]["Vertex"]:
            raise ValueError(f"{file}: remap and lookup do not use the same vertex shader")
        for variant in ("Surface", "ProbeRemap", "ProbeLookup"):
            module = program[variant]
            # All five graphs share shader code. Check each complete module,
            # including its material identity, in the compact release JSON.
            packed = json.dumps(module, separators=(",", ":")).encode("utf8")
            if archive.count(packed) != 1:
                raise ValueError(f"{file}: expected one {variant} module in game.dat")
            for key in ("Properties", "SamplerLabels", "Responses", "InstanceLayout"):
                if module["Shader"].get(key) != program["Surface"]["Shader"].get(key):
                    raise ValueError(f"{file}: {variant} changed {key}")
            bindings = {(stage["Type"], desc["Binding"]): (desc["Type"], desc["Count"])
                        for stage in module["Shader"]["LayoutGroups"] for desc in stage["Layouts"]
                        if desc["Binding"] in (2, 3, 12, 13)}
            expected = {("Fragment", 2): ("sampler2D", 20), ("Fragment", 3): ("samplerCube", 20)}
            if variant != "Surface":
                expected["Vertex", 12] = ("StorageBuffer", 1)
            if variant == "ProbeLookup":
                expected["Fragment", 13] = ("sampler2D", 1)
            if bindings != expected:
                raise ValueError(f"{file}: {variant} descriptor mismatch {bindings}")
            digests = []
            for stage in ("Vertex", "Fragment"):
                code = base64.b64decode(module[stage], validate=True)
                digests.append(hashlib.sha256(code).hexdigest())
            print(file.name, variant, *digests)
    print("Verified pre-P1 off shaders, remap, separate atlas binding and archive",
          hashlib.sha256(archive).hexdigest())


if __name__ == "__main__":
    cache = CACHE_ROOT
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--project", type=Path, default=cache / "gi-dedicated-game")
    p.add_argument("--original", type=Path, default=cache / "gi-production")
    p.add_argument("--apk", type=Path)
    args = p.parse_args()
    verify(args.project, args.original, args.apk)
