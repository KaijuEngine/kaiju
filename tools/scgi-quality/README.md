# Bistro quality and traversal checks

Use the [Bistro project workflow](../scgi-bistro/AUTHORING.md) and the
current selection manifest. The M5 Shared project has 702 selected models.
Keep the original three projects and their builds. For a renderer change,
work on new copies alongside them so the relative SDK path stays valid.
Use an updated raw-source editor. Never edit a live test project during a run.

## Prepare the desktop players

Use an existing **Low** project with the editable route, once per full
scene. Validate it before making changes. Rebuild the conversion cache,
refresh Studio programs and install the new controls. Check each command's
exit code before proceeding. The example assumes an isolated Interior copy.
Use QualityExterior for the second project.

```powershell
$env:CGO_ENABLED='0'
$base="$PWD\.cache\scgi"
$p="$base\QualityInterior"
$editor="$PWD\kaiju-scgi-quality.exe"
& $editor validate --project $p
Push-Location src
$env:AFTERLIGHT_REFRESH_STOCK='1'
go run -tags='editor,debug,rawsrc,filedrop' ../tools/gi-production/android/archive.go $p scgi
Remove-Item Env:AFTERLIGHT_REFRESH_STOCK
Pop-Location
python -B tools/scgi-bistro/refresh.py $editor $p --blend all
python -B tools/scgi-quality/install.py $editor $p
& $editor validate --project $p
Push-Location src
go run -tags='editor,debug,rawsrc,filedrop' ../tools/gi-production/android/archive.go $p
Pop-Location
```

Open **Guided tour** in Stage and edit the **bistro-tour** component.
Save Quality as Low, Medium, High, Ultra or Custom. The numerical fields
and lighting switches only apply to Custom. Hardware Queries is independent
of Quality. Reopen the Stage and run Play with no SCGI overrides to use
the saved selection. The desktop tour starts with Ultra enabled. The
mobile Low recheck uses refreshed Studio programs and the existing Low
tour, without install.py. Follow the Android section of the Bistro workflow
including the memory guard. Phone runs remain on the software path.

## Capture and time

Launch game.exe from its build directory. Use a new process and a fresh
absolute output path for each arm. SCGI_MODE=off leaves the direct lights
and shadows intact, with no surface cache, queries or patch dispatches.
Use one control across all presets. Run timings alone after captures finish.
Use the following example once per project and choose a new prefix for a
repeat. The audit accepts the software timings when --software is set.

```powershell
$prefix="$base\room5"
$env:SCGI_VARIANT='red'
Push-Location "$p\build"
try {
    foreach ($action in 'motion','measure') {
        $env:SCGI_ACTION=if ($action -eq 'motion') {'capture'} else {'measure'}
        foreach ($backend in 'hardware','software') {
            if ($backend -eq 'software' -and $action -eq 'motion') {continue}
            $env:SCGI_BACKEND=$backend
            $tag=if ($backend -eq 'software') {'sw-'} else {''}
            foreach ($q in 'off','low','medium','high','ultra') {
                if ($backend -eq 'software' -and $q -eq 'off') {continue}
                $env:SCGI_QUALITY=if ($q -eq 'off') {'Ultra'} else {$q}
                $env:SCGI_MODE=if ($q -eq 'off') {'off'} else {'on'}
                $env:SCGI_OUTPUT="$prefix-$tag$action-$q-$env:SCGI_MODE-red"
                if (Test-Path $env:SCGI_OUTPUT) {throw 'Existing evidence'}
                & .\game.exe
                if ($LASTEXITCODE) {throw 'Player failed'}
            }
        }
    }
} finally {
    Pop-Location
    foreach ($name in 'ACTION','QUALITY','MODE','BACKEND','VARIANT','OUTPUT') {
        Remove-Item -LiteralPath "Env:SCGI_$name" -ErrorAction SilentlyContinue
    }
}
python -B tools/scgi-quality/audit.py $p $prefix --software
python -B tools/scgi-bistro/motion.py "$prefix-motion-off-off-red" "$prefix-motion-ultra-on-red" "$prefix-ultra-review"
```

The player advances 48 warmup frames and records 456 poses. The 24 Hz
review movies are for inspection. Only measure records frame intervals
and GPU timestamps. Native build time includes pipeline setup, upload
and a fence wait. Native bytes are additional to the packed geometry
and tinybvh data. Scratch is temporary. PatchesNS includes traversal,
lighting, temporal accumulation and any patch filtering. OpaqueNS includes
material reconstruction and any pixel denoising. GPU events may overlap.

## Single-variable checks

Run `python -B tools/scgi-quality/control.py $editor $p $base/Detail5`
for Interior and use a separate Range5 destination for Exterior. This
build overlays only the game's selector and copies the same archive.
Use SCGI_ACTION=still for the 19 endpoints. Set SCGI_CONTROL to baseline,
raw (no denoising), local (no distant light), narrow (two cascades), or
narrowLocal (two cascades without distant light). These last two deliberately
bring the boundary near the camera. Keep the standard preset runs separately.
For traversal use the normal player with SCGI_BACKEND=hardware or software.
The fallback value requests hardware for the cache while deliberately
omitting the device feature at startup. Verify the recorded reason.

Run `python -B tools/scgi-quality/compare.py FIRST SECOND MODE OUT`.
Use mode distance for probe versus local, filter for denoised versus raw,
or native for hardware versus software. FIRST and SECOND are evidence
directories. OUT is a fresh prefix for the JSON measurements and crop sheet.
Differences use display RGB codes from 0 to 255. The sheet amplifies
absolute differences eightfold only in the right column.

## Measured changes

Keep each executable and its matching game.dat in its own build
directory. Use the original game archive unchanged. For the capture loop
above, choose a separate prefix for motion if space is tight. To replay
an existing player, set the working directory to its build directory and
use a new output prefix. The audit checks recorded output paths.

```powershell
$timings="$base/room6b"
$motion="D:/Kaiju-SCGI-20261226/room6b"
python -B tools/scgi-quality/audit.py $base/QualityInterior $timings --motion-prefix $motion
$ref="$base/room5-motion-ultra-on-red"
$test="$motion-motion-ultra-on-red"
python -B tools/scgi-quality/regression.py $ref $test
python -B tools/scgi-quality/pixels.py $ref $test "$base/room6b-ultra-deltas.json"
python -B tools/scgi-bistro/motion.py "$motion-motion-off-off-red" $test "$base/room6b-ultra-replay"
```

Use city6b, city5 and QualityExterior for the second scene. The regression
test requires byte identity. Keep its nonzero exit when native acceleration
changes traversal order. The separate pixel report gives the maximum
absolute RGB channel difference per pixel and counts across the route.
It does not override the strict result. The audit compares restored frames
within each build separately. Use SCGI_ACTION=measure with the same
inputs and no image recording for timing. Run one player at a time.

For CPU sampling, run
`python -B tools/scgi-quality/profile.py $editor $p $base/Trace` with
a new destination. Launch that copy with the same measurement settings.
Use `go tool pprof -top -cum EXE OUTPUT/cpu.pprof`. Go samples can span
concurrent workers. Compare elapsed times from uninstrumented runs.

PatchRigidBytes counts retained placement payload on CPU. PatchReusedFaces
counts contributions reused during grid preparation. Android uses streaming.
PatchNativeInputBytes counts the actual TLAS records and changed vertex
positions sent on a build. PatchNativeReusedFaces counts triangles skipped
from that upload. Both counters reset on ordinary frames. Packed cache
uploads are separate. A shared BLAS can outlive an older descriptor set,
so native bytes describe the current scene, not peak process residency.

## Persistent storage checks

M6d through M6f use one coherent mapped snapshot for the cascaded desktop
scene. After waiting for submitted readers, the renderer can reuse an
unchanged mesh tree or world-space triangle stream at the same offset.
M6e also reuses unchanged primitive-to-material references and pixels
from immutable, copy-on-write images. The material coefficients and
tile dimensions are rewritten. The site and feedback records are rebuilt.
Only the existing identical-site migration rule can restore history after
camera shifts. Android retains streaming with no residency map.

`UploadedBytes` counts logical writes to the packed scene, light payloads
and push constants, excluding unchanged ranges and alignment gaps.
It does not measure physical bus traffic, double writes during packing
or total memory consumption. Read `GPUBytes` for packed capacity and
`PatchNativeInputBytes` separately for native acceleration inputs.
The active cache metadata estimate excludes map overhead. The device
idle wait during snapshot replacement is charged to preparation.

Run `python -B tools/scgi-quality/traffic.py OUTPUT.json RUN1 RUN2`
with measurement directories for wall time, GPU scopes, preparation,
startup and byte totals. Older single-BLAS inputs are inferred and marked.
Use `go test -count=1 ./rendering/gi/patches -run 'TestResident|TestRigid|TestReceiverRangeShifts'`
from src to test retention, invalidation, changed materials and failed builds.

M6f also retains ordered receiver candidates for each group of 64
consecutive triangles on rigid desktop placements. A camera shift can
reuse those candidates only when the grid pitch, level count and clipped
cell ranges still match. Dense placements can revert to one reduction
per placement. This stores geometry on the CPU, without changing how
radiance history is validated. Compare PatchPrepareNS at frames with
PatchHistoryCopies, startup preparation, and peak PatchRigidBytes.
The retained byte estimate excludes transient copies and map overhead.

## Snapshot residency

To identify actual memory types on a desktop Vulkan driver, build the
diagnostic overlay and run it with the same measure settings as the
ordinary player. Keep the matching archive read-only. Save stderr
alongside the run directory with an added .err suffix. Use fresh
output paths for each comparison.

```powershell
python -B tools/scgi-quality/memory.py $editor $base/QualityExterior $base/MemoryTrial
python -B tools/scgi-quality/residency.py $base/city6i-binding-on-red $base/city6j-binding-on-red
```

memory.py logs memory type bits at successful buffer binding and the
actual handle at each snapshot reservation. residency.py checks the
handle, capacity, coherent mapping and flag mask before grouping CPU
and GPU costs by grid changes, scene edits and ordinary frames. This
observes the selected heap, not physical page migration by the driver.
Use a separate ordinary build for elapsed performance.

M6j prefers coherent device-local memory for desktop cascades and falls
back to a regular coherent allocation. M6k additionally refreshes cached
placements on worker threads for large desktop grid shifts. Inputs stay
immutable, each worker owns its cell table and the final reduction uses
scene order. PatchScratchBytes estimates the larger of packing scratch
and concurrent worker tables plus job records. It excludes map overhead,
temporary slice growth and prior cache generations. PatchRigidBytes
counts retained placement payload separately. Android stays on the
bounded streaming path.

## Native GPU profiling

Build a separate timing overlay from the repository root. It uses
the validated game archive through a hard link. Treat the source and
linked copies as immutable. Run only one player at a time.

```powershell
python -B tools/scgi-quality/gpu_profile.py $editor $base/QualityExterior $base/ProfileTrial
```

Use the measure loop above with this build for four exterior runs.
Append the suffixes below to a prefix such as `$base/route-gpu`.
Keep the hardware request fixed. Check settings and poses against the
uninstrumented controls with regression.py.

| Suffix | SCGI_MODE | SCGI_QUALITY | SCGI_GPU_REPLAY |
| --- | --- | --- | --- |
| -off-off-red | off | Ultra | 0 |
| -timers-on-red | on | Ultra | 0 |
| -replay-on-red | on | Ultra | 1 |
| -repeat-on-red | on | Ultra | 1 |

Run `python -B tools/scgi-quality/gpu_cost.py $base/route-gpu`.
The timer-only run records bottom-of-pipe spans around actual dispatches
and the opaque render pass. Comparing the latter with GI off includes all
material and raster interactions. The total opaque timer already includes
surface compute. The replay runs execute four diagnostics in rotating
order. They trace identical primary sample directions into one reserved
word per site. The lit variant includes materials, previous incident light
and visibility. It omits the final temporal write and distant probe.
The extra storage can change allocation growth. Cache warming, overlap
and shader compilation prevent exact attribution from timing differences.
Use the original player for whole-game performance.

## Comparing Android captures with limited device storage

After budget.py creates the temporary mobile overlay and before packaging
the APK, run the first command. Supply the two local lossless 1920×1080
control directories. Run the guarded capture procedure in the Bistro
guide with fresh output directories. Pull each result to the same local
volume as the references. Allow space on the phone for changed images.

```powershell
python -B tools/scgi-quality/mobile_reuse.py instrument $overlay $off $on
# After replay and transfer, repeat for each matched pair.
python -B tools/scgi-quality/mobile_reuse.py recover $off $offNew
python -B tools/scgi-quality/regression.py $off $offNew
python -B tools/scgi-quality/mobile_reuse.py recover $on $onNew
python -B tools/scgi-quality/regression.py $on $onNew
```

Each capture writes a SHA-256 digest of its own raw readback before
comparing with the control. Changed frames also write PNGs. Recovery
verifies each record against decoded pixels and hardlinks identical
frames locally. Keep the linked files immutable. Timing runs skip
image readback, digest comparison and encoding.

## Measuring frame pacing

Pass `--fps 120` to `times.py` for the two desktop scenes or
`--fps 30 --fps 60` for the phone. Use separate outputs for each device.
The table counts whole-game and GPU intervals separately using the exact
fraction of a second. The JSON includes frame indices for each category.
Grid shifts and geometry changes can coincide. The all-frame count includes
each interval once. Keep loading and the 48 warmup frames outside the
456-frame measurement.

## Reusing identical captures

Generate a reference manifest once per complete lossless motion directory.
Build a separate capture player and set SCGI_REFERENCE to the absolute
matching reference directory for each arm. Set SCGI_ACTION to capture.
Use a fresh destination on the same volume.

```powershell
$ref="$base/city6f-motion-ultra-on-red"
python -B tools/scgi-quality/motion_reuse.py $ref "$ref.rgba.json"
python -B tools/scgi-quality/motion_reuse.py $base/QualityExterior $base/ReplayTrial --editor $editor
```

The overlay hashes every new GPU readback before PNG encoding. It uses
a hard link only for a matching SHA-256 of the opaque RGBA bytes at
the same pose. Each mismatch is saved separately. Preserve these files
as immutable. Check actual.sha256 against the manifest, then use
regression.py to compare the saved images and poses. Use the ordinary
player for performance tests.

## Implementation scope

The [published presets](https://docs.unity.com/en-us/engine/6000.7/manual/lighting-overview/lighting/surface-cache-gi/volume-override-reference)
and [surface cache description](https://docs.unity.com/en-us/engine/6000.7/manual/lighting-overview/direct-and-indirect-lighting/lightmapping/surface-cache-gi-introduction)
guide the feature ordering. Numerical settings and algorithms below are
Kaiju choices. There is no matched cross-engine test.

| Tier | Pitch | Grids | Rays per patch | First sample multiplier | History cap | Feedback and patch filter | Probe | Pixel passes |
| --- | ---: | ---: | ---: | ---: | ---: | --- | --- | ---: |
| Low | .25 | 4 | 2 | 1 | 64 | off | off | 0 |
| Medium | .125 | 4 | 2 | 1 | 32 | on | off | 0 |
| High | .09375 | 5 | 4 | 2 | 16 | on | on | 1 |
| Ultra | .0625 | 6 | 8 | 2 | 8 | on | on | 3 |

M5 flattens all eligible triangles into one world-space BLAS under
an identity TLAS. M6b uses groups of consecutive placements with identity
transforms. The custom index adds the group's starting primitive to the
local triangle ID for both candidate and committed hits. M6c recomputes the Vulkan opaque flag at every TLAS build for groups
with no alpha cutouts. Mixed groups retain per-hit alpha testing.
All versions use the same lighting and sample directions. The
software BVH stays available. For distance, six cosine hemispheres trace
64 rays each from the snapped center. The outer two cells blend toward
that directional estimate. It cannot reproduce local parallax or distant
occluder detail. The pixel passes sample symmetric tangent-plane pairs in
the full-resolution material resolve. This differs from a separate
low-resolution screen-space denoiser. Recursive orders use the preceding
incident field and are not a fixed bounce count.
