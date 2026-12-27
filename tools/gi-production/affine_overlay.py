"""Build-time diagnostic for isolated Studio projects using just affine charts.

Run from the checkout root. Pass the printed path to go build -overlay
when building the disposable editor. Only cook projects that will run the
affine chart player and the ordinary disabled control with this binary.
"""
import argparse
import json
from pathlib import Path

from kaiju_cache import CACHE_ROOT

def main():
    source = Path("src/materials/renderer_glsl.go").resolve(strict=True)
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--relay", action="store_true", help="Isolate the opaque winner pass in selector 20")
    group.add_argument("--tile", action="store_true", help="Read the opaque depth winner through color attachment 0")
    group.add_argument("--bands", action="store_true", help="Resolve private world-space contact bands on Windows")
    group.add_argument("--fans", action="store_true", help="Use conforming contact cells on Windows")
    group.add_argument("--ring", action="store_true", help="Match cell edge limits and reconstruct the centre from its perimeter")
    group.add_argument("--probeview", action="store_true", help="Classify the actual ring lookup in the diagnostic image")
    group.add_argument("--centre", action="store_true", help="Retry a refused key at the exact camera sample")
    group.add_argument("--polar", action="store_true", help="Resolve near and far irradiance on projected receivers")
    group.add_argument("--pointplane", action="store_true", help="Use geometric point shadow filtering with the guarded reader")
    group.add_argument("--horizon", action="store_true", help="Limit grazing point visibility by geometric incidence")
    args = parser.parse_args()
    if args.horizon:
        args.pointplane = True
    if args.pointplane or args.polar:
        args.centre = True
    if args.centre:
        args.ring = True
    if args.probeview:
        args.ring = True
    mode = "tile" if args.tile else "relay" if args.relay else "affine"
    macro = "KAIJU_SURFACE_TILE_ONLY" if args.tile else "KAIJU_SURFACE_RELAY_ONLY" if args.relay else "KAIJU_SURFACE_CHART_ONLY"
    if args.bands:
        mode, macro = "bands", "KAIJU_SURFACE_BANDS"
    if args.fans or args.ring:
        mode, macro = "ring" if args.ring else "fans", "KAIJU_SURFACE_BANDS"
    if args.probeview:
        mode = "probeview"
    if args.centre:
        mode = "centre"
    if args.polar:
        mode = "polar"
    if args.pointplane:
        mode = "horizon" if args.horizon else "pointplane"
    target = CACHE_ROOT / f"gi-{mode}-overlay"
    target.mkdir(parents=True, exist_ok=True)
    text = source.read_text(encoding="utf-8")
    anchor = '\tif active.lattice {\n\t\te.write("layout(location = %d) FRAG_INOUT vec3 giVertexIncident;", location)'
    if text.count(anchor) != 1:
        raise ValueError("Review the current emitter before using this overlay")
    alternate = target / source.name
    declaration = f'\n\t\te.write("#define {macro}")'
    if args.fans or args.ring:
        declaration += '\n\t\te.write("#define KAIJU_SURFACE_FANS")'
    if args.ring:
        declaration += '\n\t\te.write("#define KAIJU_SURFACE_RING")'
    if args.probeview:
        declaration += '\n\t\te.write("#define KAIJU_SURFACE_PROBE")'
    if args.centre:
        declaration += '\n\t\te.write("#define KAIJU_SURFACE_CENTRE")'
    if args.polar:
        declaration += '\n\t\te.write("#define KAIJU_SURFACE_POLAR")'
    if args.tile:
        declaration += '''
        if !vertex {
            e.write("layout(early_fragment_tests) in;")
            e.write("layout(input_attachment_index=0,set=0,binding=15) uniform subpassInput giIncidentTile;")
        }'''
    if args.pointplane:
        # Standard Studio cooks do not request the directional receiver
        # variant. Do not also change early tests or directional shadows.
        lit = 'e.write("#define SHADOW_SAMPLERS")'
        plane = 'if e.ReceiverPlane {\n\t\t\te.write("    vec3 face = cross(dFdx(fragPos), dFdy(fragPos));")'
        if text.count(lit) != 1 or text.count(plane) != 1:
            raise ValueError("Check the receiver plane variant")
        opaque = '(e.Blend == "" || e.Blend == "opaque")'
        text = text.replace(lit, lit + '\n\t\t\tif ' + opaque + ' { e.write("#define KAIJU_POINT_PLANE") }')
        if args.horizon:
            text = text.replace('e.write("#define KAIJU_POINT_PLANE")', 'e.write("#define KAIJU_POINT_PLANE"); e.write("#define KAIJU_POINT_HORIZON")')
        text = text.replace(plane, plane.replace("if e.ReceiverPlane", "if e.ReceiverPlane || " + opaque))
    alternate.write_text(text.replace(anchor, anchor + declaration), encoding="utf-8")
    overlay = target / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(source): str(alternate)}}), encoding="utf-8")
    print(overlay)

if __name__ == "__main__":
    main()
