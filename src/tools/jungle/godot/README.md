# Jungle Ruins pyramid in Godot

This standalone Godot 4.2.2 Forward+ project exercises the same isolated opaque mesh and camera path as Kaiju's `jungle-pyramid`. It loads the Blender 5.3 benchmark extraction directly. The forest, terrain, wind, and static-instance occlusion are outside this control.

## Run on Windows

Prepare the [verified Jungle dataset](../../../../docs/engine/jungle_ruins_benchmark.md#extract-once) once. Use a fresh output directory per run and leave the game window visible. Run engines sequentially on the same GPU. From the repository root:

```powershell
$env:KAIJU_JUNGLE = "$HOME\Documents\KaijuBenchmarks\JungleRuins_1_0_1b"
$env:KAIJU_JUNGLE_OUTPUT = (New-Item -ItemType Directory -Path ".cache\godot-jungle-01" -ErrorAction Stop).FullName
$godot = "$HOME\Programs\Godot\Godot_v4.2.2-stable_win64_console.exe"
& $godot --path src\tools\jungle\godot --verbose --render-thread separate --rendering-method forward_plus --rendering-driver vulkan --gpu-validation --quit-after 1000 *> "$env:KAIJU_JUNGLE_OUTPUT\godot.log"
if ($LASTEXITCODE -ne 0 -or !(Test-Path "$env:KAIJU_JUNGLE_OUTPUT\godot-pyramid.json")) { throw "Godot pyramid failed" }
```

The frame limit is a guard against script failures. A normal launch exits after the opening view is restored and captured. This project checks the manifest's source identifier, version, geometry counts, and material links. Verify file hashes first with the Kaiju CPU benchmark. No Godot asset import or editor session is needed.

For the corresponding Kaiju run use the integration build, default 120 warmup frames, a 1280 × 720 drawable, and no optional Hi-Z or profiling overrides. With the same output directory selected, launch `.\kaijuengine.com.exe -integrationtest=jungle-pyramid`. Preserve `pyramid.json`, `pyramid.png`, and `pyramid-original.png`.

From `src`, run `go run ./tools/jungle/cmd/junglecompare -pyramid $env:KAIJU_JUNGLE_OUTPUT $env:KAIJU_JUNGLE_OUTPUT`. When using separate directories, supply Kaiju's first. The command checks the source, device, viewport, mailbox presentation, primitive counts and sampling windows. It reports wall times and compares both Kaiju screenshots with Godot. Keep the UTF-8 `godot.log` and inspect both logs for validation layer availability. Treat a nonzero `GodotValidationErrors` as a failed timing control even if the executable exited successfully.

## Interpretation

* Both runs use 19 material sections and 303,580 triangles from `Pyramid_EmitterShell` at identity. Godot reverses the winding for its clockwise convention and uses the same split normals, flipped first UV layer, and 57 full-resolution base color, roughness, and tangent-space normal PNGs. All sections are opaque with zero metallic.
* The camera has a 43° vertical field of view, 0.1–180 m clip range, and a target at the center of the exported local bounds. The eye starts at 30°, 64 m out and 17 m above the target. After 120 warmup draws and 360 stationary draws the camera advances one degree per draw for 360 draws beginning at the opening pose.
* `godot-pyramid.json` reports intervals between process callbacks, in milliseconds using nearest-rank percentiles. `WallSamplesUS` contains all 720 intervals in order, in microseconds. Compare `Idle` and `Orbit` to the corresponding **wall** intervals in Kaiju. No GPU duration is inferred from them. The project checks the draw count, settled primitive counts, output size and mailbox mode. Screenshot readback and file writes follow the timed frames.
* Inspect `godot-pyramid.png` against Kaiju's original mesh capture. For a framing check, classify foreground by a difference greater than four in any RGB channel from each image's own upper-left background pixel. Compare masks and report foreground RGB error separately.
* Godot uses an indexed ArrayMesh, generated tangents, native StandardMaterial3D, and four splits in an 8192² directional atlas. Kaiju uses virtual geometry, derivative normals, its own GGX shader, and three 4096² cascades. Sun direction and shadow distance match. Godot uses light energy 4/π, ACES exposure 0.69, and a calibrated background to approximate the Kaiju opening shot. The engines' filtering, bias, lighting, and tone mapping differ.
* Record the renderer, driver, validation settings, build type, presentation mode, and clock conditions for both runs. A packaged Godot executable and a Kaiju validation build carry different overheads. These results characterize two configurations of the isolated workload and cannot establish an engine-wide speedup.
