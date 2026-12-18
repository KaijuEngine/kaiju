# Playing rigged sprites

Build a [rig in Sprite Studio](../editor/sprite_rig.md), save the `.sprite`
and select it in a Stage **Sprite Renderer**. The renderer uses stable IDs
for meshes, bones, clips, poses, parameters and attachment points. Renaming a
display label preserves the link.

## Choose a starting sample

Use **Simple** or **Fit** for a deforming mesh. A composition can mix ordinary
layers and meshes. The renderer prefers a mesh assigned to the layer, then a
mesh on its region, then a rectangular sprite. Variations and solo layers work
at any sample. Repeating backgrounds and nine-slicing require a surface
without a mesh. Clear the [frame clip](sprite_animation.md) before setting
rig animation controls.

| Sprite Renderer field | Effect |
| --- | --- |
| `RigClip` | Primary clip ID. Its duration and loop flag control the simulation clock. Leave empty for a still pose. |
| `RigTime` | Stage preview and initial Play sample in seconds. |
| `RigSpeed` | Nonnegative playback multiplier. Stage defaults to 1. Use 0 when driving time from a [sequence](sequence.md). |
| `RigBlendClip`, `RigBlend` | Sample a second clip at the same time. A weight of 0 keeps the primary clip and 1 fully selects the second. |
| `RigAdditiveClip`, `RigAdditive` | Add the clip's offsets and rotations to the mix at a weight from 0 to 1. |
| `RigPose` | Add a reusable pose at full strength. |
| `RigParameters` | JSON object of signed pose weights keyed by parameter ID, such as `{"lift":0.25}`. Unspecified parameters use their authored defaults. |

The evaluator linearly interpolates bone rotations, translations and vertex
offsets. A rotation from 0 to 360 degrees makes a full turn. Each looping
clip wraps at its own duration. Missing channels contribute zero. The
evaluator applies local limits and inverse kinematics to the mixed pose,
then skins vertices and moves attachment points.

The UVs stay bound to the original image. The mesh's moving vertices drive
selection, bounds and culling. A limb can move beyond the original rectangle
without changing the entity transform or its sorting origin. The renderer
keeps the authored layer order and the sprite's position in its sorting group.

## Runtime API

Use `kaijuengine.com/engine_entity_data/engine_entity_data_sprite` on the
simulation thread after the renderer initializes. In the following fragment
the package is imported as `sprite`, `e` is the entity and `host` is its host.
The example uses clip and attachment IDs from the rig.

```go
if player := sprite.PlaybackFor(e); player != nil && player.Rigged() {
    next := *sprite.RuntimeFor(e)
    next.RigClip, next.RigSpeed = "wave", 1
    if err := next.Refresh(e, host); err != nil {
        return err
    }
    if err := player.Seek(0.5); err != nil {
        return err
    }
    if position, ok := player.Attachment("hand"); ok {
        prop.Transform.SetWorldPosition(position)
    }
    player.Play()
}
```

`Seek` pauses on the requested sample. `Play` resumes a paused clip and
restarts a completed one-shot. `Pause`, `Playing`, `Time`, `Duration`,
`Speed` and `Mode` work for both frame and rig clips. Changing a parameter
through `Refresh` keeps the current time. A changed primary clip or authored
time starts at `RigTime`. Invalid IDs or parameters return an error and leave
the last working sample displayed.

`Attachment(id)` and `RigAttachments()` return world positions after pivot,
resize, flip and parent transforms. `Bounds()` returns the visible geometry's
world-space bounding box and a presence flag. These coordinates precede
camera-relative placement, parallax and pixel snapping.

For offline sampling, call `doc.Rig.Prepare()` once on a validated, immutable
sprite document. Call the evaluator's `Sample(visual2d.RigOptions{...})` for
each time. Prepare again after editing the source. Mesh coordinates are pixels
from the top left of each trimmed image. A layered rig's bones and attachment
points use the shared canvas. Positive X points right, positive Y points down
and positive angles turn clockwise.

## Inspect the running game

Choose `kind="sprite"` when the actor also has a sequence or timeline.
`game.timeline` reads the current sample, including a still rig.
`game.seek` requires a clip. Use `game.play` to resume it.

```lua
local g = kaiju.game
local before = g.timeline{id="Hero", kind="sprite"}
local half = g.seek{id="Hero", kind="sprite", time=0.5}
assert(half.rigAttachments.hand and half.bounds)
return {start=before.rigAttachments.hand, hand=half.rigAttachments.hand,
        min=half.bounds.min, max=half.bounds.max}
```
