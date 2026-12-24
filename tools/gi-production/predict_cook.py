"""Private hint table for the display-joint Gallery control."""
from triangles import replace_once

HINTS = """// Select by the two centroid samples on each diagonal. Prefer the pair
// with the largest minimum barycentric margin. Only validated CSR members
// can be returned. Prediction has no authority over actual containment.
func localHints(b []byte, words []uint32, n int) {
    half := func(at int) int { return int(binary.LittleEndian.Uint16(b[at:])) }
    at := func(off int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[off:]))) }
    cells := 24 + 12*half(16)
    csr := cells + 4*half(18)
    indices := csr + 2*(n*n+1)
    for bin := range words {
        first,last := half(csr+2*bin),half(csr+2*bin+2)
        if first==last {continue}
        probe := func(x,y float64) (int,float64) {
            px:=at(0)+(at(4)-at(0))*(float64(bin/n)+x)/float64(n)
            py:=at(8)+(at(12)-at(8))*(float64(bin%n)+y)/float64(n)
            id,best := half(indices+2*first),math.Inf(-1)
            for j:=first; j<last; j++ {
                t := half(indices+2*j)
                f:=cells+4*t
                a,c,d:=24+12*int(b[f]),24+12*int(b[f+1]),24+12*int(b[f+2])
                edge:=func(u,v int) float64 {
                    return (at(v)-at(u))*(py-at(u+4))-(at(v+4)-at(u+4))*(px-at(u))
                }
                u,v,w:=edge(a,c),edge(c,d),edge(d,a)
                if m:=min(u,v,w)/(u+v+w); m>best { id,best=t,m }
            }
            return id,best
        }
        const s = 1./3
        a,ma:=probe(s,s)
        c,mc:=probe(1-s,1-s)
        d,md:=probe(s,1-s)
        e,me:=probe(1-s,s)
        flag:=0
        if min(md,me)>min(ma,mc) { a,c,flag=d,e,1<<18 }
        words[bin]=uint32(1<<19 | flag | c<<9 | a)
    }
}
"""

FAST = """    // The bin and directory are identical to the exhaustive reader.
    // One validated CSR member is tested ahead of the ordered loop.
    uint hint = surfaceGI.words[at - 2u*n - n*n + bin];
    uint tried = 0xffffffffu;
    vec3 saved = vec3(0);
    if (hint != 0u) {
        vec2 f = uv*float(n) - vec2(first);
        bool side = (hint & 262144u) != 0u ? f.x > f.y : f.x+f.y > 1.0;
        tried = (hint >> (side ? 9u : 0u)) & 511u;
        uint tri = surfaceGI.words[cells + tried];
        uvec3 ids = (uvec3(tri) >> uvec3(0,8,16)) & 255u;
        uvec3 v = verts + 3u*ids;
        vec2 a = giPair(v.x), b = giPair(v.y), c = giPair(v.z);
        saved = vec3(giEdge(p,b,c,ids.y,ids.z), giEdge(p,c,a,ids.z,ids.x),
                      giEdge(p,a,b,ids.x,ids.y));
        float area = saved.x+saved.y+saved.z;
        // Reject near ties as well as exact edge hits. They follow the
        // ordinary row order and retain the original snapping behavior.
        if (min(saved.x,min(saved.y,saved.z)) > area*1e-5 && area > 0.0) {
            uvec3 sites = uvec3(surfaceGI.words[v.x+2u], surfaceGI.words[v.y+2u],
                                surfaceGI.words[v.z+2u]) & 65535u;
            ivec3 rgb = ivec3(face.y + 3u*sites);
            vec3 w = saved / area;
            return giVector(rgb.x)*w.x + giVector(rgb.y)*w.y + giVector(rgb.z)*w.z;
        }
    }
"""


def lattice(source):
    text = replace_once(source.decode(), "0x4c4f434c", "0x50524544")
    text = replace_once(text, "x,y,z:=bins[a],bins[c],bins[d]", """
        va,vc,vd:=24+12*int(a),24+12*int(c),24+12*int(d)
        area:=(realAt(vc)-realAt(va))*(realAt(vd+4)-realAt(va+4))-
              (realAt(vd)-realAt(va))*(realAt(vc+4)-realAt(va+4))
        if !(area>0) {return 0}
        x,y,z:=bins[a],bins[c],bins[d]""")
    text = replace_once(text, "samples += 2*int(levels[i])",
                        "samples += (2+int(levels[i]))*int(levels[i])")
    text = replace_once(text, "pos+2*n>samples", "pos+n*n+2*n>samples")
    text = replace_once(text, "span := localChart", "pos+=n*n\n        span := localChart")
    text = replace_once(text, "w[4+i] =", "localHints(b,w[pos-2*n-n*n:pos-2*n],n)\n        w[4+i] =")
    return (text + HINTS).encode()


def shader(source):
    source = replace_once(source, "    uint begin =", FAST + "    uint begin =")
    source = replace_once(source, "uint tri = surfaceGI.words[cells + giHalfWord(csr, n*n+1u+i)];",
                          "uint cell = giHalfWord(csr, n*n+1u+i);\n        uint tri = surfaceGI.words[cells + cell];")
    return replace_once(source, "vec3 w = vec3(giEdge(p,b,c,",
                        "vec3 w = saved;\n        if (cell != tried) w = vec3(giEdge(p,b,c,")


def direct_bin(source):
    """Validate proposed indices against exactly the cuts used by the slow path."""
    begin = "    uvec2 first = uvec2(0), last = uvec2(n);"
    end = "    uint bin = first.x*n + first.y;"
    if source.count(begin) != 1 or source.count(end) != 1 or "uvec2 guess =" in source:
        raise ValueError("Expected one unmodified bin search")
    start = source.index(begin)
    fallback = source[start:source.index(end, start)]
    # Keep both upper reads in the cut table, even on the last bin. Float
    # mix and the FP32 ceiling of a cut need not invert one another.
    fast = """    uvec2 first;
    uvec2 finalBin = uvec2(n - 1u);
    uvec2 guess = min(uvec2(clamp(uv, vec2(0), vec2(1))*float(n)), finalBin);
    uvec2 left = at - 2u*(uvec2(n)-guess);
    uvec2 right = at - 2u*(uvec2(n)-min(guess+1u, finalBin));
    vec2 lowCut = uintBitsToFloat(uvec2(surfaceGI.words[left.x], surfaceGI.words[left.y+1u]));
    vec2 highCut = uintBitsToFloat(uvec2(surfaceGI.words[right.x], surfaceGI.words[right.y+1u]));
    if (all(greaterThanEqual(p, lowCut)) &&
            (guess.x == finalBin.x || p.x < highCut.x) &&
            (guess.y == finalBin.y || p.y < highCut.y)) {
        first = guess;
    } else {
"""
    slow = fallback.replace(begin, "    first = uvec2(0);\n    uvec2 last = uvec2(n);")
    return replace_once(source, fallback, fast + "".join("    " + line for line in slow.splitlines(True)) + "    }\n")
