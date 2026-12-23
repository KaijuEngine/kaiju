"""Host verification of the paired Gallery specialization using an archived cook."""
import argparse
import json
from pathlib import Path
import subprocess

from specialize import RELAXED, LOOKUP, inline, patch_pair, verify_inputs


def instructions(binary):
    asm = subprocess.check_output(["spirv-dis", "--raw-id", "-"], input=binary).decode()
    return [line.strip() for line in asm.splitlines() if line.strip() and not line.startswith(";")]


def reject(action):
    try:
        action()
    except ValueError:
        return
    raise AssertionError("Invalid cook input was accepted")


def verify(archive, digest):
    assets = inline.verified_assets(archive, digest)
    modules = verify_inputs(assets)
    pair = patch_pair(modules)
    for key, binary in modules.items():
        original = inline.sha(binary)
        patched = pair[original]
        subprocess.run(["spirv-val", "--target-env", "vulkan1.0", "-"], input=patched, check=True)
        before, after = instructions(binary), instructions(patched)
        # Strip only four new constants, Nop padding and the three changed
        # assignments. Every remaining instruction must be identical.
        start = before.index("%4 = OpFunction %2 None %3")
        if len(after) != len(before)+7 or after[:start] != before[:start]:
            raise AssertionError("Unexpected SPIR-V layout")
        constants = after[start:start+4]
        if [x.split()[2] for x in constants] != ["OpConstant"] + ["OpConstantComposite"]*3:
            raise AssertionError("Missing inline constants")
        after = after[:start]+[line for line in after[start+4:] if line != "OpNop"]
        if len(after) != len(before):
            raise AssertionError("Changed instruction count")
        changed = [(b, a) for b, a in zip(before, after) if a != b]
        if (len(changed) != 3 or any("OpImageSampleImplicitLod" not in b or "OpCopyObject" not in a
                                   or b.split()[0] != a.split()[0] for b, a in changed)):
            raise AssertionError("Unexpected shader change")
        if original == LOOKUP and sum("OpImageSampleExplicitLod" in op for op in after) != 1:
            raise AssertionError("Missing explicit GI sample")
        print(key, original, "->", inline.sha(patched))
    key = next(key for key, data in assets.items() if data.startswith(b'{"Program":{"ProbeRemap":'))
    for slot in (1, 2, 3):
        scene = json.loads(assets[key])
        scene["Textures"][slot]["Texture"] = "changed.png"
        reject(lambda: verify_inputs({**assets, key: json.dumps(scene, separators=(",", ":")).encode()}))
    for variant in modules:
        scene = json.loads(assets[key])
        scene["Program"][variant]["Fragment"] = "AA=="
        reject(lambda: verify_inputs({**assets, key: json.dumps(scene, separators=(",", ":")).encode()}))
    print("All five material records checked. Modified slots and modules rejected.")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("archive", type=Path)
    p.add_argument("--expected-digest", default=RELAXED)
    args = p.parse_args()
    verify(args.archive, args.expected_digest)
