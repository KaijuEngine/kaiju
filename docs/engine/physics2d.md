# 2D physics

Use a **Shape 2D** component by itself for pointer targets. Add **Body 2D**
on the same Stage entity to make it participate in the XY simulation. Each
body requires one shape. A [tile layer](tilemap.md) can instead contribute
its own static composite collider. Keep input, movement rules and responses
to contacts in project components.

## Body settings

| Kind | Motion | Geometry |
| --- | --- | --- |
| `static` (default) | Stays at the authored transform | Closed outlines, edges or chains |
| `kinematic` | Follows world velocity and can push dynamic bodies | Same as static |
| `dynamic` | Responds to gravity and collision impulses | One closed convex shape |

The binding projects the entity's world transform onto XY, including scale,
rotation and reflection. It preserves Z on writeback. Avoid singular XY
transforms. Physics uses polygonal outlines for circles and capsules.
Rotation is authored, with no torque or angular impulse.

- Set **Layer** to one or more category bits and **Mask** to the categories
  this body accepts. Both masks must include a bit from the other body's
  layer. Layer defaults to 1 and Mask to all 32 bits. Mask 0 ignores all
  contacts. A ray can still query that layer.
- Enable **Trigger** to collect contacts without applying impulses. A dynamic
  body can interact with every kind. Kinematic bodies can also enter triggers.
  Two static bodies never produce contacts with each other.
- Enable **OneWay** on solid static or kinematic surfaces to block approaches
  from above. The solver tests upward normals (Y at least 0.5), the previous
  support point and relative velocity. Approaches from below pass through.
- **Velocity** is in world units per second. **GravityScale** multiplies
  world gravity, which defaults to (0, −9.81). Dynamic **Mass** must be
  positive. A pair uses the greater **Restitution** (0 to 1) and the
  geometric mean of the two nonnegative **Friction** values.

## Runtime and queries

`host.Physics2D()` returns the host's `engine/systems/physics2d.World`.
Gameplay fixed updates run before the world advances. They read contacts
from the previous tick and can set velocity for the upcoming tick.
The fixed clock also controls pause and manual steps. Activate, deactivate
and destroy the entity to enable, disable and remove its body.

Look up `body := world.Body(string(entity.Id()))`. Check that the result
is non-nil and enabled before writing `body.Velocity`.
`body.Contacts()` copies the last tick's contacts, including transient crossings.
Each has the other body's ID, a world point, a normal facing this body and a
trigger flag. `Grounded()` requires a solid contact with normal Y above 0.5.
An external transform change takes effect at the next tick. Use velocity
for continuous motion. Changing the transform directly teleports the body.

- `world.Point(point, mask)` returns the stable IDs of enabled closed bodies
  containing the point, accounting for holes. Open edges have no interior.
- `world.Raycast(from, to, mask)` returns the nearest boundary hit and a
  boolean. The finite segment reports the first exit when starting inside.
  Read `ID`, `Point`, `Normal`, `Fraction` (0 to 1) and `Trigger`.
  Coincident hits favor the lowest ID. Both queries filter by layer and
  include triggers.
- `world.Add(id, physics2d.DefaultSettings(), contours)` creates a body
  directly. Supply vertices relative to `body.Position`, counterclockwise
  around solids and clockwise around holes. `body.Replace(contours)` validates
  before replacing geometry. Use `world.Remove(id)` for cleanup. Perform
  mutations on the simulation thread.

In the [game driver](automation_mcp.md), use the entity ID or unique name
for a Stage body. An omitted ray mask includes all layers.

```lua
local g = kaiju.game
local body = g.body2d{id="Mover"}
local hit = g.ray2d{from={0, 3}, to={0, -3}, mask=1}
return {velocity=body.velocity, contacts=body.contacts, hit=hit, world=g.physics2d{}}
```

`game.physics2d` reports registered bodies, total ticks, and the last
tick's solid contacts, trigger overlaps, narrow-phase pair tests and
substeps. Pair tests include repeated solver passes. Use `game.query2d`
for authored pointer targets, including those without bodies.

## Solver choice

The dedicated XY solver uses the engine's matrix package, convex separating
axes and boundary clipping for open or concave geometry. Merged terrain
can represent holes and one-way boundaries directly. The existing Box3D
world remains available independently. Both worlds use the same fixed clock.

The comparison drops a unit box from (0.5, 4) onto a 64 × 8 floor. Both
candidates use 60 Hz, gravity −9.81 and zero friction. Box3D locks Z and
rotation with sleep disabled. Each tick also checks a vertical ray at
X = 4.25 and reads the contact state. Three 120-tick runs per configuration
reproduced identical samples within each configuration. All stayed in plane
and hit the floor at Y = 0. XY first reported contact at tick 51 and settled
at Y ≈ 0.5000. Box3D reported tick 52 and Y ≈ 0.4997.

Measured on Windows amd64, AMD Ryzen 9 7900X, CGO disabled. One operation
includes one tick, ray and contact read after 120 warm-up ticks.

| Floor | Solver | ns/op | B/op | allocations/op |
| --- | --- | ---: | ---: | ---: |
| 512 separate cells | Constrained Box3D | 19,620 | 12,592 | 10 |
| 512 separate cells | XY | 22,562 | 0 | 0 |
| Merged rectangle | Constrained Box3D | 10,249 | 5,360 | 10 |
| Merged rectangle | XY | 537 | 0 | 0 |

The merged case and steady-state allocation results favor XY for composite
tile layers. Box3D was faster with hundreds of separate cells. XY scans
body bounds in stable ID order, so merge terrain and measure scenes with
many independent movers. The solver uses at most 32 motion subdivisions
and four resolution passes per subdivision. Very fast objects can tunnel.
Use segment queries for explicit crossing tests. Replay results here cover
one machine and build.

Reproduce from `src` with `CGO_ENABLED=0` in the environment.

```sh
go test -count=1 ./engine/systems/physics2d -run '^TestPhysicsComparison$' -bench '^BenchmarkPhysicsComparison$' -benchtime=400ms -v
```

The same comparison test binary cross-compiled for Linux amd64 and macOS
arm64 with CGO disabled. Only the Windows binary was executed. The solver
adds no native library or binding.
