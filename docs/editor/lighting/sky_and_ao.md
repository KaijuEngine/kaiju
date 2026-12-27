---
title: Skylight and Ambient Occlusion | Kaiju Engine Editor
description: Balance indoor and outdoor light, inspect sky visibility and bake a fixed area in the Lighting workspace.
---

# Sky & AO

Open **Lighting → Sky & AO** to adjust how much ambient light reaches
surfaces under roofs, trees and other cover. Ambient occlusion (AO) darkens
areas where nearby geometry blocks light. For a shadow that moves when you
turn the sun, use [Shadows](shadows.md).

## Inspect the cover

Set **Visibility** to **Dynamic**, frame an area with a roof and some open
ground, then use **Show** to inspect the result.

| Show | What to look for |
| --- | --- |
| Sky visibility | White means open sky. Black means complete cover. A bright patch inside a room can indicate a gap or a grid too coarse to pick up the roof. |
| Bent normals | RGB encodes the direction of the open sky. Watch the color change as you move from a doorway into a room. |
| Occlusion | White marks strong blocking from material AO or sky occlusion, before screen detail. |
| Shaded | Shows the lit scene. Return here before saving because the profile stores the diagnostic view. |

![Sky visibility shows the roof in white, the covered steps in gray and the interior in black.](../../img/lighting-visibility.png)

Read the values on the surfaces. In this view the roof has full access
to the sky, the steps have partial cover and the room is almost enclosed.
The black background above the roof is outside the geometry.

## Balance a room against the outdoors

1. Set **Occlusion strength** to 1 to see the full effect of the indoor
   and outdoor controls. At 0, sky cover has no effect on ambient light.
2. Start with **Outdoor gain** at 1. Raise **Indoor fill** to recover detail
   under overhead cover. Reduce **Occlusion strength** to soften the difference
   between the two areas.
3. Use **Intensity** for overall skylight brightness and **Red**, **Green**
   and **Blue** for its linear color. To change the visible sky, open
   [Air & fog](air_and_fog.md).
4. Adjust **Transmission** for masked or transparent surfaces. At 0 they
   block skylight, and at 1 they let it through. Check foliage from below.

Use **Screen range** for the distance in meters over which visible surfaces
can add fine detail. **Screen strength** controls the extra darkening.
A strength of 0 removes that darkening. A range of 0 skips the whole
screen-space pass, including its bounce light. Use the
[GI tab](../../engine/lighting.md#global-illumination) to control traced
diffuse bounce separately.

## Choose how the grids update

| Visibility | When to use it |
| --- | --- |
| Dynamic | Doors, platforms or other moving objects change the cover. **Update interval** sets the frames between movement checks. The grids still follow the camera. |
| Static | The camera travels through fixed scenery. The grids refresh when they recenter or are invalidated. |
| Baked | The playable area fits inside a fixed pair of saved grids. Moving objects leave the bake unchanged. |
| Off | Skip the world visibility grids. |

**Distance** is the width of the inner grid. The outer grid is four times
as wide. With Balanced, 32 probes per axis span 24 m inside and 96 m outside.
That puts samples 0.75 m apart near the camera and 3 m apart farther away.
If thin cover disappears, reduce **Distance** or increase **Resolution**.
Doubling the resolution produces eight times as many probes. Check the
memory estimate below **Resolution** and the updated probe count in the footer.

## Bake a fixed area

1. Save the stage. Select the platform, check **Current stage only** and
   position the camera near the center of the playable area. The camera's
   position sets the bake center, regardless of where it is looking.
2. Set **Resolution**, **Distance** and **Transmission**. Under **Static
   visibility**, click **Bake here**. Kaiju samples the stage meshes and
   selects **Baked** for this stage and platform.
3. Inspect **Sky visibility** at the edges of the playable area. Visibility
   fades to open sky at the outer boundary. If the area is too large,
   switch to **Static** or **Dynamic**.
4. Return **Show** to **Shaded** and click **Save** in Lighting.

Rebake after moving or changing the geometry, or after changing transmission,
distance or resolution. Changing color or intensity leaves the bake valid.
If you see **Bake needed for this stage and grid**, bake again or choose a
live mode before saving. **Clear bake** removes the selected bake and
switches a baked profile to **Dynamic**. Save to keep the change.
