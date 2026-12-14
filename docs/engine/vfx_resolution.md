---
title: VFX resolution and depth-aware upsampling | Kaiju Engine
---

# VFX resolution and depth-aware upsampling

Try **half** in the [VFX workspace](../editor/vfx.md) when several layers of smoke
fill the view. Scrub to a frame where a plume crosses a foreground object and
compare the silhouette against **full**. The live editor also accepts
`kaiju.vfx.preview{time=1.2, playing=false, resolution="half", overdraw=false}`.

Set the resolution when reserving a pool in Go. This leaves the authored
population, simulation and lifetimes intact.

```go
pool, err := effects.ReserveBudgeted(host, plan, 8, effects.Budget{
    Resolution: effects.VFXAdaptive,
})
```

| Go setting | Preview | Shading grid for a 1920 × 1080 view |
|---|---|---|
| `effects.VFXFull` (default) | full | 1920 × 1080 in ordinary transparency |
| `effects.VFXHalf` | half | 960 × 540 |
| `effects.VFXQuarter` | quarter | 480 × 270 |
| `effects.VFXAdaptive` | adaptive | Full below one screen of estimated area, half from one to under eight screens, quarter from eight screens |

Only weighted `smoke`, `glow`, `flame` and `sprite` layers participate. Sharp
streaks, geometry, additive particles and distortion retain full detail.
The overdraw diagnostic uses full resolution. If the opaque pass cannot
supply sampleable single-sample depth, the renderer uses ordinary transparency.

## Choosing a budget

Adaptive mode counts overlapping area. Ten billboards each covering 20%
of the screen represent two screens of work. Per view, the renderer samples
up to 64 visible sprites per adaptive draw group. For device-generated
particles, it estimates size and distance from the baked curve and emitter
history without GPU readback. Estimates can be less accurate for rapidly
moving particles or heavily culled GPU groups.

All visible reduced groups share one pass per view. The finest requested
grid wins, including the adaptive choice. A full-resolution pool stays in
the ordinary transparency pass. Reduced particles composite over the opaque
scene first, so ordinary translucent surfaces can appear in front of them
regardless of depth. Keep layers that must blend together in the same pass.
Reduced layers do not write motion vectors.

The first subpass limits the viewport and scissor to the requested grid,
rounding each dimension up. Each fragment tests the corresponding scene
depth before shading. The second subpass reconstructs the full image from
four neighboring samples, weighting premultiplied color and opacity by
spatial distance and depth agreement. It rejects taps across depth breaks
and skips pixels without a matching neighbor. Very thin details can vanish
at quarter resolution.

The framebuffer reserves full-size accumulation and revealage attachments
so the grid can change each frame without recreating GPU resources. The
fullscreen resolve has a fixed cost. Use the default for sparse effects
and profile dense layers on the target device.

## Reproduce the measurement

From the repository root in PowerShell, build the integration executable,
check the foreground silhouette with validation enabled, then benchmark
with validation disabled.

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Pop-Location
$env:KAIJU_VULKAN_VALIDATION = "1"
.\kaijuengine.com.exe -integrationtest=vfx-reduced
$env:KAIJU_VULKAN_VALIDATION = "0"
$env:KAIJU_GPU_STATS = "1"
$env:KAIJU_VFX_SMOKE = "1"
$env:KAIJU_VFX_COUNT = "131072"
foreach ($mode in "full", "half", "quarter", "adaptive") {
    $env:KAIJU_VFX_RESOLUTION = $mode
    .\kaijuengine.com.exe -integrationtest=vfx-million
}
```

On a GeForce RTX 4080 SUPER at 1280 × 720, the 131,072-particle smoke
field ran for 120 warmup frames and 240 measured frames per mode. Times
cover the transparency pass including its resolve. Fragment counts cover
particle draws alone. Every mode recorded 1,048,576 vertex invocations
per frame and zero Go heap allocations or garbage collections during
measurement.

| Mode | Median GPU time | p95 | Particle fragments per frame |
|---|---:|---:|---:|
| Full | 1.728 ms | 1.962 ms | 72.00 million |
| Half | 0.757 ms | 0.766 ms | 18.00 million |
| Quarter | 0.488 ms | 0.491 ms | 4.50 million |
| Adaptive | 0.488 ms | 0.491 ms | 4.50 million |

Quarter resolution cut this scene's median pass time by 72%. Results vary
with screen coverage, material cost and hardware. The separate silhouette
test compares a red glow behind a black foreground quad against the full
resolution image. No pixel with a reference red value below 2 exceeded
16 in the reconstructed images on this device, on a scale of 0 to 255.
