# Adaptive particle lighting

Open **Ashen Dawn** in the VFX workspace, pause at two seconds and select
**Valley fog**. Change **GPU quality** from **100%** to **50%**. The status
line shows **Lit 50%**. The fog still uses the same particles and density
samples, but lighting is now evaluated once along each ray. Switch the layer's
**Emission → GPU priority** to **Critical** to keep the full three samples
even when the rest of the effect runs at a lower budget.

The budget applies to `cinematic.lighting` values `lit` and `sixWay`,
including particles simulated on the CPU. It changes how particles receive
light. Emissive color and lights cast by `builtin/light` stay independent.
Unlit and overdraw passes skip this budget. Without a budget the shader keeps
the original lighting model.

## Runtime

```go
pool, err := effects.ReserveBudgeted(host, plan, 8, effects.Budget{
    TargetGPUFrame: 14 * time.Millisecond,
    TargetCoverage: 2,
    MinPercent:     25,
})
if err != nil { return err }
host.OnClose.Add(pool.Close)
```

The [GPU budget](../editor/vfx.md#limit-gpu-work-and-adapt-to-load) controls
density and lighting together. The whole-frame GPU timing controller reduces
quality after sustained overload and restores it gradually. For a fixed
comparison use `FixedPercent: 50` with `TargetGPUFrame` and `TargetCoverage`
left at zero. CPU particles always keep their authored density.

`TargetCoverage` also limits lighting in each camera. A target of two means
two screens of overlapping projected area. After density selection, each lit
draw group samples up to 64 sprites or GPU birth records and baked sizes.
A group covering four screens requests 50% lighting in that view. The tighter
of the frame and coverage requests wins. The estimate can miss fast movement,
transparent edges and occlusion. It never reads particles back from the GPU.

The layer priority and floor apply before rounding **up** to the next tier.
With the default floor of 25, a 50% request gives Background 25%, Normal
50%, High 75% and Critical 100%. A floor of 35 guarantees at least the 50%
lighting tier. Each view captures a preallocated material variant, so a second
camera or a later budget change cannot modify an in-flight frame.

| Lighting tier | Detailed local lights per large particle | Lighting samples per volume ray |
| ---: | ---: | ---: |
| 100% | All relevant lights | 3 |
| 75% | 4 | 3 |
| 50% | 2 | 1 |
| 25% | 1 | 1 |

At reduced tiers the vertex shader ranks local lights by their strongest
attenuated color channel at the particle center. It considers spot cones
that graze the particle and keeps all directional lights. The fragment shader
uses the selected lights for detailed scattering and adds the remaining
lights as diffuse fill. Six-way sprites retain the average of the six baked
responses for fill. Small particles below about 256 projected pixels of area
skip ranking to avoid paying more per vertex than they save per fragment.

Lower tiers can soften highlights or change how narrowly focused spotlights
illuminate a moving volume. Light rankings can switch as the particle moves.
Use Critical for hero layers with strong directional detail. At low light
counts, ranking may cost more than it saves. Measure the actual scene.

## Inspect a live preview

Run the following Lua in the editor with **Ashen Dawn** open.

```lua
kaiju.vfx.current()
kaiju.vfx.preview{time=2, playing=false, qualityPercent=50}
```

On the next call, read `kaiju.vfx.current().layerLightingPercent["Valley fog"]`.
The map lists lit layers only. In Go, `playback.LayerLightingPercent(i)`
returns zero for unlit layers, overdraw, invalid layers and expired leases.
Both values include priority and exclude camera-specific coverage. The
separate `LayerQualityPercent(i)` reports density.

## Reproduce the checks

From the repository root in PowerShell, build once and run both tests.

```powershell
Set-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
$env:KAIJU_VULKAN_VALIDATION = "0"
.\kaijuengine.com.exe -integrationtest=vfx-lighting
.\kaijuengine.com.exe -integrationtest=vfx-lighting-alloc
```

The first test freezes one surface and one smoke volume under 12 local
lights and keeps particle count, camera and resolution constant. Each run
warms 24 frames, measures 90 GPU timestamps per tier and compares a captured
frame against full quality. It also repeats the 50% check on GPU simulation
using that backend's full-quality smoke pattern as its reference. The table
gives the median of three run medians on an RTX 4080 SUPER at 1280×720 for
the CPU-simulated probes. Only the GPU transparent pass is timed. Error is
the sum of absolute RGB differences divided by the reference RGB sum for each
half of the image.

| Tier | GPU time | Surface error | Volume error |
| ---: | ---: | ---: | ---: |
| 100% | 105.28 µs | 0% | 0% |
| 75% | 81.60 µs | 6.4% | 2.9% |
| 50% | 70.88 µs | 7.6% | 3.3% |
| 25% | 68.61 µs | 8.3% | 2.9% |
| Critical at 25% | 104.32 µs | 0% | 0% |

The second test runs **Ashen Dawn** with temporal AA, motion vectors,
coverage sampling and an intentionally unreachable GPU frame target.
On this device it reached the 25% lighting tier during warmup and recorded
zero Go heap allocations and zero garbage collections over 300 measured frames.
