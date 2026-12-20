# Inspect game audio

Use **Stage → View → Game Audio Monitor** after launching an instrumented game
from this editor. Choose **Run with live preview** or run the current stage
with `aiDriver=true`. The monitor connects to the most recent successful
instrumented launch. Reopen it to switch to a new game. With MCP, use
`actions.run("stage.audioMonitor")` in the attached editor to open the same panel.
Dismiss it with `actions.run("stage.closeAudioMonitor")` in a separate call.

### Find a silent cue

1. In Stage, select the sound or music component and use **Audition audio**.
   This plays the clip directly. A successful audition checks the asset and
   editor device. It bypasses gameplay triggers and spatial attenuation.
2. In the game monitor, check the backend, category volumes and voice counts.
   A silent mixer may still report playing voices. **Sources** shows the
   current state of each Stage binding, the configured trigger or autoplay,
   clip ID, voice handle, stream time in seconds and gain. A failed binding
   shows the failure reason even if the clip could not load. Active direct
   mixer voices appear after the Stage sources, labeled **direct sound** or
   **direct music**.
3. Switch to **Recent events** and perform the game action. The newest
   transitions appear first with their simulation tick. Use **Freeze** to
   hold the display without pausing the game. The monitor combines up to 128
   Stage and 128 direct events, including short sounds that already finished.
   Events from different histories at the same tick have no defined relative order.
4. Use the **Master**, **Music** and **Sound** controls to attenuate the
   running game's mix in 10% steps. Gain is linear. **Reset mix** restores
   unity. Changes last until reset or game exit, including while the monitor
   is closed. The game retains its own volume, mute state and fade controls.
   Speaker volume is unchanged.

A voice's reported gain is the source level times the current category gain
and the master and category diagnostic multipliers. Check the source radius
and camera position for spatial sounds. A positive gain or advancing
stream time cannot verify audible speaker output.

## Game automation

Inspect `session` first. Require game mode with the `game.audio` capability.
The operations below are available on instrumented builds. To query a
standalone instrumented game with the CLI, run
`kaiju inspect game.audio --attach --port 7777`. For an editor launch use
the port and job ID from the [build job](automation_mcp.md#build-and-play-from-the-attached-editor).

When a launch uses `startPaused=true`, the driver can accept requests
before the first simulation tick initializes Stage bindings. If the source
list is unexpectedly empty, run `kaiju.game.step(1)` and inspect again.
Allow more ticks for game-specific loaders. Count these startup ticks in
any fixed-frame checkpoint route. Moonlight showed all seven bindings and
one music voice after four ticks.

This example assumes a Stage sound with Trigger set to `loot` and a
gameplay handler that calls `stageaudio.Trigger(entity, "loot")` when E
is pressed. It tests actual playback through gameplay. Allow enough
ticks to cover the source's configured delay.

```lua
local game = kaiju.game
assert(kaiju.supports("game.audio"))
local before = game.audio{}
game.press("E")
local after = game.audio{trigger="loot", after=before.cursor}
assert(not after.historyLost, "poll game.audio more frequently")
for _, event in ipairs(after.events) do
    assert(event.event ~= "failed", event.error)
    if event.event == "started" and event.voice ~= 0 then
        return {clip=event.clip, tick=event.tick, gain=event.gain}
    end
end
error("no loot voice started")
```

`game.audio{}` is read-only. The optional `id` matches an exact entity ID or
name. Use the ID to avoid ambiguous names. The optional `trigger` matches an
exact nonempty Stage trigger and excludes direct playback. Both filters apply
to current state and events. The optional `limit` is 1–500, default 100,
applied independently to Stage sources and direct voices. `truncated` flags additional sources. The
event history has its own fixed bound. `after` is a nonnegative sequence
number, default zero. The returned `cursor` is global to this host, including
events outside the filter. Use a separate poll cursor per filter.
`historyLost` is true for an expired or future cursor.

| Field | Meaning |
| --- | --- |
| `backend` | Current game backend or `unavailable` |
| `mixer` | Game levels `music`, `sound`, live counts `musicVoices`, `soundVoices`, and diagnostic multipliers `trim.master`, `trim.music`, `trim.sound`. Omitted without a device. Counts include direct mixer voices. |
| `sources` | Current Stage bindings. Each has `instance`, `id`, `name`, `kind`, `clip`, `trigger`, `entityActive`, `loop`, `decoded`, duration `seconds`, `delay`, `remaining`, `radius`, `volume`, `gain`, `pending`, `playing`, `voice`, `streamTime` and optional `error`. |
| `events` | Chronological Stage transitions with source fields at the time, `sequence`, simulation `tick` and `event`. Stopped and finished events retain the old voice handle. |
| `direct` | Direct mixer `voices`, `events`, `cursor`, `historyLost` and `truncated`. Pass `directAfter` to poll this separate history. |

Stage emits `loaded`, `requested`, `started`, `inactive`, `stopped`,
`finished` and `failed`. Trigger requests for the same binding within
a tick coalesce. The trace records requests consumed by the host. A
misspelled trigger that matches no binding returns false from
`stageaudio.Trigger` and emits no request. A delayed or paused source can
be pending. Device playback and simulation ticks advance independently.

### Direct mixer calls

Instrumented games automatically trace direct calls such as `Audio.Play`,
`PlayWithGain`, `PlaySound`, `PlaySoundWithGain`, `Play3D`, `PlayMusic` and
`PlayMusicVoice`. Stage playback remains exclusively in the top-level history.
The two cursors advance independently so a burst of direct sounds cannot
overwrite Stage events.

```lua
local game = kaiju.game
local before = game.audio{}
game.press("E")
local after = game.audio{after=before.cursor, directAfter=before.direct.cursor}
assert(not after.direct.historyLost, "poll direct voices more frequently")
return {active=after.direct.voices, changes=after.direct.events}
```

Each direct voice has a `voice` handle, `clip` key, `kind` (sound or music),
`loop`, relative `volume`, effective `gain` before spatial attenuation,
`streamTime` and `playbackPosition` in seconds. Read world `position` when
`spatial` is true. To include an entity's `id` and `name` at playback time,
use a source label with `PlayWithGain`, `Play3D` or `PlayMusicVoice`.

```go
source := host.Audio().ForSource(string(entity.Id()), entity.Name())
voice := source.PlayWithGain(clip, 0.8)
```

Direct events include `sequence`, simulation `tick`, `event` and voice details.
`started` reflects initial settings. Poll active voices for later changes.
`stopped` records an explicit stop or unload. `finished` records when the
host observes a voice ended or was stolen. Its times are the last sampled
values and may be zero for a short sound. `failed` includes an `error`
for a missing cached key, invalid playback request or rejected voice.
Loading a clip alone and skipping a muted or zero-gain cached one-shot
produce no direct playback events.

### Temporary mix changes

Use `kaiju.game.audio_mix{music=0, sound=1, master=0.5}` to isolate sound
effects. Supply any subset of the three linear multipliers in 0–1.
Use `kaiju.game.audio_mix{reset=true}` to restore unity. When inspecting
an existing session, save `game.audio{}.mixer.trim` before adjustment
and restore it with `game.audio_mix(saved)`. The command cannot raise a
category beyond the game's own level or unmute the game.
