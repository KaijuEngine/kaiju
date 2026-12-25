"""Author the fixed P1 receiver comparison in a new, isolated Afterlight project.

python -B tools/gi-production/textured.py kaiju-gi-general.exe .cache/gi-general-textured
Pass --check to change and restore authoring values, compare matching Play
and production captures and record both checkpoints in the new project.
"""
import argparse
import json
from math import cos, hypot, sin, tau
import os
from pathlib import Path
import struct
import subprocess
import zlib

import author

HERE = Path(__file__).resolve().parent
MAPS = ("Glaze.png", "Relief.png", "Finish.png")


def ceramic(path, radius_at_waist=.46):
    """Turn a stepped profile into a closed indexed mesh with a repeated UV seam."""
    profile = [(0, .24), (.05, .28), (.11, .27), (.28, .40), (.55, radius_at_waist),
               (.76, .41), (.99, .23), (1.10, .18), (1.15, .21), (1.20, .20)]
    sides = 16
    positions, normals, tangents, uv, colors, indices = [], [], [], [], [], []

    def vertex(position, normal, tangent, texcoord):
        y = position[1] / profile[-1][0]
        positions.append(position)
        normals.append(normal)
        tangents.append(tangent)
        uv.append(texcoord)
        colors.append((.7 + .3*y, .8 + .2*y, 1, 1))

    for j, (y, radius) in enumerate(profile):
        y0, r0 = profile[max(0, j-1)]
        y1, r1 = profile[min(j+1, len(profile)-1)]
        dy, dr = y1-y0, r1-r0
        length = hypot(dy, dr)
        for i in range(sides+1):
            theta = tau * (i % sides) / sides
            x, z = cos(theta), sin(theta)
            vertex((radius*x, y, radius*z), (dy*x/length, -dr/length, dy*z/length),
                   (-z, 0, x, 1), (2*i/sides, 1-y/profile[-1][0]))
            if j and i:
                a = (j-1)*(sides+1) + i-1
                b = a + sides+1
                indices.extend((a, b, b+1, a, b+1, a+1))
    # Separate cap vertices keep the normals discontinuous at the two rims.
    for sign, (y, radius) in ((-1, profile[0]), (1, profile[-1])):
        center = len(positions)
        for i in range(-1, sides):
            theta = tau*i/sides
            x, z = (0, 0) if i == -1 else (cos(theta), sin(theta))
            vertex((radius*x, y, radius*z), (0, sign, 0),
                   (1, 0, 0, -sign), (.5+x/2, .5+z/2))
        for i in range(sides):
            a, b = center+1+i, center+1+(i+1) % sides
            indices.extend((center, a, b) if sign < 0 else (center, b, a))

    data, views, accessors = bytearray(), [], []

    def attribute(values, kind, fmt, **extras):
        start = len(data)
        for value in values:
            data.extend(struct.pack("<"+fmt, *value))
        views.append(dict(buffer=0, byteOffset=start, byteLength=len(data)-start))
        accessors.append(dict(bufferView=len(views)-1, type=kind, count=len(values),
                              componentType=5123 if fmt == "H" else 5126, **extras))
        return len(accessors)-1

    attrs = dict(POSITION=attribute(positions, "VEC3", "3f",
                                    min=list(map(min, zip(*positions))), max=list(map(max, zip(*positions)))),
                 NORMAL=attribute(normals, "VEC3", "3f"),
                 TANGENT=attribute(tangents, "VEC4", "4f"),
                 TEXCOORD_0=attribute(uv, "VEC2", "2f"),
                 COLOR_0=attribute(colors, "VEC4", "4f"))
    primitive = dict(attributes=attrs, indices=attribute([(i,) for i in indices], "SCALAR", "H"))
    gltf = dict(asset=dict(version="2.0"), scene=0, scenes=[dict(nodes=[0])],
                nodes=[dict(name="Ceramic", mesh=0)], meshes=[dict(name="Ceramic", primitives=[primitive])],
                accessors=accessors, bufferViews=views, buffers=[dict(byteLength=len(data))])
    header = json.dumps(gltf, separators=(",", ":")).encode("ascii")
    header += b" " * (-len(header) % 4)
    path.write_bytes(struct.pack("<4sIII4s", b"glTF", 2, 28+len(header)+len(data), len(header), b"JSON")
                     + header + struct.pack("<I4s", len(data), b"BIN\0") + data)
    return len(indices)//3


def textures(folder):
    """Produce independently varying base color, tangent normal and linear ORM."""
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    size = 128
    planes = [bytearray() for _ in MAPS]
    for y in range(size):
        for plane in planes:
            plane.append(0)
        for x in range(size):
            u, v = tau*x/size, tau*y/size
            stripe = cos(3*v + .65*sin(4*u))
            planes[0].extend((244, 203, 129) if stripe > .7 else (74, 167, 184))
            nx, ny = .18*sin(8*u), .12*cos(6*v)
            nz = (1-nx*nx-ny*ny)**.5
            planes[1].extend(round(127.5*(1+a)) for a in (nx, ny, nz))
            planes[2].extend((round(238+17*cos(4*v)), round(153+78*sin(4*u+v)), 62 if stripe > .7 else 0))
    for name, plane in zip(MAPS, planes):
        png = b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 2, 0, 0, 0))
        (folder/name).write_bytes(png + chunk(b"IDAT", zlib.compress(plane)) + chunk(b"IEND", b""))


def add_pair(editor, root, check=False):
    def command(*args, env=None, **params):
        cli = [editor, *args, "--project", root]
        if params:
            cli.extend(["--params", json.dumps(params, separators=(",", ":"))])
        return json.loads(subprocess.check_output(cli, cwd=editor.parent, env=env))

    print(command("validate"))
    folder = root / "Imports"
    faces = ceramic(folder / "Ceramic.glb")
    textures(folder)
    for name in ("Ceramic.glb", *MAPS):
        plan = command("eval", "return kaiju.assets.plan_import(kaiju.params())",
                       source="Imports/" + name)["value"]
        if plan["dependencies"] or plan["path"] != "Content/" + name:
            raise ValueError(plan)
        command("eval", "return kaiju.assets.import(kaiju.params())", "--allow-save",
                source=plan["source"], revision=plan["revision"])
    expected = 12*len(author.gallery.parts) + 2*faces
    (root/"src/gameplay/textured.go").write_text(
        "//go:build surfacegi\n\npackage gameplay\n\n"
        f"func init() {{ ExpectedFaces = {expected} }}\n", encoding="utf-8")
    print("expected triangles", expected)

    # The GLB contains no material. Inspect the importer fallback, seed the
    # stock PBR graph as in author.py and recook it under the original ID.
    path = "Content/Ceramic_mat.material"
    native = command("eval", f'return kaiju.assets.get("{path}")')["value"]
    if native["material"]["Shader"] != "basic.shader" or native["material"]["Textures"]:
        raise ValueError(native)
    source = (root/"Content/Finishes/Plaster.material").read_text(encoding="utf-8")
    seeded = source.replace(json.loads(source)["ContentID"], native["id"])
    (root/path).write_text(seeded, encoding="utf-8")

    def studio(mode, changed=False):
        extra = [] if mode == "verify" else ["--allow-save"]
        return command("run", HERE/"textured.lua", *extra, mode=mode, changed=changed)["value"]

    for mode in ("cook", "place", "verify"):
        print(studio(mode))
    print(command("validate"))
    if check:
        from PIL import Image

        for changed in (True, False):
            # Reimport a widened profile and then restore it, preserving both
            # placements and their different bindings on the same mesh.
            ceramic(folder/"Ceramic.glb", .50 if changed else .46)
            review = dict(id="Content/Ceramic.glb", source="Imports/Ceramic.glb")
            plan = command("eval", "return kaiju.assets.plan_reimport(kaiju.params())", **review)["value"]
            if (not plan["canApply"] or not plan["sourceChanged"] or plan["incoming"] != ["ceramic"]
                    or {e["name"] for e in plan["instances"]} != {"Stock ceramic", "Studio ceramic"}):
                raise ValueError(plan)
            command("eval", "return kaiju.assets.reimport(kaiju.params())", "--allow-save",
                    revision=plan["revision"], **review)
            for mode in ("material", "texture", "stage", "verify"):
                print(studio(mode, changed))
            print(command("validate"))
            out = root / "build" / f"round-{changed}"
            result = command("test", HERE/"textured_play.lua", "--launch", "--checkpoints", out,
                             "--update-checkpoints", env=dict(os.environ, AFTERLIGHT_ROUTE="lamp"))
            pose = result["value"]
            if pose["changed"] != changed:
                raise ValueError(pose)
            # Preview only. Apply the measured lamp pose without saving it.
            command("eval", 'kaiju.stage.current():get("Track lamp").position=kaiju.params().lamp',
                    "--target", "production", "--camera", "Visitor", "--width", "1280",
                    "--height", "720", "--out", out/"preview.png", lamp=pose["lamp"])
            with Image.open(out/"ceramics.png") as played, Image.open(out/"preview.png") as preview:
                if played.size != (1280, 720) or played.size != preview.size or (
                        played.convert("RGB").tobytes() != preview.convert("RGB").tobytes()):
                    raise ValueError(f"Play differs from the production preview in {out}")
            print("Matching Play and production preview", pose)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("editor", type=Path)
    parser.add_argument("project", type=Path)
    parser.add_argument("--check", action="store_true", help="Run edit, restore and Play checks (needs Pillow)")
    args = parser.parse_args()
    editor, root = args.editor.resolve(), args.project.resolve()
    author.author(editor, root, door=True)
    add_pair(editor, root, args.check)
