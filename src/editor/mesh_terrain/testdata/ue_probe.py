"""Read live UE tool defaults and exercise two halves of one planar mesh.

Invoked only by TestTerrainUEProbe in a temporary, content-free project.
All geometry lives in transient objects. No editor assets or CDOs are edited.
"""
import json
import pathlib
import unreal


def defaults(name):
    klass = unreal.load_class(None, "/Script/MeshPartitionModelingToolset." + name)
    return unreal.get_default_object(klass)


def measure(mesh):
    area, _volume = unreal.GeometryScript_MeshQueries.get_mesh_volume_area(mesh)
    box = unreal.GeometryScript_MeshQueries.get_mesh_bounding_box(mesh)
    return {
        "area": area / 10000,
        "faces": mesh.get_triangle_count(),
        "bounds": [coord / 100 for coord in (box.min.x, box.min.y, box.max.x, box.max.y)],
    }


def rectangle(width, depth):
    mesh = unreal.DynamicMesh()
    unreal.GeometryScript_Primitives.append_rectangle_xy(
        mesh, unreal.GeometryScriptPrimitiveOptions(), unreal.Transform(),
        width * 100, depth * 100, 0, 0)
    return mesh


root = pathlib.Path(unreal.Paths.convert_relative_path_to_full(unreal.Paths.project_dir()))
fixture = json.loads((root / "fixture.json").read_text())
palette = {}
for path, fields in json.loads((root / "palette.json").read_text()).items():
    obj = unreal.get_default_object(unreal.load_class(None, "/Script/" + path))
    palette[path] = {}
    for key in fields:
        value = obj
        for part in key.split("."):
            value = value.get_editor_property(part)
        palette[path][key] = float(value)
expand = defaults("ExpandToolProperties")
spline = unreal.get_default_object(unreal.load_class(None, "/Script/MeshModelingToolsEditorOnlyExp.DrawSplineToolProperties"))
resection = defaults("MeshPartitionResectionToolProperties")
layout = resection.get_editor_property("SectionLayout")
report = {
    "engine": unreal.SystemLibrary.get_engine_version(),
    "palette": palette,
    "expand_steps": expand.get_editor_property("NumSteps"),
    "expand_step_m": expand.get_editor_property("StepSize") / 100,
    "expand_even": expand.get_editor_property("bAdjustToExtrudeEvenly"),
    "expand_corner": expand.get_editor_property("CornerThresholdDegrees"),
    "expand_mirror": expand.get_editor_property("bShouldMirrorCorners"),
    "expand_min_span": expand.get_editor_property("MinSpanSize"),
    "expand_neighbor": expand.get_editor_property("bUseUnselectedForFrames"),
    "spline_spacing": spline.get_editor_property("MinPointSpacing") / 100,
    "spline_offset": spline.get_editor_property("ClickOffset") / 100,
    "spline_fit": spline.get_editor_property("bFitToSurface"),
    "spline_fit_limit": spline.get_editor_property("MaxNewPoints"),
    "spline_tolerance": spline.get_editor_property("DistanceThreshold") / 100,
    "merge_weld": defaults("MergeToolProperties").get_editor_property("bWeldEdges"),
    "resection_weld": resection.get_editor_property("bWeldEdges"),
    "resection_layout": [layout.x, layout.z, layout.y],
    "samples": [],
}
for width, depth in fixture:
    row = [measure(rectangle(width, depth))]
    for flip in (False, True):
        mesh = rectangle(width, depth)
        options = unreal.GeometryScriptMeshPlaneCutOptions()
        options.fill_holes = False
        options.fill_spans = False
        options.flip_cut_side = flip
        plane = unreal.Transform(rotation=unreal.Rotator(pitch=90))
        unreal.GeometryScript_MeshBooleans.apply_mesh_plane_cut(mesh, plane, options)
        row.append(measure(mesh))
    report["samples"].append(row)

(root / "probe.json").write_text(json.dumps(report))
