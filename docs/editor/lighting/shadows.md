---
title: Directional Shadows and Sun | Kaiju Engine Editor
description: Set the sun direction, inspect shadow cascades and tune contact shadows, map coverage and caching.
---

# Shadows and sun

**Lighting → Shadows** controls the shadow maps for the first directional
light with **Casts Shadows** checked. In Stage, choose **Create → Light** if
you need one. Set its **Type** to directional, enable **Casts Shadows** and
save the stage. In Lighting, check **Shadows → Enabled** and look at a PBR
surface with an object above it.

## Point and spot lights

Choose **Create → Light** in Stage and set **Type** to point or spot.
Check **Casts Shadows**. These lights can cast shadows in a room without
a sun. The renderer reuses shadow maps when the light and blockers stay still.

**Range** and **Shadow priority** both start at 0 for Automatic. Enter a
positive range in world units to control where the light fades out.
Give a moving flashlight a positive priority to favor its shadow updates
or a decorative fixture a negative priority to let other lights go first.
Return either field to 0 to restore the default. Save the Stage to keep
these changes in Play.

See [upgrading an existing project](../../engine/lighting.md#upgrading-an-existing-project)
for changes to older scenes.

## Set the sun direction

For a fixed direction, turn off **Air & fog → Animate sun**. Check
**Override stage sun** to use the profile's angles while preserving the
light entity's rotation.

- **Azimuth** turns the sun around the vertical axis. At 0° the sun is on
  the negative Z side of the scene. At 90° it is on the positive X side.
- **Elevation** raises the sun above the horizon. Try 15° for long shadows
  and 75° for short ones. At 90° the light points straight down.

![A sun override at −125° azimuth and 30° elevation casts the ball's shadow to the right across the doorway.](../../img/lighting-sun.png)

Clear **Override stage sun** to follow the Stage light again. With
[Animate sun](air_and_fog.md#set-the-time-of-day) active, the clock takes
priority and these angles define noon.

## Fit the maps to the view

Each shadow map covers a distance range called a *cascade*. Splitting the
view lets nearby shadows use more texels per meter. Choose **Show → Cascades**
to see the ranges in green, blue and orange. Red marks the area beyond the
last map.

![Cascades view of the same doorway. The green foreground uses the closest map and the blue doorway uses the second map.](../../img/lighting-cascades.png)

| Depth budget | Coverage |
| --- | --- |
| 32 MiB | One map covers the full shadow distance. |
| 64 MiB | Two maps split at **Near range**. |
| 96 MiB | Three maps split the near region again for extra detail close to the camera. |

Set **Shadow distance** to the farthest point where shadows matter. The
camera's far plane limits coverage. With multiple maps, shorten **Near range**
to sharpen nearby edges. Keep it positive and below **Shadow distance**.
For example, Balanced in a typical perspective view has boundaries near
10 m, 44 m and 320 m.

Raise **Transition** if you see a seam while walking across a boundary.
A value of 0.1 blends the last 10% of a range into the next, and the final
range fades to unshadowed light. Zero gives a hard boundary.

## Restore small shadows

If a chair leg appears to float, try **Contact reach** at 0.35 m. Choose
**Show → Contact** and look for dark patches where the legs meet the floor.
This check uses visible geometry on opaque PBR surfaces, so a blocker can
disappear when it leaves the screen. Zero reach skips the check. Restore
**Shaded** before saving.

If distant silhouettes lose detail, raise **Shadow detail** to use finer
caster geometry. **Far cutoff** skips groups of streamed instances smaller
than the threshold in shadow texels on the last of multiple maps. Set it to
0 to retain even small groups.

## Reuse shadow work

Enable **Cache static depth** to reuse unchanged map regions. In a perspective
view with caching and at least two maps, try **Stable far map** to reduce
redraws when turning in place. Compare both turns and long camera moves.
Moving the sun can force redraws even when the camera stays still.

**Pages per frame** limits optional detail refreshes on the stable far map.
Zero removes the limit. Urgent updates can exceed it. Watch the updated,
cached and deferred page counts in the footer as you move.

The footer's depth figure is the largest map allocation the game may need
across [profiles](profiles.md) on that platform. Lowering the budget on one
stage may leave that figure unchanged.
