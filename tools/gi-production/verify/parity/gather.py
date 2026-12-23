"""Replay the original SPIR-V with its four material samples exposed before lighting."""
import base64
import hashlib
from pathlib import Path
import re
import subprocess

HERE = Path(__file__).resolve().parent
ORIGINAL = "a6fc2dfc2bb50224afeb025d57b69a207891c3232bfef0e9feef5850e626b1ee"


def compile_probe(game):
    # IDs below are local to this exact shader. Refuse every other input.
    dat = (game / "build/game.dat").read_bytes()
    modules = [base64.b64decode(m, validate=True) for m in re.findall(rb'"Fragment":"(AwIjBw[A-Za-z0-9+/=]+)"', dat)]
    targets = [b for b in modules if hashlib.sha256(b).hexdigest() == ORIGINAL]
    if len(targets) != 5:
        raise ValueError("Expected all five original Gallery surface fragments")
    raw = game / "build/original.spv"
    raw.write_bytes(targets[0])
    source = subprocess.check_output(["spirv-dis", "--raw-id", raw], text=True)
    samples = re.findall(r"(%[0-9]+) = OpImageSampleImplicitLod %32 %\d+ %2841\b", source)
    if samples != ["%2849", "%2888", "%2904", "%2919"] or source.count("OpReturn") != 1:
        raise ValueError("Unexpected material sample instructions")
    for target, loc in ((327, 1), (337, 2), (3248, 0)):
        if f"OpDecorate %{target} Location {loc}\n" not in source:
            raise ValueError("Unexpected output locations")
    # Keep the original HDR stores, all sample instructions and the original
    # control flow. Only the two auxiliary MRT stores are replaced at return.
    # White UNORM input has RGB minimum 1 iff every component is 1.
    extra = []
    for slot, minimum, output in ((2849, "base", 327), (2904, "orm", 337)):
        sample = 2919 if slot == 2849 else 2888
        for i in range(3):
            extra.append(f"%{minimum}{i} = OpCompositeExtract %6 %{slot} {i}")
        extra += [
            f"%{minimum}rg = OpExtInst %6 %1 FMin %{minimum}0 %{minimum}1",
            f"%{minimum}rgb = OpExtInst %6 %1 FMin %{minimum}rg %{minimum}2",
            f"%{minimum}vec = OpCompositeInsert %32 %{minimum}rgb %{sample} 3",
            f"OpStore %{output} %{minimum}vec",
        ]
    assembly = game / "build/gather.spvasm"
    assembly.write_text(source.replace("OpReturn", "\n".join(extra + ["OpReturn"])), encoding="ascii")
    probe = game / "build/gather.spv"
    subprocess.run(["spirv-as", "--target-env", "vulkan1.0", "--preserve-numeric-ids", assembly, "-o", probe], check=True)
    subprocess.run(["spirv-val", "--target-env", "vulkan1.0", probe], check=True)
    patched = probe.read_bytes()
    # SPIR-V generator and bound may change. All original instructions before
    # OpReturn and the final OpReturn / OpFunctionEnd must be byte-identical.
    if patched[20:len(targets[0])-8] != targets[0][20:-8] or patched[-8:] != targets[0][-8:]:
        raise ValueError("Probe altered the original shader instructions")
    return patched


def prepare(game, change):
    binary = compile_probe(game)
    digest = hashlib.sha256(binary).hexdigest()
    print("gather SPIR-V", ORIGINAL, "->", digest)
    renderer = game / "kaiju/rendering"
    overlay = renderer / "gather.go"
    payload = (HERE / "gather.go.txt").read_text(encoding="utf8")
    overlay.write_text(payload.replace("SOURCE_SHA", ORIGINAL).replace("PROBE_SHA", digest)
                       .replace("PROBE_BASE64", base64.b64encode(binary).decode()), encoding="utf8", newline="\n")
    loader = renderer / "gpu_device_shader_vulkan.go"
    anchor = "frag, ok = g.createSpvModule(fMem)"
    change(loader, anchor, "fMem = parityGatherModule(fMem)\n\t" + anchor)
    trial = game / "src/gameplay/trial.go"
    anchor = 'logging.ExtPlatformLogInfo(line + " " + planeChanges(first, current))'
    change(trial, anchor, "logging.ExtPlatformLogInfo(rendering.ParityGatherSummary(sessionID, tick, first, current))\n\t\t\t" + anchor)
    subprocess.run(["gofmt", "-w", overlay, loader], check=True)


def summarize(result, lines, token):
    entries = [s.split() for s in lines if s.startswith("AFTERLIGHT_GATHER ")]
    if not entries:
        return result
    planes = [s.split() for s in lines if s.startswith("AFTERLIGHT_PLANES ")]
    if len(entries) != len(planes):
        raise ValueError("Missing material input sample")
    changes, overlap, neutral, probes = 0, 0, [], set()
    for (_, run, *fields), (_, _, *data) in zip(entries, planes):
        row = dict(x.split("=", 1) for x in fields)
        plane = dict(x.split("=", 1) for x in data)
        if (run != token or len(row) != len(fields) or row["tick"] != plane["tick"]
                or row["source"] != ORIGINAL or int(row["modules"]) <= 0
                or not re.fullmatch("[0-9a-f]{64}", row["probe"]) or row["probe"] == ORIGINAL):
            raise ValueError("Bad gather shader or tick")
        probes.add(row["probe"])
        neutral.append(int(row["neutral"]))
        delta, both = int(row["changed"]), int(row["hdr_overlap"])
        counts = [int(plane[k].split(",")[0]) for k in ("xyz", "flags", "normal_xyz", "response")]
        hdr = int(plane["hdr"].split(",")[0])
        if (not 1000 <= neutral[-1] <= 1280*720 or not max(counts) <= delta <= min(1280*720, sum(counts))
                or not 0 <= both <= min(hdr, delta)):
            raise ValueError("Inconsistent material input counts")
        changes += delta
        overlap += both
    if len(probes) != 1:
        raise ValueError("Changed gather shader")
    result["gather"] = dict(source=ORIGINAL, probe=probes.pop(), neutral=neutral, changed=changes, hdr_overlap=overlap)
    # Keep the physical attachment names for hashes and texels but label their
    # new contents so this probe cannot be mistaken for an ordinary replay.
    labels = {"xyz": "normal_sample", "flags": "base_min", "normal_xyz": "emission_sample", "response": "orm_min"}
    result["total_by_channel_and_intersection"] = {
        labels.get(k, k): v for k, v in result["total_by_channel_and_intersection"].items()}
    return result
