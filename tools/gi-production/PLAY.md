# Afterlight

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
