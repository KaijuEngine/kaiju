# Kaiju GI implementation

**28 delivered as an opt-in renderer demonstration.** [Results and reproduction](experiments/28-functional.md) · [Architecture](ARCHITECTURE.md) · [Open issues](ENGINEERING_DEBT.md) · [Roadmap](ROADMAP.md)

## Run it

From the checkout root in PowerShell, run one command at a time. Close the demo window before rebuilding.

```powershell
./tools/gi28-desktop.ps1
./tools/gi28-desktop.ps1 -Gallery
./tools/gi28-android.ps1 -Install
```

The desktop script builds the editor integration target and launches `-integrationtest=gi28`. Open the default room first. Press **2** to see the shadows without bounce light, **3** to see what the walls add, then **1** for both. Press **Space** to animate the lamp. The arrow keys move the camera, **Q/E** move the light manually, **B** selects one or three indirect bounces, **F** switches smoothing, and **R** resets. The title bar shows the current state. The gallery option loads the existing Nocturne GLB as a stress scene.

On the tested phone, launch **Kaiju GI 28**. Tap Combined, Direct or Indirect, play or pause the light, drag in the image to move the camera, change bounce count or reset. The phone uses the room only. Reinstall with the same debug key and `-Serial` if multiple devices are attached. Default build outputs and the local development key live under `$env:TEMP/kaiju-gi28`. Keep the key private. Use `-Output` for another directory. See [requirements and checks](experiments/28-functional.md#reproduction).

## What works

A static triangle snapshot with diffuse RGB reflectance receives a moving point light and up to five indirect orders. The demo defaults to three. Light from hidden surfaces survives camera cuts. Edits respond in the first update and a second equal update finishes accumulation. Direct mode disables bounce work. The solver, guarded filter and Vulkan reconstruction are reusable packages under [rendering/gi](../../../src/rendering/gi). The [desktop example](../../../src/integration_testing/integration_test_gi28.go) uses a native opaque draw. [Android](../../../tools/gi28/Demo.java) presents the engine's Vulkan compute image through an Activity bitmap. This feature is opt-in. The ordinary renderer and saved game content are unchanged.

| Measured configuration | Result |
|---|---|
| Windows desktop, 1280×720, uncapped room | 3.017 ms moving frame vs 1.426 direct, .507 static |
| Physical SM-F936U1, 640×400 | 21.242 to 28.638 ms paced moving blocks, 16.693 to 22.775 ms requests |
| Native desktop gallery, 36,308 triangles | 28.592 ms moving vs 21.606 direct, 1.400 static |
| Room accuracy, three views | 5.33–6.20% settled indirect normalized absolute luminance error |
| Retained room solver | 5,015,300 bytes, plus backend and presentation buffers |

This is a diffuse demo with one light, fixed geometry and a dedicated material. No ordinary Stage switch, dynamic mesh repair, streaming or shipping Android swapchain path exists yet. The gallery exposes dark surfaces and coarse shadows. No 2020 phone, sustained game, Unity or Unreal qualification has been established. Continue with **29 — Dynamic lighting and geometry**.
