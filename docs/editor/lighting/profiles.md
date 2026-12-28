---
title: Lighting Profiles and Overrides | Kaiju Engine Editor
description: Choose the game default or a stage and platform override, compare presets and save or discard lighting edits.
---

# Profiles and overrides

A lighting profile holds the settings from every Lighting tab. The controls
above the tabs choose which profile you preview and edit. When you open
Lighting, the editor selects the profile in use for the current stage and
machine. **Check the scope before making your first edit.**

## Which profile wins?

Kaiju uses the first matching profile in this table. Choose **Windows**,
**Linux**, **macOS** or **Android** for a specific platform. Save the stage
before checking **Current stage only**.

| Priority | Platform | Current stage only | Applies to |
| --- | --- | --- | --- |
| 1 | One platform | Checked | This stage on that platform |
| 2 | All platforms | Checked | This stage across platforms |
| 3 | One platform | Clear | Stages on that platform |
| 4 | All platforms | Clear | Game default |

Selecting a scope previews the settings it would use. The first edit creates
a complete copy for that scope. Later edits to the game default leave
existing overrides unchanged.

For example, suppose Android uses **Fast** and the courtyard has a stage-wide
**Balanced** profile. The courtyard uses **Balanced** even on Android. To
reduce its shadow cost on Android alone, open the courtyard, select **Android**,
check **Current stage only** and lower **Shadows → Depth budget**. Other stages
and platforms keep their settings.

The platform selector previews settings on your editor's GPU. Measure
performance on the target device before choosing a budget.

## Choose a starting point

The **2D**, **Fast**, **Balanced** and **Ultra** buttons in **Profile** replace the entire selected
profile. This includes imported panoramas and grading tables, local volumes,
sun overrides, camera passes, ray settings, GI quality, texture filtering
and the preview frame budget. To change just one setting, edit it in its
own tab. For example, select **Ultra** under [GI quality](../../engine/lighting.md#global-illumination)
to make a reference image while keeping your shadow and camera settings.
Use **Undo** immediately if you replace a profile by mistake.

| Preset | Shadow distance | Depth budget | Sky grids | Other changes |
| --- | ---: | ---: | --- | --- |
| 2D | Off | 0 MiB | Off | Uses None with neutral camera settings and disables atmosphere, fog, reflections and ray tracing |
| Fast | 128 m | 64 MiB | Two at 16³ | Disables environment reflections and sets screen strength to zero |
| Balanced | 320 m | 96 MiB | Two at 32³ | Default profile with reflections and a thin layer of fog |
| Ultra | 1,024 m | 96 MiB | Two at 48³ | Adds contact shadows, light shafts, bloom and auto exposure |

Choose **2D** for an unlit sprite scene. The camera stays enabled so you
can add effects later. To preserve an existing profile's lighting, maps
and camera passes, change only [Camera → Tone map](camera.md#preserve-sprite-colors)
to **None**. Preview the result and use **Save** to keep it.

## Keep or discard changes

| Action | Result |
| --- | --- |
| **Save** | Writes all previewed profile changes and bakes to `database/lighting.json`, including edits in other scopes. |
| **Undo** and **Redo** | Step through Lighting edits across scopes in this workspace session. Save again to keep an undo. |
| **Profile → Reset** | Removes the selected override and its associated stage bake, revealing the next matching profile. At the game default, restores Balanced. |
| **Profile → Reload** | Asks before discarding unsaved edits across all scopes. Reloading clears Lighting history and reads the project file again. |

If you see **lighting changed, reload before saving**, another edit has
changed the project file. Record the values you want to keep, use **Reload**,
then reapply those changes and save. If a bake blocks saving, check the
[grid and transmission settings](sky_and_ao.md#bake-a-fixed-area).
