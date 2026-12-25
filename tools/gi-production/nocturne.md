# Nocturne imported geometry check

Use the [Afterlight build prerequisites](PLAY.md). Start in the repository root and choose a new empty project directory. The following commands use the ordinary editor and its matching embedded SDK.

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../kaiju-gi-general.exe ./
Pop-Location
$p = Join-Path $PWD '.cache/gi-general-nocturne'
.\kaiju-gi-general.exe "-newproject=$p" -projectname=Nocturne -enginemode=embedded
python -B tools/gi-production/nocturne.py kaiju-gi-general.exe $p
python -B tools/gi-production/nocturne.py kaiju-gi-general.exe $p --verify
.\kaiju-gi-general.exe validate --project $p
python -B tools/gi-production/desktop.py off --project $p --build-only
```

The scene uses the existing [Nocturne kit](../../docs/examples/velvet/Content/models/Nocturne.glb) and [14 benchmark placements](../../src/integration_testing/gilab/meshgi/demo.go). The source has vertex paint and no texture coordinates. The Studio PBR graphs use vertex colors and constant default texture assets. The three plinths, two palms and two cats reuse their original meshes. Across the ten distinct mesh keys, the placements use 36,308 triangles. This fixture checks repeated imported geometry separately from the textured mesh test.

Use the tour, lamp or idle routes. The saved lamp and camera start at the benchmark positions. The lamp follows Afterlight's point light attenuation model, so its brightness must be calibrated before comparing with historical images. The Gallery vault and door routes are specific to that project. Check the actual active face count and fallback reason in every GI run. A build with missing coverage cannot supply a GI timing result.

## Authoring evidence

Run `--verify` only on a disposable, freshly generated copy. It edits and restores four fields, reopens saved assets from disk between edits and launches Play twice. Inspect `build/nocturne-checks/stage.png` alongside `restored/start.png` and the two `moved.png` files. An initial simulation tick can shift the first image slightly.

In the Windows check at the P1 restart from `97ec07f8d`, disk and live authoring validation found 16 entities, four components, two editable materials out of two and no issues. The imported GLB matched the source SHA-256 `1620548ae486f9352807fc7e5b36837f9ac92197a2792e0f38873a96686dcab1`. Reopening confirmed the following edits and restorations.

| Field | Edited | Restored |
|---|---:|---:|
| Room material roughness | 0.38 | 0.76 |
| First plinth X | −2.25 | −2.5 |
| Manual control | M | Space |
| Track lamp stroke | 0.35 | 1.25 |
| Lamp Z in Play after 45 driver steps | 1.4497868 | 2.3492384 |

The separate live check selected Track lamp in the Stage inspector. The exposed GalleryLamp fields showed stroke 1.25 and period 360. Changing just the stroke through the attached editor's component API and reopening both saved variants in Play reproduced the two positions above at the same camera position. The production preview and Play showed the painted geometry at 1280 × 720. These checks cover ordinary Play with GI disabled. They do not verify Android, GI lighting or sustained performance.
