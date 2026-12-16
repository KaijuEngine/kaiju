# Driving materials from gameplay

Open [Material Studio](../editor/material_studio.md), choose **Magical Emission**, and add the **charge** example in the gameplay panel. Scrub through the input. The body tint, rim intensity and pulse speed all respond to the same value. Try **Loop** and **Restore**. Saving keeps the keys and authored material controls. The playhead is temporary.

| Example input | Starting material | Motion to inspect |
| --- | --- | --- |
| charge | Magical Emission | Violet tint, faster pulse and brighter rim |
| freeze | Ice | Crystalline tint, roughness and frost scale |
| corruption | Toon Glass | Violet tint and green rim |
| damage | Toon Glass | Red flash and a broader painted highlight |
| wetness | Wetness | Dark body, lower roughness and spreading sheen |

An example uses compatible, connected parameters on the current graph. Set **New input** to a stable ID, choose an exposed target and click **Add parameter track** to make a custom response. Keys use normalized positions from zero to one. A track holds its nearest key outside the keyed interval. The mode on a key describes the segment ending at that key. Use **step**, **linear** or **smooth** for float, vector and linear RGB targets. Integer and boolean targets require **step**. Boolean values use 0 or 1.

Give each input a description, a default and an increasing range. Float is the default type and the default range is 0 to 1. Integer inputs require whole values. Boolean inputs use 0 to 1. Each target has one driver. Remove a track before disconnecting or deleting its target.

## Bind a component field

Save the material and apply it to a selected Stage mesh. The mesh needs one attached component with a compatible, exposed field. Return to the gameplay input, choose **Source field**, optionally set **Remap range**, and click **Bind input**. A field spanning 0 to 100 can drive a 0 to 1 response. Without remapping, the field uses the input's own units. Values clamp at the response limits.

Bindings belong to the stage. Review, undo and save them there. **Detach input** removes the link for this input. During gameplay the component reads live values during LateUpdate. Losing the source, replacing the draw or removing the binding releases the affected overrides.

The same stage edit is available through Lua. Use the component schema ID and the exposed field key on an entity that already has the saved material and component.

```lua
local e = kaiju.stage.current():get("Orb")
return kaiju.material.bind{
    entity=e.id, response="charge",
    component="game.Magic", field="Power", min=0, max=100
}
```

Pass `remove=true` with just the entity and response to detach. Preview changes to a private material draft separately.

```lua
local m = kaiju.material
m.create{preset="magic"}
m.response{preset="charge"}
local sample = m.audition{input="charge", value=0.6}
m.preview{}
return sample
```

## Compare several gameplay states

Use `material.response_states` to check up to eight named states before rendering.
Each state samples the material independently. Supply numeric response inputs in
their declared units, after any component remapping. An omitted input leaves its
parameters at their authored values. A name alone gives the unmodified material.
Use 0 or 1 for booleans and whole numbers for integer inputs.

```lua
local m = kaiju.material
m.create{preset="magic"}
m.response{preset="charge"}
local report = m.response_states{states={
    {name="Idle", inputs={charge=0}},
    {name="Half", inputs={charge=.5}},
    {name="Full", inputs={charge=1}}
}}
assert(report.states[3].parameters["layer.rim.intensity"][1] == 5)
m.preview{mesh=kaiju.params().mesh or "sphere"}
return report
```

The read operation accepts an open draft, `path`, `id` or `variation`. It returns
the source revision and each state's requested inputs, normalized values and
driven parameters. Supply multiple inputs together, such as
`inputs={charge=.5,alarm=1}`, when both are defined. Pass a previous `revision`
to reject edits made since review.

In the same MCP session, capture the sheet with the following arguments.

```json
{
  "target": "studio", "width": 1152, "height": 384, "columns": 3, "time": 1,
  "states": [
    {"name":"Idle","inputs":{"charge":0}},
    {"name":"Half","inputs":{"charge":0.5}},
    {"name":"Full","inputs":{"charge":1}}
  ]
}
```

Editor and headless sessions render the sheet on an isolated Vulkan stage.
The current Studio source and mesh are used by default. To bypass the active
preview, specify a saved `path`, `id` or `variation` and a project `mesh` ID.
Use `rig`, `exposure`, `time`, `pose`, `ground` and `shadows` for a common study.
The worker frames the mesh automatically and defaults to studio lighting and
shader time zero. Use a clip pose for animation, since a live Stage pose needs
the editor viewport. A temporary audition does not affect this comparison.

Read `frames[i].state` for the name and sampled values, and `frames[i].rmse`
for the normalized RGBA difference from the first cell, including the background.
A change to a parameter may be invisible under some lighting or camera angles.
Check the bound component in a running game separately to verify field remapping
and gameplay updates. The comparison never writes the Stage, asset or playhead.

## Control an instance in Go

Resolve the handle once for an individual draw. Update on the gameplay thread before capture. Keep the handle alive while the effect owns its target overrides.

```go
power, err := draw.Response("charge")
if err != nil {
    return err
}
if err := power.Set(0.75); err != nil {
    return err
}
```

Use `SetInt` and `SetBool` for discrete inputs. `power.Definition()` returns a copy of the authored description, range, default and tracks. Use `power.Set(power.Definition().Default)` to sample the declared default. `power.Reset()` restores earlier explicit values or resumes inheritance. Compatible reloads resolve the input by stable ID on the next update. Check the returned error if the input no longer exists. Avoid writing a bound input from both a component and a manual handle in the same frame.

The runtime samples the same curves as Studio. Repeated writes to a resolved handle allocate no memory, and neither shader compilation nor new draw groups are required.
