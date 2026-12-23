# Gallery first-bounce reference

**At the tested floor point, the 13-interval chart can reproduce the bounce within 2% if its taps contain accurate illumination.** The 32-direction adaptive field with shared light queries underestimates it by 6.8–15.6% depending on pose and filter. Changing the filter alone leaves most of that error in place.

The [CPU reference and reproduction instructions](../../../../tools/gi-production/verify/truth/README.md) cover all 23 authored boxes, the moving lamp, the limestone texture, the hidden Vermilion panel and visibility on both segments. [Measurements](truth.txt) retain both sample counts, RGB, luminance, individual tap positions, uncertainty, candidate outputs and input hashes. These are fixed visible world points in linear incident irradiance divided by π, before receiver shading. They complement the [region-wide panel test](README.md). No whole-image, hardware filtering or performance verdict follows from these points.

## Floor at (0.3, 0, −1.6) metres

Each value after the reference column is signed luminance bias versus the independently integrated world point. The first two reconstructions integrate each surrounding tap with the same full-scene reference. The other four use actual 32-direction incident fields. Live traces each sampled donor's lamp segment. Shared reuses lamp queries in 35 cm cells. Both use identical receiver taps.

| Frame | Reference Y | Ideal triangle | Ideal bilinear | Live triangle | Live bilinear | Shared triangle | Shared bilinear |
|---|---:|---:|---:|---:|---:|---:|---:|
| 1 | 0.08311462 | −1.545% | −1.682% | −14.21% | −14.47% | −14.94% | −15.15% |
| 46 | 0.06418729 | −1.312% | −1.445% | −2.23% | −2.27% | −6.79% | −6.84% |
| 101 | 0.09194528 | −1.773% | −1.902% | −13.21% | −13.49% | −15.29% | −15.58% |

The adaptive floor and uniform 13 control agree at these probes. Uniform six shared triangular bias ranges from −22.51% to −21.04%. At frame 101 the ideal bilinear reconstruction loses 1.90% of reference Y. Switching to the live incident samples loses another 11.59 percentage points. Sharing donor lighting loses 2.09 more. The live residual includes angular sampling, visibility, offset and precision differences. It cannot uniquely identify missed paths.

The floor point falls at (4.42, 6.9875) on the 13-interval chart in OBJ (Z, X) order. All four surrounding grid nodes are exposed and strictly inside one triangle. No boundary inset or seam averaging applies. The [floor calculation](../../../../tools/gi-production/verify/truth/floor.go) rejects a changed cell outside this domain. Paired standard errors for the six fine reconstruction errors are at most 0.0000123 Y. The maximum change in paired error between sample counts is 0.204% of the direct reference.

## Temporal and visibility checks

At EastPier (2.5, 2.7, −2.325), the reference Y rises from 0.09590799 to 0.09602980 on frames 101→102. The paired change is **+0.00012181** with standard error 0.00000203. The six-interval shared triangular step is 141 times that change. Bilinear interpolation also retains the jump.

| Layout | Live ΔY | Shared ΔY | Shared bilinear ΔY |
|---|---:|---:|---:|
| Uniform 6 | −0.00044431 | +0.01721492 | +0.01745563 |
| Uniform 13 | −0.00025705 | −0.00031015 | −0.00031353 |
| Adaptive | −0.00044431 | +0.00048503 | +0.00048369 |

The hidden Vermilion panel contributes 0.02110631 of 0.22276194 Y at the Plinth. Both sealed probes, the vault side of the partition and the Control front, are exactly black at both reference counts and across all six fields with both filters. Raising the partition 10 metres restores 0.03800015 Y at Control. Adaptive shared returns 0.03559406, a 6.33% deficit. The room side of the partition receives 0.08189641 Y. Adaptive shared bias there is −4.10% triangular and −3.67% bilinear.

## Conditions and limits

- The reference uses analytic box intersections and eight independently jittered equal-area grids at each count, totaling 131,072 and 2,097,152 rays per point. All lit probes passed the 0.5% drift and twice-standard-error checks. These are empirical numerical diagnostics. They exclude modeling and sampling differences between the solid boxes and the production triangles.
- The first setup check rejected a Control coordinate outside its face. Both Control cases now use the authored front at Z = 0.1. A preliminary OBJ-order reconstruction gave 8,443 shared donors at six subdivisions and an EastPier step of +0.00059160. Kaiju registers groups by root material. Reconstructing that order matched the [runtime capture](../../../../tools/gi-production/verify/dump.py) hashes for all 276 triangles, including winding, UVs, tints and metal factors. The recorded fields have 8,522, 13,705 and 7,512 shared donors at six, thirteen and adaptive density. This ordering dependence matters when comparing samples or representative choices.
- The bilinear screen requires identical RGB taps along the entire shared quad diagonal at the tested pose. Uniform six and adaptive met this test on all 138 quads at the inspected poses. Uniform thirteen had mismatches on both X faces of Step and the underside of Bench. None of the selected probes uses those faces. Equal values on a dark seam cannot certify visibility at other lamp positions.
- The reference uses the authored light attenuation without range fade. The transport comparison calls public incident APIs and filters the reconstructed linear field at known positions. It excludes pixel coverage, stored texture precision, shader address selection, temporal reconstruction, display conversion, later bounces and CPU or GPU timing.

## Static lookup input

The [diagnostic atlas generator](../../../../tools/gi-production/verify/truth/README.md#static-filtered-receiver-diagnostic) packed the adaptive live idle field into 262,144 bytes of linear RGBA8. Its 6,228 triangle sites give 5,454 distinct taps across 138 quads after merging equal diagonal samples. The largest channel was 0.64743477. No channel clipped. Simulated CPU filtering at all nodes, edge midpoints and cell centers differed from the floating-point chart by at most 0.00196041, below half a quantization step. Contrasting-neighbor and incompatible-diagonal tests passed. The frozen file has SHA-256 `853ec7f4b399c63080c927443b0decf4a0888f464b01e47158106f4db307bf11`. These checks only establish the input for the static lower bound.
