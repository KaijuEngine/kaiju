"""Compile diagnostic camera shaders for the Jungle traversal in a fresh directory.

Only substitute these SPIR-V files in an isolated copy of rawsrc editor content.
The diagnostic colors are deliberately wrong. Compare opaque GPU timestamps.
"""

import argparse
from pathlib import Path
import subprocess


RENDERER = Path(__file__).resolve().parents[2] / "editor/editor_embedded_content/editor_content/renderer"
SOURCE = RENDERER / "src/pbr.frag"
SHIPPED = RENDERER / "spv/pbr_masked.frag.spv"


def variants(source):
    """Keep the base lookup, discard, depth and three render targets in every probe."""
    cutout = "#ifdef MASKED\n\tif (alpha < 0.5) discard;\n\talpha = 1.0;\n#endif"
    view = "vec3 V = pbrSafeNormalize(cameraPosition.xyz - fragPos, N);"
    if source.count(cutout) != 1 or source.count(view) != 1:
        raise ValueError("Review probes after changes to masked PBR shading")

    # Force the coarsest available mip while keeping the full lighting path.
    # This also changes filtering and sampled values, so it measures sensitivity,
    # not bytes transferred. Keep UV derivatives for tangent-space reconstruction.
    coarse = source
    for slot in (1, 2, 3):
        lookup = f"textureGrad(textures[{slot}], fragTexCoords, duvdx, duvdy)"
        if coarse.count(lookup) != 1:
            raise ValueError(f"Review texture probe for slot {slot}")
        coarse = coarse.replace(lookup, f"textureLod(textures[{slot}], fragTexCoords, 32.0)")

    # Consume every material term so the optimizer cannot drop those fetches.
    material = source[:source.index(view)] + """processGBuffer(N);
\toutNormal.w = transmission;
\tvec3 color = albedo * vec3(metallic, roughness, occlusion) + emission;
\tprocessFinalColor(vec4(color, alpha));
}
"""
    coverage = source[:source.index(cutout) + len(cutout)] + """
\tprocessGBuffer(fragNormal);
\tprocessFinalColor(vec4(baseSample.rgb, alpha));
}
"""
    return dict(control=source, coarse=coarse, material=material, coverage=coverage)


def compile_variants(out):
    out = out.resolve()
    if out.is_relative_to(RENDERER):
        raise ValueError("Choose a scratch directory outside the renderer")
    shaders = variants(SOURCE.read_text(encoding="utf-8"))
    out.mkdir(parents=True, exist_ok=False)
    for name, source in shaders.items():
        frag = out / f"{name}.frag"
        spv = out / f"{name}.spv"
        frag.write_text(source, encoding="utf-8")
        subprocess.run(["glslc", "-O", "-DMASKED", "-I", SOURCE.parent, frag, "-o", spv], check=True)
        subprocess.run(["spirv-val", spv], check=True)
        if name == "control" and spv.read_bytes() != SHIPPED.read_bytes():
            raise ValueError("Compiled control differs from the shipped masked shader")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", required=True, type=Path, help="new scratch directory")
    compile_variants(parser.parse_args().out)
