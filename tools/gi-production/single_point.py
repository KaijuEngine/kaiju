"""Single unshadowed point alternate for a private, guarded Gallery SDK."""
import json
from pathlib import Path
import subprocess

from triangles import ROOT, replace_once


def lighting():
    src = ROOT / "src/editor/editor_embedded_content/editor_content/renderer/src"
    code = (src / "pbr_lighting.glsl").read_text(encoding="utf8")
    # Preserve the point expressions from the ordinary GGX shader. Validate
    # the final view mask at upload, including the zero-lamp blackout case.
    direct = code.index("void pbrAccumulateLight(")
    begin = code.index("if (light.type == 0)", direct)
    point = code.index("vec3 toLight =", begin)
    range_test = code.index("if (clusterParams.x", point)
    direction = code.index("lightDirection = pbrSafeNormalize(toLight,", range_test)
    spot = code.index("if (light.type == 2)", direction)
    end = code.index("// Apply the same finite support", spot)
    code = code[:begin] + code[point:range_test] + code[direction:spot] + code[end:]
    begin = code.index("#ifdef KAIJU_RAY_SHADOWS", direct)
    end = code.index("// Ambient light has already", begin)
    code = code[:begin] + "float visibility = 1.0;\n    " + code[end:]
    begin = code.index("#ifdef KAIJU_MATERIAL_LIGHT_MASK", code.index("void pbrAccumulateLights("))
    call = code.index("pbrAccumulateLight(index,", begin)
    code = code[:begin] + """#if !defined(KAIJU_MATERIAL_LIGHT_MASK) || defined(KAIJU_RAY_SHADOWS)
#error Unsupported single-point profile
#endif
    if (clusterParams.w == 1.0) {
        """ + code[call:]
    return replace_once(code, "pbrAccumulateLight(index,", "pbrAccumulateLight(0,")


def compiler(emitted):
    include = r'e.write("#include \"pbr_lighting.glsl\"")'
    return replace_once(emitted, include, """if e.UniformMaps && active.lattice && len(e.slots) == 4 {
            e.block(%s)
        } else {
            %s
        }""" % (json.dumps(lighting()), include))


def install(sdk):
    device = sdk / "rendering/gpu_device.go"
    code = device.read_text(encoding="utf8")
    code = replace_once(code, "ubo.materialLightMask()", """ubo.materialLightMask()
    if !eligibleSinglePoint(&ubo, profile.RayTracing.Enabled) {
        return fmt.Errorf("unsupported single-point experiment view: grid=%v mask=%v type=%d shadow=%d",
            ubo.ClusterParams[0], ubo.ClusterParams[3], ubo.LightInfos[0].Type, ubo.LightInfos[0].ShadowIndex)
    }""")
    code += """
// This SDK deliberately refuses other profiles before submitting a frame.
func eligibleSinglePoint(ubo *GlobalShaderData, ray bool) bool {
    grid, mask := ubo.ClusterParams[0], ubo.ClusterParams[3]
    if ray || (grid != 0 && grid != 1) { return false }
    if mask == 0 { return true }
    l := &ubo.LightInfos[0]
    return mask == 1 && l.Type == int32(LightTypePoint) && l.ShadowIndex < 0 &&
        (grid == 0 || l.ClusterRange <= 0)
}
"""
    device.write_text(code, encoding="utf8")
    tests = Path(__file__).with_name("testdata") / "single_point_test.go.txt"
    out = device.with_name("single_point_test.go")
    out.write_bytes(tests.read_bytes())
    subprocess.run(["gofmt", "-w", device, out], check=True)
