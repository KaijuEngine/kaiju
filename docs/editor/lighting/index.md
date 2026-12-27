---
title: Lighting Workspace | Kaiju Engine Editor
description: Preview a saved stage, light a scene and choose which stages and platforms use the result.
---

# Lighting workspace

Use **Stage** to place lights and edit their properties. Open **Lighting**
to control how the scene looks under those lights, from the shadows on the
ground to the final image on screen. The two workspaces share a camera, so
you can frame a shot in Stage and keep it while you adjust the lighting.

If the tab is hidden, enable **Lighting** in
[Settings → Workspaces](../settings.md#workspaces).

![Lighting opens on Sky & AO. The platform and stage controls sit above the tabs, beside a live view of a shaded doorway.](../../img/lighting-workspace.png)

## Light a doorway

Choose a view with a sunlit surface, an overhang and a darker interior.
Keeping all three in view makes it easier to tell whether a change affects
direct sunlight, ambient light or the whole image.

1. In [Stage](../stage.md), use a surface with a physically based (PBR)
   material. Select a directional light or add one with **Create → Light**.
   Set its **Type** to directional, check **Casts Shadows** and save the stage.
2. Open **Lighting**. Choose **All platforms** and check **Current stage only**
   to try a look for this stage. Check [profile priority](profiles.md#which-profile-wins)
   if you already have platform overrides.
3. Open **Shadows** and check **Enabled**. For a fixed sun, turn off
   **Animate sun** in **Air & fog**, then check **Override stage sun** in
   **Shadows**. Try an elevation of 30° and turn **Azimuth** until the
   doorway casts a shadow across the floor.
4. In **Sky & AO**, choose **Dynamic** and set **Show** to **Sky visibility**.
   Look for lighter ground outside and darker ground under the roof. Switch
   back to **Shaded**. Raise **Indoor fill** if the room is too dark.
5. In **Camera**, check **Enabled** and turn off **Auto exposure** for a
   repeatable comparison. Adjust **Exposure** if both areas need to get
   brighter or darker.
6. Check that the **Show** menus read **Shaded**. Click **Save** in
   Lighting and look for **Saved game lighting**. Saving a stage and saving
   lighting are separate actions.

## Find a control

| What you want to change | Lighting tab |
| --- | --- |
| Which stages and platforms share a look | [Profile](profiles.md) |
| Shading under cover, ambient occlusion and baked sky visibility | [Sky & AO](sky_and_ao.md) |
| Sun angle, shadow sharpness and draw distance | [Shadows](shadows.md) |
| Sky color, time of day, mist and light shafts | [Air & fog](air_and_fog.md) |
| Environment reflections, local probes and surface highlights | [Materials](materials.md) |
| Exposure, color grading and full-screen effects | [Camera](camera.md) |
| Light bouncing between surfaces, GI quality and texture filtering | [GI](../../engine/lighting.md#global-illumination) |
| Ray-traced shadows, ambient occlusion and reflections | [Rays](rays.md) |

To see the effect of bounced light in the doorway, open **GI** and check
**Enable GI**. Keep the camera still. Compare **Show → Shaded** with
**GI off**, then choose **GI only** to see how much light reaches the
shaded floor. Changing **Show** is temporary. Switch back to **Shaded**
to judge the combined lighting before saving.

## Compare the preview with Stage

Lighting opens on **Sky & AO**. The controls on the left update the viewport
as you edit. Hover over a row for help. Check the message below **Save** for
invalid values or unsaved changes. Use **Grid & helpers** to hide distracting
guides while you judge the image.

Lighting shows the authored environment. Returning to Stage restores the
current machine's lighting profile and your Stage display preferences.
For a closer comparison, open [Viewport Display](../settings.md#viewport-display)
in Stage and choose **Production**. The default **Editing** view skips the
full-screen camera passes to keep picking aligned.

Compare the same view before and after an edit. When the device provides
GPU timestamps, **Camera** and **Rays** report timings below the viewport.
The **GI** tab shows the indirect lighting time and the whole GPU frame
against your target budget. For repeatable measurements in a game, see
[Lighting diagnostics](../../engine/lighting.md#lighting-diagnostics).
