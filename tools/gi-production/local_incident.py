"""Cook the two validated strict Gallery layouts into a private exported SDK."""
from hashlib import sha256
from pathlib import Path
import re
import struct
import subprocess

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
SOURCE = HERE/"verify/comparison/unity/localfield.go.txt"

# Independently reconstructed using truth.py ordered parts and candidate.go
# FP32 triangle fan, archived levels, medial directories and certified UVs.
# Pin each key to both payloads. Mixing states or cook versions must fail.
LAYOUTS = {
    "false": ("Closed", "807018d2e6cea7ae45a8bd7a973e1e71f2509dd476006791c4f281fd7a8c129d",
              "72dae9b1362579f1785bbe810aecc5dd202aee8f0e8131611ca5d21574f3f72e",
              "20b544348ee7148e5c6e8c1529cf98210979bce0e43f375709a89039d45d3700",
              "3feacf560530b64e9dcde9fcd200286421f398558b1075db17fa9219c285b53f"),
    "true": ("Open", "404837066e2943caeb7710988d49a5e83c9d55bc842820ba6209b644a12eb4aa",
             "993a29fe39c53cfa6bd8fdd7dbc7fec486f37b98ad5cd4c6d364e8a4d153823d",
             "0efcaae49bbc21fdd703df2b3818d0065c45435f2cf32b84823771860ae8b21e",
             "bce58d986c7b131935a53aff774ac094f483dbc3e2ef20bc4315320baabd223a"),
}

SNAPPED = {
    "false": (*LAYOUTS["false"][:2],
              "f174d24f6eb9ed6333abad401fa5cab9abf23216dd6da53d3719efe093a57f75",
              "1c1694653af8aa80e5cc60ba60d29a1caacf31f6f39c562537fa1ec51f952077",
              "db77c51f45b7de19ec75138406946831c53deda17511502263c67e5848aefda9"),
    "true": (*LAYOUTS["true"][:2],
             "d21285f96067da681b042f0b4f025f684910ca2f3e9993796c1da05e89df796d",
             "0fd6b075e54b0d3b66570f4f8e46a07ede612d43329bda87a2fad5e889e5fac0",
             "a96cb27c953e319e847b6f56f633e6db717f80abc2b80221d80bdc9b19127c4f"),
}

FLIPPED = {
    "false": (*LAYOUTS["false"][:2],
              "f863e8ea3bc320057f68da58413f34290cb627c05be5d0efdddec72103b26b9f",
              "0c1dad1cc737ee423cf73a8f67af3c623127ca161d87d69378bfc0d58803c6dd",
              "9958f3b37fcb4196798ea9ee87ebbff9ce30417c1d733dae9bdbd60b7403d9ab"),
    "true": (*LAYOUTS["true"][:2],
             "bdac26909e59f1b73e8546582eab35d31b7f2bd2081758e1449ace914fc08222",
             "bb6a1d36f39d5530535e91e07543cb7074ed3f48d3a40ef3dfcb10695a7ff45a",
             "861297109209cb230bd1d44435b714b0e106ec1d04f754ed9e0128253c2d4da9"),
}


FINITE = {
    "false": (*FLIPPED["false"][:3],
              "e1b86f22f9986e2573f0ce1f8554bc9ad667dcecf9e523481691041441be5986",
              "c2cea097eba468554665d088c90252efe09c4a3b48e9e6fdde59d4c72a219462"),
    "true": (*FLIPPED["true"][:3],
             "13f8ade6b18f2536840c24073d25f56d3fda211722d44c3de92eb692294ab69c",
             "45d39e43a8527d5c2313455a96b086346c9d88ff81ace040af45279bb87173fe"),
}


def once(source, start, replacement):
    if source.count(start) != 1:
        raise ValueError(f"expected one SDK anchor {start!r}")
    return source.replace(start, replacement)


JOINT_DIGESTS = {
    "false": "d4d0c9856c52a400f977a8b0e86ca61275f41d602853c55213a31bb18fdf4f3c",
    "true": "c2cf6d8c60e86346a701c071539bafc177186f3144761b892614dfcd165fd5a5",
}


def joint_digest(table, rows, pairs):
    header = struct.pack("<III", len(table), len(rows), len(pairs))
    return sha256(header+table+rows+pairs).hexdigest()


def joint_uv(table, rows, pairs):
    # Lossless signed offsets in the FP32 bit representation. An escape
    # retains all four bytes, including across sign and exponent changes.
    if len(rows) != 6228*14 or pairs is not None and (not pairs or len(pairs)%4):
        raise ValueError("unexpected joint field size")
    out = bytearray()
    owners = {}
    for chart, offset in enumerate(struct.unpack_from("<138I", table)):
        if not offset:
            continue
        n, = struct.unpack_from("<H", table, offset+16)
        for k in range(n):
            x, y, slot = struct.unpack_from("<IIH", table, offset+24+12*k)
            face, *xyz = struct.unpack_from("<hIII", rows, slot*14)
            if face != 2*chart or slot in owners:
                raise ValueError("invalid joint routing")
            owners[slot] = face
            for j, base in enumerate((x, y), 1):
                target = xyz[(face%12//4+j)%3]
                if target & 0x7f800000 == 0x7f800000:
                    raise ValueError("invalid joint origin")
                delta = target-base
                if -127 <= delta <= 127:
                    out.append(delta & 255)
                    restored = (base + struct.unpack_from("b", out, len(out)-1)[0]) & 0xffffffff
                else:
                    out.extend(struct.pack("<bI", -128, target))
                    restored, = struct.unpack_from("<I", out, len(out)-4)
                if restored != target:
                    raise ValueError("lossy joint origin")
    # The display-only variant has its own publication map. No new
    # transport seams are allowed there.
    if pairs is None:
        pairs = b""
    used = set()
    for a, b in struct.iter_unpack("<HH", pairs):
        if (a == b or a in used or b in used or a not in owners or b not in owners
                or owners[a]%12 != owners[b]%12 or owners[a]//12 == owners[b]//12):
            raise ValueError("invalid joint pair")
        used.update((a, b))
    # Charge the immutable pair list as well as the publication indices
    # retained by Field.Bytes (count, first slot, second slot).
    total = 32 + len(table) + len(out) + len(pairs) + 6*(len(pairs)//4)
    if total > 65536:
        raise ValueError(f"joint geometry costs {total} bytes")
    return bytes(out), total


def display_patch(table, display):
    """Exact copies from the finite table interleaved with literal spans."""
    if not (0 < len(table) < 65536 and 0 < len(display) < 65536):
        raise ValueError("invalid display or source table size")
    positions = {}
    for i in range(len(table)-7):
        positions.setdefault(table[i:i+8], []).append(i)
    encoded = bytearray(struct.pack("<H", len(display)))
    restored = bytearray()
    def emit(index, data):
        encoded.extend(struct.pack("<HH", index, len(data)))
        if index == 65535:
            encoded.extend(data)
            restored.extend(data)
        else:
            restored.extend(table[index:index+len(data)])
    start = i = 0
    while i+8 <= len(display):
        best = 7
        for pos in positions.get(display[i:i+8], ()):
            n = 8
            while pos+n < len(table) and i+n < len(display) and table[pos+n] == display[i+n]:
                n += 1
            if n > best:
                best, at = n, pos
                if i+n == len(display):
                    break
        if best < 8:
            i += 1
            continue
        if start < i:
            emit(65535, display[start:i])
        emit(at, display[i:i+best])
        start = i = i+best
    if start < len(display):
        emit(65535, display[start:])
    if restored != display:
        raise ValueError("inexact display patch")
    return bytes(encoded)


def joint_payload(assets, state):
    label, identity = LAYOUTS[state][:2]
    key, table, rows, pairs = [(assets/f"{state}.{ext}").read_bytes()
                               for ext in ("key", "bin", "rows", "pairs")]
    if key.hex() != identity or joint_digest(table, rows, pairs) != JOINT_DIGESTS[state]:
        raise ValueError(f"unexpected {state} joint key or payload")
    uv, _ = joint_uv(table, rows, pairs)
    return label, (("Key", key), ("Table", table), ("UV", uv), ("Pairs", pairs))


DISPLAY_DIGESTS = {
    "false": "bdd13b717a69f7edae3f841167ba62b94f6f158d0deeb319047ccd122b22ecad",
    "true": "89a5f13d933cebabdd36013bf74bb275216b9d567b804a37f2dd510cf17377c6",
}


def display_payload(assets, state):
    label, identity, index, positions, _ = FINITE[state]
    key, table, rows, display, patch, records = [
        (assets/f"{state}.{ext}").read_bytes() for ext in ("key", "bin", "rows", "display", "patch", "map")]
    if (key.hex(), sha256(table).hexdigest(), sha256(rows).hexdigest()) != (identity, index, positions):
        raise ValueError(f"display cook altered {state} finite transport")
    if not records or joint_digest(display, patch, records) != DISPLAY_DIGESTS[state]:
        raise ValueError(f"unexpected {state} display inputs")
    if patch != display_patch(table, display):
        raise ValueError(f"inexact {state} display patch")
    uv, total = joint_uv(table, rows, None)
    if total+len(patch)+len(records)+16 > 65536:
        raise ValueError(f"{state} display geometry exceeds storage budget")
    return label, (("Key", key), ("Table", table), ("UV", uv), ("Patch", patch), ("Map", records))


def constants(assets, joint=False, display_joint=False):
    declarations = []
    def add(label, blobs):
        for kind, blob in blobs:
            escaped = "".join(f"\\x{v:02x}" for v in blob)
            declarations.append(f'const local{label}{kind} = "{escaped}"')
    if joint or display_joint:
        for state in ("false", "true"):
            add(*(display_payload if display_joint else joint_payload)(assets, state))
        return "\n".join(declarations)
    # Select one entire pair. All variants have identical world keys.
    first = sha256((assets/"false.rows").read_bytes()).hexdigest()
    layouts = next((v for v in (LAYOUTS, SNAPPED, FLIPPED, FINITE) if first == v["false"][3]), None)
    if layouts is None:
        raise ValueError("unexpected sealed geometry")
    for state, (label, identity, index, positions, packed) in layouts.items():
        key, table, rows = [(assets/f"{state}.{ext}").read_bytes() for ext in ("key", "bin", "rows")]
        if (key.hex(), sha256(table).hexdigest(), sha256(rows).hexdigest()) != (identity, index, positions):
            raise ValueError(f"unexpected {state} geometry, levels or trace positions")
        uv = bytearray()
        used = set()
        for chart, offset in enumerate(struct.unpack_from("<138I", table)):
            if not offset:
                continue
            count, = struct.unpack_from("<H", table, offset+16)
            for k in range(count):
                slot, = struct.unpack_from("<H", table, offset+24+12*k+8)
                face, *xyz = struct.unpack_from("<hfff", rows, slot*14)
                if face != 2*chart or slot in used:
                    raise ValueError("invalid local routing")
                used.add(slot)
                axis = face%12//4
                uv.extend(struct.pack("<ff", xyz[(axis+1)%3], xyz[(axis+2)%3]))
        if sha256(uv).hexdigest() != packed or len(table)+len(uv) > 65536:
            raise ValueError("unexpected geometry storage")
        add(label, (("Key", key), ("Table", table), ("UV", uv)))
    return "\n".join(declarations)


def strict_helpers():
    # Keep the rare FP64 analytic retry identical to the independent
    # control. Remove diagnostic counters and move geometry to the build.
    source = SOURCE.read_text(encoding="utf8")
    source = source[source.index("func localPosition("):]
    if sha256(source.encode()).hexdigest() != "fc90aa4b80f52b17ed22051093c1e4f0681c62f8d57c33f775341862c31103c7":
        raise ValueError("review changed strict hit control before cooking")
    source = once(source, "!corrected || current.offset", "s.table.offset")
    source = once(source, "t, id := slabFirst(", "t, id := s.slabFirst(")
    source = once(source, 'panic("convex hit outside triangle hull")', "return p, false")
    source = once(source, 'panic("retry off surface")', "return matrix.Vec3{}, false")
    source = once(source, "if uint32(index) != h.Prim {\n\t\tredirects.Add(1)\n\t}", "")
    source = re.sub(r"(?m)^(?:var .+|[ \t]*\w+\.Add\(1\))\n", "", source)
    source = source.replace("limits", "s.limits")
    return source.replace("func ", "func (s *localBuild) ")


def patches():
    return {
        "field.go": [
            ("type Field struct {", "type Field struct {\nlocal *localBuild"),
            ("origins := make([]matrix.Vec3, size)", """origins := make([]matrix.Vec3, size)
            if guided {
                if err:=f.prepareLocal(faces, levels, verts, origins, offsets); err!=nil {return nil, err}
            }"""),
            ("seed := face*gi.Stride(n) + local", "seed := originalSeed"),
            ("origins[site] = origin", """originalSeed := face*gi.Stride(n) + local
            // Window offsets are relative. Read the original ownership
            // map with a global index before changing surface or basis.
            face,s,tangent,bitangent := face,s,tangent,bitangent
            if f.local!=nil {
                owner:=f.local.owner[f.local.offsets[face]+local]
                if owner == -2 {continue}
                if owner>=0 {
                    face=int(owner)
                    s=f.surfaces[face]
                    tangent=s.normal.Orthogonal().Normal()
                    bitangent=s.normal.Cross(tangent)
                    origin=origins[site]
                }
            }
            origins[site] = origin"""),
            ("index := int(f.counts[site])", """if f.local!=nil {
                point, ok = f.local.localPosition(q, point, h.Prim, h.U, h.V)
                if !ok {
                    point, ok = f.local.localRetry(verts,origin,d,&h)
                    if !ok {return false}
                    if f.surfaces[h.Prim].normal.Dot(d)>=0 ||
                        target>=0 && int(h.Prim)!=target && int(h.Prim)!=patches[target].other {return true}
                }
            }
            index := int(f.counts[site])""")],
        "padding.go": [
            ("n := int(levels[id])", """if f.local!=nil && f.local.table.offset(id)!=0 {continue}
            n := int(levels[id])""")],
        "seams.go": [
            ("n := int(levels[a])", """if f.local!=nil && (f.local.table.offset(a)!=0 || f.local.table.offset(b)!=0) {continue}
            n := int(levels[a])""")],
        "propagation.go": [
            ("""if bounces < 1 || bounces > 16 {
		return nil, errors.New("incident: expected 1 to 16 diffuse orders")
	}""", """if !guided || directions!=168 || cell!=.35 || bounces!=16 {
                return nil, errors.New("incident: unsupported local propagation settings")
            }"""),
            ("p.taps[i] = f.makeTap(h, faces[h.face], int(levels[h.face]), offsets[h.face])",
             """if at:=f.local.table.offset(int(h.face)); at!=0 {
                 tap, ok:=f.localTap(h,at)
                 if !ok {return nil, errors.New("incident: invalid local donor support")}
                 p.taps[i]=tap
             } else {
                 p.taps[i] = f.makeTap(h, faces[h.face], int(levels[h.face]), offsets[h.face])
             }"""),
            ("p.contractive = p.decays(c)", """f.local=nil
            p.contractive = p.decays(c)
            if !p.contractive {return nil, errors.New("incident: noncontractive local field")}""")],
    }


def joint_code(code):
    code = once(code, " || len(uv)<8", "")
    return once(code, """p[(axis+1)%3], p[(axis+2)%3] = matrix.Float(uv.f(0)), matrix.Float(uv.f(4))
			uv = uv[8:]""", """for j:=0; j<2; j++ {
                v, ok := uv.coordinate(b.word(at+24+12*i+j*4))
                if !ok {return errors.New("incident: invalid joint origin")}
                p[(axis+1+j)%3] = v
            }""")


def joint_patch():
    return ("f.buildPadding(faces, levels, offsets)\n\t}", """f.buildPadding(faces, levels, offsets)
    }
    if l:=f.local; l!=nil {
        var pairs localAtlas
        switch l.table {
        case localClosedTable: pairs=localClosedPairs
        case localOpenTable: pairs=localOpenPairs
        default: return nil, errors.New("incident: unexpected joint table")
        }
        if err:=f.addLocalSeams(pairs,origins,func(slot int) int { return int(l.owner[slot]) },
            l.blockedSegment,sample); err!=nil {return nil,err}
    }""")


def display_hooks():
    # Publish only after all regular seam groups and padding were resolved.
    # Unlit updates already clear the entire field, including spare sites.
    return [("type Field struct {", "type Field struct {\ndisplay localAtlas"),
            ("f.resolveChart()", "f.resolveChart()\n\tf.publishDisplay()")]


def display_setup():
    end = "f.buildPadding(faces, levels, offsets)\n\t}"
    return (end, end + """
    if l:=f.local; l!=nil {
        var data localAtlas
        switch l.table {
        case localClosedTable: data=localClosedMap
        case localOpenTable: data=localOpenMap
        default: return nil, errors.New("incident: unexpected display transport table")
        }
        if err:=f.bindDisplay(data,origins,offsets,func(slot int) int { return int(l.owner[slot]) },
            l.blockedSegment,sample); err!=nil {return nil,err}
    }""")


def install(sdk, assets, joint=False, display_joint=False):
    sdk = Path(sdk).resolve(strict=True)
    inc = (sdk/"rendering/gi/incident").resolve(strict=True)
    if sdk.name != "kaiju" or not inc.is_relative_to(sdk) or inc.is_relative_to((ROOT/"src").resolve()):
        raise ValueError("expected a fresh private Gallery SDK")
    local = inc/"local_incident.go"
    if local.exists() or local.is_symlink():
        raise FileExistsError(local)
    code = (HERE/"testdata/local_incident.go.txt").read_text(encoding="utf8")
    if display_joint:
        if joint:
            raise ValueError("cannot combine two publication rules")
        code = joint_code(code[:code.index("// JOINT HELPERS")] + code[code.index("// SDK JOINT DECODER"):])
        code = once(code, "return []byte(b), nil", """switch b {
        case localClosedTable: return b.displayDirectory(localClosedPatch)
        case localOpenTable: return b.displayDirectory(localOpenPatch)
        default: return nil,errors.New("incident: unexpected display table")
        }""")
    elif joint:
        code = joint_code(code.split("\n// DISPLAY DECODER")[0])
    else:
        code = code.split("\n// JOINT HELPERS")[0]
    code = once(code, "// INSERT CONSTANTS", constants(Path(assets), joint, display_joint))
    files = {local: once(code, "// INSERT STRICT HELPERS", strict_helpers())}
    for name, changes in patches().items():
        if joint and name == "field.go":
            changes.append(joint_patch())
        if display_joint and name == "field.go":
            changes.extend([*display_hooks(), display_setup()])
        path = inc/name
        if path.resolve(strict=True).parent != inc or path.stat().st_nlink != 1:
            raise ValueError(f"expected private copy of {name}")
        source = path.read_text(encoding="utf8")
        for old, new in changes:
            source = once(source, old, new)
        files[path] = source
    # Parse everything before modifying the SDK.
    ready = {p: subprocess.check_output(["gofmt"], input=s.encode()) for p, s in files.items()}
    for path, blob in ready.items():
        path.write_bytes(blob)
