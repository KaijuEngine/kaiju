# Gallery first-bounce reference

Run the [full comparison](../../../../docs/research/gi/p1/truth.md) from the repository root with Python 3 and the engine Go toolchain. This diagnostic uses only the CPU. Schedule it outside performance trials.

```powershell
$env:GOMAXPROCS = '2'
python -B tools/gi-production/verify/truth/truth.py --check
python -B tools/gi-production/verify/truth/truth.py | Tee-Object -FilePath .cache/gi-truth.txt
if ($LASTEXITCODE) { throw 'Gallery comparison failed to complete' }
```

The full command runs the tests first. It regenerates the limestone texture in a temporary directory, imports the 23 boxes from [gallery.py](../../gallery.py), reads the diffuse tint and metal factors from [material.lua](../../material.lua) and calls the Go files from the engine module. The hashes in [the recorded output](../../../../docs/research/gi/p1/truth.txt) cover the input files and concatenated production or diagnostic source files, excluding tests. Local line endings can change source hashes.

## Reference

For each point, [main.go](main.go) checks the authored receiver plane, the pinhole camera frustum and the unobstructed sight line. The [Stage](../../stage.lua) starts at (0, 1.55, 3.5) with −8° pitch and a 60° vertical field of view. The inspected 16∶9 tour poses precede the first yaw. The vault camera is at (5.7, 1.55, 2.6). As in the [capture checks](../README.md), frame N means tick N−1. The white lamp follows [the game](../../gameplay/tour.go) at (−3, 2.35, 2.10 + 1.25 sin(4π tick / 360)). Its intensity is 12. The fixed probes precede blackout. The open control raises the partition by 10 metres.

[reference.go](reference.go) intersects a cosine-distributed receiver ray against all other boxes using double-precision slab intervals. It takes the nearest front hit Q and checks the open segment from Q to the lamp against every other box. This includes the receiver and off-camera objects. For lamp distance d, outgoing diffuse radiance at Q is

```text
ρ × 12 × max(0, cos(donor normal, direction to lamp))
─────────────────────────────────────────────────────
             π × (1 + 0.05 d + 0.45 d²)
```

Misses and blocked paths contribute zero. The average over the projected unit disk gives **incident irradiance divided by π** in linear RGB. There is no receiver albedo, direct surface light, sky, specular term, postprocessing, cluster cutoff or later bounce. The donor diffuse reflectance ρ is 0.96 × linear tint × linear base texture × (1 − metallic). White maps contribute one. For limestone, the OBJ tiles one 128×128 texture period per metre. The reference filters the repeating grey texels in encoded space and converts the result from sRGB. Gunmetal blocks light and returns zero diffuse energy. The panel column isolates the hidden Vermilion object by hit identity, excluding the red Recess.

The two independent estimates use eight PCG streams per count. Each stream jitters one point in every equal-area stratum of squared radius and azimuth on a 128² or 512² grid. The totals are 131,072 and 2,097,152 rays per world point. SE denotes the standard error of linear Rec.709 luminance over the eight replicate means. Equal seeds across poses and taps allow paired errors. A resolved direct reference requires absolute coarse-to-fine drift and twice the fine SE each at most 0.5% of fine reference luminance. For ideal floor reconstructions, apply the same screen to the paired reconstruction error. Sealed controls require zero. These are empirical numerical guards. They do not bound modeling errors.

## Production comparison

[candidate.go](candidate.go) regenerates both OBJ triangles of each quad. It groups by first appearance of each root material, preserving author order inside each draw. It checks the SHA-256 of the marshaled FP32 triangles and material rows against [the capture helper](../dump.py) and validates the three shared donor counts. No captured input is required to rerun. The ideal reference uses no triangle or incident solver APIs. Only candidate evaluation uses the public incident package. The receiver positions and filter arithmetic use double precision. Texture sampling follows the same mathematical filter in both paths, with FP32 UV interpolation on candidate hits. This checks the lighting model independently of GPU texture storage, raster coverage and display codes.

Each uniform or adaptive field uses 32 cosine directions. The live arm traces exact lamp segments from those hits. The shared arm applies the 35 cm donor cache to the same field. Bilinear uses four unchanged taps from the square chart. Any unequal diagonal RGB tap rejects that chart at that pose. The reported mismatched count is the union over the inspected poses. Equality alone cannot prove a seam physically valid under all future lighting.

To compare area sampling against the same reference and all six controls, run

```powershell
python -B tools/gi-production/verify/truth/truth.py --area > .cache/gi-area-truth.txt
if ($LASTEXITCODE) { throw 'Area comparison failed to complete' }
```

The two added arms use the adaptive chart with 168 directions at each of 6,228 sites, or 1,046,304 possible rays. The exact and shared arms use identical receiver samples. Each reports the retained CPU field size after the last probe. Builder scratch, GPU storage and the rest of the game require separate measurements. Interpret the reported biases as errors at selected points. They cannot establish whole-image brightness or a timing verdict.

[floor.go](floor.go) independently integrates the four surrounding chart taps in world space and compares their triangular and bilinear combinations to direct integration at the probe. All four sit strictly inside the same triangle, so neither a boundary inset nor a seam average is needed. The code rejects a moved cell outside that domain or a buried tap.

[Tests](truth_test.go) cover the analytic infinite-plane limit 2/(3+k) for attenuation d⁻ᵏ with k = 0, 1 and 2, its half-plane counterpart, a blocker visible only on the lamp segment, signed face normals, finite segment endpoints, chart coordinates, mismatched diagonal rejection and floor weights. Exit success indicates a complete diagnostic. Inspect individual biases, leakage and uncertainty separately.

## Static filtered receiver diagnostic

[atlas.go](atlas.go) exports a frozen illumination field for a lower-bound test of the material lookup. It runs the adaptive 32-direction field at the idle lamp position using exact direct shading at the sampled hits. It writes the selected output path and reports range, clipping, chart checks and the SHA-256 digest.

```powershell
python -B tools/gi-production/verify/truth/truth.py --atlas .cache/gi-filtered-atlas.rgba
```

Use 256 × 256 linear RGBA8 UNORM, top row first, bilinear filtering, LOD zero. There are 16 tiles across each row. Quad q owns triangle IDs 2q and 2q+1 in the verified draw order. Each 16 × 16 tile stores the n+1 nodes in each direction at local indices 1 through n+1. Replicate the outermost row, column and corner nodes one texel beyond the chart. Alpha is 255 on valid and replicated texels. Unused texels are zero. UV is the OBJ texture coordinate divided by the face dimensions in local OBJ axis order. U is already reversed on negative faces.

```glsl
vec2 origin = 16.0 * vec2(q % 16, q / 16);
vec2 location = (origin + vec2(1.5) + float(n) * normalizedUV) / 256.0;
```

The exporter rejects unequal densities, unequal diagonal RGB values, overlapping or missing taps, unexpected scene data and placement errors beyond half a UNORM step after clipping. It compares every node, edge midpoint and cell center to an independent world-coordinate evaluation. A separate test alternates red and cyan across 256 maximum-size charts and reads across the replicated borders. These are CPU checks. Verify the sampler, binding, coverage and placement separately in the renderer. The frozen output cannot respond to scene changes.
