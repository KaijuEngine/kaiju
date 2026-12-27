"""Export independently checked receiver inputs from the two authored P1 projects.

Run python -B tools/gi-production/verify/chartcheck.py after authoring the games.
The output keeps each Stage placement separate. Indices address mesh-local
positions; apply translation exactly once. No GI implementation is imported.
"""
import argparse
import hashlib
import json
import math
from pathlib import Path
import sys
import struct

sys.path.append(str(Path(__file__).resolve().parents[1]))
from kaiju_cache import CACHE_ROOT

ROOT = Path(__file__).resolve().parents[3]
CACHE = CACHE_ROOT
KIT = ROOT / "docs/examples/velvet/Content/models/Nocturne.glb"

# Independent controls from the reference placements in gilab/meshgi/demo.go.
NOCTURNE = {
    "gallery": [(0, 0)], "marble": [(0, 0)],
    "plinth": [(-2.5, -1.4), (0, -1.4), (2.5, -1.4)],
    "opal": [(-2.5, -1.4)], "ruby": [(0, -1.4)], "key": [(2.5, -1.4)],
    "palm": [(-3.6, -2.5), (3.6, -2.5)], "sentry": [(1.55, -.2)],
    "bullion": [(-1.3, -3.8)], "velvet": [(-2.55, .6), (2.55, .6)],
}
CERAMIC = {"ceramic": [(-1.15, .83), (1.15, .83)]}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def load_glb(data):
    """Read only the indexed, untransformed GLB subset used by the two kits."""
    magic, version, size, n, kind = struct.unpack_from("<4sIII4s", data)
    require((magic, version, size, kind) == (b"glTF", 2, len(data), b"JSON"), "GLB header")
    model = json.loads(data[20:20+n])
    length, kind = struct.unpack_from("<I4s", data, 20+n)
    binary = memoryview(data)[28+n:]
    buffer, = model["buffers"]
    require(kind == b"BIN\0" and len(binary) == length and
            0 <= length-buffer["byteLength"] <= 3 and "uri" not in buffer, "GLB data")

    def read(index, shape):
        a = model["accessors"][index]
        v = model["bufferViews"][a["bufferView"]]
        require(v["buffer"] == 0 and "sparse" not in a and a["type"] == shape, "accessor")
        width = {"VEC2": 2, "VEC3": 3, "VEC4": 4, "SCALAR": 1}[shape]
        code = {5121: "B", 5123: "H", 5125: "I", 5126: "f"}[a["componentType"]]
        fmt = struct.Struct("<" + code * width)
        count, stride = a["count"], v.get("byteStride", fmt.size)
        offset, start = a.get("byteOffset", 0), v.get("byteOffset", 0)
        require(0 <= start and 0 <= offset and count > 0 and stride >= fmt.size and
                offset + (count-1)*stride + fmt.size <= v["byteLength"] and
                start + v["byteLength"] <= buffer["byteLength"], "accessor bounds")
        values = [fmt.unpack_from(binary, start+offset+i*stride) for i in range(count)]
        if a.get("normalized"):
            require(shape == "VEC4" and code in "BH", "invalid normalized attribute")
            scale = 255 if code == "B" else 65535
            return [tuple(x/scale for x in value) for value in values]
        require((shape == "SCALAR") == (code != "f"), "unexpected component type")
        return values

    meshes = {}
    for node in model["nodes"]:
        require(node.keys() <= {"mesh", "name"}, "unexpected local transform or hierarchy")
        mesh = model["meshes"][node["mesh"]]
        key = mesh["name"].lower()
        p, = mesh["primitives"]
        require(key not in meshes and p.get("mode", 4) == 4, key)
        a = p["attributes"]
        result = dict(positions=read(a["POSITION"], "VEC3"), normals=read(a["NORMAL"], "VEC3"),
                      colors=read(a["COLOR_0"], "VEC4"),
                      indices=[i for i, in read(p["indices"], "SCALAR")])
        if "TEXCOORD_0" in a:
            result["uv"] = read(a["TEXCOORD_0"], "VEC2")
        meshes[key] = result
    return meshes


def gallery_obj(data):
    """Read every authored OBJ quad, preserving the importer's fan order."""
    attributes = {"v": [], "vn": [], "vt": []}
    meshes = {}
    for line in data.decode("ascii").splitlines():
        kind, *args = line.split()
        if kind in attributes:
            attributes[kind].append(tuple(map(float, args)))
        elif kind == "o":
            key = args[0].lower()
            require(key not in meshes, key)
            mesh = meshes[key] = dict(positions=[], normals=[], indices=[], colors=[], uv=[])
        else:
            require(kind == "f" and len(args) == 4, line)
            base = len(mesh["positions"])
            for corner in args:
                i, t, n = map(int, corner.split("/"))
                require(min(i, t, n) > 0, corner)
                mesh["positions"].append(attributes["v"][i-1])
                mesh["normals"].append(attributes["vn"][n-1])
                mesh["uv"].append(attributes["vt"][t-1])
                mesh["colors"].append((1, 1, 1, 1))
            mesh["indices"].extend(base+i for i in (0, 1, 2, 0, 2, 3))
    require(len(meshes) == 23 and all(len(m["indices"]) == 36 for m in meshes.values()),
            "Gallery geometry changed")
    return meshes


def validate_mesh(name, mesh):
    points, indices, normals = mesh["positions"], mesh["indices"], mesh["normals"]
    for kind in ("positions", "normals", "colors", "uv"):
        if kind in mesh:
            require(len(mesh[kind]) == len(points) and
                    all(math.isfinite(x) for row in mesh[kind] for x in row), f"{name}: {kind}")
    require(all(abs(math.hypot(*v)-1) < .0002 for v in normals), f"{name}: normal length")
    require(all(0 <= x <= 1 for v in mesh["colors"] for x in v), f"{name}: color range")
    require(indices and len(indices) % 3 == 0 and min(indices) >= 0 and
            max(indices) < len(points), f"{name}: indices")
    require(len(set(indices)) == len(points), f"{name}: unused vertex")
    faces = set()
    for offset in range(0, len(indices), 3):
        i, j, k = indices[offset:offset+3]
        face = tuple(sorted((i, j, k)))
        require(face not in faces, f"{name}: duplicate face {offset//3}")
        faces.add(face)
        a, b, c = points[i], points[j], points[k]
        x, y, z = (r-l for l, r in zip(a, b))
        u, v, w = (r-l for l, r in zip(a, c))
        cross = (y*w-z*v, z*u-x*w, x*v-y*u)
        require(math.hypot(*cross) > 0, f"{name}: degenerate face {offset//3}")
        require(sum(cross[q]*normals[index][q] for index in (i, j, k) for q in range(3)) > 0,
                f"{name}: reversed normals at face {offset//3}")


def objects(root, kit):
    nocturne = kit == "Nocturne"
    content = root / "Content"
    stage = json.loads((content / ("Nocturne.stage" if nocturne else "Gallery.stage")).read_bytes())
    assets = json.loads((content / ".kaiju.json").read_bytes())["files"]
    file = kit + ".glb"
    data = (KIT if nocturne else root / "Imports" / file).read_bytes()
    require(data == (content / file).read_bytes(), f"import mismatch: {file}")
    meshes = load_glb(data)
    expected = NOCTURNE if nocturne else CERAMIC
    for key in expected:
        validate_mesh(key, meshes[key])
        require(len(set(meshes[key]["colors"])) > 1, f"{key}: missing vertex paint")
    if not nocturne:
        m = meshes["ceramic"]
        require(max(u for u, v in m["uv"]) == 2 and len(set(m["normals"])) > 16,
                "missing repeated UVs or smooth normals")
        room = gallery_obj((content / "Gallery.obj").read_bytes())
        for key, mesh in room.items():
            validate_mesh(key, mesh)
        meshes.update(room)
    placements, names, ids, results = {}, set(), set(), []
    for e in stage["Entities"]:
        address = stage["Meshes"][e["Mesh"]]
        if not address:
            require(e["Name"] in ("Track lamp", "Visitor"), "skipped mesh")
            continue
        asset, key = address.split("#mesh=")
        name = e["Name"]
        require(asset == assets[file if key in expected else "Gallery.obj"]["id"], name)
        if key == "ceramic":
            stock = name == "Stock ceramic"
            require(name in ("Stock ceramic", "Studio ceramic") and
                    e["P"][0] == (-1.15 if stock else 1.15), f"{name}: placement")
            material = "pbr_opaque.material" if stock else assets["Ceramic_mat.material"]["id"]
            require(stage["Materials"][e["Mat"]] == material, f"{name}: material")
        else:
            require((name[3:] if nocturne else name).lower() == key, f"{name}: mesh")
        require(name not in names and e["Id"] not in ids, f"{name}: duplicate identity")
        names.add(name)
        ids.add(e["Id"])
        require(e["R"] == [0, 0, 0] and e["S"] == [1, 1, 1], f"{name}: transform")
        placements.setdefault(key, []).append(e["P"])
        results.append(dict(name=name, translation=e["P"], **meshes[key]))
    for key, offsets in expected.items():
        require(sorted(placements[key]) == sorted([x, 0, z] for x, z in offsets),
                f"{key}: placements")
    if not nocturne:
        require(room.keys() <= placements.keys(), "missing room geometry")
    print(file, hashlib.sha256(data).hexdigest())
    return results


def export(out, name, instances, count, faces, low, high):
    require(len(instances) == count and sum(len(o["indices"]) for o in instances) == 3*faces,
            f"{name}: placement or triangle count")
    bounds = [[fn(p[i]+o["translation"][i] for o in instances for p in o["positions"])
               for i in range(3)] for fn in (min, max)]
    require(math.dist(low, bounds[0]) < 1e-5 and math.dist(high, bounds[1]) < 1e-5,
            f"{name}: unexpected bounds {bounds}")
    path = out / (name + ".json")
    path.write_text(json.dumps(dict(objects=instances), separators=(",", ":"), allow_nan=False),
                    encoding="ascii")
    print(path, count, "objects,", faces, "faces, bounds", bounds)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--nocturne", type=Path, default=CACHE / "gi-general-nocturne")
    parser.add_argument("--textured", type=Path, default=CACHE / "gi-general-textured")
    parser.add_argument("--out", type=Path, default=CACHE / "gi-chartcheck")
    args = parser.parse_args()
    args.out.mkdir(exist_ok=True, parents=True)
    textured = objects(args.textured, "Ceramic")
    export(args.out, "textured", textured, 25, 916, (-4.2, -.2, -5.2), (7.4, 4.2, 5.2))
    pair = [o for o in textured if o["name"] in ("Stock ceramic", "Studio ceramic")]
    export(args.out, "ceramic", pair, 2, 640, (-1.61, 0, .37), (1.61, 1.2, 1.29))
    export(args.out, "nocturne", objects(args.nocturne, "Nocturne"), 14, 36308,
           (-10.33, -.745, -6.35), (10.33, 2.86, 6.88))
