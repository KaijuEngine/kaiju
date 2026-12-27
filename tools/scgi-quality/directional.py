"""Build an isolated graph-lighting experiment from verified Studio modules.

Run after budget.py and baseline_emit.go.txt, from the repository root.
Only the test overlay changes. Keep the project and game.dat untouched.
"""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("out", type=Path)
parser.add_argument("emitted", type=Path)
parser.add_argument("--cascades", action="store_true")
parser.add_argument("--log-selection", action="store_true")
shapes = parser.add_mutually_exclusive_group()
shapes.add_argument("--single", action="store_true",
                    help="Specialize the dummy GI pipeline for one directional light")
shapes.add_argument("--four", action="store_true",
                    help="Specialize for one directional and three ordered local lights")
args = parser.parse_args()
out, emitted = args.out.resolve(), args.emitted.resolve()
cfg = out / "memory.json"
overlay = json.loads(cfg.read_text())
include = Path("src/editor/editor_embedded_content/editor_content/renderer/src")
renderer = Path("src/rendering/gpu_device_shader_vulkan.go").resolve()
if str(renderer) in overlay["Replace"] or (out / renderer.name).exists():
    raise SystemExit("Use a fresh mobile overlay")


def replace(text, before, after):
    if text.count(before) != 1:
        raise ValueError(before)
    return text.replace(before, after)


def compile_module(source, target):
    subprocess.run(["glslc", "-O", "-I", include, "-fshader-stage=fragment",
                    "-o", target, "-"], input=source.encode(), check=True)
    subprocess.run(["spirv-val", "--target-env", "vulkan1.0", target], check=True)
    return target.read_bytes()


def byte_list(data):
    return "{" + ",".join(map(str, data)) + "}"


def patch_go(name, edits):
    path = renderer.with_name(name)
    output = out / name
    if str(path) in overlay["Replace"] or output.exists():
        raise ValueError("Use a fresh overlay for " + name)
    code = path.read_text()
    for before, after in edits:
        code = replace(code, before, after)
    output.write_bytes(subprocess.check_output(["gofmt"], input=code.encode()))
    overlay["Replace"][str(path)] = str(output)


def specialize_lights(variant):
    # Retain the original directional invocation, including all shadow math.
    lighting = (include / "pbr_lighting.glsl").read_text()
    body = lighting.index("{", lighting.index("void pbrAccumulateLights(")) + 1
    end = lighting.index("\n}", body)
    call = lighting.index("pbrAccumulateLight(true, 0,", body, end)
    last = lighting.index(";", call, end) + 1
    if ("#define KAIJU_MATERIAL_LIGHT_MASK\n" not in variant or
            "(mask & 1u) != 0u && lightInfos[0].type == 0" not in lighting[body:call]):
        raise ValueError("Recheck material mask semantics")
    direct = lighting[call:last]
    calls = "\n\t" + direct
    if args.four:
        local = replace(direct, "true, 0,", "false, index,")
        calls += """
    uint remaining = uint(clusterParams.w) & ~1u;
    for (int i = 0; i < 3; ++i) {
        int index = findLSB(remaining);
        remaining &= remaining - 1u;
        """ + local + """
    }"""
    lighting = lighting[:body] + calls + lighting[end:]
    if args.four:
        # The CPU proves the other three bits select point or spot lights.
        # Avoid inlining a second directional cascade tree in the local loop.
        lighting = replace(lighting, "if (light.type == 0) {", "if (directional) {")
        lighting = replace(lighting, "if (lightType == 0) {", "if (directional) {")
        if lighting.count("pbrLightVisibility(") != 3:
            raise ValueError("Recheck light visibility calls")
        lighting = lighting.replace("pbrLightVisibility(", "pbrLightVisibility(directional, ")
        lighting = replace(lighting, "float pbrLightVisibility(directional, ",
                           "float pbrLightVisibility(bool directional, ")
    return replace(variant, '#include "pbr_lighting.glsl"', lighting)


def light_check():
    if args.single:
        return "return ubo.ClusterParams[3] == 1"
    return """if ubo.ClusterParams[0] != 0 { return false }
        mask := uint32(ubo.ClusterParams[3])
        if mask & 1 == 0 || mask >= 1 << len(ubo.LightInfos) ||
            matrix.Float(mask) != ubo.ClusterParams[3] { return false }
        mask >>= 1
        count := 0
        for i := 1; mask != 0; i++ {
            if mask & 1 != 0 {
                kind := ubo.LightInfos[i].Type
                if kind != int32(LightTypePoint) && kind != int32(LightTypeSpot) { return false }
                count++
            }
            mask >>= 1
        }
        return count == 3"""


modules = []
specialized = []
shape = "four" if args.four else "single"
for kind in ("opaque", "masked"):
    code = (emitted / (kind + ".frag")).read_text()
    original = compile_module(code, out / (kind + "-original.spv"))
    if original != (emitted / (kind + ".spv")).read_bytes():
        raise ValueError("Recompile original Studio programs first")
    variant = (emitted / (kind + "-primary.frag")).read_text()
    if replace(variant, "#define KAIJU_PRIMARY_DIRECTIONAL\n", "") != code:
        raise ValueError("Unexpected change to the Studio program")
    if args.cascades:
        glsl = (include / "kaiju.glsl").read_text()
        start = glsl.index("float directShadowCalculation(")
        end = glsl.index("\n\t\t}", start) + 4
        if glsl[start:end].count("sampleCascade(") != 5:
            raise ValueError("Recheck cascade implementation")
        modified = glsl[:start] + Path(__file__).with_name("cascades.glsl").read_text() + glsl[end:]
        variant = replace(variant, '#include "kaiju.glsl"', modified)
    data = compile_module(variant, out / (kind + ".spv"))
    if data == original:
        raise ValueError("No directional path emitted")
    print(kind, len(original), len(data), hashlib.sha256(data).hexdigest())
    modules.append(byte_list(hashlib.sha256(original).digest()) + ":" + byte_list(data))
    if args.single or args.four:
        spec = compile_module(specialize_lights(variant), out / (kind + "-" + shape + ".spv"))
        print(kind, shape, len(spec), hashlib.sha256(spec).hexdigest())
        specialized.append(byte_list(hashlib.sha256(data).digest()) + ":" + byte_list(spec))

source = renderer.read_text()
source = replace(source, '"kaijuengine.com/engine/assets"',
                 '"kaijuengine.com/engine/assets"\n "kaijuengine.com/engine/systems/logging"')
# Analyze the actual module that will be submitted, including selection flags.
hook = "shader.RenderId.selectionFree = false"
source = replace(source, hook, """if shader.data.modules != nil && !shader.data.standaloneFragment &&
        shader.pipelineInfo != nil && len(shader.pipelineInfo.ColorBlendAttachments) == 3 {
        if data := firstDirectional[sha256.Sum256(fMem)]; data != nil {
            fMem = data
            logging.ExtPlatformLogInfo(fmt.Sprintf("SCGI_DIRECTIONAL %d", len(data)))
        }
    }
    """ + hook)
source += "\nvar firstDirectional = map[[32]byte][]byte{" + ",".join(modules) + "}\n"
if specialized:
    source += "\nvar lightVariants = map[[32]byte][]byte{" + ",".join(specialized) + "}\n"
    patch_go("short_surface_vulkan.go", [
        ('"unsafe"', '"unsafe"\n "crypto/sha256"'),
        ("code := spirv.FixedFragmentLength(fragment,", """variant := lightVariants[sha256.Sum256(fragment)]
        if variant == nil { return }
        code := spirv.FixedFragmentLength(variant,"""),
    ])
    # Record the decision even when no descriptor write is needed this frame.
    patch_go("gpu_device.go", [
        ('"fmt"', '"fmt"\n "kaijuengine.com/engine/systems/logging"'),
        ("type globalUniformBufferSet struct {", """func matchesLightVariant(ubo *GlobalShaderData) bool {
        if (ubo.ClusterParams[0] != 0 && ubo.ClusterParams[0] != 1) ||
            ubo.LightInfos[0].Type != int32(LightTypeDirectional) { return false }
        """ + light_check() + """
        }

        type globalUniformBufferSet struct {
        lightVariant [maxFramesInFlight]bool
        loggedLight, lastMatch bool"""),
        ("ubo.materialLightMask()", """ubo.materialLightMask()
        match := matchesLightVariant(&ubo)
        state.lightVariant[frame] = match
        if !state.loggedLight || state.lastMatch != match {
            logging.ExtPlatformLogInfo(fmt.Sprintf("SCGI_LIGHT_VARIANT eligible=%t cluster=%g mask=%g type=%d",
                match, ubo.ClusterParams[0], ubo.ClusterParams[3], ubo.LightInfos[0].Type))
            state.loggedLight, state.lastMatch = true, match
        }"""),
    ])
    bind = "active = vk.Pipeline(s.RenderId.shortSurfacePipeline.Handle)"
    patch_go("gpu_device_drawing_vulkan.go", [
        (bind, "if u := g.globalUniformsForView(view.Key()); u != nil && u.lightVariant[frame] {\n" +
         bind + "\n}"),
    ])
target = out / renderer.name
target.write_bytes(subprocess.check_output(["gofmt"], input=source.encode()))
overlay["Replace"][str(renderer)] = str(target)
if args.log_selection:
    cache = renderer.with_name("combined_target_cache.go")
    output = out / cache.name
    if str(cache) in overlay["Replace"] or output.exists():
        raise ValueError("Use a fresh combine overlay")
    code = replace(cache.read_text(), '"errors"',
                   '"errors"\n "kaijuengine.com/engine/systems/logging"')
    code = replace(code, "if specs[i].selectionFree {", """if specs[i].selectionFree {
                logging.ExtPlatformLogInfo("SCGI_SELECTION no outlines")""")
    output.write_bytes(subprocess.check_output(["gofmt"], input=code.encode()))
    overlay["Replace"][str(cache)] = str(output)
cfg.write_text(json.dumps(overlay, indent=2))
if args.four:
    # Keep the test overlay separate from the APK build.
    test = Path(__file__).with_name("light_variant_test.go.txt").resolve()
    overlay["Replace"][str(renderer.with_name("light_variant_test.go"))] = str(test)
    (out / "four-test.json").write_text(json.dumps(overlay, indent=2))
