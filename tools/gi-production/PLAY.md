# Afterlight

The examples assume the default `.cache` directory. If you set
`KAIJU_ENGINE_CACHE`, substitute that directory for `.cache` in explicit
paths. The tools use it automatically for default inputs and outputs.
Keep required evidence outside volatile storage.

## Sparse transfer comparison

Use a fresh copy of a validated Gallery, textured or Nocturne project
with the matching SDK and gameplay. Keep the second1 control separate.
The captured receiver uses 32 fixed geometric links per row. Camera
motion leaves this world data intact. Live lighting updates on a source
change. The zero and frozen controls keep the same supported footprint.
All three measure full redraw on both arms by default.

For variable-width live transfer, select `--transfer variable` on the
capture and timing commands and `--visible-requests 9` on the Android
build. The existing 32 setting identifies the control configuration.
The variable solver prepares 1,024 directions and retains up to 96 links
per row. Both arms must log `transfer=9`. The door test rebuilds on three
switches after initial preparation, outside the warm timing window.

Use `--transfer quadrature` for selector 10. The Windows tour, door, lamp
and timing commands use the same 32 control setting. Each row starts
with 4,096 directions and stores at most `min(48, 1000000 / sites)` hits
using integer division. The donor counter reports the actual stored hits.
The Windows live watchdog allows 900 seconds per arm including preparation.

Use `--transfer shared` for selector 11, retaining the same 32 setting.
Preparation uses 4,096 directions per row, up to 128 links per row and
1,250,000 links overall. The donor counter now measures the shared
surface pool independently of receiver count, up to 65,535 positions.
This runs the off and live arms. On Android the matching build requires
`--visible-requests 11`.

For a separate matched trial, append `--stationary reuse` to the transfer
capture and timing commands on both platforms and to the Android APK build.
Replay checks a submitted reuse decision on the last
warm frame and all 120 idle frames on each arm. It requires a timed
`stationary-inputs` transition in place of each idle opaque pass. The
moving tour must always redraw, including during blackout. After each
Gallery door change, replay requires one to five `reject_batch` frames
starting immediately, then one `cold` frame. It verifies the same schedule
on both arms and requires reuse on every other stationary door frame.

For a matched depth-first trial, append `--opaque-depth` alongside
`--stationary reuse` on each transfer command and the Android build.
For Nocturne use `--scene nocturne --transfer live` and APK selector 7.
The APK check requires both the depth session marker and renderer flag.
The depth counter measures **recorded** work and must advance every
frame, even during idle reuse. A reused frame discards the opaque command
before submission. Its GPU timings must show `stationary-inputs`, zero
opaque time and no opaque pass. Moving frames require the opaque pass.

### Windows device relighting

Run `--transfer device` (selector 12) only on Windows. Android rejects
this selector. Use the same fresh Windows player for the `--transfer live`
CPU control. Both use 32 links per row and up to 16,384 donors. Each
device update pushes 64 bytes for direct light and 64 for the gather.
Unchanged frames upload zero. Replay checks constant allocation counters
within each geometry state. Partition edits also upload geometry and the
initial atlas. Complete GPU timings include both dispatches.

```powershell
$tools = 'tools/gi-production'
$project = '.cache/gi-transfer-device-nocturne'
$pair = @('--project',$project,'--scene','nocturne','--stationary','reuse','--opaque-depth')
foreach ($control in 'live','device') {
    python -B "$tools/android/visible_pixels.py" @pair --transfer $control --output "$project-$control.json"
    if ($LASTEXITCODE) { throw "Inspect the tour capture" }
    python -B "$tools/desktop_visible_cost.py" @pair --transfer $control --screen --output "$project-$control-cost"
    if ($LASTEXITCODE) { throw "Inspect the timing logs" }
}
python -B "$tools/android/visible_pixels.py" --replay "$project-device.json" --compare-live "$project-live.json"
```

For the Gallery variant, set the matching project path and scene. Run
the pixel command separately with `--lamp` and `--door` for each control.
Use a fresh output filename for each run.

### Windows contact patches

For the contact patches run the Windows loop above with a fresh player
and `foreach ($control in 'device','pieces-zero','pieces')`. Compare the
live tours using `--replay "$project-pieces.json" --compare-live "$project-device.json"`.
Use `--transfer pieces` (selector 13) for the Gallery lamp and door checks.
`--transfer pieces-zero` (selector 14) measures the same material lookup
with zero indirect light. The tour must match off on every frame.
Android rejects both selectors.

Keep the 32 control setting. Each patch has a private address in an atlas
of up to 1024 × 512 texels. Replay checks 1 to 524,288 reported sites
and 1 to 65,535 donors independently. It charges the recorded allocation
and rebuild bytes, including the extra chart addresses and packed inputs.
Live light changes push 128 bytes. A geometry rebuild can upload more.
Unchanged geometry and lighting require zero upload.

Run the Windows variant with `--transfer exposed` (selector 15) on the
same tour, timing, Gallery lamp and door commands as `--transfer pieces`.
Keep the 32 setting and the same site, donor and upload limits. Both
arms must report `transfer=15`. Compare the live tours with
`--replay "$project-exposed.json" --compare-live "$project-pieces.json"`.
Android rejects this selector.

### Windows packet transfer

Use `--transfer packets` (selector 16) on the Windows tour, timing,
Gallery lamp and door commands. Both arms must report `transfer=16`.
Keep `--rays 32` as the control setting. Packets are eight entries wide,
with up to 384 packets per row and 128 on large scenes. The live update
uses two 64-byte pushes. Android rejects this selector.

Run the first trial in Gallery. Hold the full Nocturne packet player
pending the [capacity review](../../docs/research/gi/CURRENT.md).
Use the loop below with a fresh Gallery project, a matching geometry file
and `$pair = @('--project',$project,'--scene','gallery','--transfer','packets','--stationary','reuse')`.
The manual writer uses `KAIJU_GI_REQUESTS=16`. Use a separate file from selector 15.
The harness allows up to two hours per live packet launch, including
the repeated PNG capture and any rebuilds after moving the door.

### Windows compressed packets

Use `--transfer compressed` (selector 17) with the same Windows tour,
timing, lamp and door commands. Android rejects this selector. Both
arms report `transfer=17` and keep `--rays 32`. All scenes now use a
fixed limit of 128 packets per row, eight entries per packet. Packing
is lossless for those rows. Gallery selector 16 uses a larger row
limit, so compare the images separately. The 60,000,000 byte cap
includes the packed payload, descriptors and taps. The prepared file
contains additional geometry. Each live light update pushes 128 bytes.

Omit `--prepared` to build in the live player. To prepare offline, use a
clean PowerShell session at the repository root with a fresh, validated
project and matching Windows build. Export the exact placement order in
one manual selector 15 launch. Close the game before building the file.
Use new absolute paths outside the project for both outputs. The writers
refuse to overwrite files.

```powershell
$project = '.cache/gi-transfer-compressed-nocturne'
$placements = Join-Path $PWD "$project-placements.json"
$file = Join-Path $PWD "$project.gi"
$env:KAIJU_GI_VISIBLE = '1'
$env:KAIJU_GI_VISIBLE_RAYS = '32'
$env:KAIJU_GI_REQUESTS = '15'
$env:KAIJU_GI_EXPORT_PLACEMENTS = $placements
try {
    python -B tools/gi-production/desktop.py live --receiver charts --project $project --reuse
    if ($LASTEXITCODE -or !(Test-Path -LiteralPath $placements -PathType Leaf)) { throw "Check the placement export" }
} finally {
    Remove-Item Env:KAIJU_GI_VISIBLE, Env:KAIJU_GI_VISIBLE_RAYS, Env:KAIJU_GI_REQUESTS, Env:KAIJU_GI_EXPORT_PLACEMENTS
}
Push-Location src
try {
    $env:KAIJU_GI_PLACEMENTS = $placements
    $env:KAIJU_GI_PREPARE = $file
    go test -tags=surfacegi -v -count=1 -timeout 2h -run '^TestBuildCompressedGeometry$' ./rendering
    if ($LASTEXITCODE -or !(Test-Path -LiteralPath $file -PathType Leaf)) { throw "Inspect the builder log" }
} finally {
    Remove-Item Env:KAIJU_GI_PLACEMENTS, Env:KAIJU_GI_PREPARE
    Pop-Location
}
```

Check the builder's `KAIJU_GI_PREPARED wrote` digest and byte count.
For the comparison loop below use this project and file, and set
`--transfer compressed`. Timing and pixel launches clear inherited
placement export and input settings on both arms.

### Visible intervals and opaque winner controls

Selector 20 is a lookup-only Nocturne control. Generate the isolated Studio
editor with `python -B tools/gi-production/affine_overlay.py --relay`, using
the printed overlay in the editor build as for the affine test. Recook and
validate both materials in an isolated copy. Use `--visible-requests 20`
in the Android build and `--transfer relay-zero` for measurement. Require
`--opaque-depth --stationary reuse` on both arms and the full material
texel mirror. The fragment stage is built with
`glslc -O -I src/editor/editor_embedded_content/editor_content/renderer/src src/rendering/gi/firsthit/opaque_relay.frag -o src/rendering/gi/firsthit/opaque_relay.frag.spv`.
Black parity is only a negative test.

For 21 use the original 16 Gallery archive and a refreshed SDK and project
Go sources. The two controls share neither an operator file nor a solver.
Use `--transfer intervals --scene gallery --stationary reuse` with
`android/visible_pixels.py` and the short cost harness. Use the Windows
writer below with `KAIJU_GI_REQUESTS=21` and a closed Gallery. The same
unlit file can be used for another lamp or tint. Compare the live and off
tour, then `--lamp` and `--door`. Keep an individual log per run. From src,
set `KAIJU_GI_CHART_INPUT` to the exported chartcheck folder,
`KAIJU_GI_INTERVAL_INPUT` to the resulting geometry file and run
`go test -tags=gireference,surfacegi -count=1 -v -run '^TestIntervalGalleryReference$' ./rendering/gi/charts`.

On the physical Duo 2 use only the side-by-side research session. Build
with `--visible --visible-requests 21 --point-shadows --stationary reuse`.
The first untimed Gallery pixel tour writes a single unlit file in app
storage under the session build identity. Subsequent launches verify
its digest and geometry. A geometry mismatch builds at runtime. Keep the
same APK for `android/visible_cost.py --screen`, lamp and door. Capture
construction separately. A new APK needs its own first tour.

For a closed 21 writer launch, use a fresh PowerShell from the repository
root. Keep the generated file outside the editable copy. The writer exits
after the pixel tour. Point the pixel and cost readers at the resulting
file via `--prepared` in a new shell.

```powershell
$p = '.cache/gi-transfer-interval-gallery'
$env:KAIJU_GI_TRANSFER_STATS='1'
$env:KAIJU_GI_PREPARE="$PWD/$p-geometry.bin"
$env:KAIJU_GI_REQUESTS="21"
$env:KAIJU_GI_VISIBLE='1'
$env:KAIJU_GI_VISIBLE_RAYS='32'
$env:AFTERLIGHT_RECEIVER='charts'
$env:AFTERLIGHT_POINT_SHADOWS='1'
$env:AFTERLIGHT_MATERIAL_TEXELS='0'
$env:AFTERLIGHT_RESOLUTION='1280x720'
$env:AFTERLIGHT_DIGESTS='1'
$env:AFTERLIGHT_ROUTE='tour'
$env:AFTERLIGHT_STATIONARY_REUSE='1'
$env:AFTERLIGHT_COST_ARCHIVE=(Get-FileHash "$p/build/game.dat").Hash.ToLower()
$env:AFTERLIGHT_MODE='live'
$env:AFTERLIGHT_CAPTURE=(New-Item -ItemType Directory "$p/build/writer").FullName
Push-Location $p
.\build\game.exe *> ../gi-transfer-interval-gallery-writer.log
$status=$LASTEXITCODE
Pop-Location
if ($status) { throw "Check the writer log" }
```

### Color input on the original depth winner

Selector 22 uses the same unlit file as 21 on Windows. Use a new validated
Gallery copy with the current SDK, refreshed gameplay sources and all five
original graphs. Generate the isolated Studio editor from the root.

```powershell
$env:CGO_ENABLED='0';$overlay=python -B tools/gi-production/affine_overlay.py --tile; if($LASTEXITCODE){throw 'overlay'}
Push-Location src; go build "-overlay=$overlay" -tags="debug,editor,filedrop,rawsrc" -o ../kaiju-gi-tile.exe ./;if($LASTEXITCODE){throw 'editor'};Pop-Location
Get-FileHash kaiju-gi-tile.exe |Format-Table Hash
$env:KAIJU_OPAQUE_DEPTH='1';$env:KAIJU_OPAQUE_TILE='1'
$env:GOFLAGS="-overlay=$overlay"
```

Open, validate and save each material with this editor, then check
`project.validate`, reopen the restored graph and validate the project
on disk. Keep those settings through the archive build with
`go run "-tags=editor,debug,rawsrc,filedrop" ../tools/gi-production/android/archive.go $project surfacegi`
from src with an absolute project path. Shader source
`src/rendering/gi/firsthit/opaque_tile.frag` uses the same glslc options
as relay. From a new shell use the following Windows pair.

```powershell
$p = '.cache/gi-transfer-tile-gallery'
$pair = @('--project',$p,'--scene','gallery','--transfer','tile','--opaque-depth','--stationary','reuse','--prepared','.cache/gi-transfer-interval-gallery-geometry.bin')
python -B tools/gi-production/android/visible_pixels.py @pair --keep-frames --output "$p-tour.json"
python -B tools/gi-production/android/visible_pixels.py @pair --lamp --output "$p-lamp.json"
python -B tools/gi-production/desktop_visible_cost.py @pair --screen --output "$p-cost"
```

On Duo 2 use that copy, the same archive and the research-only package
procedure with `--reuse-archive --visible --visible-requests 22 --point-shadows --stationary reuse --opaque-depth`.
Pass `--scene gallery --transfer tile --opaque-depth --stationary reuse`
to Android visible_pixels.py and visible_cost.py. Run the untimed tour
first as for 21. Check the actual output and preflight flags on both arms.

### Gallery graphics queue and compact CPU pages

Use fresh copies for each hardware path. Validate before and after.
Use the editor and SDK from the same checkout, including the project
gameplay files and `sustain_visible.go`. The desktop 23 game reads 21's
closed unlit input. For the 916-face textured comparison refresh all six
editable graphs in Studio and set `AFTERLIGHT_REFRESH_STOCK=1` only
for the copied game's `android/archive.go` packaging step. This calls
the editor's RefreshStock and replaces editor-owned stock content.
Do not use that flag to reuse an existing material control.

Use the Windows writer above for the textured game, setting
`KAIJU_GI_REQUESTS=23` and selecting the new project and output paths.
For independent geometry checks also set
`$env:KAIJU_GI_EXPORT_PLACEMENTS="$PWD/$p.placements"` before launching
the writer. This path must be new. Use a new shell for all reader runs.
Use `--scene textured` with the new file. For swept and refined
geometry use request 25 on Windows and `--transfer flux`. It has a
separate geometry key. The original queue and CPU inputs cannot
substitute for it.

For contact bands (27) make fresh copies named
`.cache/gi-transfer-bands-gallery` and `.cache/gi-transfer-bands-textured`.
Use the original Studio and stock projects, validate each before editing,
and keep the ordinary archives separate. From the repository root run

```powershell
$overlay=python -B tools/gi-production/affine_overlay.py --bands
if($LASTEXITCODE){throw 'overlay'}
$env:CGO_ENABLED='0'
Push-Location src
go build "-overlay=$overlay" "-tags=debug,editor,filedrop,rawsrc" -o ../kaiju-gi-bands.exe ./
Pop-Location
if($LASTEXITCODE){throw 'editor'}
python -B tools/gi-production/band_cook.py --scene gallery
if($LASTEXITCODE){throw 'gallery'}
python -B tools/gi-production/band_cook.py --scene textured
if($LASTEXITCODE){throw 'textured'}
```

Use the current SDK and gameplay including the band reader. Set
`$env:GOFLAGS="-overlay=$overlay"` while running the archive.go step in
src with the same editor tags and `surfacegi` player. Clear GOFLAGS
after packaging. Use the Windows writer with request 27, separate
placement and geometry outputs for each scene, then `--transfer bands`
and that geometry in the paired commands below. For the textured
reference set KAIJU_GI_FLUX=2, KAIJU_GI_INTERVAL_PLACEMENTS,
KAIJU_GI_TEXTURED_INTERVAL, KAIJU_GI_INTERVAL_SHA, KAIJU_GI_TEXTURED_TOUR
(path prefix through -tour) and KAIJU_GI_CHART_INPUT. In src run
`go test -count=1 -tags=gireference,surfacegi -v ./rendering/gi/charts -run '^TestTexturedInterval(Reference|Bases|Contact)$'`.

#### Planar receiver and diagnostic replays

Use the same 27 archive and paired arguments above. Keep each trial in a
separate game copy. In its src directory build with
`go build -tags=surfacegi "-ldflags=-X kaijuengine.com/rendering.planarPieceOption=2" -o ../build/game.exe ./`
for the support test. Set the option to 1 for the earlier nearest-site
control. Omit the linker flag for 27. Never mix the unlit geometry files.
Use KAIJU_GI_FLUX=4 and 3 respectively for the textured reference replay.
The selector in the paired tool stays bands. Record the binary digest,
prepared key and geometry digest alongside it.

To isolate the material-modulated indirect response, start a fresh shell
at the checkout root after the paired run. Set $p to that game copy.
Change tour to door for Gallery containment. Use a fresh directory each
time. Repeat with AFTERLIGHT_DIGESTS=0 to retain the PNGs for a pixel
comparison. This is a readback launch outside timing.

```powershell
$env:KAIJU_GI_TRANSFER_STATS='1'
$env:KAIJU_GI_PREPARED="$PWD/$p-geometry.bin"
$env:KAIJU_GI_PREPARED_SHA256=(Get-FileHash $env:KAIJU_GI_PREPARED).Hash.ToLower()
$env:KAIJU_GI_REQUESTS='27'
$env:KAIJU_GI_VISIBLE='1'
$env:KAIJU_GI_VISIBLE_RAYS='32'
$env:AFTERLIGHT_RECEIVER='charts'
$env:AFTERLIGHT_POINT_SHADOWS='1'
$env:AFTERLIGHT_MATERIAL_TEXELS='0'
$env:AFTERLIGHT_RESOLUTION='1280x720'
$env:AFTERLIGHT_DIGESTS='1'
$env:AFTERLIGHT_ROUTE='tour'
$env:AFTERLIGHT_STATIONARY_REUSE='1'
$env:AFTERLIGHT_COST_ARCHIVE=(Get-FileHash "$p/build/game.dat").Hash.ToLower()
$env:AFTERLIGHT_MODE='indirect'
$env:AFTERLIGHT_CAPTURE=(New-Item -ItemType Directory "$p-indirect").FullName
Get-FileHash "$p/build/game.exe"
Push-Location $p
try {
    .\build\game.exe
    if ($LASTEXITCODE) {throw 'indirect'}
} finally { Pop-Location }
```

#### Contact interpolation trial

Keep the original band projects. Use `affine_overlay.py --fans` to
build the separate kaiju-gi-fans.exe editor with the same tags and
overlay procedure as 27. Copy the already verified bands gallery and
textured control projects, excluding build and kaijuPrevious, to
`.cache/gi-transfer-fans-gallery` and `.cache/gi-transfer-fans-textured`.
Run `band_cook.py --fans --scene textured` and repeat with gallery.
Check both validations and the restored Plaster hash. Use the fans overlay
for the archive command and the conforming renderer sources for the SDK.
Build each surfacegi game with planarPieceOption=3. Generate its own
prepared file and use the bands commands above. Compare original off
hashes and the full direct / indirect / combined sequence. Never use
a player linked to the fan table with another archive. The separate
`TestConformCapacity` takes the earlier KAIJU_GI_FLUX=4 inputs and
measures the cost of the extra unlit rows.

KAIJU_GI_FLUX=5 selects the textured fan reference. Pass the original
ordered placement file, the fan prepared SHA and the full paired tour
prefix as for 27. Add `TestTexturedIntervalSeams` to the reference tests.

For the second comparison use `--ring` instead of `--fans` for both
overlay and graph commands. Name the editor kaiju-gi-ring.exe. Make
new ring copies from the saved fans projects. The build must select
both options in a single argument,
`"-ldflags=-X kaijuengine.com/rendering.planarPieceOption=3 -X kaijuengine.com/rendering.conformingRingOption=1"`.
Reuse the same unlit fans geometry with the corresponding original SHA.
Keep all controls, including knots not fetched at regular edges. Check
the exact stock selection proof on the rebuilt executable. Use fresh
output prefixes. The paired command stores the PNGs at the project
prefix irrespective of the JSON name.

KAIJU_GI_FLUX=6 selects the ring CPU reference. Include
`TestFragmentCoverage` for centre and offset first hits. The test needs
the same original placement file and geometry as the preceding trial.
For the fragment diagnosis, use a new `.cache/gi-transfer-probeview-textured`
copy of ring with `--probeview` for the overlay and graph commands, using
kaiju-gi-probeview.exe. Keep both ring linker options. Run only the
indirect tour. Never count it as a lighting or timing result. Read the
first 32 columns for the RGB code mapping. For an unmodulated RGB
triplet of codes r, g, b the face is
`(faceCount + floor(nodeWords/12) - r - 32*g) mod 1024` in this build.
Bits 3 and 4 of b indicate positive incident and reflected RGB. Low
bits 0–7 mean bypass, missing frame, guard, band, constant, buried,
ordinary and patch respectively. Check for display attenuation before
inverting any channel.

Use separate `--centre` overlays and graph commands from ring copies
for the guarded retry. Use kaiju-gi-centre.exe with the project copy
`.cache/gi-transfer-centre2-SCENE`.
Add `-X kaijuengine.com/rendering.rasterCentreOption=1` inside the same
linker argument and include raster_edge.go from the checkout. This
reuses the prepared unlit file and adds camera-independent boundary
records in the player. Compare with the three ring modes, cost screen
and Gallery lamp and door. Keep capture and timing separate.

For point shadow comparisons repeat the procedure with `--pointplane`
for both Python commands, editor kaiju-gi-pointplane.exe and the new
`.cache/gi-transfer-pcf-SCENE` copied from centre2. Then `--horizon`,
kaiju-gi-horizon.exe and `.cache/gi-transfer-horizon-SCENE` from pcf.
Check that the Studio surface modules change and run
`go test -tags=surfacegi -count=1 ./rendering/spirv ./rendering -run '^Test(CentrePrograms|RasterCentreDirectory)$'`
from src with KAIJU_GI_CENTRE_PROJECT pointing to each new copy.
Time each build against its own disabled arm. Compare direct costs
between builds from the repository root after both cost screens.

```powershell
$base='.cache/gi-transfer-centre2-textured'
$alt='.cache/gi-transfer-pcf-textured'
python -B tools/gi-production/direct_cost.py --projects $base $alt --prepared .cache/gi-transfer-fans-textured-geometry.bin --output "$alt-direct"
python -B tools/gi-production/direct_cost.py --replay "$alt-direct"
```

Use the same compact Nocturne export with KAIJU_GI_CHART_INPUT,
KAIJU_GI_PLACEMENTS and KAIJU_GI_PREPARED pointing to the chartcheck
directory, gi-transfer-compact-nocturne.placements and
gi-transfer-compact-nocturne.gi respectively. Set KAIJU_GI_CONDITIONAL=1
and KAIJU_GI_OVERLAP=1 for
`go test -count=1 -tags=gireference,surfacegi -v ./rendering/gi/charts -run '^Test(ConditionalEndpoints|OverlapCost)$'`.
Clear these variables before any player launch.

#### Runtime first hits and balanced quadrature

Work on separate validated centre2 Gallery copies. Keep the saved archive,
address generator and guarded-fragment modules. Copy updated rendering
sources including firsthit and SPIR-V to each exported SDK. From its src,
build with the guarded settings below. Select option 1 and hits or option
2 and balance. Neither accepts --prepared. Both use request 27 on Windows.

```powershell
$ld='-X kaijuengine.com/rendering.planarPieceOption=3 -X kaijuengine.com/rendering.conformingRingOption=1 -X kaijuengine.com/rendering.rasterCentreOption=1'
go build -tags=surfacegi "-ldflags=$ld -X kaijuengine.com/rendering.runtimeHitOption=2" -o ../build/game.exe ./
```

From the checkout root use new output paths.

```powershell
$p='.cache/gi-transfer-balance-gallery'
$env:KAIJU_GI_TRANSFER_STATS='1'
$pair=@('--project',$p,'--scene','gallery','--transfer','balance','--stationary','reuse')
python -B tools/gi-production/android/visible_pixels.py @pair --door --output "$p-door.json"
python -B tools/gi-production/android/visible_pixels.py @pair --lamp --output "$p-lamp.json"
python -B tools/gi-production/android/visible_pixels.py @pair --keep-frames --output "$p-tour.json"
python -B tools/gi-production/desktop_visible_cost.py @pair --screen --output "$p-cost"
```

Also launch indirect with the same capture settings as centre2, without
a prepared path or digest. For TestHitGalleryReference under gireference
use the public chart input, KAIJU_GI_INTERVAL_INPUT pointing to
gi-transfer-fans-gallery-geometry.bin and KAIJU_GI_GALLERY_PLACEMENTS to
gi-transfer-fans-gallery.placements. The sites come from the saved control.
TestVisibleCutBound and TestVisibleCutBoundRelative use the public chart input
with KAIJU_GI_VISIBLE_REF=1 and surfacegi. Run TestConditionalPacketOracle
with TestConditionalEndpoints above.

For the private-row comparison use option 3 in place of 2 and the same
balance commands. Options 4, 5 and 6 use --transfer cubature, pool and
stable respectively. For the textured pair, use a centre2-textured copy
and option 7 with --scene textured --transfer flexible, then a fresh copy
with option 8 and --transfer projected. Include cache_regions.go with the
updated SDK sources. Keep planarity and ring settings. Capture the tour,
indirect and --screen without the Gallery-only door and lamp checks.
Always include the embedded firsthit SPIR-V modules, not just Go files.

For the angular comparison validate the projected copy first. Make a
fresh .cache/gi-transfer-polar-textured copy. Regenerate the overlay,
stock and Studio programs with --polar using the same procedure as
--centre, editor kaiju-gi-polar.exe and band_cook.py --polar --scene
textured. Require complete validation, roughness restore and reviewed
stock hash 12159c5a. Use this overlay for archive.go with surfacegi.
Carry selection_stock_vulkan.go, surface_piece_prepared.go,
surface_piece_vulkan.go and charts/{piece_atlas,conform_fan,polar}.go
from this revision in addition to the projected SDK. Use linker option
9 instead of 8. Run TestCentrePrograms with the new project and the
same flags as above. Keep the original archive and earlier launches
separately. No prepared stream. Use --transfer polar, --stationary reuse,
--scene textured, --keep-frames on the tour and --screen on the cost run.
For isolated output retain the projected settings with the new archive
hash. The accepted capture names use -checked-tour.json, -tour-live-a,
-tour-off-a and -proof-only after earlier rejected launches.
Use TestPolarEdges and TestPolarRecords with the projected edge inputs.
Repeat TestPolarScale with KAIJU_GI_POLAR_CELL=1 for the full 25 cm
radius. The default checks a 12.5 cm radius.

For the corrected player copy the validated polar project into
.cache/gi-transfer-polarfix-textured. Copy charts/band_prepared.go from
this revision as well, preserving the archive. Rebuild option 9 and
repeat validation, TestPolarRecords, TestPolarEdges,
TestPolarContactWitnesses, TestPolarChanges and the three runs above.
Use distinct output names for all attempts. Compare projected as well as
the c880b3d8 player with the earlier address error.

For the moving-source census from src, set CGO_ENABLED=0 and GOMAXPROCS=4.
Use absolute paths for KAIJU_GI_CHART_INPUT (.cache/gi-chartcheck),
KAIJU_GI_PLACEMENTS (.cache/gi-transfer-compact-nocturne.placements)
and KAIJU_GI_PREPARED (.cache/gi-transfer-compact-nocturne.gi, hash
0583edd2). Run
`go test -p=1 -tags=gireference,surfacegi -run '^Test(Volume|Silhouette)Reference$' -count=1 -v ./rendering/gi/charts`.
These CPU replays use actual fixed geometry and lamp edits. They do not
exercise a device shader.

### Optional ray-query and moving-edge comparisons

To reproduce the archived swept-light comparison, extract
gi-transfer-silhouette-source into the original compact Nocturne copy's
kaiju/rendering directory. The compiled module is included. To rebuild
run glslc in gi/firsthit on events.comp with --target-env=vulkan1.1 -O
-DPACKET_TRANSFER -DCOMPRESSED_TRANSFER -o compressed_transfer.spv.
Use the original selector 17 build and prepared stream. This experimental
copy consumes three 64-byte pushes. Reproduce the CPU checks above separately.

For fresh world queries copy the compact project without changing
game.dat. Use the current rendering package, rendering/spirv and
rendering/gi in the copied SDK. Validate before, after and using
inspect project.validate. Build from the copied src with CGO_ENABLED=0.

```powershell
go build -tags=surfacegi "-ldflags=-X kaijuengine.com/rendering.freshOption=1" -o ../build/game.exe ./
```

Option 1 uses fresh.spv ceb97211. To reproduce the earlier 00920326
comparison use the archived 8868229d from gi-transfer-fresh-nocturne in
transfer.zip in that copy only. For the angular diagnostic substitute
gi-transfer-freshdense.spv (b28191b6). Rebuild it from the matching
gi-transfer-freshdense.comp in the archive with -DFRESH_STRATA=32
and the flags in fresh.go. Option 2 uses strata.spv, a geometry build
of 1,024 cosine samples and at most 16 retained hits per tap.
The renderer chooses original static world geometry for the ray-query
stream, enables device support on both arms and requires a Windows
Vulkan device supporting ray queries. Never provide a prepared file for
these options. The harness's legacy rays=32 selects the same raster route.
The preparation dictionary records the actual angular samples.

Use a new output path for each experiment. The commands below reproduce
the comparison metadata used by the original two Python runners. Set
$mode to fresh, dense, strata or silhouette. For silhouette only, append
--prepared and the 0583edd2 file path to $pair. For archived results
replace @pair and the capture arguments with --replay FILE.json or
--replay COST_DIR. Run from the checkout root.

```powershell
$env:PYTHONPATH="$PWD/tools/gi-production;$PWD/tools/gi-production/android"
$env:KAIJU_GI_TRANSFER_STATS='1'
$mode='fresh'
$p='.cache/gi-transfer-freshfix-nocturne'
$pair=@('--project',$p,'--scene','nocturne','--opaque-depth','--transfer','compressed','--stationary','reuse')
$env:GI_REPLAY_PROFILE=$mode
$setup=@'
import visible_pixels as v
import os
mode=os.environ['GI_REPLAY_PROFILE']
if mode=='silhouette':
    v.PREPARATION['compressed']['dispatches']=3
    v.DEVICE_PUSH=192
else:
    count={'fresh':16,'dense':512,'strata':1024}[mode]
    config=dict(transfer=17,**v.PIECE_LIMITS,dispatches=1,push_bytes=64,query_directions=count)
    if mode=='strata':
        config.update(representatives=16,cold_dispatches=1)
    v.PREPARATION['compressed']=config
    v.DEVICE_PUSH=64
'@
python -B -c "$setup`nv.main()" @pair --keep-frames --output "$p-tour.json"
python -B -c "$setup`nimport desktop_visible_cost as d`nd.main()" @pair --screen --output "$p-cost"
```

The dense tour is for diagnostic images only. The original timing runs
use fresh, silhouette and strata. For unmodified compact-17 use the
original two-push commands with the prepared file. For independent
reference tests use the same environment as TestVolumeReference,
plus KAIJU_GI_PREPARED_SHA256 equal to the full digest of 0583edd2.
Run the regex
`^Test(FreshReference|FreshDivider|Fresh16Reference|GuideReference|MultilevelReference|StrataReference)$`.
The precomputed file verifies matching input positions in the CPU tests.
It supplies no lighting to any of these players.

From the validated private copy install chart_cost_windows.go from gameplay
in the exported game source and rebuild for separate change timing.
This enables the ordinary Windows submission counter for the Gallery
door route. In a clean shell run the following from the checkout.

```powershell
$p='.cache/gi-transfer-edit-gallery'
python -B tools/gi-production/desktop_door_cost.py --project $p --output "$p-door"
python -B tools/gi-production/desktop_door_cost.py --replay "$p-door"
```

Supply the matching --transfer on door timing capture. Keep these results
separate from the ordinary continuous tour, stationary and sustained
comparisons. Each log retains submission sequences 33 through 152 with
the preceding boundary 32. Host timestamps are update intervals, not
scanout times. Always report all three 40-frame windows in each arm.

From src use KAIJU_GI_GALLERY_PLACEMENTS as above and run
`go test -tags=surfacegi -count=1 -v ./rendering/gi/charts -run '^Test(PartitionDependencies|PrivateRuntimeFans|ConformCells)$'`.
For the profile use TestConformCells alone with -count=2 and
-cpuprofile FILE. Use the TestHitGalleryReference environment and tags
gireference,surfacegi for TestBalanceGalleryReference and
TestBalanceGalleryCause, then TestPairedOpeningReference with the
public chart input. TestCubatureGalleryReference checks both options
4 and 5. TestPoolGalleryReference checks the position scramble of 6.
With KAIJU_GI_CHART_INPUT set to the public gi-chartcheck directory and
KAIJU_GI_PLACEMENTS set to gi-transfer-compact-nocturne.placements use
`go test -tags=gireference,surfacegi -count=1 -v ./rendering/gi/charts -run '^Test(AreaNocturneReference|AreaAttribution|ApertureReference)$'`.
Check each reported error and unsupported count, including on exit zero.
Use the same flags for TestTransverseSupport, TestTransverseReference and
TestTransverseDiagnosis, TestSlopeReference and TestPolarScale.
For the two pedestal replays, keep the tour-live-a and only PNG folders
for centre2, flexible and projected under the original cache names. Set
KAIJU_GI_TEXTURED_INTERVAL to gi-transfer-fans-textured-geometry.bin and
KAIJU_GI_INTERVAL_PLACEMENTS to gi-transfer-fans-textured.placements,
retaining the chart input. Run TestFlexiblePedestal, TestProjectedPedestal,
TestProjectedEdges and TestContactCoverageReference
with gireference,surfacegi. The saved stream is a separate reference arm.
The near-contact control uses FP64 geometry. Keep
the older FP32 logs when reporting changes.

#### Geometry visibility surveys

Make isolated copies .cache/gi-transfer-window-nocturne from compact Nocturne
and .cache/gi-transfer-window-gallery from centre2 Gallery. From the root
set $scene to nocturne or gallery, then build the matched player.

```powershell
$overlay=python -B tools/gi-production/window_survey.py $scene
$ld='-X kaijuengine.com/rendering.windowSurveyOption=1'
if ($scene -eq 'gallery') {$ld+=' -X kaijuengine.com/rendering.planarPieceOption=3 -X kaijuengine.com/rendering.conformingRingOption=1 -X kaijuengine.com/rendering.rasterCentreOption=1'}
Push-Location ".cache/gi-transfer-window-$scene/src"
go build "-overlay=$overlay" -tags=surfacegi "-ldflags=$ld" -o ../build/angular.exe ./
Pop-Location
```

Run angular.exe in the project with the original live digest settings
including stationary reuse, point shadows and pinned unlit file. Use
17 and opaque depth for Nocturne tour, 27 without the extra depth pass
for Gallery tour, door and lamp. Use AFTERLIGHT_LAMP_CHECK=1 for lamp
only. Capture WINDOW_LIGHT with KAIJU_GI_WINDOW_PACKETS unset, then
with it set to 1. Check against unchanged AFTERLIGHT_RGB images.
These builds measure counts only. Keep instrumentation out of timing.

#### Depth election and phone controls

For the 29 control, use the 26 Gallery CPU route with
`--transfer demand --opaque-depth --material-texels --stationary reuse`
on Windows. Link the surfacegi player with
`"-ldflags=-X kaijuengine.com/rendering.opaqueTileWinnerOption=1"`.
Check the player digest since the desktop route number stays 26.
On Android, add `--tile-winner` to the 26 APK build and specify
`--transfer winner` to the device verification and timing tools.
Use the same ordinary shadows and original tile input archive.

On Duo 2, use the original color input Studio build, mirror all material
texels, and select the research package throughout. Set
`AFTERLIGHT_SIDE_BY_SIDE=1` before invoking any Android tool.
Use `--reuse-archive --visible --visible-requests 24 --point-shadows --stationary reuse --opaque-depth --material-texels`.
Follow the reviewed side-by-side procedure, including focus and APK
checks. The first pixel run prepares fresh geometry on the phone.
Never use the desktop queue or flux mode there.

For current demand (26) keep the same color input, opaque depth,
stationary reuse, point shadows and mirror. Build a new session
with `--visible-requests 26`, use `--transfer demand` instead of pages
and a fresh output directory. Keep 27 desktop only.

From the repository root with the reviewed `$id` and `$apk`, a freshly
built project and unused output paths, run the following. Pixel and cost
captures use separate processes. Both persistent geometry and revisions
of the executable are verified. For Gallery repeat the untimed pixel
command separately with `--lamp` and `--door` and new paths. Door
requires the unprepared open pose to be generated during playback.

```powershell
$env:PYTHONPATH="$PWD/tools/gi-production;$PWD/tools/gi-production/android"
$env:AFTERLIGHT_SIDE_BY_SIDE='1'
$project='.cache/gi-transfer-steadyq-gallery'
$file='.cache/gi-transfer-interval-gallery-geometry.bin'
$a='tools/gi-production/android'
$win=@('--project',$project,'--scene','gallery','--transfer','queue','--stationary','reuse','--prepared',$file)
$mobile=@('--serial',$id,'--apk',$apk,'--scene','gallery','--transfer','pages','--opaque-depth','--material-texels','--stationary','reuse')
python -B "$a/visible_pixels.py" @win --keep-frames --output "$project-tour.json"
python -B tools/gi-production/desktop_visible_cost.py @win --output "$project-cost"
$out='.cache/gi-transfer-steadyp-gallery-apk'
python -B "$a/visible_pixels.py" @mobile --output "$out/tour.json"
python -B "$a/visible_cost.py" @mobile --output "$out/cost"
```

Check each command before proceeding. A short `--screen` block is
diagnostic. Omitting it measures three blocks. Run sustained trials on
the exact same builds and controls, one job per device. Keep each game
in the foreground for both consecutive 30-minute arms. The harness
checks a moving camera, lamp, power and GPU submissions and records raw
intervals without image readback. A new APK needs its own tour and cost run.

```powershell
python -B tools/gi-production/visible_sustained.py --transfer queue --project $project --prepared $file --control "$project-cost" --output "$project-long"
python -B tools/gi-production/visible_sustained.py --transfer pages --serial $id --apk $apk --control "$out/cost" --output "$out/long"
python -B tools/gi-production/visible_sustained.py --replay "$project-long"
python -B tools/gi-production/visible_sustained.py --replay "$out/long"
```

The replay pairs host intervals from complete laps. The latest GPU timestamp
can skip or repeat. Report absolute throughput and temperature with the
paired result. PSS and RSS are process samples. Run memory accounting
separately for geometry construction, allocation overlap and retirement.

### Optional prepared geometry on Windows

For `--transfer exposed`, `--transfer packets` or `--transfer compressed`, compare runtime construction and a matching
unlit geometry file using the same player, content, depth and stationary
settings. A separate manual launch with `KAIJU_GI_PREPARE` pointing to
a new file in a disposable directory creates the input. Both harnesses
clear inherited writer and reader settings. Only `--prepared FILE` on
the live arm supplies the resolved path and SHA-256 to the player.

```powershell
$tools = 'tools/gi-production'
$project = '.cache/gi-transfer-cull-nocturne'
$file = "$project-geometry.bin"
$pair = @('--project',$project,'--scene','nocturne','--transfer','exposed','--stationary','reuse','--opaque-depth')
foreach ($run in 'runtime','prepared') {
    $inputArgs = @()
    if ($run -eq 'prepared') { $inputArgs = @('--prepared',$file) }
    python -B "$tools/android/visible_pixels.py" @pair @inputArgs --output "$project-$run-tour.json"
    if ($LASTEXITCODE) { throw "Inspect the tour capture" }
    python -B "$tools/desktop_visible_cost.py" @pair @inputArgs --screen --output "$project-$run-cost"
    if ($LASTEXITCODE) { throw "Inspect the timing logs" }
}
python -B "$tools/android/visible_pixels.py" --replay "$project-prepared-tour.json" --compare-live "$project-runtime-tour.json"
```

Replay checks the saved SHA-256 and file size against the engine's
load record in each prepared live run. For the Gallery door test, prepare
the closed geometry. The open state uses the runtime builder.
Omit `--prepared` during replay.
Compare the off and live `rgb_sha256` values from both individual tour
reports to establish full pixel parity. The display gain ratio alone
cannot establish it. Hashing reads the file before launch and may warm
the filesystem cache. Record preparation time and storage separately
from the 120 measured submissions.

### Full redraw control

```powershell
$tools = 'tools/gi-production'
$scene = 'gallery'
$project = ".cache/gi-transfer1-$scene"
python -B "$tools/desktop.py" off --receiver charts --project $project --build-only
if ($LASTEXITCODE) { throw "Build failed" }
$pair = @('--project',$project,'--scene',$scene,'--transfer','live')
python -B "$tools/android/visible_pixels.py" @pair --keep-frames --output "$project-tourA.json"
if ($LASTEXITCODE) { throw "Inspect the tour capture" }
python -B "$tools/desktop_visible_cost.py" @pair --screen --output "$project-costA"
```

For the partition add `--door` to the Gallery pixel command with
a fresh output path. `--keep-frames` repeats each Windows capture
without digest logging and checks the PNGs against every recorded digest.
It requires Pillow and unused `PROJECT-ROUTE-MODE-a` directories.
Use `--transfer zero` and `--transfer frozen` separately for the
two lookup controls, each with its own JSON and cost directory. Omit
`--keep-frames` when these share a project. Replay with `--replay`
and compare the two lookup captures with `--replay ZERO.json --compare-frozen FROZEN.json`.
Add `--opaque-depth` consistently for the depth-first comparison.
Compare two verified live tours using `--replay LIVE.json --compare-live PRIOR.json`.
This requires identical disabled frames and matching camera, light and
material records. The reported ratio measures displayed RGB increments
over all powered ticks. It cannot establish linear energy or light placement.

For the [side-by-side Duo procedure](android/README.md#surface-cache-comparison),
use `--visible-requests 7` for live and zero, `8` for frozen, and
`--transfer` instead of `--cache` on both the pixel and cost runners.
Use the matching linked selector on every launch. A live sparse run
requires the new APK. Never run the old live 32-direction Nocturne
tracing workload on the phone.

For the Nocturne address controls, build a new isolated session with
`--visible --visible-requests 18 --point-shadows --stationary reuse --opaque-depth --material-texels`.
Choose `--transfer exposed-zero` in both Android runners, including
`--scene nocturne --stationary reuse --opaque-depth --material-texels`.
Omitting the material switch on both the build and runners reproduces
the prior unstable baseline. Use 19 and `--transfer bins-zero` for
preclassified bins, with a fresh archive cooked by the matching editor.
These selectors only compare off with black lookup. Run visible_pixels.py
before visible_cost.py --screen. Use separate outputs, check the installed
APK digest and focus before every run and keep any system review intact.

### Single texture control

For an isolated Studio-only project using selector 7 with its matching
off mode, run `python -B tools/gi-production/affine_overlay.py` from
the root. Use its absolute output as the Go `-overlay` argument when
building the editor. Open, validate and resave both original graphs in
the disposable copy. Keep their IDs. Reopen, round-trip roughness and
check disk authoring before and after. Supply the same overlay to the
archive builder in GOFLAGS. Build a fresh archive. Verify the generated
programs changed and the Studio documents survived. The overlay does
not specialize stock PBR. Do not use the resulting materials in other
projects or with other selectors.

Run the mirrored Nocturne CPU control with `--visible-requests 7`,
`--point-shadows --stationary reuse --opaque-depth --material-texels`.
Use `--transfer live` on both Android verifiers. Compare all RGB hashes
and sums to the archived depth control, then run the short timing check.

## Surface cache comparison on Windows

Use a validated project with a matching editor, SDK, gameplay and shaders.
Keep the original player in a separate directory. Build once per scene
and preserve the executable and archive for both pairs. Use `gallery`,
`textured` or `nocturne`. See the [Duo 2 procedure](android/README.md#surface-cache-comparison).

```powershell
$tools = 'tools/gi-production'
$scene = 'gallery'
$project = ".cache/gi-cache-$scene"
python -B "$tools/desktop.py" off --receiver charts --project $project --build-only
foreach ($control in 'zero','frozen') {
    $out = ".cache/gi-cache-$scene-$control-" + [guid]::NewGuid().ToString("N")
    $arm = @('--project',$project,'--scene',$scene,'--cache',$control)
    python -B "$tools/android/visible_pixels.py" @arm --output "$out.json"
    if ($LASTEXITCODE) { throw "Inspect $out.json before timing" }
    python -B "$tools/desktop_visible_cost.py" @arm --output $out --screen
    if ($LASTEXITCODE) { throw "Inspect $out before continuing" }
}
```

The runners set `KAIJU_GI_REQUESTS` to `3` for mapped zero and `4` for
frozen markers. Both compare off against lookup. The 32-direction
setting matches the old control. Neither lookup traces rays. Use
`--opaque-depth` on both commands for a separate depth-first comparison.
Replay a pair offline with `visible_pixels.py --replay FILE.json` and
`desktop_visible_cost.py --replay DIRECTORY`. Use
`visible_pixels.py --replay ZERO.json --compare-frozen FROZEN.json` to
require matching off frames, settings and per-tick receiver counters.

Newer cache builds report `cache_rejected`, `cache_draw_bytes` and
`total_uploaded_bytes` in the capture and timing summaries. Each
includes a per-frame range and a sum over 363 tour frames or one
120-submission timing block. Timings also retain ordered samples and
require identical counts and uploads across repeated launches. The
constant `uploaded_bytes` omits draw headers. Add `cache_draw_bytes` once
to get `total_uploaded_bytes`. These count logical transfers only.
Rejections refer to unsupported pixels in the 320×180 request grid.
Capture counts describe the last retired slot. Timed counts belong to
the measured submission. Neither measures native 720p coverage. Older
logs omit the pair and give no breakdown.

Require exact zero parity and a positive frozen RGB sum change on all
363 ticks, including the 36 lamp-off frames. These are whole-frame checks.
Spatial isolation, thin-surface coverage and live response require separate
verification. Each cost screen runs off, lookup, lookup, off on tour and
idle with 32 warm submissions and 120 measured per launch. Omit `--screen`
for three mirrored blocks. The receiver marker, site counts, updates and
failures are checked on the boundary and every timed submission.

## Live first-hit tour

Use a validated Gallery, textured pair or Nocturne project with the current gameplay files, exported SDK and shaders. Build the release once with ordinary materials. Run the two interactive commands from a clean PowerShell session, closing each game before the next launch.

```powershell
$tools = 'tools/gi-production'
$scene = 'gallery'
$project = ".cache/gi-general-$scene"
python -B "$tools/desktop.py" live --project $project --build-only
$env:KAIJU_GI_VISIBLE = '1'
$env:KAIJU_GI_VISIBLE_RAYS = '32'
$env:AFTERLIGHT_RESOLUTION = '1280x720'
python -B "$tools/desktop.py" live --project $project --reuse
python -B "$tools/desktop.py" off --project $project --reuse
Remove-Item Env:KAIJU_GI_VISIBLE, Env:KAIJU_GI_VISIBLE_RAYS, Env:AFTERLIGHT_RESOLUTION
```

`KAIJU_GI_VISIBLE=1` selects current first hits for `live` and ordinary point shadows for both modes. The ray count accepts 1–64 and defaults to 32. Add `--route idle` for a stationary view. Leave the setting unset for the frozen zero and placement controls. See [Android live sessions](android/README.md#live-first-hit-sessions) for the equivalent APK.

Windows has two additional controls for original triangles. Before running the tour, set `$env:KAIJU_GI_REQUESTS='1'` for constant cells or `$env:KAIJU_GI_REQUESTS='2'` for guarded interpolation and shared directions. Keep this choice through paired captures, door checks and timings. Record the value with the results. Use `Remove-Item Env:KAIJU_GI_REQUESTS` to return to the original tile control. These experimental options require the corresponding SDK and stock shaders.

For the separate untimed display check, choose a new JSON path. The paired command sets its own environment and captures the same executable and archive twice.

```powershell
$report = ".cache/gi-visible-$scene-" + [guid]::NewGuid().ToString("N") + ".json"
python -B "$tools/android/visible_pixels.py" --project $project --scene $scene --output $report --rays 32
python -B "$tools/android/visible_pixels.py" --replay $report
```

Replay checks all 363 public tour ticks in each arm. It requires matching poses, original geometry, shadow and material counters, fresh GI updates, exact blackout and a positive RGB sum change on powered ticks, including the first restored frame. Retired GPU counts describe earlier submissions. The last submissions may still be pending at the end of capture. Full-frame hashes cannot establish bounce location, isolation, transport accuracy or cost.

For a Gallery authored with `--door`, use the same Windows game and choose `--route door` with `AFTERLIGHT_DIGESTS=1`, a fresh `AFTERLIGHT_CAPTURE` directory per mode, and `KAIJU_GI_VISIBLE=1`. Save each game's stderr. Run `python -B tools/gi-production/android/visible_door.py --off OFF.log --live LIVE.log` to compare ticks 10–160. The partition opens at 41 and 121 and closes at 81. Each switch must produce the expected image immediately. Only the retired receiver count may lag while the GPU completes its first submissions after a rebuild.

## Desktop test packages

Extract the local `.cache/Afterlight-Gallery-Windows.zip` to an empty directory. Launch `tour-shared.cmd` to follow the camera and lamp, or `door-shared.cmd` to see the partition alternate. Each has matching `-off.cmd` and `-shared-indirect.cmd` controls. The tour uses 16 orders and temporal reuse. The partition recomputes all orders when required. [See timings and limitations](../../docs/research/gi/p1/qualification.md).

### Reproduce the resumed Gallery

The [R4 package](../../docs/research/gi/p1/resume-results.md) uses a matching editor, exported SDK and desktop game. Rebuilding from the latest code includes subsequent changes and generates new asset IDs. Use a fresh project and output directory. Keep the system Go cache on its configured drive.

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc,uniformmaps" -o ../kaiju-gi-test.exe ./
Pop-Location
$dir = '.cache/afterlight-test'
$tools = 'tools/gi-production'
python -B "$tools/author.py" kaiju-gi-test.exe $dir --door
python -B "$tools/desktop.py" shared --receiver adaptive --sampler temporal16 --uniform-maps --project $dir --build-only
python -B "$tools/package_gallery.py" $dir .cache/Afterlight-test.zip
foreach ($size in '1280x720','2560x1440','3840x2160') {
    python -B "$tools/receivers.py" "$dir/build/game.exe" ".cache/trials-$size" --temporal16 --resolution $size
}
```

The release window provider requests each size. The receiver runner checks the actual window and submitted raster. Repeat at the default size for comparisons with earlier builds. To test the [floor joint](../../docs/research/gi/p1/threshold.md), add `--joined` alongside `--door` in a separate project. The comparison build keeps the original floor opening.

For the disabled comparison use the older engine procedure below with `--door` and `--build-only`. Capture the door and tour per [the door procedure](../../docs/research/gi/p1/door-verification.md#repeat-the-final-checks) in both projects. Place each set in `PROJECT-images/ROUTE/MODE`, choosing `original` for the pre-GI build and `off` for the current one. Run `python -B tools/gi-production/disabled.py ORIGINAL_PROJECT CURRENT_PROJECT NEW_RESULTS`. It checks the 514 PNGs before launching the paired measurements. Use `--reuse` with the same inputs to replay the measurements.

Rebuild with the [optional partition](#optional-moving-partition) enabled. Pass `--receiver adaptive --sampler temporal16` to desktop.py for the moving lamp and `--route door --receiver adaptive --sampler orders16` for the partition. Run `python -B tools/gi-production/receivers.py PROJECT/build/game.exe OUT --temporal16` for the matched tour and idle screens. Use a fresh OUT directory. To try the [saved profile](../../docs/research/gi/p1/transport.md) without benchmark options, extract `.cache/Afterlight-Profile16-Windows.zip` separately and run game.exe.

Afterlight is a saved Stage game for testing indirect light. Its source is here. The generated project, SDK and captures live under `.cache`. Each authoring run allocates new asset IDs. Keep the generated project fixed when comparing runs.

## Build and play

Use PowerShell 7, Python 3.11 or later, the repository's Go toolchain, Vulkan and `glslc`. Run from the checkout root. Pick new, empty project directories for a fresh build. Keep your existing projects if you have already authored them.

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../kaiju-gi-live.exe ./
Pop-Location
python -B tools/gi-production/author.py kaiju-gi-live.exe .cache/gi-live
python -B tools/gi-production/desktop.py live
```

The authoring script exports the SDK, imports the grouped interior and limestone texture, cooks editable PBR graphs using the matching editor and binds each mesh in Stage. The OBJ importer generates a basic material without a graph. The script checks its type, seeds it from the Studio plaster asset and saves it again through Studio with the original ID. Author a fresh copy after renderer or shader changes to update both SDK and material programs. The game stores no light bake.

Run `desktop.py off --reuse`, `lookup --reuse`, `live --reuse` or `indirect --reuse` with the same release. The lookup mode freezes the first update. Live shades each sampled hit separately. Try `shared` and `shared-indirect` for the faster 35 cm approximation. This can flicker at moving shadow edges. The diagnostic `audit` also computes exact lighting on the same rays and writes the relative error. Close the game between runs. Check the GI stats and fallback reason before using a capture. [Android builds](android/README.md) use the same game.

For the original control, restore the prior engine in a separate empty directory and use its matching editor. The original executable omits the `surfacegi` build tag. Use the same game sources for both arms.

```powershell
New-Item -ItemType Directory -Path .cache/gi-original
git archive --output=.cache/gi-archive.tar c5c04c9b6 src
tar -xf .cache/gi-archive.tar -C .cache/gi-original
Push-Location .cache/gi-original/src
go build -tags="debug,editor,filedrop,rawsrc" -o ../kaiju-gi-p1.exe ./
Pop-Location
python -B tools/gi-production/author.py .cache/gi-original/kaiju-gi-p1.exe .cache/gi-production
python -B tools/gi-production/desktop.py original
```

## Controls

For the [area sampling trial](../../docs/research/gi/p1/recovery.md), build a current SDK and game. Run `python -B tools/gi-production/desktop.py shared --receiver adaptive --sampler area --reuse` for the 168-direction field. Select `live` for exact lighting at those hits. The default is the original cosine sampler. The area mode is a diagnostic and still uses the adaptive mesh. Time the two paths with `python -B tools/gi-production/receivers.py .cache/gi-live/build/game.exe .cache/area-trial --area` in a fresh directory. Use the same executable and archive for every arm.

The [adaptive comparison](../../docs/research/gi/p1/adaptive.md) uses the same editable Gallery. With a freshly exported project run `python -B tools/gi-production/desktop.py shared --receiver adaptive`. Use `--receiver lattice` and `--subdivisions 6` or `13` for uniform controls. Adaptive chooses the density from world area, with 32 directions per site. The older spatial control remains the script default. For captures set `AFTERLIGHT_CAPTURE` to an empty absolute directory. The tour saves frames 010 through 372. Clear this environment variable before measuring. [Frozen lookup testing](../../docs/research/gi/p1/filtered.md) requires its own disposable build.

The release tour takes 12 seconds. The camera travels inward, turns 155 degrees and returns. The lamp crosses the hidden reflector twice per cycle and switches off for the last tenth. Debug Play, timing and capture advance by one tick per update with 360 ticks per loop. Use `--route idle` for the authored view, `--route lamp` to freeze the camera while the lamp travels or `--route vault` for the sealed receiver.

| Action | Keyboard | Touch |
| --- | --- | --- |
| Manual camera or tour | Space | Tap upper left |
| Sealed control or atrium | V | Tap upper centre |
| Invert lamp switch | L | Tap upper right |
| Move and turn in manual mode | W/S and A/D | Hold below the top fifth and move away from the centre of that area |

The manual camera is a free inspection camera. It can pass through walls. The two components on Visitor and Track lamp expose travel, turn, speed, stroke and loop length. The vault view uses the test layout's fixed inspection position.

## Optional moving partition

Author a separate project with `--door` to add **GalleryPartition** to **Partition** in Stage. Existing routes keep the partition in its saved position. The door route holds the camera in the vault and leaves the lamp at its start position. It moves the wall instantly between two poses to expose stale lighting. The inspector's `lift` adds metres to the starting Y and `switchEvery` sets updates between switches, with a minimum of one update. This route counts updates regardless of display rate.

```powershell
$k = (Resolve-Path ./gi-profile-editor.exe).Path
$p = Join-Path $PWD '.cache/gi-door16'
$g = (Resolve-Path tools/gi-production).Path
python -B "$g/author.py" $k $p --door
if ($LASTEXITCODE) { throw "Choose an unused project directory" }
& $k inspect stage.components --project $p --params '{"query":"gallery-partition"}'
python -B "$g/desktop.py" shared --receiver adaptive --sampler orders16 --route door --project $p --build-only
```

For separate captures use a fresh absolute `AFTERLIGHT_CAPTURE` directory for each mode. The door route records updates 010 through 160. With the default 10 m lift and 40-update interval, the first 40 updates are sealed, the next 40 open, followed by another sealed and open hold. Check the transitions as well as the held poses. For timing, clear `AFTERLIGHT_CAPTURE` first and set `AFTERLIGHT_MEASURE` to a fresh absolute CSV path. Use the same executable and archive for all modes.

```powershell
python -B "$g/desktop.py" shared-indirect --receiver adaptive --sampler orders16 --route door --project $p --reuse
```

For the authoring check, run these edits **only on a disposable copy**. The two passes tune and then restore the wall. Ordinary editor Play checks the component behavior without enabling the release solver. The older material, input, texture and Stage checks below also work on this project.

```powershell
$previousRoute = $env:AFTERLIGHT_ROUTE
$env:AFTERLIGHT_ROUTE = 'door'
try {
    foreach ($changed in $true,$false) {
        foreach ($edit in $true,$false) {
            $params = @{changed=$changed; edit=$edit} | ConvertTo-Json -Compress
            & $k run "$g/door_check.lua" --project $p --params $params --allow-save
            if ($LASTEXITCODE) { throw "Door save or readback failed" }
        }
        & $k validate --project $p
        if ($LASTEXITCODE) { throw "Authoring failed" }
        & $k test "$g/door_play.lua" --project $p --launch --checkpoints "$p/build/door-$changed" --update-checkpoints
        if ($LASTEXITCODE) { throw "Door Play failed" }
    }
} finally {
    $env:AFTERLIGHT_ROUTE = $previousRoute
}
```

The [saved results](../../docs/research/gi/p1/door-authoring.json) record height changes at updates 10, 30, 50, 90 and 130. The [live inspector](../../docs/research/gi/p1/door-inspector.png) shows the restored values. The Stage edits used editor automation. A disposable Go overlay selected the entity in an isolated editor and invoked Validate Authoring. Manual typing into the live inspector remains unverified. In this GI-off run, production previews with the same camera and wall poses matched the open and resealed Play checkpoints pixel for pixel. Lifting the original wall exposes a gap between the two authored floor slabs. The separate debug inspector reported two live buffers and two live memory allocations during Vulkan device teardown. The Play and production preview logs did not show that error.

## Compare desktop releases

Build both projects as above first. Run from the checkout root with fresh output paths. Keep each executable beside its matching archive. The executable directory takes precedence over the working directory.

```powershell
Push-Location .cache/gi-production/src
go build -o ../build/measure.exe ./
Pop-Location
Push-Location .cache/gi-live/src
go build -tags=surfacegi -o ../build/measure.exe ./
Pop-Location
python -B tools/gi-production/measure.py .cache/short
python -B tools/gi-production/sustain.py .cache/gi-live/build/measure.exe .cache/long
python -B tools/gi-production/analyze_sustained.py .cache/long
```

The short trial uses three mirrored comparisons per route. Use `--reuse` to analyze the [extracted raw CSV files](../../docs/research/gi/p1/timings.zip). The Windows sustained run occupies the desktop for about one hour with GPU timing enabled and ten-second process and NVIDIA telemetry. It samples the latest completed GPU timestamp, which can skip or repeat. Each little-endian binary row contains five uint64 fields in order, host frame, elapsed ns, latest GPU sequence, GPU ns and dropped pass count. Only the host intervals are paired.

For image checks, start in a fresh shell. For example, capture frames 010 through 372 from the normal presentation path with this command.

```powershell
$env:AFTERLIGHT_CAPTURE = Join-Path $PWD '.cache/tour-shared'
python -B tools/gi-production/desktop.py shared --reuse
Remove-Item Env:AFTERLIGHT_CAPTURE
```

Repeat with a separate output path per mode. Idle, lamp and vault save only frame 012. Recording and audit synchronization perturb timing. Leave capture and sustained variables unset during short measurements.

## Compare receiver layouts

Use a current authored release for both arms. The original spatial method searches for the triangle per fragment. The vertex method subdivides rigid flat meshes and interpolates the incident term in hardware. The latter is a test for single placements without a depth prepass. Check for a fallback before interpreting the image. Supported subdivision counts are six and thirteen. The [P1 record](../../docs/research/gi/p1/README.md) reports limitations.

```powershell
python -B tools/gi-production/desktop.py shared --receiver lattice --subdivisions 13 --reuse
python -B tools/gi-production/verify/verify.py --ideal --subdivisions 6
python -B tools/gi-production/verify/verify.py --ideal --subdivisions 13
foreach ($n in 6,13) {
    $env:AFTERLIGHT_SUBDIVISIONS = "$n"
    python -B tools/gi-production/receivers.py .cache/gi-live/build/measure.exe ".cache/receivers-$n"
}
Remove-Item Env:AFTERLIGHT_SUBDIVISIONS
```

The six-subdivision quadrature test is expected to fail on the floor. The receiver runner uses one executable with both settings. Reanalyze extracted receiver CSV and log files with `--reuse`. See [mask verification](verify/README.md) for image inputs.

## Isolated lighting controls

Start from a built live release with `build/game.dat` and a matching release executable called `build/measure.exe`. If necessary, copy `build/game.exe` to that name. Use fresh working and output directories. Close other timing jobs before capture.

```powershell
python -B tools/gi-production/controls.py prepare
python -B tools/gi-production/controls.py capture
```

Preparation validates isolated copies under `.cache/gi-controls`, changes one Stage field in each modified copy, saves and reopens, and checks the resolved entities against the source. The manifest records the executable and archive hashes. Each capture uses the same executable and saves tick 12 to `.cache/gi-images/<case>/012.png`.

- Compare `vault-open` with `vault-indirect`. The partition rises from Y 2 to Y 12. Both routes use the same moving lamp.
- Compare `idle-black` with `idle-indirect`. The hidden reflector alone receives a black instance tint. The visible inset keeps its red material.
- `vault-off` shows the original sealed room with GI disabled and normal composite shading. Use it to check shared image defects.

The indirect baselines use the unchanged project. Launch `measure.exe` with `AFTERLIGHT_ROUTE` set to `vault` or `idle`, `AFTERLIGHT_MODE=indirect` and `AFTERLIGHT_CAPTURE` set to the absolute baseline directory. Leave `AFTERLIGHT_MEASURE` unset for all image runs.

## Authoring evidence

The original game validated with 25 entities, 4 components, 5 editable materials out of 5 and no issues. The imported floor bounds were 8 × 0.2 × 10 metres. The camera and lamp moved in Play. At 1280 × 720 the Stage production preview and game both showed the tiled floor, entry, artwork, bench and metal sculpture. The moving game and authored view use different camera poses.

Run the following on a disposable project only. The script edits and restores the saved inputs through the headless editor. It tests the Studio graph, texture filtering, input map, Stage pose and component field, then launches the game twice. The editor's normal Play build runs the control without the optional tag. Use a new process each time to read the saved values.

```powershell
$k = (Resolve-Path ./kaiju-gi-live.exe).Path
$p = Join-Path $PWD '.cache/gi-check'
$g = (Resolve-Path tools/gi-production).Path
python -B "$g/author.py" $k $p
if ($LASTEXITCODE) { throw "Use a fresh project" }
foreach ($changed in $true,$false) {
    foreach ($edit in 'material','input','texture','stage','check') {
        $params = @{changed=$changed;edit=$edit} | ConvertTo-Json -Compress
        & $k run "$g/roundtrip.lua" --project $p --params $params --allow-save
        if ($LASTEXITCODE) { throw "Round trip failed on $edit" }
    }
    & $k test "$g/verify.lua" --project $p --launch --checkpoints "$p/build/round-$changed" --update-checkpoints
    if ($LASTEXITCODE) { throw "Play failed" }
}
& $k validate --project $p
& $k render --project $p --target production --width 1280 --height 720 --camera Visitor --out "$p/build/preview.png"
```

In the isolated baseline run, lamp stroke 0.35 produced Z 2.4491472 after 45 driver steps. Restoring 1.25 produced Z 3.3492384. Startup differed by one simulation tick, so those screenshots establish response only. The checks also confirmed the Plinth X position changed from −0.95 to −1.3 and back, Plaster roughness from 0.86 to 0.38 and back, filtering from Inherit to Nearest and back, and manual control from Space to M and back. Disk and headless Stage validation passed after restoration. These are automation checks. They do not verify manual editing in a live editor window or touch behavior on hardware.
