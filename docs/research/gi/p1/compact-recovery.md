# Recovering light at the step

**Two buried samples darkened the exposed floor at Tile-step.** Extending the adjacent exposed values into those two chart positions changed the compact error from −12.08% triangular and −10.87% bilinear to **−0.97% with either filter**. Tile-near and Vault-open still have separate sampling errors. This is a fixed-geometry point check.

## Separate interpolation from lighting errors

The [holdout](compact-holdout.md) identified three misses. At each point, integrate incoming luminance both directly and at its four neighboring chart positions using the [independent box reference](../../../../tools/gi-production/verify/truth/reference.go). Use the same eight independent batches of 128² and 512² rays, apply the field's boundary inset and average the two incident values at a shared diagonal. Count a position inside an opaque block as zero. This reference only diagnoses the field.

Read the columns as signed changes in percentage points of the direct reference. First reconstruct from reference taps, then replace them with 168-ray samples using exact lamp shadows, then share light queries in 35 cm cells. The last column is the [original compact result](compact-holdout.txt).

| Point and filter | Reconstruction | Sampled paths | Sharing | Total |
|---|---:|---:|---:|---:|
| Tile-step, triangle | −9.672 | +0.417 | −2.821 | −12.076 |
| Tile-step, bilinear | −8.257 | +0.332 | −2.950 | −10.875 |
| Tile-near, triangle | +2.638 | +5.418 | −0.571 | +7.485 |
| Tile-near, bilinear | −0.671 | +4.247 | −0.684 | +2.892 |
| Vault-open, triangle | +0.071 | −5.215 | +1.119 | −4.025 |
| Vault-open, bilinear | +0.009 | −5.016 | +1.070 | −3.937 |

The following incident luminances use chart coordinates in OBJ order. Each tap list runs from the lower-left integer corner through +U, +V and +U+V. Across exposed taps the larger of the absolute coarse-to-fine difference and twice the fine standard error was at most 0.000179.

| Point, tick | Chart coordinates | Direct reference | Four reference taps |
|---|---|---:|---|
| Tile-step, 110 | 3.9, 6.6625 | 0.09760635 | 0, 0.11330280, 0, 0.09246289 |
| Tile-near, 64 | 4.81, 6.825 | 0.07343724 | 0.05312327, 0.05943372, 0.05706758, 0.08052123 |
| Vault-open, 91 | 2.8, 1.6 | 0.03627153 | 0.03661671, 0.03532365, 0.03762277, 0.03651506 |

At Tile-step, the row at Z = −2.6923 m lies inside the step. Both filters give the row 10% weight even though the receiver is exposed. At Tile-near the upper-right corner gets 81% triangular weight and 66.825% bilinear weight. Its sampled value is 0.08560084 against 0.08052123. At Vault-open the upper-right corner gets 60% and 48% respectively. Its sampled value is 0.03395239 against 0.03651506.

## Guarded display padding

The [builder](../../../../src/rendering/gi/incident/padding.go) uses fixed geometry. It permits an extension inside a right triangle only if a closed convex solid contains the destination and one perpendicular boundary cuts its filter footprint. A second boundary or potential foreign blocker vetoes it. The exposed neighbor supplies the value after seam repair. An early bounding-box check rejected the whole Gallery because a coplanar sibling overlapped the receiver bounds. The corrected test checks the plane side and [covers this case](../../../../src/rendering/gi/incident/padding_test.go), thin walls, a corner, a gap, a second divider, an open shell, full burial and blackout.

The geometry check adds no visibility rays or fragment work. Each accepted pair stores two 16-bit indices. The builder skips components over 128 faces, scenes over 4,096 faces and more than 4,194,304 face-site pairs. Unsupported geometry keeps its original interpolation errors. The extension can smear a gradient at the edge. Rebuild on geometry changes. Keep padding out of recursive transport.

In the authored Gallery the guard added 88 retained bytes. Both probe sets matched the dense shared solver on every component of 62,280 vectors per set. All sealed controls stayed black. Compact bilinear interpolation passed the 5% screen at every lit point. With the same samples and exact lamp shadows, Vault-open still missed by 5.01%. The benefit of sharing there may be accidental.

## Rejected source sampling change

A separate scratch build tested whether sampling below the receiver horizon wasted directions. On rectangular donors with one edge parallel to the horizon, clip the domain to its upper part and use the clipped area for both sampling and the complementary cosine weights. Keep 168 directions per site, 6,228 sites, the same lighting and both probe sets. Reject if the Vault-open miss persists.

| Bilinear luminance measure | Guarded field | With clipping |
|---|---:|---:|
| Vault-open, exact lamp shadows | −5.01% | −5.31% |
| Vault-open, compact | −3.94% | −4.32% |
| Tile-near, compact | +2.89% | +2.91% |
| Original set, compact normalized absolute error | 1.675% | 1.365% |
| Holdout, compact normalized absolute error | 2.085% | 2.428% |

Normalized absolute error divides the sum of absolute luminance differences by total reference luminance. Clipping kept all sealed probes black but worsened the targeted error and increased retained compact storage in the authored scene from 7,961,772 to 8,414,756 bytes. Retain the guarded field. This single comparison used the same independent references and a local source overlay. It measured neither peak memory nor production timing.

## Replay

Run `go test -count=1 ./rendering/gi/incident` from `src`. At the repository root run `python -B tools/gi-production/verify/truth/truth.py --holdout` and repeat with `--compact`. Compare against the 5% point screen and exact sealed black. The tap decomposition above used a separate local diagnostic with the same integrator. These commands reproduce the candidate point responses.
