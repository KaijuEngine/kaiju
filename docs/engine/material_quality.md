# Material quality and baking

Open **Materials → Explore → Performance** to see the compiled graph alongside
[Studio's GPU measurements](../editor/material_studio.md). The static report
counts optimized operations by stage. Click an operation to jump to its authoring
node. Turn on **IR cost overlay** to display counts in both Graph and Layers.
Shared work is charged once to the first compiler origin. A zero can indicate a
shared value, a folded expression or unreachable work.

**Instance bytes** includes the model matrix and the host record for parameter
overrides. **Texture bytes** estimates RGBA8 residency including the complete
mip chain. Sampling traffic assumes one uncompressed read per nearest sample or
four per bilinear sample before caching. Vertex and fragment invocations occur
at different rates. Use the frame profiler to assess actual performance.
Compiled byte sizes are available for an unchanged, saved program.

## Compare an alternative

1. Open **Explore → Quality**. Pick Desktop, Handheld or Mobile. Adjust the
   material's operation, sample, texture memory and instance limits. Save
   changes to the master before generating the final alternative.
2. Choose **Find cheaper alternative** or select a recipe and choose
   **Generate and compare**. The master stays
   on the left. Inspect the candidate on the right. Adjust resolution or
   the recipe to generate another option.
3. Choose a new path under `Content/` and click **Publish as new asset**.
   Publication creates an editable material and the necessary PNGs. A path
   conflict aborts publication without replacing existing files.
4. On the master, choose **Approve published material**, select the candidate
   for the requested profile and save the master.
5. Under **Settings → General → Material quality**, enter `Desktop`,
   `Handheld` or `Mobile` for release packaging. Leave the field blank to
   ship the authored versions. Materials without an approval for the chosen
   profile use their authored programs.

| Recipe | Inputs |
| --- | --- |
| `uv` | Choose a scalar, color, Vec3 or Vec4 root graph wire. Supply the IDs of static parameters whose current values should be frozen. |
| `lut` | Choose an output wire and an upstream scalar axis. Values from 0 through 1 index a one-dimensional lookup table. The axis itself can depend on view or lighting. |
| `pack` | Enter two to four scalar channel node IDs in RGBA order. Source samples must use the same UV wire, resolution and filter. |
| `resize` | Pick a raw data texture and reduce one or both dimensions. Channels are averaged independently. |
| `optional` | Choose an enabled layer to omit. Its control slots remain available in the instance layout. |

The automatic search tries up to eight independent edits. It considers two
groups of matching raw channels, half resolution for the two largest eligible
data textures and up to four enabled layers from the top of the stack. It
skips painted textures, masked layers and sculpted lighting. Solo mode prevents
layer removal. Automatic texture edits use Studio's straight-alpha data
textures with up to 2048 pixels per side and at most one megapixel for packing.
Locks and gameplay bindings still apply. Freezing inputs requires an explicit
recipe.

The search prioritizes reducing profile overruns, then fractional savings in
operations, samples and memory. It rejects increases in these costs, sampler
count, sampling traffic or instance size. Review the chosen recipe and the
visual difference before publishing. A cheaper candidate may still exceed a
budget. If no compatible improvement is found, the draft stays unchanged.

A bake evaluates a selected root wire including any functions it calls. The
portable compiler generates a compute shader for Vulkan. The output must fit
linear RGBA8. Explicitly freeze numeric inputs that may be treated as constants.
Time, geometry, light, implicit derivatives, scene reads and texture reads
inside a procedural bake are rejected. Gameplay-driven inputs must stay live.
Texture packing and reduction use the independent PNG data channels directly,
including RGB where alpha is zero. Editable paint masks keep their original
stroke resolution.

The candidate stores the original graph, recipe and dependency revisions.
Open the candidate to **Restore editable source** or **Regenerate from recipe**.
Review and approve a fresh publication after source or texture changes. The
packer checks the selected material's instance and gameplay interface, resolves
the selected textures, then serializes stage overrides against that program.
A stale approval for the selected profile fails the build. The archive uses
the master's asset identity and omits Studio history and picking shaders.

## Automation

With a master open, omit the recipe to run the same automatic comparison.
This changes only the active draft. Publication and approval remain separate.

```lua
local c = kaiju.material.optimize{profile="Mobile"}
return {recipe=c.recipe, before=c.before, after=c.after}
```

Use a separate script for each publication or save. The following first script
assumes a saved Toon Glass master at `Content/Glass.material`.

```lua
local m = kaiju.material
local d = m.open{path="Content/Glass.material"}
local candidate = m.optimize{
    revision=d.revision, profile="Mobile",
    recipe={kind="optional",layers={"layer.highlight"}}
}
return {before=candidate.before, after=candidate.after,
    saved=m.publish{path="Content/GlassMobile.material",revision=candidate.revision}}
```

Inspect the published candidate, then approve it on the original.

```lua
local m = kaiju.material
m.open{path="Content/Glass.material"}
local approved = m.approve{profile="Mobile",asset="Content/GlassMobile.material"}
return m.save{revision=approved.revision}
```

Use `material.profile{profile="Mobile"}` for static costs and
`material.quality{profile="Mobile"}` to inspect limits and approvals.
`material.budget{profile="Mobile",budget={samples=6}}` adjusts a draft.
`material.bake` and `material.optimize` accept the same recipe. For example,
`{kind="uv",node="noise",width=256,height=256,frozen={scale={4}}}`
freezes a scalar parameter called `scale`. `material.bake{restore=true}`
restores the candidate's source into the draft. `material.bake{rebake=true}`
evaluates the stored recipe again. A private variation can hold the draft
while you review it. Publishing requires save permission.
