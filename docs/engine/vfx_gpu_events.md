# GPU event graphs

Open [Echo Crown](../examples/vfx/echo-crown.vfx) in the VFX workspace.
The ring emits 4,000 particles per tick at 60 Hz. At half life each
particle sends one spark west. At death it sends two sparks east. The
trails feed a single afterglow layer with two incoming rules.

```json
{
  "name": "Afterglow",
  "capacity": 720000,
  "eventBudget": 12000,
  "lifetime": [1, 1],
  "events": [
    {"source": "West", "on": "death", "count": 1, "inheritVelocity": 0.45},
    {"source": "East", "on": "threshold", "threshold": 0.84, "count": 1, "inheritVelocity": 0.36}
  ],
  "spread": [0.54, 0.56, 0.46],
  "acceleration": [0, -3.3, 0],
  "appearance": {"shape": "spark", "color": ["#ffdd86", "#ff7398"], "size": [0.005, 0.002]}
}
```

Hide the first three layers to inspect the afterglow in isolation.
Increase `inheritVelocity` on the second rule to carry the eastern
trail farther. To make both trails shed sparks immediately, change
both rules to `birth` and remove `threshold` from the second rule.

## Budgeting

Size `eventBudget` for the busiest tick. Echo Crown needs 4,000 west
and 8,000 east births each tick once the ring fills. A one-second
afterglow needs 12,000 × 60 slots at full density. The default budget
is the smaller of capacity and 4,096. A low budget can starve a later
source even if the receiver still has free slots.

Each layer can combine up to 16 incoming rules with a rate and bursts.
Named triggers reserve event budget first. Scheduled births get slots
first, followed by triggers and then particle events. Overflow increments
`Dropped`. A downstream rule only sees accepted births. Source order
follows the plan's dependency order, so sources can appear after their
receivers in the file. The compiler rejects cycles.

## Selecting the GPU path

Use `effects.New` or `effects.Reserve` for automatic selection. Every
layer in a connected event graph must have at least 16,384 slots for
automatic selection. `effects.ReserveGPU` also considers smaller graphs.
Check `Playback.GPULayer(i)` for the selected backend. Each connected
graph runs entirely on one backend. Other layers select independently.

- Use fixed lifetimes and world space throughout. Each layer must also
  meet the [ordinary GPU requirements](../editor/vfx.md#gpu-execution).
- Connect layers with `birth`, `threshold` or `death`. Sources and
  intermediate layers must be analytical, with constant acceleration,
  no motion stack and no wind response. They can live up to 4,096 ticks.
  The last generation may use wind, bound acceleration and any motion
  operation except flocking within the 240-tick stateful limit. This
  includes spline guides, morph targets and vector fields.
- Rates, bursts and named triggers can start a new lineage at any layer.
  A receiver with a particle source needs a fixed offset. Appearance
  controls can vary independently.
- Distance events, collisions, strips, variable lifetimes and unsupported
  motion keep the connected graph on the CPU.
- A graph reserves one GPU stream per layer per pool slot. The pool
  allows 64 individual streams and 262,144 history records (8 MiB)
  shared across layers. Packed graph tables and ancestor windows count
  toward this limit. Long chains of late events can exhaust history
  before they exhaust streams.

## Device-resident scheduling

Check `Playback.GPUEventSchedule(i)` to see whether a GPU layer also
runs its scheduler on the device. Echo Crown uses this path throughout.
For a graph that already meets the GPU requirements above, use these
settings to keep event scheduling on the GPU.

- Author constant rates in multiples of 60 particles per second.
  Delays, finite durations and one-shot bursts are supported. Continuous
  rates can loop. Keep named triggers, rate bindings, attachments and
  repeating bursts out of the connected component.
- Give each layer enough capacity for its busiest lifetime window after
  event budgeting. Event requests can exceed the budget. The device
  clips each contribution in dependency order. A later generation only
  receives events from the accepted particles.
- The compiler allows up to 256 changes in demand across the component,
  including tick zero for each layer and changes propagated through
  delayed branches. Long constant sections take a single entry.

The compiler resolves the topology, calculates when demand can change
and checks peak capacity. Each layer uploads one program containing
direct demands, parent references and budgets. On first use, a compute
workgroup evaluates the graph in dependency order and caches the accepted
birth rates and 64-bit serial prefixes in device memory. Each rendered
frame the workgroup reconstructs the current birth windows in parallel
and writes an indirect dispatch command for simulation. Skipping frames,
changing cameras and hiding intermediate layers require no GPU catch-up
loop. Stop suppresses future births while existing particles drain.

The host still supplies the clock, emitter transforms, external forces
and optional view density limits. It answers `Live`, `Dropped` and
`Finished` from separate compile-time prefixes without traversing
routes at runtime. No accepted counts or serials are uploaded and no
device readback is needed during playback.

If these scheduling conditions fail, the entire GPU component keeps
host scheduling. Each fixed tick the host sums counts per rule from
bounded birth histories and applies budgets. This handles dynamic
emission and cases where running out of slots changes future demand.

## Particle simulation

On the GPU each child selects the contributing rule and parent serial
from its rank within the accepted births. A compute invocation walks
one path back through the graph, reproducing the original spawn
distribution, acceleration, offsets and velocity inheritance. Death
uses the parent's last live position. An age threshold reached on the
death tick also uses that position. Hidden layers and expired ancestors
need no dispatch for a visible child to find its launch state.

The pool retains only the histories required by the longest downstream
delay plus the receiver lifetime. A shared ancestor appears once per
receiver, even if several branches reach it. Rendering snapshots those
histories before a lease can be reused. Restarting a lease cannot alter
an already captured frame.

### Custom renderers

`Plan.NewGPUPool` keeps host scheduling for custom renderers.
`GPUStream.Parent` identifies an opaque graph. Reserve
`GPUStream.EventTicks()` additional `GPUTick` records, call
`GPUStream.PackEvents` immediately after copying the ordinary history,
and upload the number of extra records it returns. The matching event
shader expects the table directly after the used history. Immutable
motion points start after the full reserved history and event table.
Kaiju's Vulkan renderer handles this automatically. Existing effect
JSON and the playback API are unchanged.

To opt into device scheduling use `Plan.NewResidentGPUPool`. A nonempty
`GPUStream.Plan.Schedule` requires `GPURequirements.ScheduleWords`
additional 32-bit words in binding 0, after the padded motion points.
Upload the program once per device allocation and preserve its results
between frames. Its history records contain transforms and forces only.
Follow `packVFX` for the temporary header fields. Dispatch one workgroup
of `vfx_schedule.comp` before simulation, make its writes visible to
compute shader reads and indirect command reads, then dispatch the
ordinary simulation kernel indirectly from byte 20 of binding 1.

## Verification

From `src` on Windows with a Vulkan driver, run the graph tests and
build the editor, then launch the rendered test from the repository root.

```powershell
$env:CGO_ENABLED = '0'
go test -count=1 ./vfx -run TestGPUEvent
$env:KAIJU_TEST_VULKAN = '1'
go test -count=1 ./rendering -run TestVFXEvent
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
$env:KAIJU_VULKAN_VALIDATION = '0'
.\kaijuengine.com.exe -integrationtest=vfx-event-graph
```

The readback tests check seeded launches across serial rollover, a
five-layer graph with two branches and a join, history wrap, restart,
and analytical and stateful descendants. The scheduler test compares
the device-built directories with the host reference after budget
clipping, skipped frames, stop, restart and checkpoint restoration.
It also covers tick rollover and fan-out exceeding 32-bit arithmetic.
The rendered test asserts
that all four layers use the device scheduler. It warms up for
180 frames and measures 240 frames at 1,020,000 live particles. It checks
for drops, Go allocations and collections, writes
`integration_test_vfx_event_graph.png` and hides the ancestors for
120 frames to check that the final layer still draws.

On an RTX 4080 SUPER at 1280 × 720 the three run means with device
scheduling were 0.984, 0.995 and 0.981 ms per rendered frame, with
zero Go allocations and zero garbage collections in each measured
interval. These are wall
times for this effect on a shared workstation. They include rendering
and can vary with other work on the machine.
