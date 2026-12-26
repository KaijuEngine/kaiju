"""Select whole Bistro 5.2 FBX models for the two-device entrance replay.

Pass a directory containing Bistro{Interior,Exterior}.fbx and the matching
{Interior,Exterior}-world.json surveys, followed by an output directory.
The latter receives selection.json (original FBX model names) and a separate
inventory of placement decisions. The importer must also apply the exterior
scale to positions and translations. No lighting data is generated here.
Use --initial for the original cut or --first-expansion for the dining
area revision before the denser direct shadow test.
"""
import argparse
import json
from pathlib import Path

import numpy as np

from geometry import array
from inspect_source import inventory, items


DOOR = np.array([-.79012, 1.8, -.95413])
# Door tangent, world up and inward normal in Kaiju coordinates.
FRAME = np.array([[.42477712, 0., .90529796], [0., 1., 0.], [.90529796, 0., -.42477712]])
SCALE = {"Interior": 1., "Exterior": 1 / 1.6}
TOTALS = {"Interior": 1046609, "Exterior": 2832120}

# Whole-model extensions from the camera and shadow ray audit. These are
# FBX model names, independent of material names or import order. Several
# meshes have the same name in both sources, but at different locations.
EXTERIOR_SUPPORT = {
    "Paris_StreetPivot_018_6387", "Paris_SidewalkBarrier_01A3_6175",
    "Paris_PlantPot_01A3_6141", "Lantern_Wind_24", "Paris_flowers_01e1_6053",
    "Paris_Flowers_01a1_5995", "bux_hedge_ball_small_3943",
    "paris_building_11_5577", "paris_building_11_5549",
    "paris_building_10_5489", "paris_building_10_5471",
    "paris_building_09_5467", "paris_building_09_5465", "paris_building_09_5455",
    "paris_building_09_5449", "paris_building_09_5443", "paris_building_09_5441",
    "paris_building_09_5433", "Paris_Building_08_paris_building_08_5373",
    "Paris_Building_08_paris_building_08_5369", "paris_building_07_5327",
    "paris_building_03_4945", "paris_building_02_4905",
    "Paris_BistroAwning_02B7_4127", "Paris_BistroAwning_02B_4113",
    "paris_Bistroawning_4105", "paris_Bistroawning_4099",
}
BOTTOM = "Paris_Building_01_paris_building_01_bottom_"
EXTERIOR_SUPPORT.update(BOTTOM + str(i) for i in (4903, 4887, 4885, 4869))
# Retain the six exterior fixtures present in the measured expanded cut.
# Their interior namesakes are unrelated facade pieces, not extra lights.
FIXTURES = {BOTTOM + str(i) for i in (42, 62, 70, 71, 99, 110)}

# Additional camera hits and shadow casters for receivers within eight
# meters. The curtains across the street block a moving sun direction.
NEARBY = {
    "Interior": (
        "Bistro_Research_Interior_Paris_Chair_02_2372",
        "Bistro_Research_Interior_Paris_Chair_04__2414",
    ),
    "Exterior": (
        "Lantern_Wind_21",
        "Bistro_Research_Exterior_Paris_Streetlight_Glass_01a_6313",
        "Bistro_Research_Exterior_Paris_Chair_01_Mesh_02___9__5949",
        "Bistro_Research_Exterior_paris_building_09_5451",
        "Bistro_Research_Exterior_Paris_Ashtray_01_mesh___10__4077",
        "Bistro_Research_Exterior_Paris_Ashtray_01_mesh__4075",
    ),
}


def models(directory, scene):
    path = directory / f"Bistro{scene}.fbx"
    transforms = json.loads((directory / f"{scene}-world.json").read_text())
    with path.open("rb") as f:
        for model in inventory(path)["models"]:
            if "offset" not in model:
                continue
            name = model["name"]
            f.seek(model["offset"])
            fields = {}
            for label, _, _ in items(f):
                if label in ("Vertices", "PolygonVertexIndex"):
                    fields[label] = array(f).reshape(-1, 3)
            indices = fields["PolygonVertexIndex"]
            if np.any(indices[:, 2] >= 0) or np.any(indices[:, :2] < 0):
                raise ValueError(f"{name} contains a non-triangle")
            transform = transforms[name]
            local = fields["Vertices"] - model.get("pivot", 0)
            if not np.allclose(local[:4], transform["points"], atol=.0001):
                raise ValueError(f"{name} has an unexpected pivot")
            matrix = np.asarray(transform["world"])
            world = (local @ matrix[:3, :3].T + matrix[:3, 3]) * SCALE[scene]
            yield name, world, indices, model["slots"]


def choose(scene, name, vertices, faces, slots):
    p = (vertices - DOOR) @ FRAME.T
    lo, hi = p.min(0), p.max(0)
    distance = np.linalg.norm(np.clip(0., lo, hi))
    if scene == "Interior":
        if distance <= 4.75:
            return "entrance and furnished dining area"
        if name.startswith("Bistro_Research_Exterior") or "paris_building_01_interior" in name:
            return "room envelope, trim and bar"
        if "Ceiling_Light_" in name or "Wall_Light" in name:
            return "offscreen light fixtures"
    else:
        # Use the interior's open lattice. The exterior door sits slightly
        # off that plane and its separate glass would seal the apertures.
        if name == "dOORS_2" or ("building_01_bottom" in name and "MASTER_Glass_Exterior" in slots):
            return None
        if distance <= 4.5:
            return "street, awning, signs, foliage and terrace"
        # Keep additional shell pieces around the street facing the door.
        # The distant ornate facades are outside this initial cut. Compare
        # visibility and reflected light against full scenes before use.
        if (lo[2] < 0 and hi[2] > -25 and hi[1] > 2.7 and min(abs(lo[0]), abs(hi[0])) < 7
                and "building_" in name and len(faces) < 5000):
            return "offscreen roof and facade coverage"
    return None


def extend(scene, name, vertices):
    center = (vertices.min(0) + vertices.max(0)) * .5
    if scene == "Interior":
        # The initial sphere omitted the second table and several chairs
        # casting shadows into the table view. Include the full cluster.
        if center[0] < 7.4 and -8.6 < center[2] < .25:
            return "second dining cluster and bar cart"
        if "CeilingFan" in name:
            return "ceiling fan assembly"
    else:
        terrace = ("Paris_Chair", "Paris_Table", "Paris_NapkinHolder", "Paris_LiquorBottle")
        if any(t in name for t in terrace) and np.linalg.norm((center - DOOR)[[0, 2]]) < 8:
            return "adjacent terrace seating"
        model = name.removeprefix("Bistro_Research_Exterior_")
        if model in EXTERIOR_SUPPORT:
            return "street occluders, reflected surfaces and background"
        if model in FIXTURES:
            return "exterior fixtures"
    return None


def select(directory, output, initial=False, first_expansion=False):
    selection, decisions, shell = {}, {}, {}
    for scene in SCALE:
        selected = selection[scene] = []
        records = decisions[scene] = {}
        total = kept = 0
        for name, vertices, faces, slots in models(directory, scene):
            total += len(faces)
            reason = choose(scene, name, vertices, faces, slots)
            if not initial and reason is None:
                reason = extend(scene, name, vertices)
                if not first_expansion and name in NEARBY[scene]:
                    reason = "nearby camera or direct shadow coverage"
            if scene == "Interior" and name.startswith("Bistro_Research_Exterior"):
                shell[name] = (vertices, faces)
            if scene == "Exterior":
                # Verify all vertex positions and original triangle order,
                # including repeated faces. Bounds alone are ambiguous.
                copies = [k for k, (p, f) in shell.items()
                          if p.shape == vertices.shape and np.array_equal(f, faces)
                          and np.max(np.abs(vertices - p)) < .0001]
                if copies:
                    records[name] = {"sameGeometryAs": copies}
                    continue
            if reason:
                selected.append(name)
                kept += len(faces)
                records[name] = {"triangles": len(faces), "materials": slots, "reason": reason}
        if total != TOTALS[scene]:
            raise ValueError(f"unexpected triangle count in {scene} source: {total}")
        if not initial and not first_expansion:
            # Preserve import order of the measured first expansion.
            for name in NEARBY[scene]:
                selected.remove(name)
                selected.append(name)
        print(scene, len(selected), "models,", kept, "of", total, "source triangles")
    output.mkdir(exist_ok=True, parents=True)
    (output / "selection.json").write_text(json.dumps(selection, indent=2), encoding="utf-8")
    report = {"scale": SCALE, "sourceTriangles": TOTALS, "decisions": decisions}
    (output / "selection-report.json").write_text(json.dumps(report, indent=2), encoding="utf-8")


if __name__ == "__main__":
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("source", type=Path)
    args.add_argument("output", type=Path)
    revisions = args.add_mutually_exclusive_group()
    revisions.add_argument("--initial", action="store_true", help="reproduce the first 460-model cut")
    revisions.add_argument("--first-expansion", action="store_true", help="reproduce the 694-model cut")
    options = args.parse_args()
    select(options.source, options.output, options.initial, options.first_expansion)
