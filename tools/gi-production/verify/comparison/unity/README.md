# Afterlight in Unity 6.7

The [U4 audit](../../../../../docs/research/gi/p1/unity-replay.md) covers a Windows standalone player, Medium Surface Cache GI, secondary patch allocation and Vulkan. The [movie](../../../../../docs/research/gi/p1/unity-replay.mp4) compares equal poses. Light falloff, sky, materials and display response differ. This is a cross-engine diagnostic. Do not submit the PNGs to the linear scorer.

The [calibrated U5 audit](../../../../../docs/research/gi/p1/unity-linear.md) uses a separate matched point source. Recalculate the matte comparison from the saved 160 × 90 sample grids with Python 3.10+ and NumPy.

```powershell
python -B tools/gi-production/verify/comparison/unity/linear.py --replay docs/research/gi/p1/unity-linear.zip
```

Replay checks 28 poses and the 5% direct gap limit for the 25 lit views. The stored full-frame peaks and SHA values describe the original captures. Only the sampled pixels can be reconstructed from the ZIP.

## Rebuild

Use an installed, licensed Unity 6000.7 desktop editor with its bundled URP blank template, URP 17.7 and Windows standalone support. Use fresh destinations, outside the source projects. The unjoined Kaiju Gallery must contain the original triangle cook, Stage, OBJ, four Studio finishes and Stone texture. The [exporter](inputs.py) checks the imported GLB against those inputs. All Kaiju assets remain in the Kaiju project. The external comparison copy uses separately editable Unity scene objects and URP Lit materials.

From the repository root, in PowerShell, check each command before proceeding.

```powershell
$d = 'tools/gi-production/verify/comparison/unity'
$editor = 'C:\Program Files\Unity\Hub\Editor\6000.7.1f1\Editor\Unity.exe'
$project = "$PWD\.cache\unity-gallery"
$src = '.cache/gi-bary8/gallery'
python -B "$d/test_inputs.py" -v
python -B "$d/prepare.py" $editor $project --gallery $src
& $editor -batchmode -quit -force-vulkan -projectPath $project -executeMethod Afterlight.GalleryEditor.Create -logFile "$project/create.log"
& $editor -batchmode -quit -force-vulkan -projectPath $project -executeMethod Afterlight.GalleryEditor.Build -logFile "$project/build.log"
```

Wait for the editor to exit after each step. Check the logs for the saved-scene verification and a successful exit. The [U4 archive](../../../../../docs/research/gi/p1/unity-replay.zip) includes the original C# files for an exact source replay. It predates the linear control switch. The pass observer depends on the installed RenderGraph layout. Recheck it before changing Unity versions.

## Play and measure

Open `Assets/Gallery/Afterlight.unity` in the generated project. The Visitor camera has the replay settings, Track lamp and Partition references. Launch `Build/Afterlight.exe` for the real-time tour. Options include `-galleryOff`, `-galleryRoute Door` and `-galleryRoute Idle`. The deterministic captures and host timings require an active visible 1280 Ã— 720 window. Hidden windows skipped rendering in this test. Leave the player unobstructed. Capture and timing start separate processes and retain each log. The first command opens six windows sequentially. Timing opens 24.

```powershell
$exe = "$project/Build/Afterlight.exe"
python -B "$d/player.py" capture .cache/unity-images --player $exe
python -B "$d/replay.py" .cache/unity-images .cache/unity-captures.csv
python -B "$d/footage.py" .cache/gi-bary8-images .cache/unity-images .cache/unity-pair.mp4
python -B "$d/player.py" measure .cache/unity-timing --player $exe
python -B "$d/player.py" replay .cache/unity-timing
```

Use Pillow and NumPy for RGB analysis and FFmpeg with drawtext plus ffprobe for the synchronized video. Never infer pacing from the 30 fps encode. The host measurement records 120 adjacent Update intervals starting at tick 34. Polls can lag and contain zero GPU durations. Do not use these as matched GPU records.

## Inverse-square diagnostic

Set `$cook` to the editor that authored the triangle Gallery and `$overlay` to that cook's compiler.json. The following diagnostic creates a **new** Kaiju project, validates it, edits and restores the light and Lighting profile, reopens the final calibration values, validates again and instruments only the copy.

```powershell
python -B "$d/kaiju.py" .cache/kaiju-calibration --source $src --editor $cook --overlay $overlay
& $editor -batchmode -quit -force-vulkan -galleryLinear -projectPath $project -executeMethod Afterlight.GalleryEditor.Build -logFile "$project/linear.log"
python -B "$d/player.py" linear .cache/unity-linear --player "$project/Linear/Afterlight.exe"
```

Run the Kaiju copy with `AFTERLIGHT_RECEIVER=adaptive` and `AFTERLIGHT_CAPTURE` set to an empty folder for each route and mode under `.cache/kaiju-linear`. Use `AFTERLIGHT_ROUTE=tour` with `AFTERLIGHT_SAMPLER=temporal16` and `door` with `orders16`. For each route set `AFTERLIGHT_MODE` to `off` and `shared` in turn. Run in the copy's build directory. Use absolute output paths ending in `tour/off`, `tour/shared`, `door/off` and `door/shared`. Compare the 720p half-float frames with the command below.

```powershell
python -B "$d/linear.py" "$project/Assets/Inputs/Gallery.json" .cache/kaiju-linear .cache/unity-linear .cache/linear.csv
```

Unity reads an FP16 linear camera texture at 12/Ï€ intensity and 100 m range. Kaiju reads the FP16 opaque target with an intensity of 12 and inverse-square attenuation. The common reference uses the nearest box and normal, unshadowed Lambertian lighting and linear dielectrics. Test every eighth pixel at a four-pixel offset, excluding the textured and fully metallic meshes from the matte diagnostic. Report all nonblack measurements including native specular response and keep zero-light controls separate. This comparison has no timing role.
