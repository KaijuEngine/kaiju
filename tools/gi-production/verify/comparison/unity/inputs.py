"""Export the unjoined Gallery tour in Kaiju coordinates for matched comparisons.

Run with python -B inputs.py NEW_DIR [--project PATH_TO_AUTHORED_R8_GALLERY].
The optional project is read only. No editor, player or Unity installation is used.
"""
import argparse
import hashlib
import json
import math
from pathlib import Path
import re
import runpy
import struct
import tempfile
import zipfile


HERE = Path(__file__).resolve().parent
TOOLS = HERE.parents[2]
ROOT = TOOLS.parents[1]
EVIDENCE = ROOT / "docs/research/gi/p1/resume-triangle-duo.zip"
LEDGER = "gi-bary8-id-motion.json"
R8_SHA = "0cf6ab55a2b2ae836952c639b0db6b9b1d65cdf09b27fbc5f06cfe7fbd5974c9"
PERIOD = 360


def require(condition, message):
    if not condition:
        raise ValueError(message)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def encode(value):
    return (json.dumps(value, separators=(",", ":"), sort_keys=True, allow_nan=False) + "\n").encode()


def meshes(obj, parts):
    """Mirror obj_loader.go for the generated file's single-indexed quad faces."""
    objects = []
    arrays = {"v": [], "vn": [], "vt": []}
    for line in obj.splitlines():
        kind, *values = line.split()
        if kind == "o":
            name, finish, position, _ = parts[len(objects)]
            require(values == [name], "Unexpected Gallery object order")
            current = dict(name=name, finish=finish, position=list(position), vertices=[], indices=[])
            objects.append(current)
        elif kind in arrays:
            require(len(values) == (2 if kind == "vt" else 3), "Unexpected attribute size")
            arrays[kind].append(list(map(float, values)))
        elif kind == "f":
            require(len(values) == 4 and objects, "Expected a named Gallery quad")
            start = len(current["vertices"])
            for corner in values:
                v, uv, normal = map(int, corner.split("/"))
                require(v == uv == normal and v > 0, "Unexpected Gallery OBJ corner")
                current["vertices"].append(dict(p=arrays["v"][v-1], n=arrays["vn"][v-1],
                                                uv=arrays["vt"][v-1]))
            current["indices"].extend(start+i for i in (0, 1, 2, 0, 2, 3))
        else:
            raise ValueError("Unexpected Gallery OBJ record")
    require(len(objects) == len(parts) == 23 and
            all(len(o["vertices"]) == 24 and len(o["indices"]) == 36 for o in objects),
            "Expected 23 independent Gallery box meshes")
    return objects


def finishes(source):
    palette = source.split("local palette = {", 1)[1].split("\n}", 1)[0]
    result = []
    for line in palette.strip().splitlines():
        name, raw = line.strip().rstrip(",").split("=")
        color, roughness, metallic = json.loads(re.sub(r"(?<!\d)\.", "0.",
                                                       raw.replace("{", "[").replace("}", "]")))
        require(len(color) == 3 and all(0 <= x <= 1 for x in [*color, roughness, metallic]),
                "Invalid Gallery palette")
        result.append(dict(name=name, tint=color, roughness=roughness, metallic=metallic))
    return result


def rig(stage):
    """Read the actual numeric settings in stage.lua, including component overrides."""
    def get(pattern, text):
        match = re.search(pattern, text)
        require(match, "Unexpected Stage source for " + pattern)
        return match[1]

    def number(text, name):
        return float(get(r"\b"+name+r"=([\d.-]+)", text))

    def vector(text, name):
        return list(map(float, get(r"\b"+name+r"=\{([^}]+)\}", text).split(",")))

    lamp, camera = stage.split("local lamp=stage:create", 1)[1].split("local camera=stage:create", 1)
    require(number(lamp, "period") == number(camera, "period") == PERIOD, "Expected a 360-step tour")
    return dict(camera=vector(camera, "position"), rotation=vector(camera, "rotation"),
                travel=number(camera, "travel"), turn=number(camera, "turn"),
                lamp=vector(lamp, "position"), stroke=number(lamp, "stroke"),
                light={k: number(lamp, k) for k in ("Type", "Intensity", "Constant", "Linear", "Quadratic")},
                projection={k: number(camera, k) for k in ("FOV", "NearPlane", "FarPlane")})


def f32(x):
    return struct.unpack("<f", struct.pack("<f", x))[0]


def frame(k, settings):
    """gallery-camera and gallery-lamp evaluate phase before advancing it."""
    u = f32(k / PERIOD)
    x, y, z = settings["camera"]
    lx, ly, lz = settings["lamp"]
    rotation = settings["rotation"].copy()
    if f32(.34) < u < f32(.84):
        turn = f32(f32(u-f32(.34))*4*f32(math.pi))
        rotation[1] += f32(settings["turn"] * f32(1-f32(math.cos(turn)))) * .5
    travel = settings["travel"]
    return dict(tick=k, position=[x+travel*math.sin(math.tau*u), y, z-travel*(1-math.cos(math.tau*u))],
                rotation=rotation, lamp=[lx, ly, lz+settings["stroke"]*math.sin(2*math.tau*u)],
                power=0 if u >= f32(.90) else settings["light"]["Intensity"])


def frames(settings, ledger):
    """Use recorded float32 positions after checking the independent analytic path."""
    result = [frame(k, settings) for k in range(PERIOD)]
    seen, tokens = {}, set()
    require(len(ledger["launches"]) == 4, "Expected four phone launches")
    for mode, lines in zip(("off", "shared", "shared", "off"), ledger["launches"]):
        token = lines[0].split(":")[-1]
        require(token not in tokens and lines[0] == f"AFTERLIGHT_SESSION pixels:{mode}:tour:temporal16:6:{token}"
                and lines[2] == f"AFTERLIGHT_BUILD {ledger['version']} {token}", "Unexpected motion identity")
        tokens.add(token)
        rows = [line for line in lines if line.startswith("AFTERLIGHT_TOUR ")]
        digest = sha(("\n".join(rows)+"\n").encode())
        require(len(rows) == 363 and lines[-1] == f"AFTERLIGHT_TOUR_END {token} {digest}",
                "Incomplete or corrupt motion ledger")
        for tick, row in enumerate(rows, 10):
            require(row.startswith(f"AFTERLIGHT_TOUR {token} tick={tick} mode={mode} "), "Shifted tick")
            fields = dict(entry.split("=") for entry in row.split(" GI=")[0].split()[2:])
            k = (tick-1) % PERIOD
            pose = tuple(fields[key] for key in ("eye", "lamp", "view", "projection"))
            require(seen.setdefault(k, pose) == pose, f"Inconsistent pose at tick {tick}")
    require(len({p[2] for p in seen.values()}) == PERIOD and len({p[3] for p in seen.values()}) == 1,
            "Unexpected view or projection sequence")
    for k, (eye, light, _, _) in seen.items():
        sample = result[k]
        actual = list(map(float, (eye+","+light).split(",")))
        expected = [*sample["position"], *sample["lamp"], sample["power"]]
        require(len(actual) == 7 and all(abs(x-y) < 2e-6 for x, y in zip(actual, expected)),
                f"Recorded pose differs from tour.go at k={k}")
        sample["position"], sample["lamp"] = actual[:3], actual[3:6]
    return result


def verify_glb(raw, objects):
    """Compare the exported data directly with Kaiju's packed import cache."""
    magic, version, length, count, kind = struct.unpack_from("<4sIII4s", raw)
    require((magic, version, length, kind) == (b"glTF", 2, len(raw), b"JSON"), "Invalid GLB header")
    info = json.loads(raw[20:20+count])
    start = 28+count
    require(raw[start-4:start] == b"BIN\0" and len(info["meshes"]) == len(objects), "Invalid GLB contents")

    def check(index, fmt, values):
        accessor = info["accessors"][index]
        view = info["bufferViews"][accessor["bufferView"]]
        expected = struct.pack("<"+str(len(values))+fmt, *values)
        offset = start+view.get("byteOffset", 0)
        require(accessor["componentType"] == (5126 if fmt == "f" else 5125) and
                not accessor.get("byteOffset") and not view.get("byteStride") and
                view["byteLength"] == len(expected) and raw[offset:offset+len(expected)] == expected,
                f"Kaiju mesh import mismatch at accessor {index}")

    for mesh, obj in zip(info["meshes"], objects):
        require(mesh["name"] == obj["name"] and len(mesh["primitives"]) == 1, "Unexpected submesh")
        prim = mesh["primitives"][0]
        require(prim["mode"] == 4, "Expected indexed triangles")
        for key, field in (("POSITION", "p"), ("NORMAL", "n"), ("TEXCOORD_0", "uv")):
            check(prim["attributes"][key], "f", [v for corner in obj["vertices"] for v in corner[field]])
        check(prim["indices"], "I", obj["indices"])


def verify_project(project, scene, settings, obj, stone):
    digests = {}

    def read(relative):
        data = (project/relative).read_bytes()
        digests[relative] = sha(data)
        return data

    require(read("Content/Gallery.obj") == obj and read("Content/Stone.png") == stone, "Different input assets")
    files = json.loads(read("Content/.kaiju.json"))["files"]
    mesh = files["Gallery.obj"]["id"]
    verify_glb(read(f".kaiju/meshes/{mesh}.glb"), scene["objects"])
    stage = json.loads(read("Content/Gallery.stage"))
    entities = {e["Name"]: e for e in stage["Entities"]}
    materials = {}
    for finish in scene["finishes"]:
        name = finish["name"]
        m = json.loads(read(f"Content/Finishes/{name}.material"))
        params = {p["id"]: p for p in m["Studio"]["document"]["parameters"]}
        base = files["Stone.png"]["id"] if name == "Limestone" else "square.png"
        require(params["baseMap"]["asset"] == base and params["ormMap"]["asset"] == "square.png"
                and params["tint"]["default"] == finish["tint"] and
                all(params[k]["default"] == [finish[k]] for k in ("roughness", "metallic")),
                "Different Studio parameters for " + name)
        materials[name] = m["ContentID"]
    for part in scene["objects"]:
        e = entities[part["name"]]
        require(e["P"] == part["position"] and e["R"] == [0]*3 and e["S"] == [1]*3 and
                stage["Meshes"][e["Mesh"]] == mesh+"#mesh="+e["Name"].lower() and
                stage["Materials"][e["Mat"]] == materials[part["finish"]],
                "Different Stage binding for " + part["name"])
    camera, lamp = entities["Visitor"], entities["Track lamp"]
    require(len(stage["Entities"]) == 25 and camera["P"] == settings["camera"] and
            camera["R"] == settings["rotation"] and lamp["P"] == settings["lamp"], "Different camera or light")
    for entity, key, fields in ((camera, "projection", ("travel", "turn")), (lamp, "light", ("stroke",))):
        params = {k: v for component in entity["Data"] for k, v in component["Fields"].items()}
        expected = dict(settings[key], period=PERIOD, **{k: settings[k] for k in fields})
        require(expected.items() <= params.items(), "Different settings for " + entity["Name"])
    return digests


def export(output, project=None):
    if output.exists():
        raise FileExistsError(output)
    require(sha(EVIDENCE.read_bytes()) == R8_SHA, "R8 archive identity changed")
    with zipfile.ZipFile(EVIDENCE) as archive:
        ledger = json.loads(archive.read(LEDGER))
    generator = runpy.run_path(str(TOOLS/"gallery.py"))
    with tempfile.TemporaryDirectory() as folder:
        work = Path(folder)
        generator["gallery"](work)
        generator["limestone"](work)
        obj, stone = (work/"Gallery.obj").read_bytes(), (work/"Stone.png").read_bytes()
    settings = rig((TOOLS/"stage.lua").read_text())
    scene = dict(objects=meshes(obj.decode("ascii"), generator["parts"]),
                 finishes=finishes((TOOLS/"material.lua").read_text()), frames=frames(settings, ledger))
    require({f["name"] for f in scene["finishes"]} == {o["finish"] for o in scene["objects"]},
            "Gallery finish bindings differ")
    sources = [Path(__file__).resolve(), EVIDENCE, *(TOOLS/name for name in
               ("gallery.py", "stage.lua", "material.lua", "gameplay/tour.go", "gameplay/pixels_android.go"))]
    payload = encode(scene)
    manifest = dict(format="kaiju-gallery-tour-v1", settings=settings,
                    coordinates="Kaiju metres, Y up, camera looks along -Z. Angles in degrees. UV0 unchanged.",
                    phase="frame k = (recorded tick - 1) modulo 360, blackout 324 through 359",
                    sources={p.relative_to(ROOT).as_posix(): sha(p.read_bytes()) for p in sources},
                    r8={k: ledger[k] for k in ("apk_sha256", "archive", "model", "version")},
                    inputs={"Gallery.obj": sha(obj)}, outputs={"Stone.png": sha(stone), "Gallery.json": sha(payload)},
                    sections={k: sha(encode(v)) for k, v in scene.items()},
                    project=verify_project(project, scene, settings, obj, stone) if project else None)
    output.mkdir(parents=True)
    (output/"Gallery.json").write_bytes(payload)
    (output/"Stone.png").write_bytes(stone)
    (output/"manifest.json").write_bytes(encode(manifest))
    return manifest


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--project", type=Path, help="Check a saved unjoined Gallery and its imported GLB.")
    args = parser.parse_args()
    print(json.dumps(export(args.output, args.project), indent=2))
