---
title: Atmosphere, Time of Day and Fog | Kaiju Engine Editor
description: Set a fixed hour or a moving sun, shape ground mist and place local fog and light shafts.
---

# Air & fog

Check **Enabled** in **Lighting → Air & fog** to let the atmosphere color
the sky and sunlight. Clearing it turns off atmospheric fog, shafts and the
sun clock, and restores the Stage light's color and intensity.

## Set the time of day

1. In [Shadows](shadows.md#set-the-sun-direction), choose the **Azimuth**
   and **Elevation** you want at noon.
2. In **Air & fog**, check **Animate sun**. Set **Day length** to 0 to hold
   a specific time while you tune the scene.
3. Change **Hour** from 12 to 17 to compare noon with late afternoon.
   The clock runs from 0 to 24, with midnight at either end.
4. For a moving sun, enter the number of real seconds in a full day.
   Try 120 for a two-minute cycle. Watch the shadow edges and GPU time as
   the light moves.

For a fixed Stage light, clear both **Animate sun** and
**Shadows → Override stage sun**.

## Shape the sky

Increase **Air density** for a bluer sky and warmer light near the horizon.
Increase **Aerosol haze** for a brighter halo around the sun and more
distant haze. **Sky strength** scales both the atmospheric sky and the
sunlight it supplies. If only shaded surfaces need more light, adjust
[Sky & AO](sky_and_ao.md) instead.

## Make low ground mist

Frame a view with a foreground object, distant scenery and something tall
enough to rise above the fog. Under **Height fog and light shafts**, try
these starting values.

| Control | Starting point | How to adjust it |
| --- | --- | --- |
| Base height | Ground level in world Y | Fog stays at full density below this height and thins above it. |
| Density | 0.002 per meter | Raise it until distant objects begin to fade. |
| Height falloff | 0.03 per meter | Increase it to keep the mist low. Zero gives uniform density. |
| Start | 5 m | Increase it to keep the foreground clear of height fog. |
| Color RGB | 0.34, 0.43, 0.54 | Adjust the linear tint of light scattered by the fog. |

For light shafts, use a shadow-casting directional light and frame sunlight
passing through a gap. Try **Shaft strength** at 0.5 and **Steps** at 8.
Choose 4 to 64 steps for a balance between smoothness and GPU time.
Setting either control to 0 disables shafts.

## Place a patch of fog

Use local fog to fill a hollow or a doorway without covering the entire
stage. Choose **Current stage only** if the location belongs to this stage.

1. Move the camera into the hollow. Under **Local fog**, select one of
   four **Fog** slots and click **Place at camera**. An unused slot starts
   with an 8 m radius and density of 0.06 per meter.
2. Move back to inspect the patch. Adjust **Center XYZ** in world coordinates
   and **Radius** in meters. **Density** is strongest at the center and
   falls to zero at the edge. Set **Color RGB** for this sphere.
3. Check the view from inside the patch as well. Local fog can appear
   inside the clear band set by **Start**. Click **Save** in Lighting.

Set the radius to 0 to disable a slot. **Place at camera** on an active
slot moves the existing patch.
