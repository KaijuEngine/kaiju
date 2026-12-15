# Visual authoring and exploration

Open **Materials**, start with **Toon Glass**, choose **Bottle**, and wait for **Live**. Set the sun at an angle so the shoulder catches the light. Choose **Explore** next to **Code**. The inspector can dock on either side. Drag the divider to resize it. Release an existing comparison or solo preview before entering Explore. Press **Escape** to leave the study and restore the camera, mesh, clock and lighting. Edits you accepted remain in the working copy. Undo reverses each gesture.

## Shape a potion bottle

1. In **Sculpt**, pick the highlight layer and its highlight coordinate. Drag the bright edge toward the shoulder. Widen the transition and set its final stop to pale turquoise. In **Paint**, drag on the shoulder to restrict the effect to a small patch. The [sculpting guide](material_sculpting.md) explains the brush and editable functions.
2. In **Inspect**, click a lit pixel. Compare the nearest fragment to the visible composite. Follow a path into **Graph** to edit the operation. See [Vulkan diagnostics](../engine/material_diagnostics.md) for exact function calls, negative values and the limits of contribution measurements.
3. Save the asset to create a shared gallery. Give the working version a name and choose **Fork working**. Change the tint, fork again and select either version for review. A branch records its source and base revisions. Selecting a parent determines the base for later merges.
4. In **Responses**, add the charge example. Scrub through the input or click **Loop**. Adjust the keys and choose **Restore** to return to the authored defaults. Follow [gameplay responses](../engine/material_responses.md) to bind the saved material to a component.
5. Use **Performance** to see where the optimized work comes from. In **Quality**, compare a candidate at an identical time and exposure. Publish to a separate asset, then approve it on the original and save. See [quality profiles](../engine/material_quality.md) for packaging.

## Review and combine studies

**Generate** starts from the selected branch or the working copy. Check the controls you want to vary and set the lower and upper bounds. Leave the list empty to use all eligible ranged controls. Protect a parameter or a whole layer with **Keep**. Studio records the seed and choices with the branch. Reuse the same source revision and seed to reproduce it.

**Compare** keeps the working version on the left. Rotate the pair together or click **Restore**. **Render branch comparisons** renders contact sheets on demand, with a difference image against the working copy. The RMS value is the root mean square difference of displayed RGB channels divided by 255, including the background. Keep camera, geometry, light and time identical. The **Audition** panel also provides fixed lighting studies and a shader clock independent of the game. Use [Character pose and directional shadows](material_studio.md#audition-a-character) to study a clip or follow a selected Stage character. Each sheet holds one pose across all its images.

**Merge selected changes** applies the checked declarations together. A conflict marks a declaration changed independently on both sides. Resolve it manually or choose a different subset. **Copy effect into working graph** duplicates one layer and its dependencies. **Blend numeric controls 50%** averages compatible controls. **Use branch** replaces the working version as an undoable edit. **Save copy** also starts a separate asset.

Commit the project's `database/material-galleries` directory to share branches with the team. Files are indexed by a hash of the material asset ID. Identical snapshots are stored once per material. The files stay out of release archives. The eight private MCP proposals in a session stay private until explicitly shared.

## Automate a study

Use `inspect` for the session, `help` for `material`, `execute` for Lua, and `capture` for the result. The [Enchanted Glass script](../examples/automation/material_exploration.lua) previews the bottle without writing a project file. Use a clean workspace or start from `material.current()` when the artist has unsaved work.

```powershell
.\kaijuengine.com.exe run docs/examples/automation/material_exploration.lua --project $project --target studio --out glass.png
```

For a private proposal, execute the following on a saved asset.

```lua
local m = kaiju.material
local s = m.open{path="Content/Glass.material"}
m.generate{revision=s.revision, seed=29, ranges={opacity={0.4,0.8}},
           protect={{kind="layer",id="layer.highlight"}}}
return m.variation{name="Crystal"}
```

Review it with `material.compare`. To share it, run a separate authorized command in the same session.

```lua
local m = kaiju.material
local g = m.gallery{path="Content/Glass.material"}
return m.share{variation="Crystal",galleryRevision=g.galleryRevision}
```

| Operation on `kaiju.material` | What changes |
| --- | --- |
| `gallery{branch="Crystal"}`, `probe`, `trace`, `sample`, `profile`, `gpu_profile`, `overdraw`, `quality` | Inspect a draft, a shot, or saved review data. |
| `response`, `paint`, `generate`, `transplant`, `checkout` | Edit the script's draft. Use `checkout{branch="Crystal",merge=true,paths={...}}` with reviewed paths, or `blend=0.5` for numeric controls. |
| `audition{input="charge",value=0.8}` | Sample a temporary view for `preview` and measurements. Clear it with `audition{}`. Saving retains the authored defaults. |
| `fork`, `share` | Write one gallery branch with save permission. Pass `revision` and `galleryRevision` to reject stale edits. |
| `bind` | Edit the stage. Save the stage separately. |
| `bake`, `optimize`, `budget`, `approve` | Change the draft. Publish a candidate before approving it on the original. |
| `publish`, `save` | Create a candidate asset bundle or persist a material with save permission. |

For headless comparisons, capture `{"target":"studio","columns":2,"shots":[{"mesh":"bottle","time":1},{"mesh":"bottle","time":1,"variation":"Crystal"}]}`. The metadata reports normalized RGBA RMS against the first cell. Attached captures use the active Studio viewport. See [automation](../engine/automation.md#author-materials-through-mcp) for authorization and revision handling.
