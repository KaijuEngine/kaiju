# Editable Bistro scenery

These scripts use the locally supplied Amazon Lumberyard Bistro v5.2 data from
[ORCA](http://developer.nvidia.com/orca/amazon-lumberyard-bistro), Amazon
Lumberyard, July 2017, CC BY 4.0. Keep the supplied archive and generated
projects outside Git. Each project includes the original README, license,
changelog and conversion notes under `Provenance`.

## Rebuild scenery

Run from the repository root. Use Python with NumPy and Pillow, Blender 5.1
and the current raw-source editor. Extract `BistroInterior.fbx` and
`BistroExterior.fbx` from the supplied archive into a new working directory.
The Blender pass supplies world transforms only. Importing the polygon
stream through Blender would remove repeated FBX faces.

```powershell
$env:CGO_ENABLED='0'
$editor="$PWD\kaiju-scgi-alpha.exe"
$tool="$PWD\tools\scgi-bistro"
$zip="$HOME\Downloads\Renderer Stress Tests\Bistro_v5_2.zip"
$base="$PWD\.cache\scgi"
$orca="$base\orca"
& 'C:\Program Files\Blender Foundation\Blender 5.1\blender.exe' --background --factory-startup --python "$tool\world.py" -- $orca
python -B "$tool\selection.py" $orca "$base\alignment"
```

For each of Interior, Exterior and Shared use a new, empty project path.
Stop at any failed command and inspect the issue before continuing.

```powershell
$scene='Shared'
$name="Bistro$scene"
$p="$base\$name"
if (Test-Path $p) { throw "Destination exists" }
& $editor "-newproject=$p" "-projectname=$name" '-enginemode=custom' '-enginepath=..\..\..\src'
& $editor validate --project $p
python -B "$tool\geometry_mode.py" $p
python -B "$tool\prepare.py" $scene $zip $orca $p --selection "$base\alignment\selection.json"
python -B "$tool\author.py" $editor $p
python -B "$tool\stage.py" $editor $p
python -B "$tool\verify.py" $p
& $editor validate --project $p
```

Run `verify.py` before adding gameplay. It checks exact scenery counts, mesh
keys, transforms, material links and triangle counts against the prepared
manifest and imported GLBs. It assumes a pristine Stage named after the
project. The game overlay adds its own replay, camera and light entities.
Keep the same game and scene for both devices on the shared route.

## Edit and inspect

The Stage contains a root at the bounds center of each original FBX mesh.
Single-slot objects carry their mesh directly. On multi-slot objects the root
is an editable pivot and each material slot is an editable child. Original
model names identify roots. `Provenance/source.json` links each one to GLB
parts and original material IDs. `Provenance/links.json` identifies the
corresponding Kaiju assets. For GLB edits, keep the part names and use
**Review Blender reimport** with the matching file under `Imports`.

Use Material Studio to adjust the graphs. The importer records all native
material bindings as `*.native.json`, checks the textures, seeds the Studio
PBR graph, then saves it with the original Kaiju material ID. The inspector
exposes tint, opacity, metallic, roughness, occlusion and emission scale.
The two identical Interior wood bindings share the same graph. Studio retains
separate per-instance controls. The two source materials lacking an ORM map
use the stock nonmetallic fallback.

The source base maps carry alpha. Three source maps have zero coverage
throughout. These are Paris_Table_cloth_01, Paris_LiquorBottle_01_Labels and
MASTER_Glass_Dirty_MASKED. These remain present with masked materials.
The transparent interior glass retains its source opacity of 0.2.
Base-colored textures use the Studio base map input. BC5 tangent normals
use reconstructed Z and inverted green for glTF. The source Specular map
supplies occlusion, roughness and metallic. Emissive graphs retain their
source texture and scale. The shared scene uses the supplied 1024-pixel DDS
mip in place of the 2048-pixel level for 198 maps. See
`Provenance/textures.json` for every export's dimensions.

| Scenery | Source models | Mesh slots | Triangles | Studio graphs | Maps |
| --- | ---: | ---: | ---: | ---: | ---: |
| Interior | 1,186 | 2,062 | 1,046,609 | 70 | 213 |
| Exterior | 1,296 | 1,591 | 2,832,120 | 132 | 405 |
| Shared | 460 | 609 | 628,392 | 120 | 370 |

The exterior transform uses a factor of 0.625 to align the matching shell
geometry. Both original FBX files remain unchanged. The shared route uses
the selection manifest to avoid doubling the shell and entrance.

## Refresh after shader changes

Build the project after changing virtualized geometry settings on an existing
project. This updates the converted meshes in the debug database. With a
matching raw-source editor, run the following for cutout shaders. Use
`--blend all` for a change that also affects the other passes.

```powershell
python -B "$tool\refresh.py" $editor $p --blend masked
```

The refresh command saves through Studio and checks that graph data,
texture bindings and asset IDs stayed unchanged. Rebuild the game archive
after refreshing shaders.

## Gameplay and measurement

Use an isolated copy of each pristine project. Add the editable route,
lighting and typed links, revalidate the saved Stage and build. The archive
tool uses the current Kaiju project builder. Run it in the engine src folder.
Keep the three build folders separate.

```powershell
python -B "$tool\play.py" $editor $p
& $editor validate --project $p
Push-Location src
go run -tags='editor,debug,rawsrc,filedrop' ../tools/gi-production/android/archive.go $p scgi
Pop-Location
```

The guided camera starts in front of the entrance on Shared and Exterior.
The interior starts by the table. Frames 0–23 match the exterior approach.
Frames 72–455 match the interior turn and edits. The exterior looks back
at the entrance from the street for its own set of edits. The two permanent
work lights, switched lamp and spot are additional sources, separate from
the luminous material on existing fixtures. See tour.lua and framing.lua.

Run the game from its build directory. Default behavior loops the tour
with GI off. Set SCGI_MODE=on for Low. A recorded run needs a fresh absolute
output directory. Use still for the 19 final poses or capture for all 456.
Measure omits image transfers and saves frame intervals and GPU query data.
Compare the four directories with check.py and save a review copy with
motion.py. Its left half is the disabled control and its right half shows
Low at identical poses. Review cadence is 24 frames per second. Use the
measurement reports for actual speed.

```powershell
$env:SCGI_VARIANT='red'
Push-Location "$p\build"
foreach ($action in 'capture','measure') {
    foreach ($mode in 'off','on') {
        $env:SCGI_ACTION=$action
        $env:SCGI_MODE=$mode
        $env:SCGI_OUTPUT="$base\$scene-$action-$mode"
        if (Test-Path $env:SCGI_OUTPUT) { throw 'Existing run' }
        & .\game.exe
        if ($LASTEXITCODE) { throw 'Game failed' }
    }
}
Pop-Location
python -B "$tool\check.py" $p "$base\$scene-capture-off" "$base\$scene-capture-on" "$base\$scene-measure-off" "$base\$scene-measure-on"
python -B "$tool\motion.py" "$base\$scene-capture-off" "$base\$scene-capture-on" "$base\$scene-review"
```

For the physical Duo 2, build from the same Shared archive. Use the
side-by-side research ID and the project SurfaceView. Set NDK to the
installed Android NDK path, and put the JDK on PATH.

```powershell
$env:AFTERLIGHT_SIDE_BY_SIDE='1'
$overlay = Join-Path $base "phone-src"
python -B "$tool\android\budget.py" $p $overlay --share --settle --residency
if ($LASTEXITCODE) { throw 'Could not create game overlay' }
$prior = $env:GOFLAGS
try {
    $env:GOFLAGS = "-overlay=" + (Resolve-Path "$overlay\memory.json").Path
    python -B "$tool\android\apk.py" original --engine . --project $p --reuse-archive --store-archive --ndk $env:NDK --output-dir "$base\phone"
    if ($LASTEXITCODE) { throw 'Could not build APK' }
} finally {
    $env:GOFLAGS = $prior
}
```

For the separate renderer residency experiment, append `--reserve` to
the `budget.py` invocation above in a fresh overlay. Keep both `--share`
and `--residency`. This allows 256 MiB of additional hidden image
allocations after the query fence. Use the same memory guard, route,
materials and visible mip chains. Leave this option out for the original
control. Include the extra residency when reporting memory costs.

Keep the original archive. Check the SHA-256 of the uncompressed
assets/game.dat entry against build/game.dat before installing. The
overlay opts this packaged game into sharing read-only PNGs, releasing
load scratch after first present and loading full raster maps on demand.
Use it with one native-resolution Vulkan camera, the undeformed opaque
Studio meshes on the basic pipeline and separate masked and blended
pipelines. Ray tiles are taken before camera culling. All mips of a
needed image come from the original PNG. Keep trace.py out of timed runs.
Frame intervals include visibility queries and synchronous transfers.
GPU pass timestamps do not separately time those submissions.

On the Duo 2 keep the memory guard active throughout replay. Check the
device serial, package, expected installed APK hash and foreground before
each start. The research activity accepts `--ez bistroReplay true` for a
locked-screen replay without dismissing keyguard. Poll for report.json
once per second and sample /proc/meminfo every twelfth poll starting
at poll 7. Stop the verified research package if the sample cannot be
read or if two consecutive MemAvailable samples are below 800,000 kB.
Retain the partial run and record a failure. The original guarded suite
and individual settings are in the local evidence folder
`.cache/scgi/duo-generation`. Its controller pins the old and new hashes
and output paths to that specific run. Use fresh names for new evidence.

The game reads scgi.json from its Android external files directory. Use
the same Mode, Action and Variant fields and a fresh relative Output name
for each run. Save the complete output directory including report.json.
Repeat both timings on a warm device. The graphics surface is fixed at
1920×1080. Its size on the display can differ. Check the Raster and Output
values and image dimensions. Leave Mode on and Action interactive for Play.
