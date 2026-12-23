"""Dedicated frozen-atlas control for filtered.py. Patches only its disposable SDK.

Select one cooked variant before loading the Gallery. Each trial runs in a fresh
process. The controls have the same material parameters, graph and shadow passes.
Off omits both the GI vertex stream and the atlas binding. Remap retains the
vertex stream only. Lookup and zero use the same shader with different textures.
This is intentionally limited to the rigid Studio Gallery and Vulkan.
"""

from pathlib import Path
import subprocess


def compact_response(src, shade, change):
    """Request relaxed precision for bounded diffuse math only, after lighting."""
    emitter = src / "materials/renderer_glsl.go"
    change(emitter, "uniform sampler2D probeAtlas;", "uniform mediump sampler2D probeAtlas;")
    lighting = shade.with_name("pbr_lighting.glsl")
    change(lighting, "vec3 probeDiffuse;", """mediump vec3 probeDiffuse;
// Same split-sum coefficients as pbrEnvironmentFresnel. Keep the original
// function and reflection paths at their ordinary precision.
mediump vec3 probeFresnel(mediump vec3 f0, mediump float nv, mediump float rough) {
    mediump vec4 r = rough * vec4(-1., -.0275, -.572, .022) + vec4(1., .0425, 1.04, -.04);
    mediump float a = min(r.x*r.x, exp2(-9.28*nv))*r.x + r.y;
    mediump vec2 ab = vec2(-1.04,1.04)*a + r.zw;
    return clamp(f0*ab.x + ab.y, 0., 1.);
}""")
    change(lighting, "vec3 F = pbrEnvironmentFresnel(mix(vec3(.04), albedo, metallic),",
           "mediump vec3 F = probeFresnel(mix(vec3(.04), albedo, metallic),")
    change(shade, "ambient += textureLod(probeAtlas, giVertexIncident.xy, 0.0).rgb * probeDiffuse;",
           """mediump vec3 bounce = textureLod(probeAtlas, giVertexIncident.xy, 0.0).rgb * probeDiffuse;
ambient += bounce;""")


def late_environment(shade, change):
    # Keep the disabled shader identical. The light loop reads no ambient
    # term, it only adds local fill. Accumulate that fill independently to
    # avoid keeping the environment response live across the loop.
    source = shade.read_text(encoding="utf8")
    call = "pbrEnvironment(albedo, N, V, metallic, roughness, occlusion, transmission)"
    start = source.index("vec3 ambient = " + call)
    end = source.index("float localResponse", start)
    original = source[start:end]
    reordered = original.replace(call, "vec3(0.0)") + "ambient += " + call + ";\n"
    change(shade, original, "#ifdef KAIJU_PROBE_LOOKUP\n" + reordered +
           "#else\n" + original + "#endif\n")


def prepare(src, shade, change):
    rendering = src / "rendering"
    variants(rendering, change)
    shaders(src, shade, change)
    descriptors(rendering, change)
    test = rendering / "materialbuild/dedicated_test.go"
    test.write_bytes((Path(__file__).parent / "testdata/dedicated_test.go").read_bytes())
    subprocess.run(["go", "test", "-count=1", "-run", "^TestDedicatedReceiver$", "./rendering/materialbuild"],
                   check=True, cwd=src)


def variants(rendering, change):
    # A single package and executable avoid cross-install timing comparisons.
    # Preserve program names for matching shadow, motion and picking modules.
    program = rendering / "material_program.go"
    change(program, "type MaterialProgram struct {", """type MaterialProgram struct {
    ProbeRemap, ProbeLookup *MaterialModule""")
    change(rendering / "gpu_device.go", "type GPUDevice struct {", """// Set once before any Stage material is loaded.
func (g *GPUDevice) SelectProbeShader(lookup bool) {
    if lookup { g.probeVariant.Store(2) } else { g.probeVariant.Store(1) }
}

type GPUDevice struct {
    probeVariant atomic.Uint32""")
    anchor = "func (d *MaterialData) compileProgram(db assets.Database, device *GPUDevice, copyShader bool) (*Material, error) {"
    change(program, anchor, anchor + """
    if mode := device.probeVariant.Load(); mode != 0 && d.Program.ProbeRemap != nil {
        selected, payload := *d, *d.Program
        module := payload.ProbeRemap
        if mode == 2 { module = payload.ProbeLookup }
        if module == nil { return nil, fmt.Errorf("missing probe module") }
        payload.Surface = *module
        selected.Program = &payload
        d = &selected
    }""")
    change(rendering / "materialbuild/build.go", "data.Program = payload", """if opt.PBR && opt.Blend == "opaque" && !opt.Skinned && opt.Diagnostic == nil {
        for mode, destination := range []**rendering.MaterialModule{&payload.ProbeRemap, &payload.ProbeLookup} {
            probe := target
            probe.Picking = false
            probe.ProbeVariant = mode+1
            module, err := compile(ctx, program, probe, payload.Surface.Shader, opt.IncludeDir)
            if err != nil {return empty, err}
            *destination = &module
        }
    }
    data.Program = payload""")


def shaders(src, shade, change):
    emitter = src / "materials/renderer_glsl.go"
    change(emitter, "type RendererGLSL struct {", """type RendererGLSL struct {
    ProbeVariant int""")
    change(emitter, "lattice: b.PBR &&", "lattice: b.ProbeVariant != 0 && b.PBR &&")
    change(emitter, 'e.write("#define KAIJU_SURFACE_LATTICE")', '''if e.ProbeVariant == 2 {
                e.write("#define KAIJU_PROBE_LOOKUP")
                e.write("layout(set=0, binding=13) uniform sampler2D probeAtlas;")
            }''')
    # Unused declarations can still change compiler IDs. Omit the obsolete
    # spatial lookup so the off shader can match pre-P1 SPIR-V byte for byte.
    change(shade.with_name("sky_visibility.glsl"), '#include "surface_gi.glsl"', '')
    code = shade.read_text(encoding="utf8")
    start = code.index("#if !defined(OIT)")
    end = code.index("vec3 color =", start)
    change(shade, code[start:end], """#ifdef KAIJU_PROBE_LOOKUP
ambient += textureLod(probeAtlas, giVertexIncident.xy, 0.0).rgb * probeDiffuse;
#endif
""")
    lighting = shade.with_name("pbr_lighting.glsl")
    change(lighting, "vec3 pbrEnvironment(vec3 albedo", """#ifdef KAIJU_PROBE_LOOKUP
vec3 probeDiffuse;
#endif
vec3 pbrEnvironment(vec3 albedo""")
    change(lighting, "if (sceneSky.w <= 0.0) return vec3(PBR_DEFAULT_AMBIENT_STRENGTH) * albedo * occlusion;",
           """if (sceneSky.w <= 0.0) {
#ifdef KAIJU_PROBE_LOOKUP
        vec3 F = pbrEnvironmentFresnel(mix(vec3(.04), albedo, metallic),
            clamp(dot(normal, viewDirection), 0.0, 1.0), roughness);
        probeDiffuse = (1.0 - F) * (1.0 - metallic) * albedo;
#endif
        return vec3(PBR_DEFAULT_AMBIENT_STRENGTH) * albedo * occlusion;
    }""")
    change(lighting, "return (diffuse * irradiance + specular * reflected) * occlusion;",
           """#ifdef KAIJU_PROBE_LOOKUP
    probeDiffuse = diffuse;
#endif
    return (diffuse * irradiance + specular * reflected) * occlusion;""")


def descriptors(rendering, change):
    # The fragment shader does not need a storage descriptor. Use the vertex
    # binding to identify a receiver and a separate texture for the lookup.
    change(rendering / "surface_gi.go", "if !mat.shaderInfo.surfaceGI {", "if !mat.shaderInfo.surfaceGIVertex {")
    change(rendering / "shader_validation.go", 'if l.Binding == 1 && (l.Image.Dim == "2D" || l.Image.Dim == "Cube") {',
           """if stage == "Fragment" && l.Binding == 13 && l.Image.Dim == "2D" && l.Count == 1 {
                return nil
            }
            if l.Binding == 1 && (l.Image.Dim == "2D" || l.Image.Dim == "Cube") {""")
    draw = rendering / "gpu_device_drawing_vulkan.go"
    change(draw, "sd.surfaceGI && u != nil && u.surface", "sd.surfaceGIVertex && u != nil && u.surface")
    change(draw, "s.data.surfaceGI && s.data.surfaceGIVertex", "s.data.surfaceGIVertex")
    change(draw, "signature := descriptorSignatureForDrawGroup(material, group, state, frame,",
           """var probe *Texture
        if sd.surfaceGIVertex && sd.DescriptorCount(13, vulkan_const.DescriptorTypeCombinedImageSampler) != 0 {
            probe = view.Options.surfaceGI.ProbeMap
            if view.Options.surfaceGI.ProbeMode != 2 { panic("missing dedicated lookup settings") }
            if !textureDescriptorReady(probe) { panic("missing dedicated lookup texture") }
            if state.lattice == nil { panic("missing probe mapping") }
            addTextureIdToDescriptorSignature(&seed, &probe.TextureId)
        }
        signature := descriptorSignatureForDrawGroup(material, group, state, frame,""")
    change(draw, "ds := vk.DescriptorSet(set.Handle)\n\t\tif sd.surfaceGI", """ds := vk.DescriptorSet(set.Handle)
        if probe != nil {
            batch.addImages(ds, 13, vulkan_const.DescriptorTypeCombinedImageSampler, 1)[0] =
                imageInfoVk(vk.ImageView(probe.View.Handle),vk.Sampler(probe.Sampler.Handle))
        }
        if sd.surfaceGI""")
