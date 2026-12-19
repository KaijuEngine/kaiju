# Checking motion in Animation

Open the [Animation workspace](../editor/animation.md) and choose **Review → Analyze**.
The report includes the range of each enabled channel, the gaps in value and
velocity at the loop seam and the resolved cue schedule. Cues never run during
analysis. With a bound Stage target, the report also measures a point on that
object. Use **Motion → Point** to choose a local XYZ offset and **Review →
Path data** to inspect its world position and speed at each sample.

## Add an editable check

1. Select the channel, marker or event in the timeline. On the **Review** tab,
   click **New**. Enter a name such as *Returns to rest*.
2. Choose **Loop · value gap**. **Use selection** copies the current binding,
   time and point into the form. For the lift example, select `position` and
   axis `y`. Set tolerance to `0.001`.
3. Click **Add check**, then **Analyze**. A passing check means that the
   measured gap is at most 0.001 units. Add a separate **Loop · velocity gap**
   check if the direction and speed should also match at the seam.
4. Pick an existing check in the list to update or delete it. Save the clip
   to persist the checks. They are authoring metadata and do not affect
   playback. Editing a check uses the same undo history as editing a key.

Each check needs a unique `name` and a `kind`. The default target is the
player (`self`). Use a named slot to follow another entity. Supply
`component` for a Go property or event. Use the exposed field or event key.
For an instant, use `time` in seconds or a `marker` name. A marker takes
precedence. A nonnegative `tolerance` permits deviations in the measured
units. Omitted numeric fields default to zero.

| Kind | What passes |
| --- | --- |
| `loop` | The channel's start and end values match within tolerance. A final step back to the start also checks the value immediately before the jump. |
| `velocity` | The initial and final slopes agree within tolerance, in channel units per second. A held or stepped segment has zero slope. |
| `value` | The stored scalar at the specified instant matches `value`. |
| `min` / `max` | The entire curve stays above the lower limit or below the upper limit in `value`, allowing tolerance. The range includes interior cubic extrema. |
| `point` | The chosen world coordinate of a local `point` matches `value` at the specified instant. |
| `speed` | The largest sampled speed of the point is at most `value` plus tolerance. |
| `clearance` | The smallest sampled world coordinate is at least `value` minus tolerance. When `obstacle` is set the measurement is signed distance to its world box. |
| `cue` | An occurrence of `event` matches the instant within tolerance in seconds. The nearest occurrence is reported. |
| `order` | The first occurrence of `event` is later than the first occurrence of `after` on the same component and target. A tolerance allows a lead strictly smaller than that many seconds. |

Scalar checks address `property` and `axis`. For `loop` and `velocity`,
omitting the property tests the largest gap across matching channels on the
target. Use specific properties to keep units consistent. Transform channels
use their stored values, including relative offsets, scale ratios and unwrapped
Euler degrees. A complete turn of 360 degrees therefore has a scalar gap of
360 degrees. Missing channels, events, markers or required bindings fail the
corresponding checks. Mute and solo affect the reviewed pose and channels.

## Point tracking and clearance

Point checks default to the local origin and the world Y axis. The animated
parent hierarchy, rotation and scale affect the point. An obstacle may be a
slot, Stage ID or unique entity name. Slot names take precedence. At each
sample, the editor transforms each obstacle mesh's local bounding box, including
descendants, and encloses the resulting corners in one world-axis box.
Distance is positive outside, zero on the surface and negative inside.

**Clearance is a sampled point test.** A bounding box can include empty space.
A thin obstacle or brief motion between samples can go undetected. Check
several relevant points, such as both ends of a door, and increase **Samples**
for fast motion. The default is 61 evenly spaced samples including both ends.
The supported range is 2–4097. Speed is the distance since the preceding
sample divided by elapsed seconds. The first sample reports zero. Clearance
and speed estimates do not certify continuous collision avoidance.

## Automation and comparisons

The same checks run through [Lua and MCP](automation_animation.md). With the
lift draft open, this example evaluates two temporary requirements.

```lua
local result = kaiju.animation.check{
    checks = {
        {name="Rest", kind="loop", property="position", axis="y", tolerance=0.001},
        {name="Height", kind="value", property="position", axis="y",
         marker="Apex", value=1, tolerance=0.01}
    }
}
return result
```

Omit `checks` to run the saved requirements. For a persistent change use
`animation.patch` with `op="check"` and a `check` table. Omit `index` to
append or supply the zero-based index to update. Use `op="removeCheck"` with
an index to delete. Publish or save the edited draft as usual.

Use `animation.analyze` for the full report, or `animation.path` for the point
samples, distance and peak speed. Supply a Stage `owner` and optional `links`
for world measurements. The report's `point` and `target` select its path.
Each stored check has its own point and target.

**Compare** and `animation.compare` evaluate a variation with the current
draft's checks, or a common supplied list. A regression means a previously
passing check failed. An improvement means a failing check passed.
Travel, speed and duration deltas are candidate minus baseline. Maximum point
separation uses equal fractions of each clip's duration, so different lengths
are comparable. Its `phase` ranges from zero to one.
