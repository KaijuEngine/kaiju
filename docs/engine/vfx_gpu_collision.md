# GPU collisions

Open [Ember Rain](../examples/vfx/ember-rain.vfx) in the VFX workspace and
choose **Floor** in the environment menu. Copper trails bounce and coals
slide on the preview floor. Choose **Empty** and
restart playback to see the embers fall freely. In a stage, the same effect
can hit visible opaque meshes without any physics bodies.

## Author a contact

In **Collisions**, choose **Opaque depth**, then **Bounce** or **Slide**.
The editor starts a new depth collider at 50% restitution. A layer in a
`.vfx` file needs an explicit response because the file default is `kill`.

```json
"collision": {
  "shape": "depth",
  "response": "bounce",
  "restitution": 0.58,
  "friction": 0.21
}
```

Each simulation tick sweeps the particle center from its previous to its
next position. A bounce retains a fraction of incoming normal speed. A slide
consumes the remaining tick along the surface. Friction removes a fraction
of tangential speed per contact. Both fractions range from 0 to 1.

| Choose | Use for | Contact surface |
|---|---|---|
| `plane` | Rain on a floor or sparks hitting a wall | World-space `center` and `normal`, default +Y |
| `sphere` | Shields and round obstacles | World-space `center` and positive `radius` |
| `box` | Ledges and rectangular barriers | World-space `center` and positive XYZ `halfExtents` |
| `depth` | Local detail on visible scenery | The current camera's opaque depth image |
| `scene` | Gameplay, physics bodies and terrain | Synchronous CPU [scene query](../editor/vfx.md#choose-a-collision-surface) |

Primitive contacts are independent of the camera and share simulation
across views. A particle starting inside a primitive can escape. Depth
contacts reserve independent state per camera. Transparent surfaces,
occluded geometry, points behind the eye and off-screen areas have no
usable depth. A segment samples up to nine surface patches. Fast particles
can miss thin features and depth discontinuities can give false normals.
When replaying missed ticks the shader uses the latest visible surfaces,
so moving objects and camera edits can change the result. Restart the
effect after changing the preview floor or camera to replay a shot.

## Execution and fallback

- Eligible standalone world-space layers can bounce or slide for up to
  240 ticks of lifetime (four seconds). Fixed and variable lifetimes use
  the same survivor directory. Every collision layer costs one compute
  group per lease. Flocking, strips and other unsupported GPU features
  cannot use this path.
- Automatic selection considers primitive layers with at least 16,384
  slots. Use `effects.ReserveGPU` to include smaller primitives. Choosing
  `depth` opts in even for a single particle. Check `playback.GPULayer(i)`
  or `kaiju.vfx.current().execution` for the selected backend.
- Kills, triggers and colliders connected to event graphs run on the CPU.
  This keeps particle counts and event positions available during the
  simulation tick without waiting for a graphics readback.
- CPU playback of `depth` uses the same cast as `scene`. Engine playback
  defaults to active stage physics. Bind `SetCollisionQuery` to a custom
  terrain or CPU depth provider if needed. An unbound player passes
  through. Use `scene` to force the query on every device.
- Primitive dispatches use `vfx_collision.comp.spv`. Depth dispatches need
  `vfx_depth.comp.spv` and a sampleable single-sample, nearest-filtered
  `opaque.depth` image. Missing device support or modules select CPU
  playback during reservation. The depth image stays on the device.

## Reproduce the checks

Run from `src` in PowerShell with Vulkan available.

```powershell
$env:KAIJU_TEST_VULKAN = "1"
go test ./vfx ./rendering -run 'Test(GPUCollision|VFXCollision|VFXVariableReadback)' -count=1
go test -tags="debug,editor,filedrop,rawsrc" ./editor/editor_workspace/vfx_workspace -run 'Test(GPUCollisionExample|PreviewFloor|InspectorEvents)'
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
.\kaijuengine.com.exe -integrationtest=vfx-depth
```

The readback test checks primitive contacts against CPU trajectories
through dropped frames, restart and lease reuse. The rendered test compares
additive and weighted particle positions before and after removing a mesh
with no physics body.
