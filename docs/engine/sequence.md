# Playing typed sequences

A Stage entity with a **Sequence** component controls one timeline. The component
keeps a library of clips and the ID of the root clip. Use a separate controller
entity for a scene that coordinates actors, cameras, sound and UI. For a single
actor, place the component on that actor and leave the target empty.

Existing [transform timelines](automation_animation.md) keep their clips and
controls. A sequence can animate different properties on the same actor. Give
each property a single owner during playback.

## Targets and keys

A track addresses a Stage entity by its stable ID. An omitted target refers to
the controller, or to the target supplied by a parent clip. Each key has a time
in seconds and a typed value. Times increase strictly within a track.

| Property | Key value |
| --- | --- |
| `transform.position`, `transform.rotation`, `transform.scale` | Three numbers, using Stage position, Euler degrees and local scale |
| `sprite.region`, `sprite.variation`, `sprite.layer` | Stable sprite document ID for the selected region, variation or layer. Empty restores the default choice. |
| `sprite.tint`, `sprite.opacity` | RGBA multiplier, or opacity from 0 to 1 |
| `sprite.material` | Material Content ID, or an empty string for the built-in sprite material |
| `sprite.rigClip`, `sprite.rigPose` | Stable clip or pose ID in the selected [sprite rig](sprite_rig.md). Use stepped keys and an empty string to clear the choice. |
| `sprite.rigTime` | Clip time in seconds. Set Rig Speed to 0 so the sequence controls the clock. |
| `sprite.rigBlend`, `sprite.rigAdditive` | Weight from 0 to 1 for the blend or additive clip selected in Stage. |
| `material.PARAMETER` | An exposed Material Studio input on a mesh, matched by its parameter ID |
| `camera.fov`, `camera.width`, `camera.height` | Perspective angle in degrees or positive projection dimensions |
| `light.color`, `light.intensity` | Diffuse RGB, or nonnegative intensity |
| `audio.volume` | Gain from 0 to 1 on an entity with one sound or music source |
| `audio.play` | Trigger name on a sound or music component |
| `event` | Event name delivered to the controller's listeners |
| `ui.ID.reveal`, `ui.ID.opacity`, `ui.ID.portrait` | Progress from 0 to 1 on an element of the target UI document, by HTML ID |
| `component.COMPONENT_ID.FIELD` | Value matching an explicitly animatable component field |

A game component opts in per exported field. For example,
`Power float32` can carry the tags `field:"energy" animatable:"true" clamp:"0,0,1"`.
The track uses the registered component ID and the stable key `energy`. A target
needs one live instance of the component. Use a component field for designer
tuning, leaving runtime state private.

Continuous values interpolate linearly by default. Use `smooth` for eased
endpoints and `step` to hold a key until the next one. Strings and booleans step
automatically. Choose `step` explicitly for integer and enum fields. A
`bezier` position segment uses the first key's `out` and the next key's `in`
as absolute control points in the same coordinates as the position.

## Reusing motion

This document moves the controller in an arc. Add a `target` to a child to
apply the same motion to another entity. An explicit target inside a clip
stays bound to that entity.

```json
{
  "root": "shot",
  "autoplay": true,
  "clips": [
    {
      "id": "shot",
      "name": "Arrival",
      "duration": 2,
      "speed": 1,
      "mode": "once",
      "children": [
        { "clip": "enter", "start": 0, "speed": 1 }
      ],
      "tracks": [
        { "property": "event", "keys": [{ "time": 1, "value": "arrived" }] }
      ]
    },
    {
      "id": "enter",
      "name": "Entrance",
      "duration": 1,
      "speed": 1,
      "mode": "once",
      "tracks": [
        {
          "property": "transform.position",
          "keys": [
            { "time": 0, "value": [-4,0,0], "interpolation": "bezier", "out": [-3,1,0] },
            { "time": 1, "value": [0,0,0], "in": [-1,1,0] }
          ]
        }
      ]
    }
  ]
}
```

Each child inserts one pass at its start time. Its speed multiplies the
referenced clip's speed. The pass must fit inside the parent. Cycles, missing
clips and overlapping writes to the same property fail validation. Consecutive
clips can share a boundary, where the later clip takes over. The first and last
keys hold outside their keyed interval, including before a delayed entrance.
The root mode controls repetition for the entire sequence.

## Seeking, replay and events

- **Play** starts or resumes simulation-time playback. A new play or replay
  sends time-zero cues once. Replaying a finished `once` clip starts at zero.
- **Seek** pauses at the exact clip time, including its endpoint. It samples
  properties silently. Moving past an event, seeking backward or seeking to zero
  never fires cues. Resuming after a seek proceeds forward from that time.
- **Loop** sends every crossed cue, including the endpoint followed by the
  next turn's zero. **Ping-pong** sends cues on the reverse leg in reverse
  order. It sends each turning point once.
- Audio cues request playback on matching sources. Multiple requests to the
  same source within one simulation update coalesce. Pausing a sequence
  leaves the current pose and already playing sounds in place.
- The controller pauses advancement when inactive. A missing target, removed
  component, conflicting player or gameplay write to a bound field stops
  playback with a diagnostic. A rigid body, Transform Tween or transform
  timeline reserves its entity's transform. A sprite frame clip reserves the
  sprite selection. Opacity and tint can still animate independently.

Use `engine_entity_data_sequence.SequenceFor(entity)` on the host thread.
The player's `OnEvent` delivers a `sequence.Cue` with the property, target,
time and value. Read `Err()` after playback stops unexpectedly.

For a sequence with autoplay disabled, attach listeners after loading Stage
and before the first play so the game receives time-zero cues. Call the
returned cleanup function when the listening game component is destroyed.

```go
package example

import (
    "errors"
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/systems/sequence"
    controller "kaijuengine.com/engine_entity_data/engine_entity_data_sequence"
)

func Play(e *engine.Entity, onCue func(sequence.Cue)) (func(), error) {
    p := controller.SequenceFor(e)
    if p == nil {
        return nil, errors.New("missing sequence")
    }
    id := p.OnEvent.Add(onCue)
    cancel := func() { p.OnEvent.Remove(id) }
    if err := p.Play(); err != nil {
        cancel()
        return nil, err
    }
    return cancel, nil
}
```

## Game driver

The game driver checks for a sequence, a transform timeline, then a sprite
frame clip. Select `kind="sequence"`, `"timeline"` or `"sprite"` on the
playback calls to address a specific player. Each player has its own clock.

```lua
local g = kaiju.game
g.pause()
local state = g.seek{id="Director", kind="sequence", time=0.5}
g.play{id=state.id, kind="sequence"}
g.step(6)
return g.pause_timeline{id=state.id, kind="sequence"}
```

Sequence results include `samples`, a cumulative `eventCount`, the most
recent `lastEvent` when available and any playback `error`. Sprite results
include the current `frame` with its region and attachment points.
