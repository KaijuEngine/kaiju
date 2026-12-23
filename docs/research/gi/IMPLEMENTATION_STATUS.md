# Kaiju GI implementation

**29 delivered — Dynamic lighting and geometry.** [Measurements and images](experiments/29-dynamic.md) · [Architecture](ARCHITECTURE.md) · [Debt](ENGINEERING_DEBT.md) · [Roadmap](ROADMAP.md)

## Run 29

From the checkout root in PowerShell with Go and Vulkan, run `./tools/gi29-desktop.ps1`. Close the window before rebuilding. For a benchmark and eleven native captures use `./tools/gi29-desktop.ps1 -Measure`. For a physical ARM64 phone run `./tools/gi29-android.ps1 -Install` with a JDK and Android SDK. See [requirements](experiments/29-dynamic.md#reproduction). The app is **Kaiju GI 29** and can coexist with 28. Local outputs and a private development key live under `$env:TEMP/kaiju-gi29`.

| Try | Desktop | Android |
|---|---|---|
| Combined, direct, indirect | 1, 2, 3 | View buttons |
| Animate, orbit, reset | Space, arrows, R | Play, drag, Reset |
| Step through motion, change bounce count | Hold Q/E, B | Play/pause, bounce button |
| Insert or remove gem and shutter | G, H | Motion panel |
| Toggle gem motion, bending and lamp travel | M, K, T | Motion panel |
| Primary, fill, glow, sun and sky | L, J, O, U, Y | Lights panel |
| Repaint left wall and gem | P | Repaint toggle |

Try **Space**, then **3**. Watch bounced color move across the floor. Press **R**, disable the lamps, sun and sky with **L J U Y**, then toggle **H** to see the folding shutter control how much light escapes from the glowing panel. **O** now tests blackout.

This opt-in diffuse renderer uses fixed triangle slots. The two moving objects cast shadows, receive light and reflect it. Sources include two points, a directional sun, uniform sky and an emissive panel. Geometry changes update the desktop Vulkan mesh and invalidate Android compute bins. Android uses an Activity bitmap bridge. These are engine test paths without saved game assets or a Stage switch.

Mixed motion at three bounces measured **10.301 ms** per uncapped desktop frame at 1280×720 and **45.981 ms** per paced Android bitmap at 640×400 on the SM-F936U1. Against full retracing the savings were 39.0% and 10.9%. The solver retains 3,185,450 bytes. On both machines, six replay sequences matched the exhaustive control every step and settled on the second update at the final pose. Against independent reference paths the five settled indirect errors were 8.31–10.17%. The 78-face room leaves scaling, fine shadows, moving illumination stability and game integration unproven. Continue with **30 — Quality and scalability**.

## Preserved 28 baseline

**28 delivered as an opt-in renderer demonstration.** [Results and reproduction](experiments/28-functional.md) · [Architecture](ARCHITECTURE.md) · [Open issues](ENGINEERING_DEBT.md) · [Roadmap](ROADMAP.md)

### Run 28

From the checkout root in PowerShell, run one command at a time. Close the demo window before rebuilding.

```powershell
./tools/gi28-desktop.ps1
./tools/gi28-desktop.ps1 -Gallery
./tools/gi28-android.ps1 -Install
```

The desktop script builds the editor integration target and launches `-integrationtest=gi28`. Open the default room first. Press **2** to see the shadows without bounce light, **3** to see what the walls add, then **1** for both. Press **Space** to animate the lamp. The arrow keys move the camera, **Q/E** move the light manually, **B** selects one or three indirect bounces, **F** switches smoothing, and **R** resets. The title bar shows the current state. The gallery option loads the existing Nocturne GLB as a stress scene.

On the tested phone, launch **Kaiju GI 28**. Tap Combined, Direct or Indirect, play or pause the light, drag in the image to move the camera, change bounce count or reset. The phone uses the room only. Reinstall with the same debug key and `-Serial` if multiple devices are attached. Default build outputs and the local development key live under `$env:TEMP/kaiju-gi28`. Keep the key private. Use `-Output` for another directory. See [requirements and checks](experiments/28-functional.md#reproduction).

### What works in 28

A static triangle snapshot with diffuse RGB reflectance receives a moving point light and up to five indirect orders. The demo defaults to three. Light from hidden surfaces survives camera cuts. Edits respond in the first update and a second equal update finishes accumulation. Direct mode disables bounce work. The solver, guarded filter and Vulkan reconstruction are reusable packages under [rendering/gi](../../../src/rendering/gi). The [desktop example](../../../src/integration_testing/integration_test_gi28.go) uses a native opaque draw. [Android](../../../tools/gi28/Demo.java) presents the engine's Vulkan compute image through an Activity bitmap. This feature is opt-in. The ordinary renderer and saved game content are unchanged.

| Measured configuration | Result |
|---|---|
| Windows desktop, 1280×720, uncapped room | 3.017 ms moving frame vs 1.426 direct, .507 static |
| Physical SM-F936U1, 640×400 | 21.242 to 28.638 ms paced moving blocks, 16.693 to 22.775 ms requests |
| Native desktop gallery, 36,308 triangles | 28.592 ms moving vs 21.606 direct, 1.400 static |
| Room accuracy, three views | 5.33–6.20% settled indirect normalized absolute luminance error |
| Retained room solver | 5,015,300 bytes, plus backend and presentation buffers |

This is a diffuse demo with one light, fixed geometry and a dedicated material. No ordinary Stage switch, dynamic mesh repair, streaming or shipping Android swapchain path exists yet. The gallery exposes dark surfaces and coarse shadows. No 2020 phone, sustained game, Unity or Unreal qualification has been established.
