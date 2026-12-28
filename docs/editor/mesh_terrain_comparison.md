# Compare Mesh Terrain scenes

[Lantern Pass](../examples/automation/mesh_terrain_islands.lua) is a stylized
study of an overhang above a winding path. Its four layers contain 51 named
mesh sections. Select a section in Stage, or edit the corresponding Convert
operation in [**Terrain**](mesh_terrain.md#open-a-saved-terrain) and republish.
Each island's cliffs and meadow share a continuous mesh. The sculpt uses
a coarse copy of the rock height map to shape the stone. In Material
Studio, open `Content/Looks/LanternPass.material` and expand **Cliff detail**.
**Additional relief (m)** displaces the cliff vertices. **Normal strength**
controls the shading of smaller chips and seams. Use **Mineral bands**
to adjust the color contrast of the rock strata. A vertex mask fades
these effects at the grass line. The broad meadow shadow uses painted
vertex colors and stays in place if you move the overhang.

Four editable cloud banks share a [procedurally lit atlas](../examples/automation/island_clouds/main.go).
The generator lights overlapping billows from above and to the left.
The lighting follows each mesh if you move it. **Sky → Cloud blend**
mixes the baked light with the painted sky gradient. The atlas alpha
softens cloud edges into this gradient. The shells are opaque and the
gradient is tuned for the overlook, so moving them or viewing them from
the side can reveal their outlines.

Use **Lantern portrait** for the view below. **Pass overlook** is the
main camera in Play. A localized volume in Lighting adds mist below
the smaller island.

![Lantern Pass overlook with a trail below a grassy overhang](../img/mesh-terrain-islands.png)

[Cinder Fold](../examples/automation/mesh_terrain_valley.lua) uses a carved
river, lit rock and vegetation. Open **Basin** in **Terrain** to edit the
river spline. Tune the four noise scales in `Content/CinderFold/stone.material`
in Material Studio. The graph projects the texture along three world axes
and weights them by the squared surface normal components. This keeps
the grain size consistent across scaled slabs, cliffs and turf. Its
unconnected opacity output lets opaque PBR use the native correction for
shadow samples on slopes. The script header includes the creation steps.

![Cinder Fold with tilted rock strata, glowing fissures and a river at sunset](../img/mesh-terrain-valley.png)

These are Kaiju renders of original procedural scenes. The references
guide composition, lighting and shape. No matching Unreal project or
source scans were available for a pixel comparison.

## Reproduce the captures

Use two fresh projects with blank stages. From the checkout root in
PowerShell 7.3 or later, set `$islands` and `$valley` to their directories.
Build the editor first. Run the Cinder Fold script's header commands with
`$project = $valley`. For Lantern Pass, run the following once. The
[map generator](../examples/automation/island_rock_maps/main.go) produces
matching 1024 × 1024 height and normal maps and a 64 × 64 height sample
for the sculpt. The [material script](../examples/automation/mesh_terrain_island_rock.lua)
imports the maps and adds the editable cliff controls.

```powershell
$kaiju = (Resolve-Path .\kaijuengine.com.exe).Path
$example = 'docs/examples/automation/mesh_terrain_islands.lua'
$rock = 'docs/examples/automation/mesh_terrain_island_rock.lua'
$maps = Join-Path (Resolve-Path $islands).Path 'Imports'
& $kaiju validate --project $islands
if ($LASTEXITCODE) { throw "Check the blank project before generating the scene" }
go -C src run ../docs/examples/automation/island_rock_maps/main.go -out $maps
if ($LASTEXITCODE) { throw "Rock map generation failed" }
go -C src run ../docs/examples/automation/island_clouds/main.go -out $maps
if ($LASTEXITCODE) { throw "Cloud generation failed" }
& $kaiju run $example --project $islands --allow-save --params '{"step":"material"}'
if ($LASTEXITCODE) { throw "Lantern Pass material failed" }
foreach ($step in 'height','normal','cloud','save') {
    $params = @{step=$step} | ConvertTo-Json -Compress
    & $kaiju run $rock --project $islands --allow-save --params $params
    if ($LASTEXITCODE) { throw "Rock material failed during $step" }
}
& $kaiju run $rock --project $islands --params '{"step":"verify"}'
if ($LASTEXITCODE) { throw "Rock material verification failed" }
$sculpt = Get-Content (Join-Path $maps 'height.json') -Raw | ConvertFrom-Json -AsHashtable
$sculpt.step = 'save'
$sculpt.elevate = $true
& $kaiju run $example --project $islands --allow-save --params ($sculpt | ConvertTo-Json -Compress)
if ($LASTEXITCODE) { throw "Lantern Pass sculpt failed" }
foreach ($step in 'compile','place','mist') {
    $params = @{step=$step; elevate=$true} | ConvertTo-Json -Compress
    & $kaiju run $example --project $islands --allow-save --params $params
    if ($LASTEXITCODE) { throw "Lantern Pass failed during $step" }
}
& $kaiju validate --project $islands
if ($LASTEXITCODE) { throw "Validation failed" }
& $kaiju render --project $islands --target production --camera 'Lantern portrait' --width 960 --height 1080 --out Pass.png
```

### Check Lantern Pass in Play

If Play flattens the sky gradient or shows blue outlines around the clouds,
select the source mesh for **Blue hour** in Content. Its flat backdrop
uses vertex colors to paint the sky. Set **Virtualized Geometry** to
**Disabled** and use **Reload** to reimport just that mesh. Recheck the
setting after recompiling the terrain.

**Lantern portrait** views the islands from about 100 m away. If you enable
[HLOD](mesh_terrain_audit/layers.md#regional-hlod), keep the first switch
beyond that range. In desktop Play we tested switches at 115, 250 and
300 m with virtualized geometry enabled on the other terrain meshes.
Together these settings reduced visible changes to the islands at startup
and the blue outlines around the clouds.

### Compare the saved scenes

The [comparison runner](../examples/automation/mesh_terrain_compare.ps1)
reads the saved scenes. Run it again after edits. Use `-Destination` to
keep a separate set of images and measurements.

```powershell
.\docs\examples\automation\mesh_terrain_compare.ps1 -Scene islands -Project $islands
.\docs\examples\automation\mesh_terrain_compare.ps1 -Scene valley -Project $valley
```

Under `.cache/terrain_comparison/`, each scene produces
`<scene>-<view>-<tier>.png` and `<scene>-results.json`. For example,
compare `islands-ground-High.png` with `islands-ground-Low.png`. The two
views are `ground` and `overlook`. The JSON includes a third test, `move`,
which traverses 24 poses starting at the Ground camera's position. This
route measures motion and compares the final frame. It does not export video.

## Authoring and Play checks

Run `kaiju validate --project DIR` before editing and after the final
save. In an isolated copy, adjust one camera field, one source operation
and one graph control. Save, reopen and verify each value. Restore the
originals in the same way. A camera change should affect the Play projection.

| Saved project | Stage entities | Terrain documents | Editable materials | Checks on the development projects |
| --- | ---: | ---: | ---: | --- |
| Lantern Pass | 55 | 1 | 1/1 | Overlook field of view 45° → 50° → 45°, High garden offset 0 → 0.25 → 0, additional cliff relief 0.12 m → 0.04 m → 0.12 m, cloud blend 1 → 0 → 1 |
| Cinder Fold | 987 | 4 | 4/4 | Field of view 52° → 49° → 52°, shale offset 0 → 0.125 → 0, stone roughness 0.79 → 0.68 → 0.79 |
| [Mossbank](mesh_terrain.md#blend-ground-color-onto-nearby-rocks) | 9 | 1 | 2/2 | Grid size 0 → 0.025 → 0, blend distance 1.05 → 0.65 → 1.05 and receiver activation in Play |

The three saved projects passed validation on disk. The Play cameras
responded to the changed field of view in both landscape examples.
At 1280 × 720, production and Play renders scored 0.982 SSIM for
Cinder Fold and 0.998 for Mossbank. These figures compare Kaiju paths
with each other. The island comparison was visual. Cinder Fold still
shows some dark submerged stones and fine shadow artifacts near the river.

## What changes

[The Lua helper](../examples/automation/mesh_terrain_compare.lua) previews
three sets of raster settings. These are example choices. They leave the
Stage, geometry, materials, sun, fog, exposure and reflections intact.

| Setting | High | Mid | Low |
| --- | ---: | ---: | ---: |
| Skylight resolution per axis | 48 | 32 | 16 |
| Skylight update interval | 1 | 1 | 4 |
| Screen AO strength | 0.9 | 0.9 | 0 |
| Atmosphere samples | 16 | 8 | 4 |
| Shadow reach, metres | 320 | 220 | 128 |
| Shadow memory budget, MiB | 96 | 96 | 64 |
| Contact shadow reach, metres | 0.35 | 0.18 | 0 |
| Lantern Pass bloom | 0.12 | 0.06 | 0 |

The painted island material responds mainly to bloom. Cinder Fold responds
more strongly to shadow and atmosphere changes. In a preliminary overlook
test, preserving the shafts and reflections at Low reduced the RGB error
from about 21 to 9, so all three settings retain them.

## Example measurements

The Lantern Pass measurements below and the Surface Duo 2 capture use the
earlier island meshes and material, before the sculpted cliffs and rock maps.
Run the comparison again to measure the revised scene.

These are single runs of the Vulkan production renderer on Windows with
an RTX 4080 SUPER at 1280 × 720. Each comparison starts separate High and
candidate workers with 16 settling frames and 24 measured frames. The
table shows GPU p95 in milliseconds. The two High columns show the actual
baseline paired with each candidate. Error is the final frame's RGB root
mean square difference from that baseline on a 0–255 scale.

| Scene and view | High | Mid | Mid error | High | Low | Low error |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Lantern Pass overlook | 0.195 | 0.192 | 0.43 | 0.194 | 0.172 | 0.66 |
| Lantern Pass ground | 0.217 | 0.210 | 0.27 | 0.206 | 0.177 | 0.43 |
| Lantern Pass move | 0.257 | 0.227 | 0.29 | 0.258 | 0.201 | 0.45 |
| Cinder Fold overlook | 0.440 | 0.430 | 3.24 | 0.437 | 0.371 | 8.45 |
| Cinder Fold ground | 0.412 | 0.409 | 3.03 | 0.408 | 0.346 | 9.12 |
| Cinder Fold move | 0.685 | 0.696 | 2.82 | 0.695 | 0.509 | 5.85 |

The table covers these two small scenes on a desktop GPU. It excludes
game logic and presentation time.

## Surface Duo 2 check

The [Surface Duo 2 capture](../img/mesh-terrain-duo.png) shows the saved
Lantern Pass Stage running in a single 1344 × 1892 pane on Android API 32
with Vulkan on Adreno 660. The ARM64 debug build used the project’s saved
lighting and the editable vertex-toon material. The overhang, meadow,
trail and trees appeared in the same framing as the desktop production
render. The phone’s sky and grass look paler. The RGB peak signal-to-noise
ratio against the desktop frame was 27.84 dB.

To repeat the check, use a copy of the example with its own unused
Android application ID. Select the current engine checkout, validate the
project and build the Android debug APK. The tested setup used Java 21,
Gradle 8.9, Android SDK 34 and NDK 27.0.12077973. Launch on a single pane
and compare the foreground game view with this camera render.

```powershell
.\kaijuengine.com.exe render --project $islands --target production --camera 'Pass overlook' --width 1344 --height 1892 --out Islands_DuoReference.png
```

The phone test exercised archive startup, debug console resources,
the packed camera component and the island shader. Vulkan validation
layers were unavailable on the phone. The check did not measure
sustained frame rates or test the three desktop lighting variants on
Android. Lower-end mobile devices, integrated graphics, open-world
streaming and visual parity with Unreal remain unverified.
