---
title: Hardware Ray Tracing | Kaiju Engine Editor
description: Preview ray-traced shadows, ambient occlusion, reflections and indirect light, then check device support and timings.
---

# Rays

Use **Lighting → Rays** to add traced shadows, ambient occlusion and
reflections to the main view. For diffuse bounce, follow **Global
illumination settings** to the [GI tab](../../engine/lighting.md#global-illumination).
Start with a scene that looks good using ordinary raster lighting. Devices
without ray queries keep raster lighting for shadows, AO and reflections.
Some Vulkan devices can still run GI in software.

## Choose a starting quality

Choose the [platform and stage](profiles.md), check **Enabled** and select
**Base quality**. The table shows starting values. On a configured profile,
changing base quality preserves GI settings, including the shared view
range, tracing path, indirect sample count, denoising and history. Check
**Animated meshes** and **Foliage** after switching presets.

Toggle **Enabled** to compare against raster lighting while keeping your
adjustments. This master switch affects GI too. **Save and relaunch the
game** so it can request hardware support at startup.

| Base quality | View range | Shadow reach | Shadow samples | Local lights | Animated meshes and foliage |
| --- | ---: | ---: | ---: | --- | --- |
| Low | 16 m | 6 m | 1 | Off | Off |
| Medium | 24 m | 10 m | 2 | Up to 4 | On |
| High | 48 m | 20 m | 4 | Up to 8 | On |
| Advanced | 24 m | 10 m | 2 | Up to 4 | On |

Choose **High** for longer shadows and more samples. **Advanced** adds
reflections to Medium. Set the diffuse bounce quality separately in **GI**.

![The Windows profile with Advanced selected. The footer reports a ray pipeline running with 36 instances and 17 materials.](../../img/lighting-rays.png)

## Set the range

**View range** measures from the camera to the surface receiving the effect.
Effects fade across the last 10% of this distance. Each **reach** measures
from that surface to the geometry a ray can hit. If a nearby floor misses a
tall tree's shadow, try increasing **Shadow reach**. If the shadow fades as
you back away, try increasing **View range**.

## Soft shadows and occlusion

- **Directional lights** traces toward the first shadow-casting directional
  light. Increase **Sun radius** in radians for softer edges. Directional
  shadows take priority over the shorter **Contact shadows** rays. Use
  **Contact reach** to limit those rays to nearby blockers.
- **Local lights** traces shadows from eligible point and spot lights with
  **Casts Shadows** enabled. **Max lights** limits how many use rays.
  The last 10% of the ray range fades to [raster shadows](shadows.md#point-and-spot-lights).
  Other local lights and materials without ray support use those maps too.
  Increase **Light radius** in meters for softer edges.
- **Ambient occlusion** darkens nearby creases. **AO radius** sets the search
  distance and **AO strength** sets the darkening. Clear the checkbox to
  disable it.

Set a light radius to 0 for sharp shadows. For noisy soft edges, try
**Denoise** before increasing **Samples** from 1 toward 8. Enable
**Animated meshes** for changing geometry and **Foliage** for alpha-masked
leaves with gaps.

## Reflections and indirect light

Use a glossy PBR surface and move a reflected object just outside the
camera frame. **Reflections** can still pick it up within **Reach**.
Lower **Max roughness** to limit tracing to glossier surfaces. If a nearby
reflection looks too bright alongside a [local probe](materials.md), lower
**Strength**.

Open **GI**, check **Enable GI** and look for color spilling from a bright
wall onto a nearby floor. **GI reach** limits the distance of each bounce.
Low traces one segment and the other qualities trace up to two. Both
strength controls accept values greater than 0 and at most 4. Use the
checkboxes to turn effects off.

Start with **Samples (1–4)** at 1. Reflections and Custom GI share this
count. Soft shadows have their own sample control. Running reflections
alongside GI forces the indirect pass to trace at every raster pixel.
Return to **GI → Show → Shaded** to measure the combined cost. **GI only**
hides traced reflections and can use a coarser grid.

## Check the preview

Move the camera and watch how quickly the image settles. With **Denoise**
on, raising **History** toward 0.98 smooths noise over more frames. Reduce
it if moving shadows leave trails. Zero uses only the current frame.

Check the strip below the viewport before comparing timings.

| Footer | What to check |
| --- | --- |
| Ray queries unavailable | The device is using raster lighting. Selecting another platform cannot add support to the preview GPU. |
| Software GI idle | Check **GI → Enable GI** and visible opaque geometry. This device can trace diffuse light in software. |
| No ray tracing pass in the latest view | Check **Enabled**, at least one active effect and nearby visible geometry. |
| Instance counts or a backend name | The pass ran. With GPU timestamps available, compare geometry build, direct effects and indirect lighting times as you enable each feature. |

See [ray tracing and GI](../../engine/ray_tracing.md#check-the-result)
for game diagnostics, supported geometry and material limits.
