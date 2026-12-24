"""Generate private compiler and CPU packing for the contact mask test."""
from pathlib import Path
import json

GAME = Path(__file__).resolve().parent


def compiler(source, star=False):
    from triangles import ROOT, replace_once
    shader = ROOT / "src/editor/editor_embedded_content/editor_content/renderer/src/surface_gi.glsl"
    original = shader.read_text(encoding="utf8")
    body = original[original.index("vec3 giInterpolate("):original.index("    if (ij.x + ij.y < n - 1")]
    body = "vec3 giVector(int a);\nuint giMask(uint pos);\n" + replace_once(body, "vec3 giInterpolate(int base,",
                                                    "vec3 giMasked(uint masks, int base,")
    body += """    bool upper = ij.x + ij.y < n - 1 && f.x + f.y > 1.0;
    vec3 c = giVector(upper ? b+3 : a);
    vec3 w = upper ? vec3(f.x+f.y-1.0, 1.0-f.y, 1.0-f.x)
                   : vec3(max(0.0,1.0-f.x-f.y), f);
    if (masks != 0u) {
        uint tri = uint(ij.x*(2*n-ij.x) + 2*ij.y) + (upper ? 1u : 0u);
        uint reject = (giMask(masks+(tri>>3u)) >> ((tri&7u)*4u)) & 7u;
        if (reject != 0u && reject != 7u) {
            vec3 kept = mix(w, vec3(0), notEqual(uvec3(reject) & uvec3(1,2,4), uvec3(0)));
            float sum = kept.x+kept.y+kept.z;
            if (sum > 1e-8) w = kept / sum;
        }
    }
    return c*w.x + u*w.y + v*w.z;
}"""
    if star:
        body = body[:body.index("        uint reject")] + """        uint bits = (giMask(masks+(tri>>2u)) >> ((tri&3u)*8u)) & 63u;
        vec3 d = vec3((uvec3(bits) >> uvec3(0,1,2)) & 1u);
        vec3 e = vec3((uvec3(bits) >> uvec3(3,4,5)) & 1u);
        float s = dot(w,e);
        w *= 1.0 + (e*dot(w,d) - d*s) / max(s,0.25);
""" + body[body.index("    }\n    return c*w.x"):]
    anchor = 'e.write("#include \\"sky_visibility.glsl\\"")'
    source = replace_once(source, anchor, anchor + '''
        e.write("#ifdef KAIJU_SURFACE_LATTICE")
        e.write("uint giMask(uint pos) { return surfaceGI.words[pos]; }")
        e.write("#endif")''')
    source = replace_once(source, "flat FRAG_INOUT uint giFace;", "flat FRAG_INOUT uvec2 giFace;")
    source = replace_once(source, 'e.write("#define giVertexIncident (giFace == 0u ? vec3(0) : giInterpolate(int(giFace >> 8u), giBary, int(giFace & 255u)))")',
                          'e.block(%s)\n            e.write("#define giVertexIncident (giFace.x == 0u ? vec3(0) : giMasked(giFace.y, int(giFace.x >> 8u), giBary, int(giFace.x & 255u)))")' % json.dumps(body))
    source = replace_once(source, "giFace = 0u;", "giFace = uvec2(0);")
    source = replace_once(source, "0x46414345u", "0x53544152u" if star else "0x4d41534bu")
    return replace_once(source, "giFace = surfaceGI.words[4 + face];",
                        "giFace = uvec2(surfaceGI.words[4 + 2*face], surfaceGI.words[5 + 2*face]);")


def lattice(star=False):
    from triangles import replace_once
    data = (GAME / "testdata/triangle_lattice.go.txt").read_text(encoding="utf8")
    data = replace_once(data, '"kaijuengine.com/rendering/gi"', '''"kaijuengine.com/rendering/gi"
    "kaijuengine.com/rendering/gi/incident"''')
    data = replace_once(data, "latticeAtlas()", "latticeAtlas(input []incident.Triangle)")
    data = replace_once(data, "samples := 4 + faces", """masks, err := incident.ContactMasks(input, s.lattice.levels)
    if err != nil { return surfaceAtlas{}, err }
    if len(masks) != faces*22 {
        return surfaceAtlas{}, errors.New("invalid contact mask size")
    }
    // Only allocate mask columns for charts with changed interpolation.
    spans := make([]uint16, faces)
    at := 4 + 2*faces
    samples := at
    for i := range faces {
        n := s.subdivisions(i)
        count := (n*n+7)/8
        for _, x := range masks[22*i:22*i+count] {
            if x != 0 {
                spans[i] = uint16(count)
                samples += count
                break
            }
        }
    }
    if (samples-4-faces)*4 > 65536 {
        return surfaceAtlas{}, errors.New("contact masks exceeded the diagnostic cap")
    }""")
    data = replace_once(data, "0x46414345", "0x4d41534b")
    data = replace_once(data, "w[4+face] = uint32(samples+3*site)<<8 | uint32(n)",
                        """w[4+2*face] = uint32(samples+3*site)<<8 | uint32(n)
            if count := int(spans[face]); count > 0 {
                w[5+2*face] = uint32(at)
                copy(w[at:at+count], masks[22*face:22*face+count])
                at += count
            }""")
    if star:
        for old, new in [("0x4d41534b","0x53544152"), ("incident.ContactMasks","incident.StarMasks"),
                         ("faces*22","faces*43"), ("(n*n+7)/8","(n*n+3)/4")]:
            data = replace_once(data, old, new)
        data = data.replace("22*i","43*i").replace("22*face","43*face")
    return data.encode()


def install(sdk, star=False):
    from triangles import replace_once
    render = sdk / "rendering"
    path = render / "surface_gi_vulkan.go"
    path.write_text(replace_once(path.read_text(encoding="utf8"), "atlas, err = s.latticeAtlas()",
                                 "atlas, err = s.latticeAtlas(faces)"), encoding="utf8")
    for name in ["contact_mask", "contact_mask_test"] + (["contact_star"] if star else []):
        (render / "gi/incident" / (name+".go")).write_bytes((GAME/"testdata"/(name+".go.txt")).read_bytes())
