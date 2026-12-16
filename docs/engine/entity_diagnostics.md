# Check an entity in a running game

Use an instrumented game or a [saved playtest](automation_mcp.md#run-a-saved-playtest).
Check the session for `game.inspect_entity`, `game.assert_entity` and
`game.assert_visible`. Pass a registered entity ID or a unique name. As in
`game.find`, IDs take precedence.

## Inspect mesh bindings

```lua
local g = kaiju.game
local item = g.inspect_entity{name="East Key"}
return {active=item.active, count=item.activeDrawings,
        draws=item.drawings, warnings=item.warnings}
```

The read-only inspection also works with MCP `inspect` and query
`game.inspect_entity`. Each entry identifies a mesh and material and reports
its activation and most recent default-view culling result. Check
`cullingKnown` before interpreting `culled`. A warning flags an inactive
entity with active mesh instances.

The count includes prepared mesh draws bound to the exact entity transform.
Several passes or submeshes may share a transform. Children, pending draws,
shadow passes, static batches and sprite batches are excluded. A shared
mesh on another actor has a different transform. Inspect the actual mesh
entity when working with imported hierarchies.

## Assert gameplay state and framebuffer changes

```lua
local g = kaiju.game
g.pause()
g.step(1)
local before = g.assert_visible{name="East Key",minimumPixels=20}
-- Substitute the pickup route in your game.
g.hold("D", 30)
g.assert_entity{name="East Key",active=false,activeDrawings=0,rendered=false}
return before.changedPixels
```

Assertions raise a Lua error on failure. Supply one or more of `active`,
`activeDrawings` and `rendered` to `game.assert_entity`. Only `rendered`
requires pixels. It expects at least one changed pixel for true and zero
for false. Use `game.assert_visible` to set inclusive bounds
`minimumPixels` or `maximumPixels`. Without either, it requires at least
one changed pixel. Use `maximumPixels=0` to check absence. Both pixel checks
accept `region={x=0,y=0,width=200,height=200}` in framebuffer pixels from the
top left. Restrict the comparison to a stable area to exclude moving HUDs.

Call `game.pause()` in the same script before any pixel check. Three
presentations are compared at the same simulation tick. The middle
presentation briefly omits this transform's mesh draws. The renderer
restores the flags before gameplay runs again. An RGB channel difference
above `tolerance` (default 2, range 0–254) against both normal frames
counts as a changed pixel. Alpha is ignored. If the normal frames differ
beyond tolerance, a frame is skipped, the size changes, or there are no
prepared mesh draws, the assertion fails as inconclusive. Each framebuffer
dimension is limited to 4096 pixels.

This measures screen contribution. Occlusion or matching background colors
can yield zero pixels. Reflections, compositing and other indirect effects
can change additional pixels. UI and real-time shaders can continue while
gameplay is paused. Use a stable camera and freeze animated overlays for
these checks. Use state-only assertions when transient visual effects
make the comparison ambiguous.
