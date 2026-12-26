"""Prepare original ORCA source, then import separately in author.py."""
import argparse
from collections import defaultdict
from pathlib import Path
import json
import re

from convert import Model, Textures
from geometry import geometry
from inspect_source import inventory


def record(path, data):
    path.write_text(json.dumps(data, indent=2),encoding="utf-8")


def load(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


def prepare(args):
    output = args.project / "Imports"
    work = args.project / "Provenance"
    output.mkdir(exist_ok=True)
    work.mkdir(exist_ok=True)
    shared = args.scene == "Shared"
    selection = load(args.selection) if shared else None
    if shared:
        record(work / "selection.json",selection)
    # FBX names are unique within one file. Distinguish colliding Stage
    # names without changing the source key used for transforms and slots.
    duplicates = set(selection["Interior"]) & set(selection["Exterior"]) if shared else set()
    def stage_name(kind, name):
        return "Exterior "+name if kind == "Exterior" and name in duplicates else name
    groups = defaultdict(list)
    materials, objects, transforms = {}, {}, {}
    for label in ("Interior", "Exterior") if shared else (args.scene,):
        source = args.orca / f"Bistro{label}.fbx"
        d = inventory(source)
        transforms[label] = load(args.orca / f"{label}-world.json")
        mats = {m["id"]:m for m in d["materials"]}
        chosen = set(selection[label] if shared else transforms[label])
        for m in d["models"]:
            name = m["name"]
            if name not in chosen:
                continue
            chosen.remove(name)
            source_name = name
            name = stage_name(label, name)
            assert name not in objects and "offset" in m
            objects[name] = dict(source=label, sourceName=source_name, slots={}, ids=m["ids"])
            for slot, key in enumerate(m["ids"]):
                source_mat = mats[key]
                signature = tuple(sorted(source_mat["textures"].items()))
                if signature in materials:
                    prev = materials[signature]
                    for prop in ("Opacity","Emissive","DiffuseColor"):
                        assert source_mat["factors"][prop] == prev["factors"][prop]
                else:
                    materials[signature] = source_mat
                groups[signature].append((label, m, slot))
        assert not chosen, sorted(chosen)
    textures = Textures(args.archive, 1024 if shared else None)
    for name in ("LICENSE.txt", "README.txt", "CHANGELOG.txt"):
        (work/name).write_bytes(textures.archive.read("Bistro_v5_2/"+name))
    (work/"conversion.txt").write_text(
        "Amazon Lumberyard Bistro, ORCA, July 2017, CC BY 4.0. See README.txt and LICENSE.txt.\n"
        "Original Bistro_v5_2.zip. Kaiju conversion uses original FBX triangles, normals and UVs in metres.\n"
        "Blender world matrices, Y up. Exterior dimensions scaled by 1/1.6 for alignment.\n"
        "BC5 normals reconstructed for glTF. Studio PBR with original base, ORM and emission.\n"
        + ("Shared selection uses DDS mips up to 1024 pixels on each axis.\n" if shared else "Full source dimensions.\n"))
    out = []
    total = 0
    print("preparing", len(objects), "objects",len(groups),"material groups",flush=True)
    for group, (signature, parts) in enumerate(groups.items()):
        source_mat = materials[signature]
        label = re.sub("[^a-zA-Z0-9_]+", "_", source_mat["name"])[:65]
        stem = f"B{group:03}_{label}"
        target = Model(source_mat, textures, output)
        for index,(kind,m,slot) in enumerate(parts):
            obj = objects[stage_name(kind, m["name"])]
            with (args.orca/f"Bistro{kind}.fbx").open("rb") as f:
                center,tri,ids = geometry(f,m,transforms[kind][m["name"]])
            tri = tri[ids == slot]
            if kind == "Exterior":
                center /= 1.6
                tri[:,:,:3] /= 1.6
            assert len(tri) > 0
            node = f"p{index:04}"
            target.add(node,tri)
            obj["center"] = center.tolist()
            obj["slots"][slot] = dict(group=group, node=node, triangles=len(tri))
            total += len(tri)
        target.save(output/(stem+".glb"))
        out.append(dict(stem=stem, mat=source_mat, maps=target.maps, masked=target.masked, count=len(parts)))
        print(stem,len(parts),total,flush=True)
    if not shared:
        assert total == {"Interior":1046609, "Exterior":2832120}[args.scene]
    record(work / "textures.json", textures.manifest)
    record(work / "source.json", dict(scene=args.scene,objects=objects,groups=out,triangles=total))


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("scene", choices=["Interior","Exterior","Shared"])
    p.add_argument("archive",type=Path)
    p.add_argument("orca",type=Path)
    p.add_argument("project",type=Path)
    p.add_argument("--selection",type=Path)
    prepare(p.parse_args())
