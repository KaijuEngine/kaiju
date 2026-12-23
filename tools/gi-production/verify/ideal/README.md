# P1 independent receiver interpolation test

This is a development diagnostic for the incremental first bounce when only **Vermilion** changes from black to red. The visible red Recess stays fixed. No result or threshold from this test is a renderer input.

## Frozen design before the first comparison

- Use [authored boxes](../../gallery.py), the [lamp](../../stage.lua), [travel](../../gameplay/tour.go) and [material](../../material.lua). Evaluate lamp (−3, 2.35, z) at z = 2.10, 0.85 and 3.35 m. Solve in world space without camera culling. Keep the opaque rectangular geometry, white point intensity 12 and attenuation 1/(1 + 0.05d + 0.45d²). Assume no range fade over the donor. The mixed white texture and tint give a Lambertian donor reflectance of 0.96 × (0.91, 0.065, 0.022) in linear RGB.
- Evaluate the positive-Z fronts of Plinth (20×20), EastPier (28×40), Control sealed (20×20) and Control open (20×20), plus the full positive-Y Atrium floor (40×50 in X,Z). Use one uniform random pair per equal-area stratum from Go PCG(20261223, 1), starting the same stream in each region and reusing the points for every lamp pose. Iterate the first axis inside the second. The open case raises Partition 10 m, preserving the receiver. Exclude comparison points inside another solid 1 nanometre outside the face. Report excluded counts. Keep all other samples including shadows and black areas. A chart node inside a solid retains its zero contribution.
- Integrate the donor area at every test point and at every site of the two fan triangles, with **no ray budget or donor grouping**. Use six subdivisions, the boundary barycentric inset (add 0.01 to all three integer weights before normalizing), and the average of the two diagonal sites when mutually visible. Interpolate piecewise linearly, splitting each subcell along the positive slope in normalized face coordinates. The test models ideal face selection and double precision, without atlas addressing, floating-point ray offsets, shading, camera reconstruction or display conversion.
- Use independent composite rules over the donor rectangle. Check a 256×256 midpoint rule and a two-point Gauss rule per axis in each of 128×128 cells against a deeper 512×512 midpoint rule. The guard for **each** lower rule and **both** reference and interpolated chart is sum of absolute linear luminance differences divided by total fine reference luminance ≤0.5%. Treat a failed guard as unresolved. Report an unresolved decision if the three rules disagree on the screening verdict. This is an empirical convergence diagnostic, not a rigorous error bound.
- At each nonsealed region and pose require positive reference energy, ≤15% normalized absolute luminance error and chart/reference brightness 95–105% inclusive. For sealed Control require ≤1e−12 absolute linear RGB in both direct integration and chart, at all three quadrature levels. Analytic obstruction predicts exact zero. Keep every region and failure separately. No averaging across poses to rescue a miss. These [engineering screens](../../../../docs/research/gi/ACCEPTANCE.md) concern the isolated additive signal. They do not establish whole-view or perceptual acceptance.

## Units and independent visibility

Only the +X rectangle of the panel faces the lamp. All lamp Y and Z coordinates lie strictly inside the panel's extents. Let P be the receiver, Q a panel point, L the lamp, d = |L−Q| and r = |P−Q|. The integrand for **incident irradiance divided by π**, before applying any receiver material, is

```text
0.96 × tint × 12 × cos(panel→lamp) × cos(panel→P) × cos(P→panel)
────────────────────────────────────────────────────────────────── × V(L,Q) × V(P,Q)
          π² × (1 + 0.05 d + 0.45 d²) × r²
```

Clamp cosines at zero. Every channel is proportional to the same scalar because the only changed donor has a uniform diffuse color. Report Rec.709 linear luminance, mean absolute RGB error, bright and dark bias, P95 and maximum absolute luminance error with its receiver point. The two visibility terms use slab intersections with the authored boxes on the open segment. The panel endpoint and receiver's own outward face are excluded. No renderer imports, acceleration structures, GI values or pixel readbacks are used.

## Reproduction

The original test uses six subdivisions. After the floor failed, a single follow-up used `python -B tools/gi-production/verify/verify.py --ideal --subdivisions 13` on the same samples. Thirteen is the maximum uniform level at 32 directions and 276 triangles under the solver cap. The [two results](../../../../docs/research/gi/p1/README.md) distinguish this diagnostic from runtime accuracy.

Run after any timing trial, from the repository root. The command uses CPU only and works without a generated game. It prints input hashes and all measurements, then exits nonzero on a miss or an unresolved comparison. Keep the output even on failure.

```powershell
python -B tools/gi-production/verify/verify.py --ideal | Tee-Object -FilePath .cache/gi-ideal.txt
```

This probes spatial interpolation with exact-site area integrals. It cannot establish the quality of the runtime angular samples, shared direct visibility, the receiver shader or multiple bounces. No generalization to unseen content or other mesh layouts is justified.
