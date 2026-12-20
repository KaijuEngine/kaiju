---
title: Hardware Ray Tracing | Kaiju Engine Editor
description: Preview ray-traced shadows, ambient occlusion, reflections and indirect light, then check device support and timings.
---

# Rays

Use **Lighting → Rays** to add hardware ray tracing to the main view.
Start with a scene that looks good using ordinary raster lighting.
Devices without ray query support keep that lighting.

## Choose a starting quality

Choose the [platform and stage](profiles.md), check **Enabled** and select
**Base quality**. Changing quality replaces the ray settings below it.
To compare with raster lighting while keeping your adjustments, toggle
**Enabled**. **Save and relaunch the game** so it can request hardware
support at startup.

| Base quality | View range | Shadow reach | Shadow samples | Local lights | Animated meshes and foliage |
| --- | ---: | ---: | ---: | --- | --- |
| Low | 16 m | 6 m | 1 | Off | Off |
| Medium | 24 m | 10 m | 2 | Up to 4 | On |
| High | 48 m | 20 m | 4 | Up to 8 | On |
| Advanced | 24 m | 10 m | 2 | Up to 4 | On |

Choose **High** for longer shadows and more samples. **Advanced** starts
with Medium and enables reflections and one bounce of diffuse light.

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
- **Local lights** covers point and spot lights with **Casts Shadows** and
  no raster shadow map. The first eligible lights take priority up to
  **Max lights**. Increase **Light radius** in meters for softer edges.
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

**Global illumination** adds one diffuse bounce. Look for color spilling
from a bright wall onto a nearby floor. **GI reach** limits the distance
of the bounce. Both strength controls accept values above 0 through 4.
Use the checkboxes to turn effects off.

Start with **Samples (1–4)** at 1. Each enabled indirect effect uses this
many rays per pixel, separately from the soft shadow samples.

## Check the preview

Move the camera and watch how quickly the image settles. With **Denoise**
on, raising **History** toward 0.98 smooths noise over more frames. Reduce
it if moving shadows leave trails. Zero uses only the current frame.

Check the strip below the viewport before comparing timings.

| Footer | What to check |
| --- | --- |
| Ray queries unavailable | The device is using raster lighting. Selecting another platform cannot add support to the preview GPU. |
| No ray tracing pass in the latest view | Check **Enabled**, at least one active effect and nearby visible geometry. |
| Instance counts or a backend name | The pass ran. With GPU timestamps available, compare geometry build, direct effects and indirect lighting times as you enable each feature. |

See [hardware ray tracing](../../engine/ray_tracing.md#check-the-result)
for game diagnostics, supported geometry and material limits.
