"""Studio and storage overlay for the two verified local Gallery layouts."""
import json
from pathlib import Path

from triangles import replace_once

HERE = Path(__file__).resolve().parent

# Both source triangles interpolate the same normalized chart coordinates
# along their diagonal. The untouched faces keep R8's exact barycentrics.
VERTEX = """    giFace = uvec2(0);
    giBary = vec2(0);
    if (surfaceGI.words.length() > 4 && surfaceGI.words[3] == 0x4c4f434cu) {
        uint face = uint(gl_VertexIndex) / 3u;
        uint corner = uint(gl_VertexIndex) - face * 3u;
        uint header = surfaceGI.words[1];
        if (face < (header & 65535u)) {
            giFace = uvec2(surfaceGI.words[4u + face], header >> 16u);
            giBary = vec2(corner == 1u ? 1.0 : 0.0, corner == 2u ? 1.0 : 0.0);
            if ((giFace.x & 128u) != 0u) {
                if ((face & 1u) == 0u) giBary.x += giBary.y;
                else giBary.y += giBary.x;
                if ((face & 2u) == 0u) giBary.x = 1.0 - giBary.x;
            }
        }
    }"""


FRAGMENT = """#ifdef KAIJU_SURFACE_LATTICE
uint giHalfWord(uint base, uint index) {
    return (surfaceGI.words[base + (index >> 1u)] >> ((index & 1u)*16u)) & 65535u;
}
vec2 giPair(uint at) {
    return uintBitsToFloat(uvec2(surfaceGI.words[at], surfaceGI.words[at+1u]));
}
// Integer IDs fix a single arithmetic order for both users of an edge.
float giEdge(vec2 p, vec2 a, vec2 b, uint i, uint j) {
    precise vec2 u = i < j ? a : b;
    precise vec2 d = (i < j ? b : a) - u;
    precise vec2 q = p - u;
    precise float v = d.x*q.y - d.y*q.x;
    return i < j ? v : -v;
}
vec3 giLocal(uvec2 face, vec2 uv) {
    if (face.x == 0u) return vec3(0);
    uint at = face.x >> 8u;
    uint n = face.x & 127u;
    if ((face.x & 128u) == 0u) return giInterpolate(int(at), uv, int(n));
    vec2 x = giPair(at), y = giPair(at+2u);
    vec2 lo = vec2(x.x, y.x), hi = vec2(x.y, y.y);
    precise vec2 p = clamp(mix(lo, hi, clamp(uv, vec2(0), vec2(1))), lo, hi);
    // The CPU verifies each inclusive lower bound against the CSR bins.
    // Binary search both axes independently in at most four iterations.
    uvec2 first = uvec2(0), last = uvec2(n);
    for (int k = 0; k < 4 && any(greaterThan(last-first, uvec2(1))); ++k) {
        uvec2 mid = (first + last) >> 1u;
        uvec2 cut = at - 2u*(uvec2(n)-mid);
        vec2 edge = uintBitsToFloat(uvec2(surfaceGI.words[cut.x], surfaceGI.words[cut.y+1u]));
        bvec2 take = greaterThanEqual(p, edge);
        first = mix(first, mid, take);
        last = mix(mid, last, take);
    }
    uint bin = first.x*n + first.y;
    uint dims = surfaceGI.words[at+4u];
    uint verts = at+6u;
    uint cells = verts + 3u*(dims & 65535u);
    uint csr = cells + (dims >> 16u);
    uint begin = giHalfWord(csr, bin);
    uint end = min(giHalfWord(csr, bin+1u), begin+19u);
    for (uint i = begin; i < end; ++i) {
        uint tri = surfaceGI.words[cells + giHalfWord(csr, n*n+1u+i)];
        uvec3 ids = (uvec3(tri) >> uvec3(0,8,16)) & 255u;
        uvec3 v = verts + 3u*ids;
        vec2 a = giPair(v.x), b = giPair(v.y), c = giPair(v.z);
        vec3 w = vec3(giEdge(p,b,c,ids.y,ids.z), giEdge(p,c,a,ids.z,ids.x),
                      giEdge(p,a,b,ids.x,ids.y));
        float area = w.x+w.y+w.z;
        if (min(w.x,min(w.y,w.z)) >= 0.0 && area > 0.0) {
            uvec3 sites = uvec3(surfaceGI.words[v.x+2u], surfaceGI.words[v.y+2u],
                                surfaceGI.words[v.z+2u]) & 65535u;
            ivec3 rgb = ivec3(face.y + 3u*sites);
            w /= area;
            return giVector(rgb.x)*w.x + giVector(rgb.y)*w.y + giVector(rgb.z)*w.z;
        }
    }
    // A solid footprint has no local triangles. Its dormant or reassigned
    // slots must never enter interpolation by falling back to the old grid.
    return vec3(0);
}
#endif"""


def snap_fragment():
    # Keep the unmodified first trial above. A true containing cell always
    # wins. Retain only the nearest segment projection during that same
    # traversal, without fetching its lighting until a miss is confirmed.
    helper = """void giNearest(vec2 p, vec2 a, vec2 b, uvec3 v,
               inout float best, inout uvec3 edge, inout vec2 weights) {
    precise vec2 d = b-a;
    precise float len2 = dot(d,d);
    if (!(len2 > 0.0)) return;
    precise vec2 q = p-a;
    precise float t = clamp(dot(q,d)/len2, 0.0, 1.0);
    precise vec2 delta = q-t*d;
    precise float dist2 = dot(delta,delta);
    if (dist2 < best && dist2 <= 1e-8) {
        best = dist2;
        edge = v;
        weights = vec2(1.0-t,t);
    }
}
"""
    source = replace_once(FRAGMENT, "vec3 giLocal(", helper+"vec3 giLocal(")
    source = replace_once(source, "    for (uint i = begin;", """    float best = 1.0;
    uvec3 nearEdge = uvec3(0);
    vec2 nearWeights = vec2(0);
    for (uint i = begin;""")
    start = source.index("    }\n    // A solid footprint")
    return source[:start]+"""        vec2 lower = min(a,min(b,c)), upper = max(a,max(b,c));
        if (all(lessThanEqual(max(lower-p,p-upper), vec2(0.0001)))) {
            giNearest(p,a,b,v,best,nearEdge,nearWeights);
            giNearest(p,b,c,v.yzx,best,nearEdge,nearWeights);
            giNearest(p,c,a,v.zxy,best,nearEdge,nearWeights);
        }
    }
    if (best <= 1e-8) {
        uvec2 slots = uvec2(surfaceGI.words[nearEdge.x+2u], surfaceGI.words[nearEdge.y+2u]) & 65535u;
        ivec2 rgb = ivec2(face.y + 3u*slots);
        return giVector(rgb.x)*nearWeights.x + giVector(rgb.y)*nearWeights.y;
    }
    return vec3(0);
}
#endif"""


def compiler(emitted, snap=False, predict=False, direct_bin=False):
    if direct_bin and not predict:
        raise ValueError("Direct bin validation requires the prediction table")
    anchor = 'e.write("#include \\"sky_visibility.glsl\\"")'
    shader = snap_fragment() if snap else FRAGMENT
    vertex = VERTEX
    if predict:
        import predict_cook
        shader = predict_cook.shader(shader)
        if direct_bin:
            shader = predict_cook.direct_bin(shader)
        vertex = replace_once(vertex, "0x4c4f434c", "0x50524544")
    emitted = replace_once(emitted, anchor, anchor+'\n        e.block('+json.dumps(shader)+')')
    emitted = replace_once(emitted, "flat FRAG_INOUT uint giFace;", "flat FRAG_INOUT uvec2 giFace;")
    emitted = replace_once(emitted,
        "#define giVertexIncident (giFace == 0u ? vec3(0) : giInterpolate(int(giFace >> 8u), giBary, int(giFace & 255u)))",
        "#define giVertexIncident giLocal(giFace, giBary)")
    start = emitted.index("    giFace = 0u;")
    return replace_once(emitted, emitted[start:emitted.index(chr(96), start)], vertex)


PACK = """
// The supplied table already has a geometry and ordering witness. Check
// the opaque byte ranges, slot IDs, bin coverage and candidate bound here
// before exposing any word to the shader. All lengths are bounded to 64 KiB.
func localWords(input []incident.Triangle, levels []uint8, sites int) ([]uint32, int, error) {
    bad := errors.New("invalid local chart table")
    faces := len(levels)
    if len(input) != faces || faces%2 != 0 || sites > 6241 { return nil,0,bad }
    table, err := incident.LocalTable(input, levels)
    if err != nil { return nil,0,err }
    dir := 4*(faces/2)
    if len(table) < dir || len(table) > 65536 || len(table)%4 != 0 { return nil,0,bad }
    // Replace the pair directory with addresses in the existing R8 face
    // words. For each chart prepend n pairs of inclusive FP32 bin bounds.
    base := 4+faces
    samples := base+(len(table)-dir)/4
    offset := func(i int) int { return int(binary.LittleEndian.Uint32(table[2*i:])) }
    for i:=0; i<faces; i+=2 {
        if levels[i] != levels[i+1] || levels[i] > 13 { return nil,0,bad }
        if offset(i)!=0 { samples += 2*int(levels[i]) }
    }
    if (samples-base)*4 > 65536 || samples>65535 { return nil,0,bad }
    w := make([]uint32, samples+3*sites)
    w[1] = uint32(samples)<<16 | uint32(faces)
    cursor, pos := dir, base
    for i:=0; i<faces; i+=2 {
        start := offset(i)
        if start==0 {continue}
        n:=int(levels[i])
        if start!=cursor || start+24>len(table) || pos+2*n>samples { return nil,0,bad }
        b := table[start:]
        span := localChart(b, w[pos:pos+2*n], n, sites)
        pos+=2*n
        if span==0 || pos+span/4>samples { return nil,0,bad }
        w[4+i] = uint32(pos)<<8 | 128 | uint32(n)
        w[5+i] = w[4+i]
        for j:=0; j<span; j+=4 {
            w[pos] = binary.LittleEndian.Uint32(b[j:])
            pos++
        }
        cursor+=span
    }
    if cursor!=len(table) || pos!=samples { return nil,0,bad }
    return w,samples,nil
}

func localChart(b []byte, cuts []uint32, n, sites int) int {
    half := func(at int) int { return int(binary.LittleEndian.Uint16(b[at:])) }
    realAt := func(at int) float64 {
        return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[at:])))
    }
    vertices, count, refs := half(16),half(18),half(22)
    if half(20)!=n || vertices<3 || vertices>256 || count<1 || count>512 { return 0 }
    triangles := 24+12*vertices
    csr := triangles+4*count
    indices := csr+2*(n*n+1)
    size := (indices+2*refs+3)&^3
    if size>len(b) || half(csr)!=0 || half(indices-2)!=refs { return 0 }
    var bins [256][2]uint8
    for axis:=range 2 {
        lo,hi:=realAt(8*axis),realAt(8*axis+4)
        if !(lo<hi) || math.IsInf(lo,0) || math.IsInf(hi,0) { return 0 }
        // A rounded multiply and divide in the fragment stage can move a
        // vertex into the next bin. Use ordered comparisons instead.
        prev := math.Inf(-1)
        for i:=range n {
            bound:=lo+(hi-lo)*float64(i)/float64(n)
            cut:=float32(bound)
            if float64(cut)<bound { cut=math.Nextafter32(cut,math.MaxFloat32) }
            if !(float64(cut)>prev) || float64(cut)>hi {return 0}
            cuts[2*i+axis]=math.Float32bits(cut)
            prev=float64(cut)
        }
        for i:=range vertices {
            x:=realAt(24+12*i+4*axis)
            if !(x>=lo && x<=hi) || half(24+12*i+8)>=sites { return 0 }
            k:=min(n-1,int((x-lo)*float64(n)/(hi-lo)))
            if x<float64(math.Float32frombits(cuts[2*k+axis])) ||
                k+1<n && x>=float64(math.Float32frombits(cuts[2*(k+1)+axis])) {return 0}
            bins[i][axis]=uint8(k)
        }
    }
    // Distinct references in the correct bounding boxes, with total count
    // equal to all box areas, imply no candidate hole on a shared edge.
    var boxes [512][4]uint8
    total:=0
    for i:=range count {
        t:=b[triangles+4*i:]
        a,c,d:=t[0],t[1],t[2]
        if int(max(a,c,d))>=vertices || a==c || c==d || d==a {return 0}
        x,y,z:=bins[a],bins[c],bins[d]
        r:=[4]uint8{min(x[0],y[0],z[0]),max(x[0],y[0],z[0]),min(x[1],y[1],z[1]),max(x[1],y[1],z[1])}
        boxes[i]=r
        total+=int(r[1]-r[0]+1)*int(r[3]-r[2]+1)
    }
    if total!=refs { return 0 }
    for i:=range n*n {
        first,last:=half(csr+2*i),half(csr+2*i+2)
        if last<first || last>refs || last-first>19 {return 0}
        prior:=-1
        for j:=first; j<last; j++ {
            t:=half(indices+2*j)
            if t<=prior || t>=count {return 0}
            prior=t
            r:=boxes[t]
            x,y:=uint8(i/n),uint8(i%n)
            if x<r[0] || x>r[1] || y<r[2] || y>r[3] {return 0}
        }
    }
    return size
}
"""


def lattice():
    data = (HERE / "testdata/triangle_lattice.go.txt").read_text(encoding="utf8")
    data = replace_once(data, '"errors"', '"errors"\n\t"encoding/binary"\n\t"math"\n\t"kaijuengine.com/rendering/gi/incident"')
    data = replace_once(data, "latticeAtlas()", "latticeAtlas(input []incident.Triangle)")
    start, end = data.index("// Each address"), data.index("w[0] =")
    data = replace_once(data, data[start:end], """w, samples, err := localWords(input, s.lattice.levels, sites)
    if err != nil {return surfaceAtlas{}, err}
    """)
    data = replace_once(data, "0x46414345", "0x4c4f434c")
    data = replace_once(data, "black        bool", "black, local bool")
    data = replace_once(data, "begin, start := site, face", "begin, start := site, face\n        local := false")
    line = "w[4+face] = uint32(samples+3*site)<<8 | uint32(n)"
    data = replace_once(data, line, "if w[4+face] == 0 { "+line+" } else { local = true }")
    data = replace_once(data, "face: start,", "face: start, local: local,")
    data = replace_once(data, "for _, d := range s.lattice.draws {", """// Some charts borrow dormant transport slots from other objects.
    // Their contiguous range alone cannot prove that this draw is dark.
    dark:=blackSites(values)
    for _, d := range s.lattice.draws {""")
    data = replace_once(data, "&& blackSites(values[d.begin:d.end])",
                        "&& (dark || !d.local && blackSites(values[d.begin:d.end]))")
    return (data+PACK).encode()


def install(sdk):
    path = sdk / "rendering/surface_gi_vulkan.go"
    path.write_text(replace_once(path.read_text(encoding="utf8"), "atlas, err = s.latticeAtlas()",
                                 "atlas, err = s.latticeAtlas(faces)"), encoding="utf8")


def check_wall(lm):
    """Both sides of paired 1 mm dividers occupy the same lookup bin."""
    import struct
    F, np, require = lm.F, lm.np, lm.require
    unit = F(0), F(1)
    walls = [((F(i-5, 10000), F(i+5, 10000)), unit) for i in (2000, 8000)]
    snap = snap_fragment()
    require(snap.count("for (uint i = begin;") == 1 and "begin+19u" in snap, "missing traversal bound")
    accepted = rejected = 0
    for n in (4, 8):
        m = lm.Mesh((unit, unit, walls), n, medial=True)
        require(m.worst <= 19, "wall mesh over budget")
        b = m.table
        nv, nt, _, refs = struct.unpack_from("<4H", b, 16)
        p = np.frombuffer(b, "<f", count=3*nv, offset=24).reshape(nv, 3)[:, :2]
        cells = np.frombuffer(b, "B", count=4*nt, offset=24+12*nv).reshape(nt, 4)[:, :3]
        csr = np.frombuffer(b, "<u2", offset=24+12*nv+4*nt, count=n*n+1+refs)
        for (lo, hi), _ in m.domain[2]:
            for edge, direction in ((lo, 1), (hi, -1)):
                for depth in (5, 99, 101, 499):
                    for k in range(1, 64):
                        q = np.array([float(edge)+direction*depth*1e-6, k/64], dtype="f")
                        require(m.locate(q) is None, "expected a raster miss")
                        i, j = (n*q).astype(int)
                        bin_id = i*n+j
                        start, end = csr[bin_id:bin_id+2]+n*n+1
                        tri = p[cells[csr[start:end]]]
                        a = tri.reshape(-1, 2)
                        z = np.roll(tri, -1, axis=1).reshape(-1, 2)
                        d, r = z-a, q-a
                        t = np.clip((d*r).sum(axis=1)/(d*d).sum(axis=1), 0, 1)
                        dist2 = ((r-t[:, None]*d)**2).sum(axis=1)
                        h = dist2.argmin()
                        require((dist2[h] <= np.float32(1e-8)) == (depth < 100), "snap radius")
                        if depth < 100:
                            # The two nonnegative coefficients must use only
                            # the facing edge and reproduce the original y.
                            require((t[h] == 1 or a[h, 0] == np.float32(float(edge))) and
                                    (t[h] == 0 or z[h, 0] == np.float32(float(edge))) and
                                    abs(a[h, 1]+t[h]*d[h, 1]-q[1]) < 1e-6, "cross-wall support")
                            accepted += 1
                        else:
                            rejected += 1
    print("1 mm walls", accepted, "near-side projections", rejected, "refused", "zero crossings")


def check():
    """Replay FP32 chart lookup at vertices, centroids and both copies of each edge."""
    import struct
    import sys
    import zipfile
    sys.path.insert(0, str(HERE / "verify/comparison/unity"))
    import localmesh as lm
    from localmesh import np, require, w

    check_wall(lm)
    with zipfile.ZipFile(w.P1/"resume-contacts.zip") as z:
        fields = {r["Key"]: r for r in map(json.loads, z.read("fields.jsonl").splitlines())}
    with zipfile.ZipFile(w.INPUT) as z:
        scene = json.loads(z.read("Gallery.json"))
    # contacts.taps inverse at all four barycentric cases. Each pair
    # must agree at corners zero and two/one of the shared diagonal.
    for positive in (False, True):
        corners = []
        for second in (False, True):
            uv = np.array([[0, 0], [1, 0], [0, 1]])
            uv[:, int(second)] += uv[:, 1-int(second)]
            if not positive:
                uv[:, 0] = 1-uv[:, 0]
            corners.append(uv.tolist())
        require(corners[0][::2] == corners[1][:2], "different source diagonals")
    for opened, key, digest in (
        (False, 1010, "72dae9b1362579f1785bbe810aecc5dd202aee8f0e8131611ca5d21574f3f72e"),
        (True, 1041, "993a29fe39c53cfa6bd8fdd7dbc7fec486f37b98ad5cd4c6d364e8a4d153823d"),
    ):
        meshes = lm.charts(scene, fields[key], opened, True, medial=True)
        table = lm.directory(meshes)
        extra = len(table)-552+sum(8*m.n for m in meshes.values())
        require(w.digest(table) == digest and extra <= 65536, "unexpected packed chart data")
        samples = 0
        worst = 0.
        for m in meshes.values():
            b = m.table
            x0, x1, y0, y1, nv, nt, n, refs = struct.unpack_from("<4f4H", b)
            require(1 <= n <= 13 and m.worst <= 19, "excess lookup work")
            lo, hi = np.array([x0, y0]), np.array([x1, y1])
            exact = lo+(hi-lo)*np.arange(n)[:, None]/n
            cuts = exact.astype("f")
            cuts = np.where(cuts < exact, np.nextafter(cuts, np.float32(np.inf)), cuts)
            p = np.frombuffer(b, "<f", count=3*nv, offset=24).reshape(nv, 3)[:, :2]
            expected = np.minimum(n-1, ((p-lo)*n/(hi-lo)).astype(int))
            require(np.all(expected == (p[:, None] >= cuts).sum(axis=1)-1), "bin boundary moved")
            start = 24+12*nv
            t = np.frombuffer(b, "B", count=4*nt, offset=start).reshape(nt, 4)[:, :3]
            csr = np.frombuffer(b, "<u2", offset=start+4*nt, count=n*n+1+refs)
            z = p[t]
            q = np.concatenate((p, z.mean(axis=1), ((z+np.roll(z, 1, axis=1))/2).reshape(-1, 2)))
            lower = np.zeros_like(q, dtype=int)
            upper = np.full_like(lower, n)
            for _ in range(4):
                mid = (lower+upper)//2
                take = q >= cuts[mid, np.arange(2)]
                lower, upper = np.where(take, mid, lower), np.where(take, upper, mid)
            require(np.all(upper-lower == 1), "unfinished bin search")
            k = lower[:, 0]*n + lower[:, 1]
            candidates = np.arange(19)+csr[k, None]
            ok = candidates < csr[k+1, None]
            ids = t[csr[n*n+1+np.where(ok, candidates, 0)]]
            a, c = np.roll(ids, -1, axis=-1), np.roll(ids, 1, axis=-1)
            u = p[np.minimum(a, c)]
            d = p[np.maximum(a, c)]-u
            delta = q[:, None, None, :]-u
            e = d[..., 0]*delta[..., 1] - d[..., 1]*delta[..., 0]
            e = np.where(a < c, e, -e)
            area = e.sum(axis=-1)
            inside = (e.min(axis=-1) >= 0) & (area > 0) & ok
            require(inside.any(axis=1).all(), f"uncovered chart point in {m.name}")
            # Check all accepting candidates, including both sides of ties.
            weights = e[inside] / area[inside, None]
            point = (p[ids[inside]] * weights[..., None]).sum(axis=1)
            worst = max(worst, float((abs(point-q[np.nonzero(inside)[0]])/(hi-lo)).max()))
            samples += len(q)
        require(worst*255 < 1, "affine reconstruction error above one code")
        print("open" if opened else "sealed", "FP32 queries", samples, "uncovered", 0,
              "worst affine codes", worst*255, "extra bytes", extra,
              "max tests", max(m.worst for m in meshes.values()))


if __name__ == "__main__":
    check()
