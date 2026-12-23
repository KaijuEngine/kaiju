---
title: Camera Grading and Full-Screen Effects | Kaiju Engine Editor
description: Adjust exposure and tone mapping, import a color grade and order built-in filters or Material Studio Camera Effects.
---

# Camera and effects

**Lighting → Camera** controls the image after the scene has been lit.
Choose a [profile](profiles.md) and check **Enabled**. With the camera disabled,
the linear scene still uses ACES when the sky, atmosphere or reflections
keep that rendering path active. To compare just the
full-screen effects while keeping the grade, use **Bypass all passes**.

## Set exposure and tone mapping

1. Frame a bright window and a darker wall. Turn off **Auto exposure** and
   start with **Exposure** at 1. A value of 2 doubles scene brightness before
   tone mapping and 0.5 halves it.
2. Choose a **Tone map**. **ACES** adds film-like contrast, **Reinhard**
   compresses each color channel, **Neutral** preserves midtones and rolls
   off highlights, and **None** skips the tone curve.
3. If the camera travels between bright and dark areas, enable **Auto
   exposure** and move through the doorway. **Exposure** still multiplies
   the result as the camera adapts.
4. Raise **Bloom** for glow around highlights. Raise **Bloom threshold**
   if the wall starts glowing too. **Vignette** darkens the corners,
   from 0 for no change to 1 for the strongest effect.

## Preserve sprite colors

For an existing scene, leave **Enabled** checked and choose **Tone map → None**.
This applies to the whole camera image. The renderer still converts linear
colors to sRGB. Each channel clips at its maximum value, so very bright
3D surfaces can lose detail.

For a new scene, [Profile → 2D](profiles.md#choose-a-starting-point) sets
neutral camera controls and disables fog and other lighting effects.
It replaces the entire selected profile.

To check a texture, use a white tint on an unlit sprite and compare an
opaque area at native resolution. Set sky and camera exposure, saturation
and contrast to 1. Disable auto exposure, bloom, vignette, grading tables,
local effects and camera passes. Transparent edges blend with the scene
and filtered samples can mix neighboring pixels.

## Grade the image

**Tint RGB** multiplies linear light before tone mapping. Start at
**1, 1, 1** for a neutral tint. **Contrast** and **Saturation** act after
tone mapping. Both start at 1. Set saturation to 0 for grayscale.

To use a color lookup table (LUT), put a 3D `.cube` file in `Content/`.
Enter its path, such as `Content/Warm.cube`, under **3D grading LUT** and
click **Import**. Compare **LUT strength** at 0 and 1, then choose a blend.
The importer accepts 2 to 128 entries per axis with red changing fastest
and resamples them to a 6 × 6 × 6 grid. Check smooth gradients in the sky.
Reimport after changing the file. **Clear** removes the baked grade from
the profile and leaves the file intact.

### Change the grade inside a room

Choose **Current stage only**. Under **Local camera grades**, select
**Grade 1** or **Grade 2** and click **Place at camera**. An unused slot
starts with an 8 m radius and copies the global **Exposure**, **Saturation**
and **Tint RGB**. Change one of these local values to see a difference.

Adjust **Center XYZ** and **Radius**, then move the camera through the
boundary. The whole image blends toward the local values as the camera
approaches the center. Overlapping grades apply in slot order. Set the
radius to 0 to disable a slot.

## Full-screen camera passes

The stack runs from top to bottom after grading and before the HUD and
editor overlays. Each pass receives the previous pass's image, including
the sky and transparent surfaces. A profile holds up to eight passes.

1. Select **Pixelate** and click **Add**. Adding a pass appends it, enables
   camera processing and clears **Bypass all passes**.
2. Add **Film grain**. Select its numbered row and set **Frames/s** to 0
   to freeze the pattern. You should see fine grain over large blocks.
3. Click **Up** to put grain before pixelation. The grain now takes on the
   block size. Use **Down** to reverse the change.
4. Clear a row's checkbox to skip just that effect. **Reset** restores
   the selected pass's parameters. **Remove** deletes the pass. Check the
   camera pass time in the footer and **Save** the stack you want to keep.

![Camera with Pixelate first and Film grain second. Frames/s is zero, so the grain pattern stays fixed.](../../img/lighting-camera.png)

| Effect | Controls |
| --- | --- |
| Lens distortion | Negative **Bend** bows lines outward. Positive bends them inward. **Zoom** crops around the center. |
| Film grain | **Strength**, **Size**, **Frames/s** and **Seed** control the monochrome pattern. |
| Pixelate | **Block** sets the square size in pixels. |
| Soft blur | **Radius** sets the spread in pixels. **Mix** blends the blur with its input. |
| Sharpen | **Strength** increases edge contrast. |
| Chromatic aberration | **Offset** separates red and blue toward the corners. Change its sign to reverse the shift. |
| Camera Effect | **Mix** blends a saved Material Studio graph with its input, from 0 for the input to 1 for the graph. |

### Use a saved graph

Select **Camera Effect**, click **Add** and choose a saved
[Camera Effect material](../material_studio.md#camera-effects). To edit it,
select the pass and click **Edit graph in Material Studio**. Saving the
graph updates every use of that asset. **Back to Camera** returns to this
pass, where you can adjust its own **Mix**. Save Lighting separately to
keep the stack and its settings.

If an effect disappears in Stage, choose
[Viewport Display → Production](../settings.md#viewport-display) or enable
both **Camera effects** and **Camera passes** under **Environment**. If it
also disappears in Lighting, check **Enabled**, **Bypass all passes**, the
row checkbox and the graph's **Mix**. For **Missing Camera Effect**, check
that the referenced material still exists in the project.
