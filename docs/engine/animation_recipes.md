# Shape motion and keep events in sync

Start with two poses in the [Animation workspace](../editor/animation.md).
For example, key a lid's X rotation at 0° and −90°. Select the track, choose
**Overshoot** under **Motion recipes**, enter `0.1` in **Amount** and click
**Apply**. The lid now swings to −99° before resting at −90°. Drag that new
key, change its interpolation in Curves or undo the entire recipe in one step.

## Choose what to change

Use **Selected track**, **Timeline selection**, **Whole clip** or **Custom tracks**.
For a custom order, type comma-separated track numbers starting at zero.
The same order controls stagger timing. Clear **Amount** for automatic defaults.

| Recipe | Result |
| --- | --- |
| Anticipation | Pull back briefly before the first selected move. |
| Overshoot | Pass the target on the last selected move and ease back to it. |
| Settle | Overshoot, correct by a smaller amount and ease into the final pose. |
| Bounce | Hit the target, rebound twice and come to rest. |
| Stagger | Delay successive tracks by the given number of seconds. Extend the clip if necessary. |
| Mirror | Reflect each selected curve about its own first selected value and invert its tangents. |
| Reverse | Reverse the selected key times and swap incoming and outgoing easing and tangents. Reversing the whole clip also reverses markers and fixed-time events. |
| Smooth | Use automatic monotone slopes between selected poses. |
| Loop | Match the final value to the first value with flat easing at both ends. A two-key move gains a return leg. |
| Normalize | Redistribute synchronized poses by distance and use linear segments for constant speed. |

For anticipation, overshoot, settle and bounce, **Amount** is a fraction of
the segment's distance. The default is `0.15`, with a maximum of `1`.
Stagger defaults to `0.05` seconds per track. Other recipes use no amount.
Choose moving segments with at least two keys when adding follow-through.
Stagger needs two or more tracks. A delay that would place keys out of
order fails the whole edit.

Normalize is useful for a platform following a path. Select its position
axes together. A three-unit move followed by a one-unit move now takes
three quarters of the selected time for the first leg. The axes must share
the same key times, with no stationary legs. Mixing degrees with meters
would make the resulting speed difficult to interpret.

The following example uses [Lua through MCP](automation_animation.md#edit-a-workspace-clip-through-mcp-or-lua)
on the open clip. Track zero should contain the two lid keys.

```lua
local a = kaiju.animation
local d = a.current()
d = a.patch{revision=d.revision, operations={
    {op="recipe", recipe="overshoot", tracks={0}, amount=0.1}
}}
return a.preview{revision=d.revision}
```

Use lower-case recipe names. Omit `tracks` for the whole clip. Supply
`from` and `to` in seconds for an inclusive range. Without a range, the
recipe uses the whole duration. Inspect `d.clip.tracks[1].keys` for the
first track's result. Lua arrays start at one, operation indices at zero.

## Protect an edit and retime around it

Select a key, marker or track and toggle its protection. Protection travels
with the saved clip. A session lock only lasts in that editing session.
Unlock or unprotect explicitly before replacing a protected item.

Select an interior marker, enter its new time in seconds and choose **Retime**.
The new time must stay between the closest protected instants to either
side. Clip endpoints, protected markers and protected keys on editable
tracks pin those instants. Locked and protected tracks remain unchanged.
The editor stretches the lead-in, compresses the follow-through or vice
versa, and adjusts the neighboring cubic tangents for their new durations.
Other markers and fixed cues in the interval move with the keys.

For a two-second clip with markers at 0.5 and 1.5 seconds, this patch
moves the first marker to 1 second and keeps the second at 1.5 seconds.
A key at 0.25 moves to 0.5. A key at 1 moves to 1.25.

```lua
local a = kaiju.animation
local d = a.current()
d = a.patch{revision=d.revision, operations={
    {op="protect", kind="marker", index=1, protected=true},
    {op="retime", index=0, to=1}
}}
return a.preview{revision=d.revision, time=1}
```

Use `kind="track", track=0` to protect a track or `kind="key", track=0, index=2`
to protect its third key. Use `protected=false` to release protection.

## Attach a cue to motion

Choose a fixed time, a named marker or a threshold on a channel in the
cue editor. Enter a signed offset in seconds for a marker or threshold.
For example, play a sound 40 ms before the lid opens, or trigger an event
when the rotation falls through −45°. Use event names and arguments from
`kaiju.animation.targets{owner="Chest"}` for your project.

The following patch assumes a marker named `Open`, an X rotation track
on slot `Lid` and two exposed events on the owner's `chest` component.

```lua
local a = kaiju.animation
local d = a.current()
d = a.patch{revision=d.revision, operations={
    {op="cue", cue={component="chest", event="creak",
        marker="Open", offset=-0.04}},
    {op="cue", cue={component="chest", event="reveal",
        crossing={target="Lid", property="rotation", axis="x",
            value=-45, direction="falling"}}}
}}
local events = a.trace{start=true}.events
a.preview{revision=d.revision}
return events
```

The source channel can also reference a component and field. Thresholds
use the authored scalar before the reference pose is applied. Choose
`rising`, `falling` or `either` (default). The compiler finds the **first**
matching arrival in forward clip order, including a step jump or a brief
cubic overshoot between frames. Starting at the threshold does not count.
The cue's separate `reverse=true` option allows playback backwards through
that resolved time.

Every successful edit recalculates the cue's `time` and preserves its offset
in seconds. Renaming a marker updates its cues. An absent marker, unreachable
threshold or offset outside the clip rejects the patch. Use `trace` to
verify event order and Play to run the Go code.
