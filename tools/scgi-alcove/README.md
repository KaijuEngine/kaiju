# Medium reflection test

Use the approved [roadmap](../../docs/research/gi/ROADMAP.md) and [protocol](../../docs/research/gi/RESEARCH_PROTOCOL.md). This is a small diagnostic scene. Bistro is the performance workload.

## Reproduce from a checkout

These PowerShell commands run from the repository root with the Vulkan SDK, Go, Python, NumPy, Pillow and FFmpeg on PATH. Use fresh project and output names. The desktop player uses the ordinary build, without a custom build tag.

```powershell
$env:CGO_ENABLED = '0'
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../kaiju-medium.exe ./
Pop-Location
python -B tools/scgi-alcove/author.py .\kaiju-medium.exe .cache/scgi/MyAlcove
$project = (Resolve-Path .cache/scgi/MyAlcove).Path
Push-Location src
go run -tags="editor,debug,rawsrc,filedrop" ../tools/gi-production/android/archive.go $project
Pop-Location
.\kaiju-medium.exe validate --project $project
.\kaiju-medium.exe run tools/scgi-alcove/verify.lua --stage Alcove --project $project
```

Open the Alcove Stage. Each wall, roof piece, floor and divider is a separate cube. Dolly exposes travel, period, grid spacing and directions. Sun has the normal light and a switch with delay, on and dark intervals. Receiver exposes an absorbing tint for the black control. Floor, White and Black are editable PBR graphs. The saved Lighting uses fixed exposure and disables the sky and reflections. The opening limits the beam to the red floor. The two floors are coplanar, and the black divider screens the recessed side. Only the back wall provides the white diffuse path to the target.

The player starts interactive on Medium. For deterministic captures and timing, run one fresh process per arm. This example avoids mixing screenshot work into the timing sample.

```powershell
$root = (New-Item -ItemType Directory .cache/scgi/MyAlcoveRuns -ErrorAction Stop).FullName
function Invoke-AlcoveReplay($action, $prefix, $arm) {
    $env:SCGI_MODE, $env:SCGI_VARIANT = $arm.Split('-')
    $env:SCGI_ACTION = $action
    $env:SCGI_OUTPUT = Join-Path $root "alcove-$prefix-$arm"
    if (Test-Path $env:SCGI_OUTPUT) { throw "Existing result" }
    $p = Start-Process -FilePath "$project/build/game.exe" -WorkingDirectory "$project/build" -WindowStyle Hidden -Wait -PassThru
    if ($p.ExitCode -or !(Test-Path "$env:SCGI_OUTPUT/report.json")) { throw "Incomplete replay" }
}
$main = @('off-medium','on-low','on-medium')
foreach ($arm in $main + @('on-one','on-filter','on-raw','on-black')) { Invoke-AlcoveReplay capture motion $arm }
Invoke-AlcoveReplay still energy on-steady
foreach ($arm in @('on-medium','on-low','off-medium')) { Invoke-AlcoveReplay measure time2 $arm }
foreach ($arm in $main + @('on-one','on-raw','on-filter')) { Invoke-AlcoveReplay measure time3 $arm }
python -B tools/scgi-alcove/check.py $root --movies
```

The reference APK uses the same game.dat in a stored ZIP entry, the Android build helper in ../scgi-bistro/android and the separate research application ID. Use only an authorized device and the guarded controller. Keep the screen lock, package and device identity checks, memory checks, and unique replay paths. The controller sets Mode, Variant, Action and relative Output in the test app's files/scgi.json, then pulls results after report.json is complete. The retained final controller is under .cache/scgi/paired/duo-medium/on-medium-capture-alc3.ps1. Its previous APK hash and output paths are specific to that test. Replaying it on the current installation is intentionally blocked.

```powershell
python -B tools/scgi-alcove/check.py .cache/scgi/paired --mobile --first 3
```

## Interpreting the evidence

At 1920 × 1080 the wall sample spans x 500–799, y 140–339 and the shaded floor spans x 1100–1399, y 460–659. Values are encoded display red levels. The wider leak check uses every channel from x 1040, y 440 to the bottom right. A 24-frame camera loop repeats twice lit, once dark, twice relit after 48 dark warmup frames. The steady arm instead keeps the sun on for 480 measured frames with periodic screenshots. Review movies run at 24 frames per second with GI off at left. Raw PNGs and reports retain the original resolution.

| Arm | Grid pitch | History | Previous incident at hits | Spatial filter |
| --- | ---: | ---: | --- | --- |
| off-medium | — | — | disabled | disabled |
| on-low | 0.25 | 64 | no | no |
| on-one | 0.125 | 32 | no | no |
| on-filter | 0.125 | 32 | no | yes |
| on-raw | 0.125 | 32 | yes | no |
| on-medium | 0.125 | 32 | yes | yes |
| on-black | 0.125 | 32 | yes, black reflector | yes |

All enabled arms use software tinybvh traversal, two cosine-weighted directions per patch, four camera-centered levels and the same raster reconstruction. Medium controls use an R2 sequence. Low retains its original sequence. The numerical settings and feedback implementation are Kaiju choices. The first dispatch reads the prior published field at a hit, applies the donor reflectance, and updates a separate temporal average. A compute barrier precedes publication. Spatial filtering uses a 3 × 3 stencil, plane and normal tests and ray visibility. Light edits reset both paths. Orders = 2 denotes recursive transport with at least a second bounce possible. It does not limit later propagation to exactly two bounces.

The GPU surface-patches timer includes traversal, integration and publication together. Opaque can overlap it. Reports include whole-frame intervals, CPU stages, patch preparation, first BVH build time and tracked allocation sizes. These counters exclude other engine, OS and driver allocations. The stability check measures this scene's visible response. It cannot exclude errors in arbitrary thin geometry or prove a radiometric bound.
