---
title: VFX preview | Kaiju Engine Editor
---

# Preview a windblown campfire

Open **VFX** to start the built-in campfire. Pause the effect to inspect a frame,
reverse the wind to see the plume change direction, or restart to replay the
same sequence. Restart keeps your current wind. **Load campfire** restores
the authored values.

## Make your own variation

Copy [campfire.vfx](../../src/vfx/campfire.vfx) into your project's
`Content` folder and open the imported effect in the Content workspace.
Keep VFX open while you or an AI edits the project copy. The preview watches
the source every 250 ms. A valid change starts a new simulation. If compilation
fails, the previous effect keeps playing and the editor logs the error.
The built-in demo is embedded at build time and has no watched source.

Try changing `wind` to `[-1, 0, 0]`, reducing the smoke opacity keys by half,
and increasing the spark rate to 50. Raise the spark capacity to 136 so the
longest-lived sparks have room. Each layer has its own stream of random numbers
derived from the effect seed and layer name, so edits to smoke leave the
other layers reproducible.

Drag an effect asset onto a stage to place it. The effect follows the entity's
world position. Previously emitted sprites stay in world space. The campfire's
firelight is a glow sprite. The logs, stones and forest in the integration
scene are test geometry and are separate from the effect.

## Version 1

An effect is a JSON object with a name, version, optional seed and wind, and
one or more uniquely named layers. The old emitter array format and stage
binding were removed. Reauthor existing effects and replace their bindings.

```json
{
  "version": 1,
  "name": "Drifting sparks",
  "seed": 715,
  "wind": [1.2, 0, 0],
  "layers": [{
    "name": "Embers",
    "capacity": 80,
    "rate": 32,
    "lifetime": [0.58, 2.4],
    "radius": 0.28,
    "velocity": [0, 2.2, 0],
    "spread": [0.75, 0.91, 0.44],
    "acceleration": [0, -1.2, 0],
    "windResponse": 0.75,
    "appearance": {
      "shape": "spark",
      "size": [0.036, 0.022, 0.004],
      "aspect": 3.2,
      "color": ["#ffda68", "#ff760b", "#ef2302"],
      "opacity": [1, 0.88, 0],
      "emission": 2.6
    }
  }]
}
```

| Field | Meaning |
|---|---|
| `capacity` | Maximum live sprites. Excess births are dropped without a backlog. |
| `rate` | Births per second. Omit or use zero for burst-only layers. Fractional births carry across ticks and loops. |
| `lifetime` | Positive minimum and maximum seconds, up to 3,600. |
| `offset`, `radius` | XYZ displacement from the emitter and radius of the spawn shape. Zero radius emits from a point. |
| `emission.shape` | Uniform XZ `disk` (default), XZ `ring`, `sphere` surface or solid `ball`. |
| `velocity`, `spread` | Initial XYZ units per second and independent random half-ranges. |
| `acceleration`, `windResponse` | XYZ units per second squared plus the effect wind multiplied by the layer response. |
| `appearance.shape` | Procedural mask, one of `flame`, `glow`, `smoke`, or `spark`. Flames and sparks follow projected velocity. |
| `appearance.texture` | Optional project texture ID. Its red channel multiplies the procedural mask. |
| `appearance.size`, `aspect` | Width keys in world units and height divided by width. Default aspect is 1. |
| `appearance.color`, `opacity` | RGB hex keys and optional opacity keys from 0 to 1. Default opacity is 1. |
| `appearance.emission` | RGB multiplier. Omitted or zero uses 1. |

The compiler bakes each curve from 1–256 evenly spaced linear keys across
particle age. A plan supports up to 128 layers and 1,048,576 reserved sprites.
The simulation advances at 60 Hz and limits catch-up to 250 ms per call.

## Timing and motion

For a pulse of orbiting embers, add this layer to the `layers` array.
The first 32 embers rise from a ring and a second wave follows 0.2 seconds
later. The upward velocity carries them along the vortex axis.

```json
{
  "name": "Orbiting embers", "capacity": 48, "lifetime": [0.8, 1.45],
  "radius": 0.62, "velocity": [0, 1.1, 0], "spread": [0, 0.25, 0],
  "emission": {
    "shape": "ring", "delay": 0.15, "duration": 2, "loop": true,
    "bursts": [{"time": 0, "count": 32}, {"time": 0.2, "count": 16}]
  },
  "motion": [
    {"type": "vortex", "axis": [0, 1, 0], "strength": 3.4},
    {"type": "turbulence", "frequency": 2.8, "speed": 1.1, "strength": 0.8},
    {"type": "drag", "strength": 0.18}
  ],
  "appearance": {
    "shape": "glow", "size": [0.04, 0.12, 0.01],
    "color": ["#fff3ff", "#c566ff", "#572bfb"], "opacity": [1, 0.9, 0],
    "emission": 2.4
  }
}
```

`emission.delay` runs once. Each cycle begins at time zero and ends before
`duration`. Omit duration for continuous emission. Set a positive duration and
`loop: true` to repeat. A burst adds its count to any continuous births on
that tick. Times are seconds rounded to the nearest tick, with a minimum of
one tick for a positive duration. Bursts must precede the end of the cycle
after rounding. A layer with just bursts and no loop plays once. Already
emitted particles live out their lifetimes when the schedule ends.

Up to 16 motion operations run in order before acceleration and wind.

| Operation | Controls |
|---|---|
| `vortex` | Signed `strength` in radians per second. Sets orbital velocity around `axis` through the current emitter plus offset, preserving velocity along the axis. Use a nonzero radius or displacement. |
| `turbulence` | Smooth world-space gusts. `strength` scales acceleration, `frequency` is cells per world unit, and optional signed `speed` is drift in cells per second. An optional integer `seed` varies the field within a layer. |
| `drag` | Exponential damping per second. A `strength` of 0.693 halves free velocity each second. |

## Go playback

Compile once with `vfx.Parse` for JSON, `vfx.Compile` for Go definitions, or
`effects.Load(host, id)` for imported content. Reserve the number of concurrent
plays you need. The rendering pool has a total budget of 1,048,576 sprites.
Call pool and playback methods on the host thread.

```go
// Import kaijuengine.com/engine/effects, kaijuengine.com/vfx and kaijuengine.com/matrix.
plan, err := vfx.Campfire()
if err != nil {
    return err
}
pool, err := effects.Reserve(host, plan, 8)
if err != nil {
    return err
}
host.OnClose.Add(pool.Close)

fire, ok := pool.Acquire()
if ok {
    fire.Attach(entity)
    fire.SetWind(matrix.Vec3{1.2, 0, 0})
    entity.OnDestroy.Add(fire.Close)
}
```

A lease ends at `fire.Close()`. Stale leases cannot change a later playback.
A standalone effect can use `effects.New(host, plan)`. For manual playback,
call `Step(dt, origin)` instead of attaching an entity. For GPU-free simulations
use `plan.NewPool(count)`, acquire a player, inspect `Sprites(i)` and
`Dropped(i)`, then call `Release()`. Borrow the sprite slice only until the
next mutation. Call `Stop()` to cancel future births and continue stepping
until `Finished()` returns true. One-shots also finish naturally. Return the
lease explicitly or call `Restart()` to play it again.

`effects.Reserve` uses the host's worker pool. A standalone CPU pool runs
serially unless you call `pool.SetThreads(threads)` with a started
`*concurrent.Threads`. Call from outside worker jobs and finish stepping
before shutting down the workers. Pass nil to switch back to serial execution.
The fixed tiles keep random draws and compaction order independent of worker
count. Small layers stay on the calling thread. On amd64, layers without
motion operations can use SSE2 for wind, acceleration, retirement and curve
sampling. Use `go test -tags=purego ./vfx` to exercise the portable fallback.

## Reproduce the checks

From the repository root in PowerShell with Go 1.27 and the Vulkan SDK installed, run

```powershell
$env:CGO_ENABLED = '0'
Set-Location src
go test ./vfx ./engine/effects ./rendering
go test ./vfx -bench . -benchmem -count=5
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
.\kaijuengine.com.exe -integrationtest=campfire
.\kaijuengine.com.exe -integrationtest=campfire-alloc
.\kaijuengine.com.exe -integrationtest=effect-preview
```

The campfire test writes `campfire.png`. Set `KAIJU_CAMPFIRE_VIDEO` to a
fresh MP4 path to record the wind reversal with FFmpeg. The allocation test
warms 120 frames and measures 360 complete rendered frames, including a wind
change. The editor test changes an imported source in an isolated project
and writes `effect-preview.png`. CPU benchmarks measure one tick with births,
deaths, motion, curve sampling and sprite preparation. They exclude graphics
submission and GPU time.

## Phase 1 baseline

Measured on Windows amd64 with Go 1.27.0, CGO disabled and a Ryzen 9 7900X.
The CPU results are medians of five runs of the commands above, using a
single simulation thread. The two population tests continuously replace
one second of uniformly aged sprites at the specified rate.

| Workload | CPU time per tick | Observed range | Heap allocations per tick |
|---|---:|---:|---:|
| Five-layer campfire | 1.072 µs | 0.993–1.219 µs | 0 |
| 100,000 live sprites | 0.386 ms | 0.365–0.437 ms | 0 |
| 1,000,000 live sprites | 5.674 ms | 4.402–6.108 ms | 0 |

## Phase 2 results

The same machine and five-run method yielded the following CPU times with
SSE2 enabled. Each population test creates one layer with continuous births
and retirements. The automatic path uses the host's worker configuration.
It runs the 100,000-sprite ballistic layer inline and schedules eight chunks
at one million sprites on this machine.

| Workload | Median per tick | Observed range | Heap allocations per tick |
|---|---:|---:|---:|
| Campfire with turbulence, drag and bursts | 5.368 µs | 5.320–5.486 µs | 0 |
| 100,000 fixed lifetime, automatic | 0.156 ms | 0.140–0.179 ms | 0 |
| 1,000,000 fixed lifetime, serial | 3.620 ms | 3.546–3.776 ms | 0 |
| 1,000,000 fixed lifetime, automatic | 1.793 ms | 1.510–2.133 ms | 0 |
| About 1,008,000 variable lifetime, automatic | 1.728 ms | 1.525–1.862 ms | 0 |

The fixed-lifetime million-sprite median improved by 3.16× over Phase 1.
The variable test emits one million sprites per second, with lifetimes from
0.5 to 1.5 seconds rounded up to whole simulation ticks. These are ballistic
tests. The campfire now evaluates spatial turbulence on three layers, which
increases its cost relative to the original campfire. Measure effects using
the motion stack separately from the ballistic path.

In a separate debug/editor Vulkan run at 1280×720, the campfire scene recorded
zero Go heap allocations, bytes allocated and collections over 360 warmed
frames. This measures the running scene. Compilation, registration, source
reload, video recording and driver memory allocation are outside that check.
