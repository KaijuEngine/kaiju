# Sprite frame animation

A frame clip lives in the same `.sprite` document as its regions. Each frame references a stable region ID. A region can occur more than once with different timing, events and attachment points.

## Animate a sheet

1. Open a sliced sheet in [Sprite Studio](../editor/sprite_studio.md) and choose **Animate**. Select a region and choose **New** under Clip. Enter a name, such as **Walk**, and press Enter.
2. Drag another region onto the canvas to append it. Drop it onto a frame to insert before it. You can also select a region and choose **+ Frame**. Use **Earlier**, **Later** or **Remove** to edit the order.
3. Set **FPS** and **Hold ticks**. At 10 FPS, holding a frame for 2 ticks shows it for 0.2 seconds. **Exact ms** overrides the ticks. Editing **Hold ticks** clears the override.
4. Choose **Loop** to repeat. **Cycles** of zero repeats indefinitely while looping. **Ping-pong** plays the interior frames in reverse before returning to the first frame. A three-frame sequence visits 1, 2, 3, 2 in each cycle. A completed one-shot holds the last frame, or the first when ping-pong is enabled.
5. Use **Play** and **Pause** to review timing. Select a frame or step with **Previous** and **Next** below the canvas. **Onion skin** overlays adjacent frames aligned at the pivot.
6. Enter a frame **Event** such as `footstep`. In Attachment, choose **Add**, name a point such as `hand` and set its pixel coordinates in the untrimmed region, measured right and down from the top left. A cross marks the point. Repeat on other frames where the point is needed.
7. Save the sprite. In Stage, select an entity with a **Sprite Renderer** using this sprite. Choose the **Clip** and set **Clip Speed**. A value of 1 uses authored time, 2 doubles the speed and 0 freezes playback. Stage shows the initial pose. Play runs the clip. Use **Still image** to switch back to a region or composition.

Use Simple or Fit drawing for clips. A clip selects one region at a time. Layer selections, variations and nine-slicing are separate modes. The renderer stores the clip ID so renaming it preserves bindings. Validate the project after removing any referenced clip.

## Aseprite

[Import an Aseprite JSON export](artwork_import.md) and open **Animate**. Each tag becomes a clip with exact millisecond holds, direction and repeat count. Untagged exports create **All frames**. Reimport an older sprite once to generate clips from existing timing metadata.

Reimport matches clips by original tag name. An untouched clip follows the source. A manually edited clip keeps its ordering, events and points while unchanged frame durations follow the source. Deleting a generated clip keeps it out of subsequent imports of that tag.

## Runtime controls

From a game component, get `engine_entity_data_sprite.PlaybackFor(entity)` after the renderer initializes. It returns nil when there is no active renderer. Subscribe with `player.OnEvent.Add(func(frame visual2d.ClipFrame) { ... })`. On each simulation update, named frame entries fire in order, including crossed frames. The callback can read `player.Attachment("hand")` to get the world position and a presence flag for that frame. Resizing, flipping, pivot overrides and the entity transform affect this position.

Use `player.Pause()`, `player.Seek(seconds)` and `player.Play()` on the simulation thread. Seeking pauses without emitting events. Playing a completed clip restarts it. `Time()` is elapsed clip time in seconds. `Duration()` is one cycle. To switch clips, set the stable clip ID on `engine_entity_data_sprite.RuntimeFor(entity)`, clear any region, layer and variation selections, and call its `Refresh(entity, host)`. Check the returned error.

## Inspect timing in automation

Use a saved clip ID and sample time in seconds. The returned frame number is one-based. The event describes the sampled frame, with no gameplay side effects.

```lua
local asset = kaiju.sprite.open{id="Content/Runner.sprite"}
local clip = asset.document.clips[1]
return kaiju.sprite.sample{id="Content/Runner.sprite", clip=clip.id, time=0.5}
```

When replacing clips with `sprite.save`, include the current revision and the complete `clips` list. Keep existing IDs to preserve Stage bindings. Review removed clips before setting `confirmRemoved=true`.
