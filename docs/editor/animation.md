# Animation

Use **Animation** to coordinate Stage objects, such as a character entering
while a camera moves and a line appears. Use [Sprite Studio](sprite_studio.md)
to arrange the frames of a single sprite. Both kinds of playback can run at
the same time.

The 2D, Visual Novel and Pixel Art workspace presets include Animation.
Existing layouts keep the tab hidden until you show it in workspace settings.
The Sequence component in Stage Details also opens the workspace.

## Make a shot

1. Select the object that owns the animation in Stage. For a scene with
   multiple actors, create an empty entity and name it after the shot.
2. Open Animation and check **Stage controller** on the left. Controllers
   with a saved sequence have a dot beside their name.
3. Choose **New track** and pick a **Target** on the right. Self addresses
   the controller. The property list reflects the target's components.
4. Choose `transform.position` and click **Set key** at zero to capture the
   starting pose. Enter `1` in Seconds, enter a new position such as
   `[2,0,0]` and click **Set key** again. This creates a Stage component.
   Set key replaces a key at the same time. Remove deletes the chosen key.
5. Pick a key below the scrubber to edit its outgoing curve. For a Bézier
   position segment, add the endpoint first. Then select the starting key,
   set the curve to Bezier and supply **Out** and **Next in** as absolute
   control points in the same coordinates as the keys.
6. Add another track for the camera, a sprite, light or [UI document](ui_presentation.md).
   To redirect an existing track, choose a target and click **Rebind track**.
   For an exposed material input use Other property and enter
   `material.PARAMETER` with the saved parameter ID, or select it from the mesh's property list.
7. Name the clip, set duration, speed and mode, then click **Apply clip**.
   Autoplay controls the sequence as a whole. **Save Stage** persists
   the edit. The first save prompts for a Stage name.

The center pane follows the main camera if present. Without one, navigate
using the editor camera. Click Play or drag the scrubber. **Restore**, Escape,
switching workspaces and saving restore the original Stage pose. Pausing
keeps the current preview on screen. Scrubbing is silent. Test events,
audio and gameplay responses in the running game.

## Reuse a movement

Choose a track and **Extract clip** to move it into a named clip. The parent
keeps a nested instance bound to the original actor. Pick the extracted
clip, select a different Target, enter the start in Seconds and click
**Insert in root**. Change the original motion once to update both instances.

Select a parent to see its **Nested clips** list. Choose an instance, adjust
Target and Seconds, then click **Apply instance**. **Remove** in that
section detaches just that instance. **Set root** chooses which clip starts
when the controller plays. The root determines looping. Keep the entire
nested motion within its parent and avoid overlapping tracks for one property.

See [typed sequences](../engine/sequence.md) for field types, event timing
and conflict handling, [animation automation](../engine/automation_animation.md)
for Lua operations and [frame clips](../engine/sprite_animation.md) for
per-frame events and attachment points.
