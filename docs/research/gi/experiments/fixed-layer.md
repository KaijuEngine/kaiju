# Fixed layer redesign after E27

[Mission](../MISSION.md) · [Roadmap](../ROADMAP.md) · [Acceptance](../ACCEPTANCE.md) · [Previous evidence](27-transport-architecture.md)

Can we share accurate first-hit lighting over the scene and recover hidden surfaces at interactive cost? Compare receiver-driven integration over actual surface fragments with forward distribution of flux from the lamp. Hold the receiver distribution, later transport operator and lookup constant. Use E26 indexed and E27 fine controls from 1b190e3fc. This is the fixed layer assignment before moving objects.

## Contract and log

All [E27 gates](../ACCEPTANCE.md) apply simultaneously. Include camera reversal, independent cavity and closure controls, an unseen mesh fixture, first-only error and rendered lookup with frame overhead. Record source rays separately and include them in a conservative combined fresh-ray comparison to prevent moving recurring work off the books. Keep power and visibility changes distinct. No per-pixel many-ray runtime gather. No shipping changes. Stop at qualification or evidence requiring another representation.

- Kickoff. Geometry and flux investigators own the first-hit alternatives. An independent investigator owns the held-out scene. Coordinator owns shared later transport, additional trials, Vulkan fixture, decisions and documentation. Paired controls started on Windows and Android with the E27 harness.
- Fast presets pass the small blind room on desktop (2.77–6.51% spatial error), but both miss 159/452 on the Nocturne turn. Geometry recovers 62.42% primary brightness and flux 11.87%. Test higher resolution, then isolate receiver coverage vs source integration with a new control. Both primary implementations produce zero on closed-divider probes.
- Dense geometry reduced primary error to 25.09% but needed 20.38 ms for Android lamp motion. Desktop 768-path direct-at-site control gives 23.49% primary and 50.11% turn error, including 159 misses. Raising the budget to 12,288 with a wider view ring still missed 166. Desktop Vulkan at 1280×720 with retained texture showed ~0.19 ms incremental frame cost for dense geometry. Next test allocation from visible triangle area on both sides and a different spatial estimator, before deciding on the whole fixed representation.
- The combined surface candidate spends up to 12,288 sites. It checks triangle sides for local exposure and guides chart placement with 32,768 forward paths at build. Desktop turn misses drop from 159 to 43 and error from 52.21% to 25.38%, but primary error rises to 27.54%. In both devices the 768-direction exact-site control still misses the spatial gate. Final diagnostic will replace the first contribution at the actual visible hit, preserving the stored four later terms, and isolate loss inside the flux transfer.
- Visible-hit test on desktop shows 56.4% recovery in later bounces for the combined operator on the primary shot. The first term at actual hits is 101.2% of its reference there. Flux transfer retains only 17.3% of hit-weighted power in dense mode. Independent review also identified self-intersection when substituting a representative on curved detail. Test a bounded normal lift on both ends, with identical photon populations and the complete isolation audit.
- Final decision. Lifting support chords increases retained flux but leaves a large brightness deficit. The two independent paths and their combination fail together. Close this investigation with an architectural change. Hold E28. No engine default changed.

## Verdict

**No qualification.** A stable texture is useful. The shared scene grid cannot serve all of receiver detail, direct shadows and hidden exchange at these budgets. In particular, accurate first-bounce evaluation at visible points still leaves too little light from bounces two through five. The next test must change how we represent those bounces as well as where we reconstruct the visible result.

## Implementation

See [meshgi](../../../../src/integration_testing/gilab/meshgi) and the opt-in [Vulkan integration](../../../../src/integration_testing/integration_test_gi_mesh.go).

- `first.go` builds up to 6,144 surface sites from lamp, instance and camera probes. Tangential interpolation checks the surface layer, normal and divider. A miss contributes black. With F equal to indirect irradiance from directly lit hits, evaluate F + TF + T²F + T³F + T⁴F. Each T uses 64 cosine samples including zeros for missing connections, donor albedo and packed integer RGB accumulation. Apply the receiver's albedo at lookup. Solve for unit source power and scale at display. Lamp translation recomputes injection and propagation. Fixed camera-independent storage allows reuse on camera changes. Geometry revision and screen changes rebuild.
- `geometryfirst.go` integrates receiver visibility over fragments, samples actual endpoints within each fragment and keeps their projected weights. Fast uses 160 taps and up to 768 leaves with two strata. Dense allows 6,144 leaves with four strata and up to 4.3 million links.
- `lightfirst.go` launches 640 or 6,144 directions from the lamp. It distributes reflected flux to a linear triangle basis, normalizes by integrated area and gathers through 96 or 640 connections per site. Conservative visibility rejects unverified support. Lifted moves both ends along the surface normals by at most the smaller of 20% spacing and 25% separation. This tests self-intersection without simply disabling visibility.
- `surfacefirst.go` combines dense receiver integration with 32,768 forward pilot paths to steer chart construction. It also checks local triangle exposure before allocating up to 12,288 sites. The pilot does not change transport weights. This is a combined trial. Do not attribute its full gain to any one change.
- TinyBVH supplies platform intersection kernels. Packed integer channel sums handle multiple colors per word. No new handwritten SIMD or GPU transport kernel. Even eliminating the solve time leaves the spatial and energy failures below. The GPU experiment measures actual sampling, upload and presentation.

## Matched comparison

Go 1.27.5, four workers, Windows 10.0.26100 amd64 Ryzen 5950X with RTX 4070 and physical Samsung SM-F936U1 Android 16 arm64 via ADB. Battery sensor readings 34.0–38.3 °C, reported thermal status 0 at sampled boundaries. CPU drivers on both devices, Vulkan on desktop. Experiments ran on local changes based on 1b190e3fc. Controls, fast, dense, blind, ceiling, combined, visible, speed repeat and lifted guard were staged as investigators finished. No concurrent timing workloads on a single device. Earlier runs predate extra mode fields, explaining retained byte differences of 8–40 bytes in repeats.

Nocturne has 36,308 triangles and 14 instances. Three trials, 32 warm updates including the first, 120 timed updates per phase. Times are medians of means in ms. p95 is median trial p95. Stop is median first stationary update following motion. A new operator in an already loaded process defines cold, excluding geometry, BVH and launch. Lookup is separate. See [Android](fixed-android.csv), [desktop](fixed-desktop.csv) and [reversed speed runs](fixed-repeat27.csv) for the two full sets, p99, maxima and failed gates.

| Solver | Desktop lamp | Android idle | Android lamp | p95 | Stop | Cold ms | Lookup ns | Retained MB |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| E26 indexed | 1.966 | 1.797 | 5.473 | 7.101 | 4.170 | 28.8 | 547 | 14.03 |
| E27 fine | 2.589 | .00073 | 8.195 | 14.417 | 23.244 | 4052 | 773 | 10.96 |
| Geometry | 1.013 | .00063 | 2.422 | 2.943 | .0024 | 1485 | 539 | 3.78 |
| Flux | 1.443 | .00262 | 3.079 | 3.641 | .0026 | 1070 | 407 | 4.96 |
| Geometry HQ | 8.009 | .00088 | 20.381 | 24.563 | .0052 | 5816 | 500 | 11.33 |
| Flux HQ | 6.883 | .00363 | 21.348 | 27.763 | .0046 | 4745 | 491 | 12.21 |
| Surface | 8.275 | .00094 | 21.196 | 24.724 | .0057 | 6689 | 521 | 13.05 |
| Lifted | 7.241 | .00098 | 23.591 | 30.154 | .0044 | 4839 | 383 | 12.81 |

Idle and orbit now test for reuse. Some Windows spans round to zero. Android repeat in flux, geometry, indexed order gave 17.207, 2.568 and 7.246 ms respectively. Desktop gave 1.400, 1.017 and 1.887 ms. The flux slowdown is unexplained. Avoid ranking it by a single pass. The fastest configuration needs at least another 38% reduction to meet 1.5 ms even in the favorable run. Surface would need over 14× speedup at its current quality.

### Accounting and gates

- All six new variants pass idle ≤0.2 ms and reported retained lighting ≤16,000,000 bytes. All miss moving ≤1.5 ms. Geometry adds 6,101,560 bytes. Surface allocates up to 92,312,824 cumulative Go bytes on Android through first update including retained storage. Peak RSS and sustained memory are unmeasured. The fixture separately uses a 524,288 byte packed lighting image and 3,538,944 bytes of shadow data, plus CPU staging and driver resources.
- All new variants drop recurring hemisphere traces from 354.43 to zero. Fast and dense flux and lifted fail the additional combined guard of 70.89 with 640 or 6,144 lamp rays plus about 829 or 7,984 discovery checks. Geometry, dense geometry and surface pass this guard but still do about 1,534, 24,457 and 24,330 direct evaluations per lamp update. Include all of that work in time. The combined count is not a count of every intersection.
- E26 uses 541,947 hemisphere samples through warmup. Geometry, flux, dense geometry, dense flux, surface and lifted respectively pay 1,376,256 / 983,040 / 4,687,872 / 4,325,376 / 5,074,944 / 4,325,376. Add separate initial lamp probes of 8,192, the extra surface pilot and the initial flux emission where applicable. Surface needs 12,790 moving updates just to recoup hemisphere count. Android geometry and flux would repay extra warm time after 252 and 148 moving updates in the first timing run. Flux has no such saving in the repeat. Dense modes and surface never repay on those means. These are projections without lookup or rebuild.
- [Energy audit](fixed-audit-summary.csv) passes on all new variants. Zero blackout, sealed leak, closure residue and diffuse bound violations with positive controls. Android RGB linearity error ≤1.87e−9. Moving-wall first-frame projection 95.05–96.96% of reference change and zero lag by four relative to the solver's own settled result. A lamp jump in Nocturne leaves surface at 30.62% error on frames 1, 4 and 32 on Android. Response passes, absolute convergence to the requested quality fails. E26 fails the wall, closure and response checks in this suite.

### Quality

Desktop normalized absolute luminance error in percent, 32 × 18 offset grid, independent 1,024 five-bounce walks per hit. Turn is a camera reversal without rebuilding. Sweep averages eight relit positions. Brightness is total estimated divided by reference indirect luminance on the primary view. Errors can exceed 100% when excess and missing light coexist. All new variants and both controls miss the simultaneous 15% error and 95–105% brightness gates. CPU differences matter, so the Android CSV is retained independently.

| Solver | Primary | Side | High | Oblique | Turn | Sweep | Primary brightness |
|---|---:|---:|---:|---:|---:|---:|---:|
| E26 indexed | 30.57 | 39.83 | 28.90 | 31.65 | 58.20 | 46.14 | 94.06 |
| E27 fine | 14.39 | 25.63 | 12.61 | 21.50 | 41.14 | 17.93 | 95.39 |
| Geometry | 41.74 | 45.20 | 37.03 | 34.96 | 66.57 | 43.67 | 62.42 |
| Flux | 90.71 | 188.74 | 75.47 | 84.18 | 88.45 | 90.92 | 11.87 |
| Geometry HQ | 25.09 | 28.75 | 17.16 | 24.24 | 52.21 | 27.48 | 82.44 |
| Flux HQ | 87.56 | 81.17 | 72.90 | 78.05 | 85.51 | 85.66 | 12.59 |
| Surface | 27.54 | 35.78 | 16.93 | 23.64 | 25.38 | 28.66 | 78.62 |
| Lifted | 75.25 | 70.51 | 57.97 | 69.44 | 80.17 | 74.04 | 25.25 |

The [unseen room](fixed-held.csv) with 18 triangles in nine instances, a folded divider, shelf and hidden reflector passed for every new variant. Surface front, reverse and relit errors were 5.20%, 2.37% and 2.05%, all covered. E26 relit brightness was 93.02%. Planar success is a weak predictor of complex-mesh quality. Surface returns exactly to its original primary estimate, yet the eight-angle coverage stress still misses 195/470 hits from another angle. Base reverse misses concentrated on one instance (129/159). Both sides of triangles improved this to 46 misses total, exposure testing to 43.

### Why change architecture

1. [Support](fixed-support.csv). Dense forward flux retains 17.29% of reflected hit-weighted power at deposit and 19.91% light-weighted support. Lifted improves both to 44.63% and 46.28% on Android. Visibility between representative samples discards real connections. A global gain would also amplify the large local excesses.
2. [Recompute at stored sites](fixed-sites.csv). A separate 2,048-walk reference and 768 fresh directions per site replace approximate first-hit integration, keeping the later operator and lookup. Desktop dense error moves from 24.43% to 23.49% primary and 51.68% to 50.11% turn. The wider ring with up to 12,288 sites gives 23.05% and 51.45%. This intervention is stochastic. It tests a large sampling increase, not an exact mathematical bound.
3. [Recompute at visible hits](fixed-visible.csv). On Android the surface first term at actual points recovers 99.75–101.24% brightness with 5.28–14.91% spatial error. Stored bounces two through five recover only 56.61–75.90% with 30.72–49.09% error. Replacing the first contribution alone yields 89.28–93.05% total brightness. Primary, side and turn errors become 14.30%, 17.88% and 11.92%. Gathering the remaining incident light at those same first hits still leaves all views dim. These checks cost 396–435 ms for just 373–512 points. They establish a dependency on both visible sampling and hidden transport. They cannot be used as an interactive solution.

### Vulkan evidence

[All 21 trials](fixed-vulkan.csv) at 1280 × 720, fixed lamp and orbiting camera. Three runs with direct, combined, combined, direct blocks each using 32 warm and 96 measured frames. Median incremental frame and GPU times in ms are separate paired deltas. CPU and GPU overlap. Variation across blocks precludes treating small deltas as precise rankings.

| Mode | Frame | GPU |
|---|---:|---:|
| Indexed | 1.470 | .352 |
| Dense geometry | .192 | .273 |
| Dense geometry forced upload | .254 | .271 |
| Dense flux | .166 | .265 |
| Surface | .270 | .366 |
| Surface forced upload | .361 | .347 |
| Lifted | .202 | .245 |

Camera-only changes reuse the texture. Forced upload repacks and sends 524,288 bytes per frame. Zero pack drops or clipped channels. Mean absolute transfer error ≤0.37 of an 8-bit level against CPU lookup, which checks agreement with the same biased operator. Captures include direct, combined and indirect. Results exclude moving-light rendering, Android rendering, thermal endurance, 2020 hardware and competitor comparisons.

### Next decision

Keep resident display, energy audits and the frozen controls. Compare a connected, area-integrated mesh representation for hidden exchange plus visibility-driven reconstruction at actual G-buffer positions against an independent persistent world-space alternative. Test hidden bounces in isolation first, then combine with bounded visible work. Enforce the same gates, arbitrary-hit lookup, disocclusion, closed partitions, streaming costs and another independent complex mesh. Include actual moving-light frames on the phone. E28 remains dependent on a viable fixed layer.

## Reproduce

Run in a clean PowerShell session from the checkout root. Change the output directory to preserve an earlier run. Use Python 3.10+ with the standard library. The archive for this run is %TEMP%/kaiju-gi-fixed/fixed-layer.zip. The checked-in CSV format uses ratios, milliseconds, decimal bytes and nanoseconds where labeled. The full logs include raw frames and reference decomposition.

```powershell
$out="$env:TEMP/kaiju-gi-fixed"
$run='./tools/gi-operators.ps1'
foreach($device in 'desktop','android') {
    $opts=@{Output=$out}
    if($device -eq 'android'){
        $opts.Phone=$true
        $opts.Adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
    }
    & $run @opts -Name controls -Modes "indexed,fine"
    & $run @opts -Name fast -Modes "geometry,flux" -Suite fixed
    & $run @opts -Name dense -Modes "geometryhq,fluxhq" -Suite fixed
    & $run @opts -Name blind -Modes "indexed,fine" -Suite held
    & $run @opts -Name ceiling -Modes "geometryhq,wide" -Suite ceiling
    & $run @opts -Name combined -Modes "surface" -Suite fixed
    & $run @opts -Name visible -Modes "geometryhq,surface" -Suite visible
    & $run @opts -Name repeat -Modes "flux,geometry,indexed" -Suite speed
    & $run @opts -Name guard -Modes "lifted" -Suite lifted
    python -B src/integration_testing/gilab/meshgi/compare_fixed.py "$out/$device"
}
Push-Location src
go build -tags "debug,editor,filedrop,rawsrc" -o "$out/mesh.exe" ./
Pop-Location
$orders=@{
    render="indexed geometryhq fluxhq geometryhq-upload surface surface-upload lifted"
    render2="surface-upload surface geometryhq-upload fluxhq geometryhq indexed lifted"
    render3="indexed geometryhq fluxhq surface geometryhq-upload surface-upload lifted"
}
foreach ($trial in 'render','render2','render3') {
    foreach ($id in $orders[$trial].Split(' ')) {
        $env:KAIJU_GI_MESH_FIXED=$id.Replace('-upload','')
        $env:KAIJU_GI_MESH_INDEXED='0'
        if ($id -eq 'indexed') {
            $env:KAIJU_GI_MESH_FIXED=''
            $env:KAIJU_GI_MESH_INDEXED='1'
        }
        $env:KAIJU_GI_FORCE_UPLOAD=if($id.EndsWith('-upload')){'1'}else{'0'}
        $env:KAIJU_GI_MESH_CAPTURE="$out/$trial/$id"
        New-Item -ItemType Directory -Force "$out/$trial/$id" | Out-Null
        & "$out/mesh.exe" -integrationtest=gi-mesh *> "$out/$trial/$id/log.txt"
        if($LASTEXITCODE){throw $id}
    }
}
python -B src/integration_testing/gilab/meshgi/compare_fixed.py "$out"
```

Regression checks passed from src/integration_testing/gilab. The separate coverage test uses the Nocturne scene and logs misses by instance.

```powershell
go test -count=1 ./... ../../tinybvh/...
go vet ./... ../../tinybvh/...
go test -count=1 -tags debug,editor,filedrop,rawsrc -run '^TestGITexture' ..
go test -count=1 -tags purego ./meshgi/... ../../tinybvh/...
go test -count=1 -tags F64 ./meshgi/...
go test -count=1 -race -cpu=4 ./meshgi/... ../../tinybvh/...
$env:KAIJU_GI_27='1'
go test -count=1 -cpu=4 -v -run '^TestSurfaceCoverage$' ./meshgi
```
