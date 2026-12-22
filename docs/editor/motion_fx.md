# Motion FX

Open **Motion FX** to make a graphic, or double-click a Motion asset in Content.
You can also open the shared asset from a Motion component in Stage Details.
The canvas previews the [Motion runtime](../engine/motion.md) at the playhead.
The editor saves a versioned `.kmotion` document in Content. The same document
can be edited in [an attached MCP session](../engine/motion_automation.md#collaborate-in-motion-fx).

## Pull a title into place

1. Choose **Text** and click **+ Add**. In **Details**, replace the text with
   `READY` and press Enter. Drag it in **Design** to wherever it should finish.
2. Choose **Enter**. Pull the title down a little. The ghost shows the finished
   pose. Release to watch it arrive. The strip selects the new position track.
3. Pause, scrub near the beginning, choose **Motion** and drag the title again.
   This changes the nearest key of the selected position, X or Y track. In
   **Design**, dragging moves the entire path along with the graphic.
4. Move past the entrance and choose **Exit**. Pull the title away from the
   canvas to send it off. A pull lasts up to 0.45 seconds. Stretch its bar
   to change the duration. If a property already has a conflicting animation
   or input, edit its keys or wrap the shape in a group and animate that.
5. Type `Content/Motion/Ready.kmotion` in the path box and click **Save**.
   For a separate copy, type a new path and click **Save as**. Drop the asset
   into Stage to play it and edit [instance settings](../engine/motion.md#motion-content-assets).

| Action | Control |
| --- | --- |
| Play or pause | Shift+Space |
| Step or seek | Left and Right arrows, or type seconds or frames and press Enter |
| Zoom, pan, fit | Wheel, middle drag or Space+drag, F |
| Scale or rotate | Drag the square or circle in Design. Hold Shift to rotate in 15° steps |
| Select several objects | Shift+click in the canvas or Objects |
| Constrain or disable snapping | Hold Shift during a move or Alt to bypass snapping |
| Cancel a drag | Escape |
| Enter a group | Double-click it. Use **Out** in Objects to move up or **Root** to leave |
| Duplicate or delete | Ctrl+D (Cmd+D on macOS) or Delete |

Use **Objects** to search, reorder, group, hide, lock or isolate objects.
Filters belong to the workspace. Locks protect an object's authored fields,
children and tracks. Shared inputs and moments can still affect its appearance.
Text and image picking uses clipped quads. For overlapping or invisible shapes,
select by name. Choose **Canvas** in Details to edit resolution, duration,
frame rate, background and playback defaults. Leave the background empty for
transparency. The transport's Loop button controls the preview.

## Inputs and reuse

Click **$** beside a populated number, color or text property to expose it.
Change the default in **Inputs** or edit a bound color using its swatch.
Type `$accent` to link a compatible property to an existing input named
`accent`. Click **$** again to keep the current value and break that link.
Change display names freely. IDs keep tracks and automation connected.

Choose **Instance** and **+ Add** to place another Motion asset. Edit its
`overrides` as JSON, for example `{"accent":"#54DDD0"}`. Arrays and structured
paint, path, shadow and glow values also use JSON. **Source** opens the complete
document. **Apply** validates and compiles the edit as a single undo step.

A Lua frame script stays procedural when you edit the surrounding composition.
**Convert script frame to shapes** replaces just the procedural output with
static shapes at the current time and removes the script and seed. Undo restores
them. Do this only when you want to freeze that instant.

## Reviewing a collaborator's changes

Have the assistant start from `motion.current()` to include unsaved edits.
It can patch a private copy, compare frames and submit a proposal. Use
**Before** and **After** to compare the same instant. **Accept** creates one
undo step. **Discard** keeps the artist's version. Save separately. If either
the open document or its disk revision changed, refresh the source and reapply
only the intended changes. See the [worked session](../engine/motion_automation.md#collaborate-in-motion-fx).


## Timing a reveal

1. Select a title, move to the first frame and choose **opacity** next to **+ Track**. Click **+ Track**. The new track fades the title in over half a second.
2. Choose **Letters** and drag **Spread** to the right, or type `0.35` in its field and press Enter. The last letter now starts 0.35 seconds after the first, regardless of the length of the title. Choose **Letters rev** or **Words rev** to start from the end of the text instead.
3. Scrub the frame ruler to one second. Type `Impact` in **Name** next to **+ Moment** and click **+ Moment**. The strip displays a thumbnail of the composition there.
4. Click the opacity lane label. Change **Free** to **End · Impact**. The last letter now finishes on Impact. Drag Impact along the strip to shift the entire reveal.
5. To notify the game, select Impact, enter an event ID such as `playChime` and click **+ Event**. The new event follows the moment. Scrubbing the editor does not invoke gameplay callbacks.

The shaded bar covers the entire action. With letter or word animation, the short parallel strokes show how the individual starts overlap. **Duration** is the length of one unit. **Spread** adds time between the first and last starts. A single unit has no stagger.

To stagger several objects, select them in order and drag **Spread**. Each needs at least one track. The editor distributes their first starts and shifts the other tracks on each object by the same amount. To reuse a motion, select a track, click **Copy**, select the destinations and click **Paste**. Copies keep the original timing, keys and parameter links. A copied position uses the same absolute coordinates.

### Editing the strip

- Click **Selection** to see all tracks. Scroll over the lane labels or hold Shift while scrolling to reach more tracks. Scroll over the ruler to zoom around the pointer. **Fit** restores the full duration.
- Drag a bar to move it. Drag its right edge to stretch its keys. Drop either end on a moment to attach it. Hold Alt to bypass frame and moment snapping.
- Type seconds in **Start** and press Enter. For a linked track this adjusts the offset. Choose **Free** to detach a link while preserving its effective time. Detach dependent tracks and events before deleting a moment.
- Select a diamond or use the previous and next key buttons. The key **Time** is relative to the track start. **Value** accepts a number, a pair such as `[48,12]`, a hex color or a parameter such as `$score`. Press Enter to apply a field. Easing controls the segment leaving the selected key.
- To insert an intermediate key, scrub between two keys, enter a value and click **+ Key** without pressing Enter. Drag the new diamond to retime it. **- Key** removes the selected key when the first key and at least two keys can be retained.
- The lower name field changes the display name. Stable IDs remain intact. **Delete** in the strip removes the selected track, moment or event. Each committed drag or edit is one undo step.
