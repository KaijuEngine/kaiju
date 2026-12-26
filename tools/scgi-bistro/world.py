"""blender --background --factory-startup --python world.py -- PATH_TO_EXTRACTED_FBXS"""
import json
from pathlib import Path
import sys
import bpy

folder = Path(sys.argv[sys.argv.index("--")+1])
for label in ("Interior", "Exterior"):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.ops.wm.fbx_import(filepath=str(folder / f"Bistro{label}.fbx"))
    inventory = {}
    for obj in bpy.context.scene.objects:
        if obj.type != "MESH":
            continue
        world = obj.matrix_world
        inventory[obj.name] = {
            "world": [list(world[0]), list(world[2]), list(-world[1]), list(world[3])],
            "points": [list(v.co) for v in obj.data.vertices[:4]]
        }
    (folder / f"{label}-world.json").write_text(json.dumps(inventory))
