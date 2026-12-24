# Afterlight in Unreal Engine 5.9

The project generator reads the same four finishes, 23 named boxes, Stone texture and 360 tour poses as the Unity 6.7 port. Check the hashes against the original R8 Stage. All authored meshes are in centimeters, with Kaiju (x,y,z) mapped to Unreal (−z,x,y). Positions and normals use the same basis change. The camera looks along +X, with horizontal FOV 91.49284° at 16∶9 for a 60° vertical field. Event tick 1 uses pose 0. The lamp is movable, white, 12 cd with a 100 m attenuation radius. Compare against the calibrated inverse-square controls. The original Kaiju polynomial falloff, point shadows, specular responses and display transforms differ.

The [generator](prepare.py) creates an isolated project. The [commandlet](Source/GalleryTools/GalleryAuthorCommandlet.cpp) builds a saved map, separate meshes and material graphs with named parameters. Use a fresh destination. The [game](Source/Gallery/GalleryMode.cpp) drives the lamp, camera and partition. Software Lumen is requested in the combined camera and disabled in the control camera. Both use the same game executable. The Windows player requests DX12, native resolution, fixed exposure, no AA, no dedicated reflections and no hardware rays. A requested mode or a camera marker alone cannot establish actual pass execution.

From the checkout root, stop on a nonzero exit code after each operation. The build uses the registered 5.9 tools, an installed compatible MSVC and the Windows SDK.

```powershell
$d = "tools/gi-production/verify/comparison/unreal"
$ue = "C:\Program Files\Epic Games\UE_5.9\Engine"
$out = "$PWD\.cache\gi-ue59"
$p = "$out\Afterlight.uproject"
python -B "$d/prepare.py" $out --gallery .cache/gi-bary8/gallery --u2
& "$ue\Build\BatchFiles\Build.bat" AfterlightEditor Win64 Development "-Project=$p" -WaitMutex -NoHotReloadFromIDE -MaxParallelActions=6
& "$ue\Binaries\Win64\UnrealEditor-Cmd.exe" $p -run=GalleryAuthor -unattended -NoSplash -NoSound -NoP4 -NullRHI -NoLiveCoding
& "$ue\Binaries\Win64\UnrealEditor-Cmd.exe" $p -run=GalleryAuthor -VerifyGallery -unattended -NoSplash -NoSound -NoP4 -NullRHI -NoLiveCoding
& "$ue\Build\BatchFiles\RunUAT.bat" BuildCookRun "-project=$p" -nop4 -platform=Win64 -clientconfig=Development -build -cook -map=/Game/Gallery/Afterlight -stage -pak -archive "-archivedirectory=$out\SM6" -unattended -utf8output
$game = "$out\SM6\Windows\Afterlight.exe"
python -B "$d/player.py" $game .cache/gi-ue-sm6 --sparse
python -B "$d/player.py" $game .cache/gi-ue-full
python -B "$d/audit.py" .cache/gi-ue-full --self-test
python -B "$d/player.py" $game .cache/gi-ue-blocks --measure
```

Capture and timing are separate. The [audit](audit.py) compares display edges to the original Kaiju off PNGs, checks phase and orientation, and reports residuals through blackout and door changes. It is advisory. Host intervals from game ticks 34 to 154 do not include loading, compilation or image readback. They cannot substitute for paired GPU measurements, sustained trials or display timing.

## Separate builds

The U2 option reconstructs the display and timing build from before the calibration extension was added. It uses the deprecated ProxyCreationWhenPSOReady setting present in that build. The preserved executable and content hashes in the [display audit](../../../../../docs/research/gi/p1/unreal-replay.md) identify the actual runs. The original U2 source tree was updated in place without an independent source hash. Exact binary reproduction is unproven. To build U3, repeat the author, verify and package steps with a fresh project directory, omit `--u2` and archive under Linear2. Use the same commandlet map. The [pre-tone comparison](../../../../../docs/research/gi/p1/unreal-linear.md) requires that separate player.

## Probe activity

Run off and shared in separate processes with the same U2 player.py measurement options. Add `-csvGpuStats` and a single argument `-ExecCmds=csvprofile frames=100`. Use fresh -abslog and -GalleryMeasure files. These runs are excluded from timing. Check both exit statuses and the profile capture-end paths. Use only the four selected numeric columns. Discard machine metadata and the duplicate header.

```powershell
$csv = "$out\SM6\Windows\Afterlight\Saved\Profiling\CSV"
python -B "$d/probe_activity.py" NEW.json --collect $csv OFF.log SHARED.log
python -B "$d/probe_activity.py" docs/research/gi/p1/unreal-probes.json
```

The first attempts with `-csvCaptureFrames=120` returned 777003 despite complete-looking CSVs. Exclude those files. Both runtime-command launches returned zero. In [100 samples](../../../../../docs/research/gi/p1/unreal-probes.json) the combined run had 100 positive UpdateLumenSceneBuffers and 97 positive LumenScreenProbeGather samples. The disabled run had just the first of each. SceneUpdate and SceneLighting had only one positive sample apiece in both modes. This distinguishes active probe work after startup. It cannot price asynchronous queues, prove every frame updated, or establish convergence.

## Android compatibility

The installed UE 5.9.0 build reports CL 61469031. At the check, Engine/Binaries/Android/UnrealGame.target was absent. Engine/Config/BaseDeviceProfiles.ini lines 960–961 select Android_Adreno_Vulkan_SM5 for Adreno 7xx and 8xx subject to OS and SM5 eligibility. The actual Duo 2 reports Adreno (TM) 660. No forced profile, alternate phone, or fallback rendering counts as a mobile Lumen comparison. See [Epic's experimental mobile Lumen requirements](https://dev.epicgames.com/documentation/en-us/unreal-engine/using-lumen-global-illumination-on-mobile-in-unreal-engine).
