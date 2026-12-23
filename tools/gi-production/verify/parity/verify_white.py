"""Verify loaded SPIR-V, key guards and the fully retained Limestone sample."""
import argparse
from pathlib import Path
import json
import subprocess
import tempfile
import shutil

import specialize
from white import base_keys, white_base, source
from verify_pair import instructions


def verify(game, expected_digest):
    game = game.resolve()
    assets = specialize.inline.verified_assets(game/"build/game.dat", expected_digest)
    originals = specialize.verify_inputs(assets)
    pair = specialize.patch_pair(originals)
    names = base_keys(assets)
    white = {specialize.inline.sha(b): white_base(b) for b in pair.values()}
    renderer = game/"kaiju/rendering"
    if ((renderer/"gallery_white.go").read_bytes() != source(names, white)
            or (renderer/"gallery_defaults.go").read_bytes() != specialize.loader_source(pair)):
        raise ValueError("Generated loader differs")
    for key, b in pair.items():
        before = instructions(b)
        after = [line for line in instructions(white[specialize.inline.sha(b)]) if line != "OpNop"]
        before = [line for line in before if line != "OpNop"]
        diff = [(x,y) for x,y in zip(before,after) if x != y]
        if (len(before)!=len(after) or len(diff)!=1 or 'OpImageSampleImplicitLod' not in diff[0][0]
                or 'OpCopyObject' not in diff[0][1] or diff[0][0].split()[0] != diff[0][1].split()[0]):
            raise ValueError("Unexpected white specialization")
        print(key, diff)
    with tempfile.TemporaryDirectory(dir=game/"build") as work:
        tmp=Path(work)
        for name in ["gallery_defaults.go", "gallery_white.go"]:
            shutil.copyfile(renderer/name,tmp/name)
        fixture = ""
        for variant, original in originals.items():
            baked = pair[specialize.inline.sha(original)]
            (tmp/(variant+".spv")).write_bytes(original)
            fixture += f'{{"{variant}", "{specialize.inline.sha(baked)}", "{specialize.inline.sha(white[specialize.inline.sha(baked)])}"}},\n'
        template = (Path(__file__).with_name("white_test.go.txt")).read_text(encoding="utf8")
        template = template.replace("FIXTURES", fixture).replace("NAMES", json.dumps(names))
        (tmp/"white_test.go").write_text(template,encoding="utf8",newline="\n")
        subprocess.run(["go", "test", "-count=1", "gallery_defaults.go","gallery_white.go","white_test.go"],
                       cwd=tmp, check=True)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("game", type=Path)
    p.add_argument("--expected-digest", default=specialize.RELAXED)
    args = p.parse_args()
    verify(args.game, args.expected_digest)
