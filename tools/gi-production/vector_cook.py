"""Private R8 vector-fetch compiler and upload layout for triangles.py --vector.

Replay the saved Studio modules without an editor or a driver:
    python -B tools/gi-production/vector_cook.py .cache/gi-vector/gallery
"""
import argparse
import base64
from collections import Counter
import hashlib
import json
from pathlib import Path
import re
import struct

from triangles import ROOT, replace_once

from kaiju_cache import CACHE_ROOT

HERE = Path(__file__).resolve().parent
SHADERS = ROOT / "src/editor/editor_embedded_content/editor_content/renderer/src"
TESTDATA = HERE / "testdata"
TAG = "0x56454334"  # VEC4, distinct from the scalar FACE contents
BLOCK = """layout(std430, set=0, binding=12) readonly buffer SurfaceIllumination {
    uvec4 vectors[];
} surfaceGI;"""


def compiler(source):
    # Both stages need identical reflected member type and runtime stride.
    # One vector holds the disabled descriptor. Only the enabled branch reads
    # a face ID or the tap stream. Group the unchanged face words four per row.
    source = replace_once(source, r'e.write("#include \"surface_gi_vertex.glsl\"")',
                          "e.block(%s)" % json.dumps(BLOCK))
    source = replace_once(source, "surfaceGI.words.length() > 4 && surfaceGI.words[3] == 0x46414345u",
                          f"surfaceGI.vectors.length() > 1 && surfaceGI.vectors[0].w == {TAG}u")
    source = replace_once(source, "surfaceGI.words[4 + face]", "surfaceGI.vectors[1 + (face >> 2)][face & 3]")
    source = replace_once(source, "giInterpolate(int(giFace", "giPackedInterpolate(int(giFace")

    original = (SHADERS / "surface_gi.glsl").read_text(encoding="utf8")
    interp = original[original.index("vec3 giInterpolate("):original.index("vec3 giIncident(")]
    # Maintain the original upper/lower control flow and FP32 expression
    # tree. Face bases and the three offsets now count whole vector records.
    packed = replace_once(interp, "giInterpolate(", "giPackedInterpolate(")
    packed = replace_once(packed, "base + 3 * (", "base + (")
    packed = replace_once(packed, "a + 3 * (", "a + (")
    packed = replace_once(packed, "giVector(a + 3)", "giVector(a + 1)")
    packed = replace_once(packed, "giVector(b+3)", "giVector(b+1)")
    packed = packed.replace("giVector(", "giTap(")
    # The same rigid material can see a spatial atlas. Keep its original
    # word addressing and interpolation in a separate branch. Other materials
    # retain the original includes, including all their scalar declarations.
    fallback = original[original.index("vec3 giVector("):]
    fallback = re.sub(r"surfaceGI\.words\[([^]]+)\]", r"giWord(\1)", fallback)
    if "surfaceGI.words" in fallback or packed.count("giTap(") != 4:
        raise ValueError("unexpected R8 interpolation")
    helpers = BLOCK + """
uint giWord(int i) { return surfaceGI.vectors[i >> 2][i & 3]; }
vec3 giTap(int i) { return uintBitsToFloat(surfaceGI.vectors[i].xyz); }
""" + packed + fallback
    sky = (SHADERS / "sky_visibility.glsl").read_text(encoding="utf8")
    sky = replace_once(sky, '#include "surface_gi.glsl"', helpers)
    include = r'e.write("#include \"sky_visibility.glsl\"")'
    source = replace_once(source, include, "if active.lattice {\n\t\te.block(%s)\n\t} else {\n\t\t%s\n\t}" %
                          (json.dumps(sky), include))
    shade = (SHADERS / "pbr_shade.glsl").read_text(encoding="utf8")
    shade = replace_once(shade, "surfaceGI.words.length() > 4", "surfaceGI.vectors.length() > 1")
    shade = replace_once(shade, "surfaceGI.words[2]", "surfaceGI.vectors[0].z")
    shade = shade.replace("surfaceGI.words[0]", "surfaceGI.vectors[0].x")
    if "surfaceGI.words" in shade:
        raise ValueError("unexpected R8 shading")
    source = replace_once(source, "e.fragment();", "e.fragment(active.lattice);")
    source = replace_once(source, "func (e *rendererEmitter) fragment() error",
                          "func (e *rendererEmitter) fragment(vectorLattice bool) error")
    return replace_once(source, "e.block(meshLighting)", '''if vectorLattice {
            e.block(strings.Replace(meshLighting, %s, %s, 1))
        } else {
            e.block(meshLighting)
        }''' % (json.dumps('#include "pbr_shade.glsl"'), json.dumps(shade)))


def overlay(out, replacements):
    # The editor, archive builder and runtime all recognize the same narrow
    # binding. isJointBlock already checks the exact std430 uvec4[] shape.
    layout = ROOT / "src/rendering/shader_layout.go"
    original = layout.read_text(encoding="utf8")
    anchor = 'return l.isViewBuffer(surfaceGIBinding, "surfaceGI")'
    updated = replace_once(original, anchor, anchor + """ ||
		(l.Binding == surfaceGIBinding && l.Set == 0 && l.Source == "buffer" &&
			l.Kind == spirv.StorageBuffer && l.Count == 1 && l.NonWritable && !l.NonReadable &&
			isJointBlock(l.Block))""")
    path = out / layout.name
    path.write_text(updated, encoding="utf8")
    replacements[str(layout)] = str(path)


def install(out, sdk, implementation):
    """Only mutate the new project SDK. No production rendering files change."""
    render = sdk / "rendering"
    if sdk.resolve() != out.resolve() / "gallery/kaiju" or render.resolve() != sdk.resolve() / "rendering":
        raise ValueError("expected isolated vector SDK")
    data = implementation.decode("utf8")
    data = replace_once(data, "Each address is an absolute word offset", "Each address is an absolute vector offset")
    data = replace_once(data, "samples := 4 + faces", "samples := (4 + faces + 3) &^ 3")
    data = replace_once(data, "samples+3*sites > 1<<24", "samples/4+sites > 1<<24")
    data = replace_once(data, "uint32(samples+3*site)<<8", "uint32(samples/4+site)<<8")
    data = replace_once(data, "0x46414345", TAG)
    data += "\n" + (TESTDATA / "vector_upload.go.txt").read_text(encoding="utf8")
    path = render / "surface_gi_vulkan.go"
    source = path.read_text(encoding="utf8")
    source = replace_once(source, "slot.block = allocate(g, 4*len(s.atlas.words),", """if !s.fitsVectorSlot() {
			stats.Fallback = "vector lattice exceeds current table budget"
			return
		}
		slot.block = allocate(g, 4*s.uploadWordCount(),""")
    source = replace_once(source, """start := 0
		if slot.revision != 0 {
			start = s.atlas.samples
		}
		dst := unsafe.Slice((*uint32)(unsafe.Pointer(&slot.block.mapped[0])), len(s.atlas.words))
		stats.UploadedBytes += 4 * copy(dst[start:], s.atlas.words[start:])""",
                          """dst := unsafe.Slice((*uint32)(unsafe.Pointer(&slot.block.mapped[0])), s.uploadWordCount())
		stats.UploadedBytes += s.publishWords(dst, slot.revision == 0)""")
    path.write_text(source, encoding="utf8")
    (render / "shader_layout.go").write_bytes((out / "shader_layout.go").read_bytes())
    (render / "vector_upload_test.go").write_bytes((TESTDATA / "vector_upload_test.go.txt").read_bytes())
    return data.encode("utf8")


def require(ok, message):
    if not ok:
        raise ValueError(message)


def instructions(blob):
    words = struct.unpack(f"<{len(blob)//4}I", blob)
    require(words[0] == 0x07230203, "invalid SPIR-V")
    cursor = 5
    while cursor < len(words):
        length = words[cursor] >> 16
        require(0 < length <= len(words)-cursor, "invalid instruction length")
        yield words[cursor] & 65535, words[cursor+1:cursor+length]
        cursor += length


ADDRESS = {128, 130, 132, 134, 135, 137, 138, 139, 194, 195, 196, 197, 198, 199}


def counts(ops):
    n = Counter(o for o, _ in ops)
    return dict(instructions=len(ops), access_chain=n[65], integer_ops=sum(n[k] for k in ADDRESS),
                iadd=n[128], imul=n[132], shift=n[194]+n[195]+n[196],
                conditional=n[250], branch=n[249], switch=n[251], select=n[169])


def paths(blocks, first, merge, seen=()):
    # The inlined tap region is acyclic. Reject any new loop, call, transfer
    # or unfamiliar switch shape instead of silently omitting a path.
    if first == merge:
        yield []
        return
    require(first not in seen and len(seen) < 32, "unbounded tap subgraph")
    block = blocks[first]
    op, args = block[-1]
    if op == 249:
        successors = args
    elif op == 250:
        successors = args[1:3]
    else:
        require(op == 251 and len(args) == 2, "unexpected tap control transfer")
        successors = args[1:]
    for target in successors:
        for rest in paths(blocks, target, merge, (*seen, first)):
            yield block + rest


def short_guard(ops, index, binding, const):
    """Follow the actual short-circuit path for range=16 and no draw mask."""
    # The uniform fragment's length check is the RHS of drawLattice || ...
    # Confirm which selector takes this edge before assuming it is reachable.
    if ops[index+3][0] == 249:
        before = ops[index-6:index]
        require([o for o, _ in before] == [199, 171, 168, 247, 250, 248], "unexpected mask gate")
        bit, test, neg, _, branch, length_block = (a for _, a in before)
        ptr, = [a[2] for o, a in ops if o == 61 and a[1] == bit[2]]
        chain, = [a for o, a in ops if o == 65 and a[1] == ptr]
        require(any(o == 59 and a[1:3] == (chain[2], 9) for o, a in ops)
                and const[chain[3]] == 1 and const[bit[3]] == 16
                and test[2] == bit[1] and const[test[3]] == 0 and neg[2] == test[1]
                and branch[:2] == (neg[1], length_block[0]), "incorrect disabled mask path")
    # On both modules, the signed array length comparison is now false.
    # Chase only structured merges, conditional branches and Phi operands.
    # The selected region must skip *all* binding-12 addresses.
    labels = {a[0]: i for i, (o, a) in enumerate(ops) if o == 248}
    reads = [i for i, (o, a) in enumerate(ops) if o == 65 and a[2] == binding]
    require(reads and reads[0] > index, "read before short range guard")
    current = max((k for k in labels if labels[k] < index), key=labels.get)
    previous = None
    zero = {ops[index+2][1][1]}
    cursor = index+3
    while cursor <= reads[-1]:
        op, a = ops[cursor]
        if op == 248:
            previous, current = current, a[0]
        elif op == 245:
            values = dict(zip(a[3::2], a[2::2], strict=True))
            if values[previous] in zero:
                zero.add(a[1])
        elif op in (249, 250):
            require(op == 249 or a[0] in zero, "unknown length branch")
            target = labels[a[0] if op == 249 else a[2]]
            require(target > cursor, "unexpected disabled loop")
            cursor = target
            continue
        else:
            require(op == 247, "unexpected work on disabled path")
        cursor += 1


def inspect(blob, layout, stage, packed):
    """Narrow binary check for the two original-triangle Gallery modules."""
    stride = 16 if packed else 4
    require(layout["Binding"] == 12 and layout["Set"] == 0 and layout["Count"] == 1
            and layout["Source"] == "buffer" and layout["Kind"] == "storage buffer"
            and layout["NonWritable"] and not layout.get("NonReadable")
            and layout["Block"]["RuntimeStride"] == stride, "incorrect Studio binding")
    ops = list(instructions(blob))
    const = {a[1]: a[2] for o, a in ops if o == 43}
    definitions = {a[0]: (o, a[1:]) for o, a in ops if o in (21, 23, 29, 30, 32)}
    decorations = {a for o, a in ops if o == 71}
    binding, = [a[0] for a in decorations if a[1:] == (33, 12)]
    require(all(o in (59, 65, 68, 71, 72) for o, a in ops if binding in a), "untracked binding use")
    ptr, = [a[0] for o, a in ops if o == 59 and a[1] == binding]
    struct_id = definitions[ptr][1][1]
    array_id, = definitions[struct_id][1]
    elem, = definitions[array_id][1]
    require(definitions[array_id][0] == 29 and (array_id, 6, stride) in decorations
            and (binding, 34, 0) in decorations and (72, (struct_id, 0, 24)) in ops
            and (72, (struct_id, 0, 35, 0)) in ops, "invalid readonly runtime array")
    scalar = definitions[elem][1][0] if packed else elem
    require(definitions[scalar] == (21, (32, 0)) and
            (not packed or definitions[elem] == (23, (scalar, 4))), "wrong tap type")
    # The fallback range covers exactly 16 bytes. Its array length alone
    # controls eligibility before any SSBO access in the disabled variant.
    i, = [i for i, (o, a) in enumerate(ops) if o == 68 and a[2] == binding]
    require(ops[i+1][0] == 124 and ops[i+1][1][2] == ops[i][1][1] and
            ops[i+2][0] == 173 and ops[i+2][1][2] == ops[i+1][1][1] and const[ops[i+2][1][3]]*stride == 16,
            "unexpected short range guard")
    short_guard(ops, i, binding, const)
    result = dict(sha256=hashlib.sha256(blob).hexdigest(), stride=stride, disabled_reads=0, module=counts(ops))
    if stage == "Vertex":
        require(int(TAG if packed else "0x46414345", 16) in const.values(), "wrong vertex atlas tag")
        return result
    # Locate giFace == 0, independently of compiler-assigned result IDs and
    # block order. This excludes both the spatial fallback and unrelated reads.
    face, = [id for id, dec, *tail in decorations if dec == 30 and tail == [5] and (id, 14) in decorations]
    face_value, = [a[1] for o, a in ops if o == 61 and a[2] == face]
    guard, = [a[1] for o, a in ops if o == 170 and a[2] == face_value and const.get(a[3]) == 0]
    branch, = [i for i, (o, a) in enumerate(ops) if o == 250 and a[0] == guard]
    require(ops[branch-1][0] == 247, "unstructured face branch")
    merge = ops[branch-1][1][0]
    _, disabled, enabled = ops[branch][1][:3]
    blocks = {}
    body = None
    for op, a in ops:
        if op == 248:
            body = blocks[a[0]] = []
        elif body is not None:
            body.append((op, a))
    require(all(o not in (61, 65) for path in paths(blocks, disabled, merge) for o, _ in path),
            "disabled face reads taps")
    stats = []
    for path in paths(blocks, enabled, merge):
        chains = {a[1] for o, a in path if o == 65 and a[2] == binding and len(a) == 5}
        loads = [a for o, a in path if o == 61 and a[2] in chains]
        require(len(chains) == len(loads) == (3 if packed else 9) and all(a[0] == elem for a in loads)
                and len(chains) == sum(o == 65 for o, _ in path), "unverified tap fetch path")
        stats.append(dict(counts(path), tap_loads=len(loads)))
    require(stats, "no active tap path")
    result["paths"] = len(stats)
    result["path_ranges"] = {key: [min(s[key] for s in stats), max(s[key] for s in stats)] for key in stats[0]}
    return result


def audit(gallery, packed):
    files = sorted((gallery / "Content/Finishes").glob("*.material"))
    require(len(files) == 4, "expected four Gallery finishes")
    files.append(gallery / "Content/Gallery_Atrium_mat.material")
    reference = None
    for file in files:
        program = json.loads(file.read_bytes())["Program"]
        result = {}
        for variant in ("Surface", "UniformSurface", "Picking", "Shadow"):
            pair = program[variant]
            for stage in ("Vertex", "Fragment"):
                blob = base64.b64decode(pair[stage], validate=True)
                labels = [l for g in pair["Shader"]["LayoutGroups"] if g["Type"] == stage
                          for l in (g["Layouts"] or []) if l["Binding"] == 12]
                key = variant+"."+stage
                if variant in ("Picking", "Shadow"):
                    require(not labels, "unexpected GI binding on coverage pass")
                    result[key] = hashlib.sha256(blob).hexdigest()
                else:
                    layout, = labels
                    result[key] = inspect(blob, layout, stage, packed)
        require(reference is None or reference == result, "inconsistent Gallery shaders")
        reference = result
    return reference


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("gallery", type=Path)
    parser.add_argument("--control", type=Path, default=CACHE_ROOT / "gi-bary8/gallery")
    args = parser.parse_args()
    original = audit(args.control, False)
    vector = audit(args.gallery, True)
    for key in original:
        if key.startswith(("Picking.", "Shadow.")):
            require(original[key] == vector[key], "changed "+key)
    print(json.dumps(dict(control=original, vector=vector), indent=2))
