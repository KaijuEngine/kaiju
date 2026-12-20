---
title: Materials and Reflections | Kaiju Engine Editor
description: Light surfaces with the procedural sky or an HDR panorama, place local reflection probes and reduce sparkling highlights.
---

# Materials and reflections

Open **Lighting → Materials** to choose what the environment contributes
to surfaces across a profile. To edit the roughness, color or shader of
an individual surface, use [Material Studio](../material_studio.md).

## Check the surface under the sky

Frame a glossy object beside a matte one. Check **Enabled** and leave
**World HDR** empty to use the procedural sky. Watch the highlights on the
glossy surface and the diffuse light on the matte one as you adjust the
following controls.

| Control | What to look for |
| --- | --- |
| Intensity | Scales both diffuse light and reflections, including local probes. Start at 1. |
| Normal filter | Raise it toward 1 if highlights sparkle as you move past a detailed normal map. It increases roughness where normals change sharply. |
| Leaf scattering | Look toward the sun through foliage. Raise it toward 1 to brighten backlit leaves. |

If you started with **Profile → Fast**, check **Enabled** before judging
the result. Fast turns these features off.

## Import a world panorama

1. Place a linear Radiance RGBE latitude-longitude panorama in the project's
   `Content/` folder. Use a project-relative path such as `Content/Sky.hdr`.
2. Enter the path under **World HDR** and click **Import**. Look for
   **World HDR · baked**.
3. Adjust **Rotation** in degrees to line up a bright part of the panorama
   with the scene. The panorama lights surfaces while the visible sky stays
   procedural. To change that sky, use [Air & fog](air_and_fog.md).
4. Click **Save** in Lighting. The game reads the filtered panorama from
   the profile. Reimport and save after changing the source image.

**Clear** restores lighting from the procedural sky and leaves the source
file untouched. If the importer rejects the image, check its Radiance
header for `FORMAT=32-bit_rle_rgbe` and `-Y height +X width`. The maximum
size is 16,384 × 8,192 pixels.

## Give a room its own reflections

If a metal object inside a room reflects the outdoor sky, use a local probe
with a panorama of the interior. Choose **Current stage only** to keep the
placement specific to this stage.

1. Move the camera to the center of the room. Under **Local reflection
   probes**, select **Probe 1** or **Probe 2** and click **Place at camera**.
   A new probe starts with an 8 m radius.
2. Enter a path such as `Content/Interior.hdr` under **Probe HDR** and click
   **Import**. Each probe has its own map, rotation and intensity. The probe
   intensity multiplies the world intensity.
3. Adjust **Center XYZ** and **Radius** so that the room's surfaces fall
   inside the sphere. The influence fades across the outer half of the
   radius. Check the doorway from both sides and save the result.

The surface's position determines the reflection. Moving the camera into
the sphere alone won't switch every surface to the local map. Set the radius
to 0 to disable the probe or use **Clear** under **Probe HDR** to remove its
map. Probes use the imported image. For reflections of moving scene geometry,
see [Rays](rays.md#reflections-and-indirect-light).
