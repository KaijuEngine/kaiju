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
and increasing the spark rate to 50. Raise the spark capacity to 120 so the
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
| `rate` | Positive births per second. Fractional births carry across ticks. |
| `lifetime` | Positive minimum and maximum seconds, up to 3,600. |
| `offset`, `radius` | XYZ displacement from the emitter and radius of a uniform horizontal disc. Zero radius emits from a point. |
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
next mutation.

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

The 100,000-sprite workload met the initial 0.5 ms target. The million-sprite
workload exceeded the 3 ms target. At this scale the simulation touches
72 MB of sprite and lifetime records per tick before frame capture.
Measure memory traffic and worker scaling before adding architecture-specific
kernels.

In a separate debug/editor Vulkan run at 1280×720, the campfire scene recorded
zero Go heap allocations, bytes allocated and collections over 360 warmed
frames. This measures the running scene. Compilation, registration, source
reload, video recording and driver memory allocation are outside that check.
