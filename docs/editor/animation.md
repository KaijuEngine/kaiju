# Animation

Use **Animation** to key an entity's local pose, change Go component fields over
time and schedule Go events. A clip is a reusable `.kanim` asset. The Stage
holds the links between that clip and the entities it animates.

The default tab order places **Animation** just before **VFX**. Existing
custom layouts keep their order. If the tab is hidden, enable **Animation**
in **Settings → Workspaces**.
Select an entity in Stage and run **Animate Selection** from the command
palette. The last selected entity becomes the preview player, called
`self`. You can also double-click a `.kanim` file in Content or choose
**Open** in Animation.

The inspector has three tabs. **Pose** holds the clip, bindings, properties
and cues. **Motion** lets you [edit a path in the viewport](animation_paths.md)
and [shape timing with recipes](../engine/animation_recipes.md). **Review**
lets you [measure animation requirements](../engine/animation_analysis.md)
and compare different versions before accepting edits.

## Try a change without losing the previous motion

1. Choose **Review**, enter a variation name and click **Keep**. This takes
   a snapshot of the current clip. Continue editing the working version.
2. Select a channel in Tracks. Choose **Motion → Overshoot → Apply**.
   You can move the added keys or undo the recipe in one step.
3. Choose **Review → Compare**. Check the candidate's numbered channels,
   travel, timing and failed requirements. **Pair** and **Contact sheet**
   show the working version above the selected variation. The preview uses
   the same camera at matched fractions of each clip's duration. Enter
   comma-separated sample times in seconds or leave the field empty for
   four evenly spaced poses. The sheet supports 16 frames or 8 pairs.
4. To restore selected motion from the snapshot, enter its channel numbers
   (for example `0,2`) and click **Accept**. Leave the field blank to take
   the entire snapshot, including its markers, cues and checks. Acceptance
   is one undo step. Save the resulting asset to keep it on disk.

The working clip's protected items and session locks constrain acceptance.
**[P]** marks protected tracks and markers. A dark center marks a protected
key. A tilde on an event indicates that it follows a marker or a property
crossing. Move such an event to adjust its offset.

Variations last for the lifetime of the open document. **Discard** removes
a snapshot from the list. Keep a version permanently with **Save as**.
An attached [MCP session](../engine/automation_animation.md#review-a-motion-variation)
can share a proposal here for the artist to inspect.

## Animate a lift

Start with a cube at local Y = 0. Try a rise and return over one second.

1. Choose **New** and name the clip **Lift**. Keep **Duration** at 1,
   **FPS** at 60 and **Auto key** on.
2. Enter **30** in **Frame**. Set **Local pose → Position → Y** to 1
   and press Enter. The first edit on a new channel after time zero also
   keys its reference value at time zero.
3. Enter frame **60** and set Y back to 0. Press **Shift+Space** to play or
   pause. Use **Left** and **Right** to step a frame.
4. In **Tracks**, drag the middle diamond to frame 36. Select **Curves**
   to shape the motion. Try **Smooth** on the first and middle keys.
   Each choice controls the segment leaving the selected key.
5. Move to frame 36 and click **+ Marker**. Type **Apex** in the marker
   name field below the timeline. Markers label moments for editing.
6. Choose **Save** to create `Content/Lift.kanim`. Click **Assign to Stage**,
   return to Stage and save the Stage. In Play, the cube rises for 0.6
   seconds and returns over the next 0.4 seconds.

The preview shows a copy of the animated transforms. Scrubbing leaves the
authored Stage pose intact. **Loop** controls the editor preview. To repeat
in the game, set the player's **Mode** to `loop` in Stage Details.

## Pose and key controls

- Use **Move**, **Rotate** or **Scale** to edit the target with the viewport
  gizmo. Auto key records the changed axes when you finish a drag. With it
  off, key the values shown in **Local pose** before seeking elsewhere.
- Click **X**, **Y** or **Z** to key one value. Click the **Position**,
  **Rotation** or **Scale** label to key all three axes in one edit.
- The inspector displays local values. New **Relative** channels store
  offsets for position and Euler rotation in degrees, and ratios for scale.
  The graph shows those stored values. For instance, from local Y = 4,
  entering 5 adds a relative key of 1. Entering 720 degrees from zero
  preserves two turns. Choose **Absolute** before creating a channel for a
  fixed local destination or a scale axis whose reference value is zero.
  Changing **New channels** leaves existing curves intact.
- Enter an exact time in seconds or a frame in the transport. FPS defines
  the editing grid. Changing it preserves times in seconds. Use **Snap** to
  align timeline drags to frames, or hold **Alt** to bypass snapping.
- **Isolate** shows the targets and their descendants. Choose another
  target in **Stage bindings** to edit its pose, fields and events.

## Edit the timeline

| View | What to do |
| --- | --- |
| **Poses** | Drag a target's diamond to retime the keys at that moment together. Use **All poses** to work across targets. |
| **Tracks** | Collapse a property to move its keyed axes together or expand it to edit individual axes. Use **L** to lock edits, **M** to mute, and **S** to solo for review. These states belong to the edit session. |
| **Curves** | Select a key to edit its time, stored value and interpolation. Drag the handles or enter **In** and **Out** slopes in units per second. **Link** matches slopes. **Flat** zeros them. |

Choose **Step** for an instant change, **Linear** for a constant rate, or
one of the ease options. **Auto** smooths monotone sections. **Cubic**
uses the left key's outgoing slope and the right key's incoming slope.
The first and last values hold outside the keyed interval.

Drag across a lane to select a range. Shift-click to extend it. The bottom
bar shows the key and track counts, frames and duration. Click an empty
lane to clear the selection. Use the mouse wheel over the time area to zoom
and over the labels to scroll. **Fit** restores the full duration.

Drag a diamond to move the selected keys. Hold Ctrl (Command on macOS)
at any point during the drag to preview copies in cyan. Release the modifier
to switch back to moving. The readout shows the destination frame, offset
and time. In Curves, drag vertically to change a key's value. Hold near
an edge to scroll a zoomed timeline. Red outlines indicate an invalid edit,
such as two keys at the same time on one channel. Release to commit a valid
drag as one undo step. Escape cancels it.

The operation menu also lets you move, copy, stretch or ripple a selection
and remove a track. Choose **Apply** to run it.

### Timeline shortcuts

Use Command in place of Ctrl on macOS. When a text field has focus, the
field keeps its editing shortcuts.

| Shortcut | Action |
| --- | --- |
| Shift+Space | Play or pause the preview. Space alone opens the action palette. |
| Ctrl+C, Ctrl+X | Copy or cut the selected keys, including grouped poses and ranges. |
| Ctrl+V | Paste at the playhead and select the pasted keys. |
| Ctrl+A | Select all keys in Tracks or Poses, or just the displayed channel in Curves. |
| Delete or Backspace | Remove the selection, like the **Delete** button. |
| Ctrl+Left or Ctrl+Right | Move the selection by one frame. Add Shift for ten frames. |
| Comma or period | Jump to the previous or next key on the active track, or across tracks if none is active. |
| Home or End | Go to the start or end of the clip. |
| Escape | Cancel a drag or clear the selection. |

The Animation clipboard stays available across clips in the editor. It
keeps channel bindings, timing in seconds, interpolation and tangents.
Paste aligns the earliest copied key with the playhead, replaces matching
keys at the same time and extends the duration if needed. Existing keys
between pasted keys stay unselected. Locks, protected destinations and
incompatible relative or absolute modes can block the edit. Markers and
cues stay outside this key clipboard. Use a modifier drag to copy one.

## Animate Go fields and events

Attach a [gameplay component with animation enabled](../engine/gameplay_components.md#animate-go-fields-and-call-cues)
to the target in Stage. Fields tagged `animate:"true"` appear under **Go
properties**. Pick a field or individual vector or color channel, set its
value and click **Key**. Component values are absolute. Boolean channels use
0 or 1. Boolean, integer and enum keys use **Step**.

An exported component method with a `//kaiju:cue` name appears under
**Go cues**. Move to the desired frame, choose an event, fill in its typed
arguments and click **+ Cue**. Enter strings as plain text, booleans as
`true` or `false`, and vectors as arrays such as `[0,1,0]`. To revise an
event, select its timeline marker and use **Update**. Drag it to change its
time. **Also in reverse** includes the return leg of ping-pong playback.

Preview shows sampled property values without invoking gameplay code.
Test the effects of fields and events in Play. Cues fire when gameplay
crosses their time, including when a single update crosses several cues.

Use **Review → Cue trace** to check the order before Play. Enter elapsed
seconds in **From** and **To**. Blank fields cover one clip duration from
zero. Choose **Once**, **Loop** or **Ping-pong**, then **Trace**. For
example, trace a two-second clip from 0 to 4 to see both legs of a
ping-pong cycle. **Include start** adds time-zero cues when starting at
zero. **Reverse** swaps the endpoints and runs the trace again. Each row
shows elapsed time, clip time, cue index, target, component and event.
Use **Previous** and **Next** for traces longer than 32 events.

## Reuse and save

Under **Stage bindings**, select **self**, choose an entity and click **Bind**
to preview another player. For a second target, choose its Stage entity,
enter a name such as **Lid** and click **+ Target**. Key that target in the
same timeline. Reuse the clip by mapping **Lid** to a different entity on
another player.

The toolbar lists unbound slots. You can keep editing and undoing while
you connect them. To move an existing curve, use **Pose → Rebind track**.
Choose the source track, destination target, channel and mode, then click
**Rebind**. This preserves key times, numeric values and tangents. Changing
units or switching between relative and absolute can change the resulting
pose. Go fields use absolute values. Crossing cues follow the curve and
keep their original receivers. One undo restores the track and cues.

**Save** updates the current asset. For a new asset or copy, enter a path
such as `Content/Props/Open.kanim` in the **Save as** field and use **Save**
for the first save or **Save as** for a copy. If another editor changed the
file, reopen it or save a copy to preserve both versions.

**Assign to Stage** uses the saved clip name unless you enter a **Clip alias**
for this player. Reusing an alias replaces its binding. Inspect
**AnimationPlayer**, **AnimationClip** and **AnimationTarget** in Stage
Details. Additional bindings may appear on child entities. Nested players
have their own names and targets. Set **Default** on an existing player
to choose its startup clip. Keep each animated channel under one writer,
including any legacy transform timeline. Undo clip edits in Animation and
undo Stage assignment in Stage. Save each separately.

## Work with an MCP agent

Attach to the editor to share an unsaved clip. Try asking the agent to keep
the endpoints fixed, delay the apex by three frames and preview the change
without saving. Use **Undo** to reverse a published edit. An agent can read
the working revision with `animation.current`, discover targets, patch the
draft, sample curves and trace cues, then publish with `animation.preview`.
Asset saving and Stage assignment are separate operations. See
[animation automation and runtime playback](../engine/automation_animation.md)
for Lua commands, validation and Play checks.
