# Reviewing particle effects in the VFX gallery

Open **Gallery** next to **Effect library**. The preset browser shows the installed library, including a thumbnail at each effect's suggested preview time. If someone has pinned an alternative, the gallery opens on **Variations**. Switch tabs to browse the library.

## Try an effect without changing your draft

1. Pick a card. The central viewport runs a separate Vulkan playback. **Play** or Space starts it. Drag the playhead to inspect a specific moment.
2. Try **Front**, **Side**, **Back** and the three lighting environments. The gallery fits the sampled bounds when they are ready. **Reset view** returns to the working camera's framing and **Fit view** fits the samples again. **Overdraw** reveals areas with overlapping transparent particles. The layer, slot, live and dropped counts refer to the playback on screen.
3. Click a frame in the bottom strip or use **Jump to largest change** to inspect a transition. A variation and the working draft use the same sample times and framing. **Show draft** and **Show variation** switch the viewport at the same time. The strip always describes the candidate.
4. **Back to editor** restores your draft, playhead and camera. **Open preset** uses the editor's unsaved-change prompt before opening an editable copy. **Apply variation** replaces the current document's source in one undoable edit. It respects layer locks and keeps the current asset's identity. Review the result before saving.

For triggered effects or trails, select the trigger or enable source motion in the workspace before opening **Variations**. The viewport, thumbnails, sampled bounds and motion diagnostics use the same tick-zero trigger and orbit for both versions. The preset browser keeps its own playback settings. If a variation lacks the selected trigger, the gallery explains the mismatch and withholds the comparison scores. Clear the trigger in the workspace or choose a compatible variation to compare.

## Keep named alternatives

Enter a variation name and choose **Pin draft** to copy the *working document*, even while previewing a different card. Return to the editor, make another change, and pin again. Select **Discard** to remove a pinned copy. Applying a variation leaves its card available for another comparison.

**Draft profile** defaults to **As authored**. Choose **Desktop**, **Handheld** or **Mobile** before pinning to create a platform variant with the same rules as `vfx.bake_platform`. Desktop preserves the source. Handheld and Mobile reduce eligible emission while protecting critical and locked layers and their event dependencies. Each pin starts from the working document, so reviewing several profiles in a row avoids compounding the reductions.

Up to eight unique names of 1–128 bytes fit in the current workspace. The gallery lives in memory. Save an effect to a project asset to keep it between sessions. Pinning copies authored source, so temporary playback overrides, solo settings and camera adjustments stay with the editor.

## Share a candidate from an agent

Connect to the live editor with [Kaiju MCP](automation_mcp.md). Check for `vfx.live` and open an effect. Run this script to create a private candidate in the session.

```lua
local f = kaiju.vfx
local original = f.current()
f.patch{revision=original.revision, set={seed=137}}
f.variation{name="Alternate seed"}
```

In another execution on the same connection, explicitly copy the candidate into the gallery.

```lua
local f = kaiju.vfx
local current = f.current()
assert(not current.galleryOpen and current.galleryCount < 8)
f.share{name="Alternate seed"}
```

`share` also accepts the private variation's `revision` to reject a stale snapshot. Sharing leaves the working preview, selection and disk untouched. An aborted script publishes nothing. Close the gallery before sharing another variation or changing the preview through automation. Discarding a gallery card leaves the agent's private variation available, and `vfx.discard` affects only the private session.

## Reading the diagnostics

Background workers render thumbnails and six candidate samples using the [CPU diagnostic renderer](vfx_direction.md). These estimates omit project textures and cinematic shading. The strip covers six equally spaced ticks across one preview interval, excluding the final endpoint. Sampling spans at most 120 seconds. Effects above 262,144 render slots skip automatic CPU analysis to bound memory use. The Vulkan viewport remains available.

**Mean change** and **Peak flicker** measure changes between samples. **Image difference** and **Motion difference** show the largest discrepancies against the working draft in the shared framing. A brief flash can land between samples. Check questionable moments in the Vulkan viewport and run denser temporal captures before deciding to change an effect.

The editor integration test `-integrationtest=vfx-gallery` exercises the native controls in a temporary project. It writes `integration_test_vfx_gallery.png` and `integration_test_vfx_gallery_review.png`. The `_warm.png` and `_cool.png` captures show the same triggered burst and moving trail with different burst colors.
