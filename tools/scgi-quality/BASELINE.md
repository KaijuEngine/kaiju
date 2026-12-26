# Profiling the GI-disabled Bistro baseline

The controls in this directory operate on a temporary game build overlay.
They do not modify the saved Stage, material graph, engine or packaged
game.dat. Run from the repository root against the validated Shared project
with the [Bistro Android workflow](../scgi-bistro/AUTHORING.md). Use its
memory guard and side-by-side package. Never use this player for acceptance
measurements or distribute its diagnostic shaders.

## Preparing the overlay

Set `$p` to the absolute Shared project path and `$overlay` to a fresh
absolute output path. Validate the project, then prepare the ordinary
mobile overlay. Add the probe before invoking the Android packaging step.

```powershell
python -B tools/scgi-bistro/android/budget.py $p $overlay --share --settle --residency
python -B tools/scgi-quality/baseline.py $overlay
```

For the additional fragment controls, create another fresh budget overlay.
Generate reference shader sources and verify that recompilation reproduces
**every** solid and masked material module byte for byte. The source tool
uses Kaiju's Studio compiler. Keep the output out of Git.

```powershell
$emit = (New-Item -ItemType Directory "$overlay/emit").FullName
$shaders = (Resolve-Path src/editor/editor_embedded_content/editor_content/renderer/src).Path
Copy-Item tools/scgi-quality/baseline_emit.go.txt "$emit/emit.go"
Push-Location src
try {
    go run "$emit/emit.go" $p $emit $shaders
    if ($LASTEXITCODE) { throw "Shader reproduction failed" }
} finally { Pop-Location }
python -B tools/scgi-quality/baseline.py $overlay $emit
```

The fragment experiments compare the SHA-256 of the loaded module to
the original before substituting any diagnostic code. To compare the
`nosurface` output to the original GI-off motion, optionally add
[local capture reuse](README.md#comparing-android-captures-with-limited-device-storage)
before packaging. Check every command exit code. Build with the overlay's
memory.json, verify the original archive digest and use fresh output names.

## Running the comparisons

Use one process per arm. In the replay config set Mode to off, Variant
to red, FullShadows to false, Action to measure and Diagnostic to a
value below. Keep the same 48 warmup frames, 456-frame tour, 1920×1080
attachments and display surface. Repeat base after warming. For captures
use Action capture on the second player in a separate process.

| Diagnostic | Change relative to base |
| --- | --- |
| base | Extra counters and visibility timestamps only |
| clip | Scissor opaque draws to a single pixel |
| quarter | Scissor opaque draws to the central 960×540 pixels |
| thin | Keep approximately one mesh key in four using FNV-1a after normal camera visibility and streaming. Measure the actual remaining triangles |
| noopaque | Omit opaque draw commands after descriptor and texture preparation |
| flat | Replace solid camera fragment code with a constant three-output shader |
| simple | Include masked materials in flat, losing cutout discard |
| reverse | Reverse opaque outer material batches only |
| noshadow | Omit shadow-map draw calls. Clears and the original shading code remain |
| nocompose | Omit the final combine draw. Retain the render pass and blit |
| shell | Empty camera opaque, transparent and shadow input lists before material visibility. Keep clears, composition, loaded Stage and updates |
| nosurface | Compile out the surface receiver with KAIJU_NO_SURFACE_GI. GI is already off in base |
| litonly | Force the light visibility result to one, without omitting the shadow passes |
| nodirect | Skip pbrAccumulateLights, retaining environment and material evaluation still used by the compiler |
| litbare | Combine nosurface and litonly |
| bare | Combine nosurface and nodirect |

After pulling completed run directories, pass an unmodified reference
GI-off timing run and the probe paths to `baseline_cost.py`. It calls
`regression.py` to compare every pose and setting, checks disabled GI,
and writes adjacent .costs.json files. Compare the per-frame candidate
and texture counts across arms. Read VisibilityGPUNS from the independent
query submission. It is outside the main GPU timer. VisibilityNS includes
CPU preparation and waiting for prior graphics. LoadNS includes both
the asset read/decode and SetupTexture. Do not add overlapping totals.
Omitting draws can also change subsequent passes, coverage, tile culling
and memory traffic. A reversed stream is a sensitivity test, not a count
of shaded fragments. Differences between variants include compiler effects.

## Reproducing the investigation table

Use separate suite directories and output names of the form
`off-red-measure-base1`. The suffix is the diagnostic followed by its
repeat number. The first suite contains base1, base2, thin1, clip1,
quarter1, noopaque1, flat1, simple1, reverse1, noshadow1, nocompose1
and shell1. The second contains base3, nosurface1, nosurface2, litonly1,
litbare1, nodirect1 and bare1. The diagnostic field itself has no number.
Run base2 and nosurface2 after the player has warmed up. Store the
separate nosurface capture outside these timing directories.

With `$reference` pointing to the unmodified GI-off measure directory
and `$suite1` and `$suite2` pointing to the two sets of pulled results,
run the following from the repository root with Python 3.10+ and Pillow.

```powershell
$runs = Get-ChildItem -Path $suite1,$suite2 -Directory -Filter 'off-red-measure-*'
python -B tools/scgi-quality/baseline_cost.py $reference $runs.FullName
if ($LASTEXITCODE) { throw 'Measurement validation failed' }
python -B tools/scgi-quality/baseline_table.py $suite1 $suite2
if ($LASTEXITCODE) { throw 'Matched controls failed' }
```

Compare the output with the [recorded table](../../docs/research/gi/DUO_BASELINE.md).
The counters validate workload selection. Establish pixel equality separately
with the capture procedure. Never use Python's `-O` flag for these checks.
