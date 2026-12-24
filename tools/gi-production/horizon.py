"""Run the saturated screen occlusion comparison in isolated triangle SDKs."""
import argparse
import csv
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
from statistics import mean
import subprocess
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
RENDERER = ROOT / "src/editor/editor_embedded_content/editor_content/renderer"


def specialized(src):
    # The rounded 48-pixel offsets are invariant across the six directions.
    # Keep the original maximum over valid elevations, in the original order.
    helper = """
float saturatedElevation(ivec2 coord, ivec2 last, vec3 pos, vec3 normal, float invRadius2) {
    if (any(greaterThan(uvec2(coord), uvec2(last)))) return 0.0;
    vec4 neighbor = texelFetch(textures[1], coord, 0);
    if (!isOccupied(gBufferFlags(neighbor))) return 0.0;
    vec3 delta = neighbor.xyz - pos;
    float d2 = dot(delta, delta);
    float falloff = 1.0 - d2 * invRadius2;
    if (falloff <= 0.0 || d2 <= 1e-10) return 0.0;
    vec3 direction = delta * inversesqrt(d2);
    return max(0.0, (dot(normal, direction) - 0.06) * falloff * falloff);
}
"""
    start = src.index("// Resolve the current frame")
    src = src[:start] + helper + src[start:]
    loop = src.index("for (int i = 0; i < 6;")
    branch = """vec2 extent = abs(postRuntime.xy);
    if (pixels >= 48.0 && bounceGain == 0.0 &&
        (max(extent.x, extent.y) <= 1.0 || extent == vec2(textureSize(textures[1], 0)))) {
"""
    for sign in (1, -1):
        for direction in (((3, 1), (14, 4), (36, 10)), ((1, 3), (4, 14), (10, 36)),
                          ((-2, 2), (-10, 10), (-26, 26))):
            def tap(x, y):
                return (f"saturatedElevation(texel + ivec2({sign*x}, {sign*y}), "
                        "gBufferMax, position.xyz, normal.xyz, invRadius2)")
            a, b, c = (tap(*v) for v in direction)
            branch += f"        blocked += max(max({a}, {b}), {c});\n"
    return src[:loop] + branch + "    } else " + src[loop:]


def compile_fragment(out):
    src = RENDERER / "src"
    work = out / "shader"
    work.mkdir()
    shutil.copyfile(src / "combine.frag", work / "combine.frag")
    shutil.copyfile(src / "selection_outline.glsl", work / "selection_outline.glsl")
    command = ["glslc", "-O", "-I", src, work / "combine.frag", "-o", work / "combine.frag.spv"]
    subprocess.run(command, check=True)
    binary = work / "combine.frag.spv"
    if binary.read_bytes() != (RENDERER / "spv/combine.frag.spv").read_bytes():
        raise ValueError("Control rebuild mismatch")
    (work / "camera_scene.glsl").write_text(specialized((src / "camera_scene.glsl").read_text()), encoding="utf8")
    subprocess.run(command, check=True)
    subprocess.run(["spirv-val", binary], check=True)
    if binary.read_bytes() == (RENDERER / "spv/combine.frag.spv").read_bytes():
        raise ValueError("No specialization")
    return binary.read_bytes()


def build(source, out):
    editor = ROOT / ("kaiju-" + source.name + ".exe")

    def validate(project):
        result = json.loads(subprocess.check_output([editor, "validate", "--project", project], cwd=ROOT))
        if not result["valid"] or result["materials"] != 5 or result["editableMaterials"] != 5:
            raise ValueError(result)

    validate(source / "gallery")
    out.mkdir(parents=True)
    binary = compile_fragment(out)
    for variant in ("base", "fixed"):
        project = out / variant
        project.mkdir()
        for folder in ("Content", "database", "Imports", "kaiju", "src", ".kaiju"):
            shutil.copytree(source / "gallery" / folder, project / folder,
                            ignore=shutil.ignore_patterns("authoring.lock"))
        for file in ("engine.json", "go.work"):
            shutil.copyfile(source / "gallery" / file, project / file)
        bench = project / "src/gameplay/bench.go"
        text = bench.read_text(encoding="utf8")
        if text.count("if sessionID !=") != 1:
            raise ValueError("Unknown measurement loop")
        bench.write_text(text.replace('if sessionID != "" {', 'if sessionID != "" || Measure != "log" {')
                         .replace('logging.ExtPlatformLogInfo("AFTERLIGHT_PASSES " + string(b))',
                                  'fmt.Println("AFTERLIGHT_PASSES " + string(b))'), encoding="utf8")
        stock = project / "database/stock"
        fragment = stock / "combine.frag.spv"
        definition = stock / "combine.shader"
        control = fragment.read_bytes()
        if control != (RENDERER / "spv/combine.frag.spv").read_bytes():
            raise ValueError("Wrong control shader")
        if variant == "fixed":
            if json.loads(definition.read_bytes())["FragmentSpv"] != fragment.name:
                raise ValueError("No matching shader definition")
            fragment.write_bytes(binary)
            reflect = out / "reflect.go"
            shutil.copyfile(HERE / "testdata/horizon.go.txt", reflect)
            subprocess.run(["go", "run", reflect, stock], cwd=ROOT / "src", check=True)

            def layout(path):
                return json.loads(path.read_bytes(), object_hook=lambda obj: {
                    k: v for k, v in obj.items() if k not in ("SHA256", "ID")
                })
            if layout(definition) != layout(out / "base/database/stock/combine.shader"):
                raise ValueError("Reflected descriptor or instance layout changed")
        validate(project)
        (project / "build").mkdir(exist_ok=True)
        subprocess.run(["go", "run", "-overlay", source / "compiler.json",
                        "-tags=debug,editor,filedrop,rawsrc,uniformmaps", HERE / "android/archive.go",
                        project, "surfacegi", "uniformmaps"], cwd=ROOT / "src", check=True)
        if variant == "fixed" and fragment.read_bytes() != binary:
            raise ValueError("Shader replaced by cook")
        if (project / "build/game.dat").read_bytes().count(fragment.read_bytes()) != 1:
            raise ValueError("Expected exactly one packaged fragment")
        for path in (project / "build/game.exe", project / "build/game.dat", fragment):
            print(variant, path.name, hashlib.sha256(path.read_bytes()).hexdigest())


def timed(out):
    import sys
    sys.path.insert(0, str(HERE / "verify/comparison"))
    import compare

    blocks = out / "timing"
    blocks.mkdir()
    modes = ("off", "lookup", "shared")
    env = {k: v for k, v in os.environ.items() if not k.upper().startswith("AFTERLIGHT_")}
    env.update(AFTERLIGHT_RECEIVER="adaptive", AFTERLIGHT_SAMPLER="temporal16",
               AFTERLIGHT_RESOLUTION="1280x720")
    with zipfile.ZipFile(blocks / "blocks.zip", "x", zipfile.ZIP_DEFLATED) as z:
        for route in ("idle", "tour"):
            for trial in range(3):
                order = ("base", "fixed") if trial != 1 else ("fixed", "base")
                for mode in modes if trial != 1 else modes[::-1]:
                    for slot, variant in enumerate(order + order[::-1]):
                        run = out / variant / "build"
                        p = blocks / f"{route}-{mode}-{trial}-{slot}-{variant}.csv"
                        env.update(AFTERLIGHT_MODE=mode, AFTERLIGHT_ROUTE=route, AFTERLIGHT_MEASURE=str(p))
                        with p.with_suffix(".log").open("x") as log:
                            subprocess.run([run / "game.exe"], cwd=run, env=env, stdout=log,
                                           stderr=subprocess.STDOUT, timeout=90, check=True)
                        compare.block(p.read_text(), mode, route)
                        lines = p.with_suffix(".log").read_text()
                        passes = [s for s in lines.splitlines() if s.startswith("AFTERLIGHT_PASSES ")]
                        if ("ERROR" in lines or len(passes) != 1 or
                                f"Afterlight tick=60 mode={mode} route={route} receiver=adaptive" not in lines or
                                "Skipped:0 " not in lines or "Fallback: Donors:" not in lines):
                            raise ValueError("Invalid run " + str(p))
                        stats = json.loads(passes[0].split(" ", 1)[1])
                        if stats["Frames"] != 120 or stats["Passes"]["combine"]["Count"] != 120:
                            raise ValueError(stats)
                        z.writestr(p.stem + ".json", json.dumps(stats))
                        z.write(p, p.name)
    summarize(blocks / "blocks.zip")


def summarize(archive):
    with zipfile.ZipFile(archive) as outer:
        if "blocks.zip" in outer.namelist():
            archive = io.BytesIO(outer.read("blocks.zip"))
    with zipfile.ZipFile(archive) as z:
        if len(z.namelist()) != 144 or len(set(z.namelist())) != 144 or z.testzip():
            raise ValueError("Incomplete comparison")
        for route in ("idle", "tour"):
            for mode in ("off", "lookup", "shared"):
                data = {"base": [], "fixed": []}
                for trial in range(3):
                    for slot in range(4):
                        variant = "fixed" if (slot in (1, 2)) != (trial == 1) else "base"
                        key = f"{route}-{mode}-{trial}-{slot}-{variant}"
                        meta = json.loads(z.read(key + ".json"))
                        rows = list(csv.DictReader(z.read(key + ".csv").decode().splitlines()[1:]))
                        if (len(rows) != 120 or sum(int(r["gpu_ns"]) for r in rows) != meta["GPU"]
                                or meta["Passes"]["combine"]["Count"] != 120 or meta["Frames"] != 120):
                            raise ValueError(key)
                        data[variant].append(meta["Passes"]["combine"]["NS"]/120e6)
                diffs = [b-a for a, b in zip(data["base"], data["fixed"], strict=True)]
                print(route, mode, "base", mean(data["base"]), "fixed", mean(data["fixed"]),
                      "delta", mean(diffs), "block changes", diffs)


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("out", type=Path)
    mode = ap.add_mutually_exclusive_group(required=True)
    mode.add_argument("--source", type=Path)
    mode.add_argument("--timed", action="store_true")
    mode.add_argument("--summary", action="store_true")
    args = ap.parse_args()
    if args.source:
        build(args.source.resolve(), args.out.resolve())
    elif args.timed:
        timed(args.out.resolve())
    else:
        summarize(args.out)
