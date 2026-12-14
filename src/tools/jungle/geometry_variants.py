"""Build isolated Jungle masked camera probes with Go source overlays.

Run every executable from the same checkout root with the normal rawsrc assets.
Only compare images for the control, the cut fix and the attribution build.
Use separate counter captures to check what the driver actually executed
before interpreting opaque timestamp differences.
"""

import argparse
import json
import os
from pathlib import Path
import subprocess


SRC = Path(__file__).resolve().parents[2]
DRAW = SRC / "rendering/gpu_device_drawing_vulkan.go"
PIPELINE = SRC / "rendering/shader_pipeline_vulkan.go"
SCHEDULE = SRC / "rendering/occlusion_schedule.go"
PROBES = ("control", "tiny", "discard", "skip", "cut")
ATTRIBUTION = ("attrib", "cutattrib")
CUT = ("cut", "cutattrib")
BUILDS = PROBES + ATTRIBUTION


def replace_once(path, needle, replacement):
    source = path.read_text(encoding="utf-8")
    if source.count(needle) != 1:
        raise ValueError(f"Review geometry probes after changes to {path.name}")
    return source.replace(needle, replacement)


def variants():
    # Reproduce the original camera workload by ignoring history resets in the
    # adaptive split schedule. Both cut builds use the new schedule.
    previous = replace_once(SCHEDULE, " && s.revision == k.revision", "")
    # These groups are already culled. Change only the draw recording, after
    # query selection, never the indirect command generation or shadow draws.
    draw = "g.renderInstanceRange(cmd, groups, shader, push, view, layerMask, 0, 0)"
    masked = 'renderPass.construction.Name == "opaque" && shader.data.Fragment == "pbr_masked.frag.spv"'
    skip = replace_once(DRAW, draw, f"""if {masked} {{
                    continue
                }}
                {draw}""")
    # A fractional viewport keeps clip-space positions and transforms intact,
    # but lies entirely before the first pixel center. Both opaque recordings
    # use the same viewport from the secondary command buffer. Keep the probe
    # viewport static since passing the local value to Vulkan can allocate.
    tiny = replace_once(DRAW, draw, f"""tiny := {masked}
                if tiny {{
                    vk.CmdSetViewport(cmd, 0, 1, &tinyProbeViewport)
                }}
                {draw}
                if tiny {{
                    vk.CmdSetViewport(cmd, 0, 1, &renderPass.activeSecondaryCommand().viewport)
                }}""")
    tiny += "\nvar tinyProbeViewport = vk.Viewport{Width: 0.25, Height: 0.25, MaxDepth: 1}\n"
    # Static split, paged and regular pipelines share this rasterizer state.
    marker = "multisampling := vk.PipelineMultisampleStateCreateInfo{"
    discard = replace_once(PIPELINE, marker, f"""if {masked} {{
        rasterizer.RasterizerDiscardEnable = boolToVkBool(true)
    }}
    {marker}""")
    return dict(control={SCHEDULE: previous}, tiny={SCHEDULE: previous, DRAW: tiny},
                discard={SCHEDULE: previous, PIPELINE: discard}, skip={SCHEDULE: previous, DRAW: skip},
                cut={}, attrib={SCHEDULE: previous}, cutattrib={})


def build_variants(out):
    out = out.resolve()
    if out.is_relative_to(SRC):
        raise ValueError("Choose a scratch directory outside src")
    sources = variants()
    out.mkdir(parents=True, exist_ok=False)
    for name, changes in sources.items():
        print("Building", name, flush=True)
        files = {}
        for path, source in changes.items():
            generated = out / f"{name}-{path.name}"
            generated.write_text(source, encoding="utf-8")
            files[str(path)] = str(generated)
        overlay = out / f"{name}.json"
        overlay.write_text(json.dumps({"Replace": files}, indent=2), encoding="utf-8")
        tags = "debug,editor,filedrop,rawsrc"
        if name in ATTRIBUTION:
            tags += ",jungleprofile"
        subprocess.run(["go", "build", f"-tags={tags}", f"-overlay={overlay}",
                        "-o", out / f"{name}.exe", "./"], cwd=SRC, check=True,
                       env=os.environ | {"CGO_ENABLED": "0"})


def check_counters(name, report, control=None):
    """Check pipeline activity after profile_resolutions.read validated the run.

    Discard can allow driver optimizations, including eliding vertex work. Never
    interpret a probe as processing vertices if the hardware did not count them.
    Precise occlusion samples are intentionally unused.
    """
    if name not in BUILDS or not report["Frames"]:
        raise ValueError(f"Unknown or empty geometry probe {name}")
    if control is not None and len(control["Frames"]) != len(report["Frames"]):
        raise ValueError(f"{name}: control length mismatch")
    shadow = 0
    for i, frame in enumerate(report["Frames"]):
        stats = frame["GPU"]["Statistics"]
        shadow += stats["ShadowMasked"]["Fragment"]
        ia, vs, clip, fs = (stats["EarlyMasked"][k] + stats["LateMasked"][k]
                            for k in ("InputPrimitives", "Vertex", "Clipping", "Fragment"))
        if name == "skip":
            valid = ia == vs == clip == fs == 0
        elif name == "discard":
            valid = ia > 0 and vs > 0 and clip == fs == 0
        else:
            valid = ia > 0 and vs > 0 and clip > 0 and (fs == 0 if name == "tiny" else fs > 0)
        if not valid:
            raise ValueError(f"{name}: unexpected masked counts at pose {frame['Pose']} "
                             f"({ia=}, {vs=}, {clip=}, {fs=})")
        if control is not None:
            ref = control["Frames"][i]
            if frame["Pose"] != ref["Pose"]:
                raise ValueError(f"{name}: control pose mismatch")
            # The cut fix deliberately changes camera selection. Skip removes
            # only masked camera draws. Shadow selection stays unchanged.
            for phase in ("Shadow", "Early", "Late"):
                for surface in ("Solid", "Masked"):
                    if phase != "Shadow" and (name in CUT or (name == "skip" and surface == "Masked")):
                        continue
                    group = phase + surface
                    expected = ref["GPU"]["Statistics"][group]["InputPrimitives"]
                    if stats[group]["InputPrimitives"] != expected:
                        raise ValueError(f"{name}: {group} input primitives changed at pose {frame['Pose']}")
                    if name == "tiny" and phase != "Shadow" and surface == "Masked":
                        if stats[group]["Clipping"] != ref["GPU"]["Statistics"][group]["Clipping"]:
                            raise ValueError(f"{name}: clipping changed at pose {frame['Pose']}")
    if shadow == 0:
        raise ValueError(f"{name}: masked shadow draws missing throughout traversal")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", required=True, type=Path, help="new scratch directory")
    build_variants(parser.parse_args().out)
