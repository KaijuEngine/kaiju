"""Isolated Gallery cook for the original-triangle FP32 receiver comparison."""
import argparse
import json
from pathlib import Path
import subprocess

import author

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]


def replace_once(source, old, new):
    if source.count(old) != 1:
        raise ValueError(f"unexpected compiler source for {old}")
    return source.replace(old, new)


def face_only(source):
    # The private face-table SDK cannot publish a spatial grid. Restrict
    # specialization to the alternate whose mask is pushed on every draw.
    shader = ROOT / "src/editor/editor_embedded_content/editor_content/renderer/src/pbr_shade.glsl"
    shade = shader.read_text(encoding="utf8")
    shade = replace_once(shade, "if (drawLattice || surfaceGI.words.length() > 4)", "if (drawLattice)")
    shade = replace_once(shade, "if (drawLattice || surfaceGI.words[2] == 0u)", "if (drawLattice)")
    shade = replace_once(shade, "drawLattice ? (flatMaps.mask & 32u) != 0u : surfaceGI.words[0] == 3u",
                         "(flatMaps.mask & 32u) != 0u")
    return replace_once(source, "e.block(meshLighting)", '''if e.UniformMaps {
            e.block(strings.Replace(meshLighting, `#include "pbr_shade.glsl"`, %s, 1))
        } else {
            e.block(meshLighting)
        }''' % json.dumps(shade))


def select_taps(source):
    # Keep the public interpolation helper available to the spatial fallback.
    # The private shader selects an address inside the owning triangle first,
    # so even divergent fragment quads use one set of three loads.
    shader = ROOT / "src/editor/editor_embedded_content/editor_content/renderer/src/surface_gi.glsl"
    original = shader.read_text(encoding="utf8")
    body = original[original.index("vec3 giInterpolate("):original.index("    vec3 u = giVector(b);")]
    # The varyings precede the lighting include which defines giVector.
    body = "vec3 giVector(int a);\n" + replace_once(body, "vec3 giInterpolate(", "vec3 giSelectedTaps(")
    body += """    bool upper = ij.x + ij.y < n - 1 && f.x + f.y > 1.0;
    int third = upper ? b + 3 : a;
    float w = upper ? f.x + f.y - 1.0 : max(0.0, 1.0 - f.x - f.y);
    vec2 uv = upper ? vec2(1.0 - f.y, 1.0 - f.x) : f;
    return giVector(third) * w + giVector(b) * uv.x + giVector(a + 3) * uv.y;
}"""
    source = replace_once(source, 'e.write("#define giVertexIncident (giFace',
                          'e.block(%s)\n            e.write("#define giVertexIncident (giFace' % json.dumps(body))
    return replace_once(source, "giInterpolate(int(giFace", "giSelectedTaps(int(giFace")


def compiler(source, normal):
    if normal:
        # Attribute the winning geometric face independently of the GI term.
        return replace_once(source, 'e.write("    outColor = vec4(materialValue.rgb, 1.0);")',
                            '''if e.PBR {
            e.write("    outColor = vec4(worldNormal * 0.5 + 0.5, 1.0);")
        } else {
            e.write("    outColor = vec4(materialValue.rgb, 1.0);")
        }''')
    source = replace_once(source, 'e.write("layout(location = %d) FRAG_INOUT vec3 giVertexIncident;", location)',
                          '''e.write("layout(location = %d) FRAG_INOUT vec2 giBary;", location)
        location++
        e.write("layout(location = %d) flat FRAG_INOUT uint giFace;", location)
        if !vertex {
            e.write("#define giVertexIncident (giFace == 0u ? vec3(0) : giInterpolate(int(giFace >> 8u), giBary, int(giFace & 255u)))")
        }''')
    return replace_once(source, 'e.write("    giVertexIncident = giVertexLookup();")',
                        '''e.block(`    giFace = 0u;
    giBary = vec2(0);
    if (surfaceGI.words.length() > 4 && surfaceGI.words[3] == 0x46414345u) {
        int face = gl_VertexIndex / 3;
        int corner = gl_VertexIndex - face * 3;
        giFace = surfaceGI.words[4 + face];
        giBary = vec2(corner == 1 ? 1.0 : 0.0, corner == 2 ? 1.0 : 0.0);
    }`)''')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    variants = parser.add_mutually_exclusive_group()
    variants.add_argument("--normal", action="store_true", help="Only identify faces on the control geometry")
    variants.add_argument("--face-only", action="store_true", help="Omit spatial fallback in the private mask variant")
    variants.add_argument("--single-point", action="store_true", help="Restrict the private uniform shader to one point light")
    variants.add_argument("--select-taps", action="store_true", help="Select addresses before the three FP32 loads")
    variants.add_argument("--local", action="store_true", help="Private constrained charts and bounded Gallery field")
    variants.add_argument("--vector", action="store_true", help="Load aligned FP32 RGB taps from uvec4 records")
    variants.add_argument("--star", action="store_true", help="Use continuous shared vertex rules")
    variants.add_argument("--contacts", action="store_true", help="Use closed-solid interpolation masks")
    parser.add_argument("--joint", action="store_true", help="Conform shared boundary sites at publication")
    parser.add_argument("--display-joint", action="store_true", help="Split the display chart only")
    parser.add_argument("--predict", action="store_true", help="Try a certified bin member before the full search")
    parser.add_argument("--direct-bin", action="store_true", help="Validate the projected UV bin before binary search")
    parser.add_argument("--finite", action="store_true", help="Bound origins by finite edges in the flipped mesh")
    parser.add_argument("--flip", action="store_true", help="Use constrained Delaunay connectivity with --snap")
    parser.add_argument("--snap", action="store_true", help="Correct near-wall strips in the local receiver")
    parser.add_argument("--joined", action="store_true")
    args = parser.parse_args()
    if args.direct_bin and not args.predict:
        parser.error("Use --direct-bin with --predict")
    if args.predict and not args.display_joint:
        parser.error("Use --predict with --display-joint")
    if (args.joint or args.display_joint) and not args.finite or args.joint and args.display_joint:
        parser.error("Use only one of --joint and --display-joint, with --finite")
    if args.finite and not args.flip:
        parser.error("Use --finite with --flip")
    if args.flip and not args.snap:
        parser.error("Use --flip with --snap")
    if args.snap and not args.local:
        parser.error("Use --snap with --local")
    if args.local and args.joined:
        parser.error("Local charts require the unjoined Gallery geometry")
    out = args.out.resolve()
    out.mkdir(parents=True, exist_ok=False)
    fmt = ROOT / "src/materials/renderer_glsl.go"
    edited = out / "renderer_glsl.go"
    emitted = compiler(fmt.read_text(encoding="utf8"), args.normal)
    if args.single_point:
        import single_point
        emitted = single_point.compiler(emitted)
    if args.contacts or args.star:
        import contact_cook
        emitted = contact_cook.compiler(emitted, args.star)
    if args.local:
        import sys
        import local_cook
        import local_incident
        sys.path.insert(0, str(HERE/"verify/comparison/unity"))
        import localfield
        localfield.assets(out/"assets", snap=args.snap, flip=args.flip, finite=args.finite, joint=args.joint,
                          display_joint=args.display_joint)
        emitted = local_cook.compiler(emitted, snap=args.snap, predict=args.predict, direct_bin=args.direct_bin)
    if args.select_taps:
        emitted = select_taps(emitted)
    replacements = {str(fmt): str(edited)}
    if args.vector:
        import vector_cook
        emitted = vector_cook.compiler(emitted)
        vector_cook.overlay(out, replacements)
    edited.write_text(face_only(emitted) if args.face_only else emitted, encoding="utf8")
    subprocess.run(["gofmt", "-w", edited], check=True)
    overlay = out / "compiler.json"
    overlay.write_text(json.dumps(dict(Replace=replacements)), encoding="utf8")
    editor = ROOT / ("kaiju-" + out.name + ".exe")
    if editor.exists():
        raise FileExistsError(editor)
    tags = "-tags=debug,editor,filedrop,rawsrc,uniformmaps"
    subprocess.run(["go", "build", "-overlay", overlay, tags, "-o", editor, "./"], cwd=ROOT / "src", check=True)
    project = out / "gallery"
    author.author(editor, project, door=True, joined=args.joined)
    # Confine both halves of the experiment to the freshly created SDK.
    sdk = project / "kaiju"
    if args.single_point:
        single_point.install(sdk)
    (sdk / "materials/renderer_glsl.go").write_bytes(edited.read_bytes())
    if not args.normal:
        implementation = (HERE / "testdata/triangle_lattice.go.txt").read_bytes()
        if args.contacts or args.star:
            implementation = contact_cook.lattice(args.star)
            contact_cook.install(sdk, args.star)
        if args.vector:
            implementation = vector_cook.install(out, sdk, implementation)
        if args.local:
            local_incident.install(sdk, out/"assets", joint=args.joint, display_joint=args.display_joint)
            implementation = local_cook.lattice()
            if args.predict:
                import predict_cook
                implementation = predict_cook.lattice(implementation)
            local_cook.install(sdk)
        lattice = sdk / "rendering/surface_gi_lattice.go"
        lattice.write_bytes(implementation)
        if args.contacts or args.star or args.local:
            subprocess.run(["gofmt", "-w", lattice, sdk / "rendering/surface_gi_vulkan.go"], check=True)
    subprocess.run([editor, "validate", "--project", project], cwd=ROOT, check=True)
    subprocess.run(["go", "run", "-overlay", overlay, tags, HERE / "android/archive.go", project,
                    "surfacegi", "uniformmaps"], cwd=ROOT / "src", check=True)


if __name__ == "__main__":
    main()
