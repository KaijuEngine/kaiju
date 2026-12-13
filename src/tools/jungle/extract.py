"""Run with Blender 5.3 --background --factory-startup --disable-autoexec."""
import argparse
import hashlib
import json
import math
from pathlib import Path
import struct
import sys
import traceback
import zipfile

import bpy
import numpy as np


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def unpack(archive, root):
    # Only reuse a completed extraction of this exact source.
    sha = digest(archive)
    marker = root / "source.sha256"
    if marker.exists() and marker.read_text() == sha:
        return sha
    root.mkdir(parents=True, exist_ok=False)
    with zipfile.ZipFile(archive) as z:
        for entry in z.infolist():
            name = entry.filename
            if not name.startswith(("JungleRuins/Blender/", "JungleRuins/textures/",
                                    "JungleRuins/Render_", "JungleRuins/credits_license.txt")):
                continue
            if not (root / name).resolve().is_relative_to(root):
                raise ValueError(name)
            z.extract(entry, root)
    marker.write_text(sha)
    return sha


def node_graph(tree, root):
    nodes = []
    for n in tree.nodes:
        if n.type == "FRAME":
            continue
        node = dict(name=n.name, type=n.type, inputs={})
        for socket in n.inputs:
            if socket.is_linked:
                link = socket.links[0]
                value = dict(node=link.from_node.name, output=link.from_socket.identifier)
            elif hasattr(socket, "default_value"):
                value = socket.default_value
                if not isinstance(value, (int, float, str, bool)):
                    value = list(value)
            else:
                continue
            node["inputs"][socket.identifier] = value
        if n.type == "TEX_IMAGE" and n.image:
            im = n.image
            if im.packed_file or not im.filepath:
                folder = root / "embedded"
                folder.mkdir(exist_ok=True)
                path = folder / f"{list(bpy.data.images).index(im)}.png"
                if im.packed_file:
                    path = path.with_suffix("." + im.file_format.lower())
                    if not path.exists():
                        path.write_bytes(im.packed_file.data)
                else:
                    im.save(filepath=str(path))
            else:
                path = Path(bpy.path.abspath(im.filepath, library=im.library)).resolve(strict=True)
            node.update(path=path.relative_to(root).as_posix(), colorSpace=im.colorspace_settings.name,
                        alphaMode=im.alpha_mode, interpolation=n.interpolation, extension=n.extension)
        for attr in ("target", "is_active_output", "space", "uv_map", "sky_type", "sun_disc",
                     "sun_elevation", "sun_rotation", "sun_size", "sun_intensity", "altitude",
                     "air_density", "aerosol_density", "ozone_density", "sun_direction",
                     "turbidity", "ground_albedo"):
            if hasattr(n, attr):
                v = getattr(n, attr)
                node[attr] = list(v) if attr == "sun_direction" else v
        nodes.append(node)
    return nodes


def material_record(mat, root):
    alpha = any(n.type == "BSDF_PRINCIPLED" and n.inputs["Alpha"].is_linked
                for n in mat.node_tree.nodes)
    return dict(name=mat.name, library=mat.library.name if mat.library else "",
                alphaLinked=alpha, backfaceCulling=mat.use_backface_culling,
                nodes=node_graph(mat.node_tree, root))


def read_array(items, field, width, dtype="<f4"):
    a = np.empty((len(items), width), dtype=dtype)
    items.foreach_get(field, a.ravel())
    return a


def y_up(a):
    a[:, [1, 2]] = a[:, [2, 1]]
    a[:, 2] *= -1
    return a


def write_mesh(file, obj, material_ids):
    mesh = obj.data
    # Geometry Nodes emitters can remain in the graph with no surface.
    # Keep the transform and prototype ID for census parity.
    if not len(mesh.loop_triangles):
        return dict(name=obj.name, offset=file.tell(), corners=0, triangles=0,
                    uvLayers=[], sections=[], placements=0, low=[0]*3, high=[0]*3)
    positions = y_up(read_array(mesh.vertices, "co", 3))
    indices = read_array(mesh.loops, "vertex_index", 1, "<i4").ravel()
    normals = y_up(read_array(mesh.corner_normals, "vector", 3))
    uvs = sorted(mesh.uv_layers, key=lambda layer: not layer.active_render)
    vertices = np.empty((len(indices), 6 + 2 * len(uvs)), "<f4")
    vertices[:, :3] = positions[indices]
    vertices[:, 3:6] = normals
    for j, layer in enumerate(uvs):
        vertices[:, 6+2*j:8+2*j] = read_array(layer.uv, "vector", 2)
    if not np.isfinite(vertices).all():
        raise ValueError(f"Nonfinite vertices in {obj.name}")
    triangles = read_array(mesh.loop_triangles, "loops", 3, "<i4")
    slots = read_array(mesh.loop_triangles, "material_index", 1, "<i4").ravel()
    sections = []
    for slot, count in zip(*np.unique(slots, return_counts=True)):
        mat = obj.material_slots[int(slot)].material if obj.material_slots else None
        sections.append(dict(slot=int(slot), material=material_ids[mat.original] if mat else -1,
                             triangles=int(count)))
    offset = file.tell()
    vertices.tofile(file)
    triangles[np.argsort(slots, kind="stable")].tofile(file)
    return dict(name=obj.name, offset=offset, corners=len(indices), triangles=len(triangles),
                uvLayers=[uv.name for uv in uvs], sections=sections, placements=0,
                low=positions.min(axis=0).tolist(), high=positions.max(axis=0).tolist())


INSTANCE = np.dtype([("mesh", "<u4"), ("rows", "<f4", (3, 4))])
CELL_SIZE = 32


def partition(root, meshes):
    raw = root / "placements.tmp"
    records = np.fromfile(raw, dtype=INSTANCE)
    rows = records["rows"]
    # Blender (x,y,z) -> Kaiju (x,z,-y), conjugate the affine transform.
    rows[:, [1, 2]] = rows[:, [2, 1]]
    rows[:, 2] *= -1
    rows[:, :, [1, 2]] = rows[:, :, [2, 1]]
    rows[:, :, 2] *= -1
    if not np.isfinite(rows).all():
        raise ValueError("Invalid instance transform")
    low = np.array([m["low"] for m in meshes], dtype=np.float64)
    high = np.array([m["high"] for m in meshes], dtype=np.float64)
    # Use transformed prototype bounds, including nonuniform scale and shear.
    centers = np.einsum("ijk,ik->ij", rows[:, :, :3], ((low+high)*0.5)[records["mesh"]])
    centers += rows[:, :, 3]
    extents = np.einsum("ijk,ik->ij", np.abs(rows[:, :, :3]), ((high-low)*0.5)[records["mesh"]])
    xyz = np.floor(centers / CELL_SIZE).astype("<i4")
    order = np.lexsort((records["mesh"], xyz[:, 2], xyz[:, 1], xyz[:, 0]))
    xyz = xyz[order]
    starts = np.r_[0, 1 + np.flatnonzero(np.any(xyz[1:] != xyz[:-1], axis=1))]
    counts = np.diff(np.r_[starts, len(order)])
    lo = np.minimum.reduceat((centers-extents)[order], starts, axis=0)
    hi = np.maximum.reduceat((centers+extents)[order], starts, axis=0)
    cells = np.empty(len(starts), dtype=[("xyz", "<i4", 3), ("count", "<u4"),
                                         ("low", "<f4", 3), ("high", "<f4", 3)])
    cells["xyz"], cells["count"] = xyz[starts], counts
    cells["low"] = np.nextafter(lo.astype("<f4"), -np.inf)
    cells["high"] = np.nextafter(hi.astype("<f4"), np.inf)
    records[order].tofile(root / "instances.bin")
    cells.tofile(root / "cells.bin")
    raw.unlink()
    return len(starts)


def camera_record(scene, dg):
    cam = scene.camera.evaluated_get(dg)
    data = cam.data
    r = scene.render
    if (data.type != "PERSP" or data.shift_x or data.shift_y or
            r.pixel_aspect_x != r.pixel_aspect_y):
        raise ValueError("Jungle benchmark requires a centered, square-pixel perspective camera")
    projection = cam.calc_matrix_camera(dg, x=r.resolution_x, y=r.resolution_y,
                                        scale_x=r.pixel_aspect_x, scale_y=r.pixel_aspect_y)
    basis = y_up(np.asarray(cam.matrix_world, dtype=float)[:3].T.copy())
    right, up, back, eye = basis
    # Blender camera scale does not change field of view or dolly distance.
    lengths = np.linalg.norm(basis[:3], axis=1)
    if not np.allclose(lengths, 1, rtol=1e-6):
        basis[:3] /= lengths[:, None]
    if not np.allclose(np.cross(right, up), back, atol=1e-5):
        raise ValueError("Invalid camera basis")
    # Deterministic closed dolly. Frame zero is the authored camera.
    path = []
    for i in range(120):
        angle = math.tau * i / 120
        point = eye + 2 * math.sin(angle) * right - (1 - math.cos(angle)) * back
        path.append(dict(eye=point.tolist(), forward=(-back).tolist(), up=up.tolist()))
    return dict(name=cam.name, lens=data.lens, width=r.resolution_x, height=r.resolution_y,
                near=data.clip_start, far=data.clip_end, projection=[list(row) for row in projection],
                verticalFOV=math.degrees(2 * math.atan(1 / projection[1][1])), path=path)


def asset_inventory(manifest, root):
    # These images are artist references, not camera-matched render outputs.
    refs = sorted(p.relative_to(root).as_posix()
                  for p in (root / "JungleRuins").glob("Render_*.png"))
    if not refs:
        raise ValueError("Missing Jungle Ruins reference images")
    credits = "JungleRuins/credits_license.txt"
    paths = {credits, *refs}
    for graph in [manifest["sky"], *(m["nodes"] for m in manifest["materials"])]:
        paths.update(n["path"] for n in graph if "path" in n)
    # These are the actual linear PNGs sampled by the Go renderer. Checking
    # just the source EXRs cannot detect missing or stale converted maps.
    linear = [(Path("linear") / name).with_suffix(".png").as_posix()
              for name in sorted(paths) if name.endswith(".exr")]
    manifest.update(referenceImages=refs, credits=credits,
                    assetSHA256={name: digest(root / name) for name in sorted(paths)},
                    linearSHA256={name: digest(root / name) for name in linear})


def export(dg, root, sha):
    if dg.mode != "RENDER":
        raise RuntimeError("Viewport geometry would omit the scatter")
    scene = bpy.context.scene
    missing = [lib.name for lib in bpy.data.libraries if lib.is_missing]
    if missing:
        raise ValueError(f"Missing linked libraries: {missing}")
    if scene.frame_current != 0 or scene.unit_settings.scale_length != 1:
        raise ValueError("Expected the original frame 0 scene in meters")
    materials = list(bpy.data.materials)
    ids = {m: i for i, m in enumerate(materials)}
    manifest = dict(version=1, sourceSHA256=sha, blender=bpy.app.version_string,
                    frame=scene.frame_current, units=scene.unit_settings.scale_length,
                    camera=camera_record(scene, dg), sky=node_graph(scene.world.node_tree, root),
                    viewTransform=scene.view_settings.view_transform, exposure=scene.view_settings.exposure,
                    materials=[material_record(m, root) for m in materials], cellSize=CELL_SIZE)
    print("Camera", manifest["camera"]["path"][0], flush=True)
    meshes, keys = [], {}
    pack = struct.Struct("<I12f").pack
    with (root / "meshes.bin").open("wb") as file, (root / "placements.tmp").open("wb") as out:
        count = 0
        for inst in dg.object_instances:
            obj = inst.object
            if obj.type != "MESH" or not inst.show_self:
                continue
            key = obj.data.as_pointer()
            if key not in keys:
                keys[key] = len(meshes)
                meshes.append(write_mesh(file, obj, ids))
            idx = keys[key]
            m = inst.matrix_world
            out.write(pack(idx, *m[0], *m[1], *m[2]))
            meshes[idx]["placements"] += 1
            count += 1
            if count % 1000000 == 0:
                print(count, "placements", len(meshes), "prototypes", flush=True)
    if not count or (root / "placements.tmp").stat().st_size != count * INSTANCE.itemsize:
        raise ValueError("Incomplete render graph")
    cells = partition(root, meshes)
    totals = dict(instances=count, cells=cells, prototypes=len(meshes),
                  triangles=sum(m["triangles"] for m in meshes),
                  expanded=sum(m["triangles"]*m["placements"] for m in meshes))
    print(totals, flush=True)
    asset_inventory(manifest, root)
    manifest.update(meshes=meshes, totals=totals,
                    sha256={f: digest(root / f) for f in ("cells.bin", "instances.bin", "meshes.bin")})
    temp = root / "scene.tmp"
    temp.write_text(json.dumps(manifest, indent=2, allow_nan=False), encoding="utf-8")
    temp.rename(root / "scene.json")


def bake_tree_maps(root, directory):
    # The palm trunk uses DWAA-compressed OpenEXR. Keep the source and graph
    # intact and let Blender write linear UNORM sidecars for the Go importer.
    raw = bpy.data.scenes.new("Linear data maps")
    raw.view_settings.view_transform = "Raw"
    raw.render.image_settings.file_format = "PNG"
    raw.render.image_settings.color_mode = "RGB"
    raw.render.image_settings.color_depth = "8"
    raw.render.dither_intensity = 0
    for source in sorted((root / "JungleRuins/textures/Trees").glob("*.exr")):
        target = directory / "linear" / source.relative_to(root).with_suffix(".png")
        target.parent.mkdir(parents=True, exist_ok=True)
        image = bpy.data.images.load(str(source), check_existing=False)
        try:
            image.colorspace_settings.name = "Non-Color"
            image.save_render(filepath=str(target), scene=raw)
            print("Baked", target, flush=True)
        finally:
            bpy.data.images.remove(image)
    bpy.data.scenes.remove(raw)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("archive", type=Path, nargs="?")
    parser.add_argument("directory", type=Path)
    parser.add_argument("--bake-exr", type=Path, metavar="OUTPUT",
                        help="Only prepare linear sidecars for an existing extraction")
    args = parser.parse_args(sys.argv[sys.argv.index("--")+1:])
    if bpy.app.version[:2] != (5, 3):
        raise RuntimeError("Use Blender 5.3")
    root = args.directory.resolve()
    if args.bake_exr is not None:
        bake_tree_maps(root, args.bake_exr.resolve())
        return
    if not args.archive:
        parser.error("archive is required for a new extraction")
    if (root / "scene.json").exists():
        raise FileExistsError("Use a new directory for another dataset")
    sha = unpack(args.archive, root)
    bake_tree_maps(root, root)
    source = root / "JungleRuins/Blender/JungleRuins_Main.blend"
    bpy.ops.wm.open_mainfile(filepath=str(source), load_ui=False, use_scripts=False)
    bpy.context.scene.frame_set(0)

    class Extract(bpy.types.RenderEngine):
        bl_idname = "KAIJU_EXTRACT"
        bl_label = "Kaiju extract"

        def render(self, dg):
            try:
                export(dg, root, sha)
            except Exception:
                traceback.print_exc()
                return
            self.end_result(self.begin_result(0, 0, 1, 1))

    bpy.utils.register_class(Extract)
    bpy.context.scene.render.engine = Extract.bl_idname
    bpy.ops.render.render(write_still=False)
    if not (root / "scene.json").is_file():
        raise RuntimeError("Extraction failed")


if __name__ == "__main__":
    main()
