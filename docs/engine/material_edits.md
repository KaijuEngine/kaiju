---
title: Material patch reference
---

# Material patch reference

Use `kaiju.material.patch` in a [Lua automation script](automation.md).
Open a private draft with `create`, `open` or `current` in the same script.
Use the returned revision to check that the draft still matches your input.
An edit list either succeeds as a whole or leaves the draft untouched.

```lua
local m = kaiju.material
local d = m.create{preset="toon-glass", name="Frosted Vial"}
local result = m.patch{revision=d.revision, edits={
    {op="set", id="tint", value={0.4,0.8,1}},
    {op="layer.add", effect="frost"},
    {op="layer.set", id="layer.frost", layer={amount=0.4}},
}}
return {changes=result.changes, validation=m.validate{}}
```

This script only checks the result. Use `m.variation`, `m.preview` or
`m.save` in the script to retain the result beyond the request.
Use `m.edits()` for a compact reference and `m.operations{query="color"}`
for node types and signatures.

## Artist protections and session locks

In Studio, choose **Edit control** for an exposed parameter or inspect a
layer, graph node, group member or function. Check **Protect value**,
**Protect layer**, **Protect node**, **Protect group** or **Protect code**.
**Settings → Artist protections** also lets you lock the material output
connections and release individual protections. Save the material to keep
them across sessions and share them with the project. Changes to protections
have their own undo steps.

Gold padlocks in the graph mark protected nodes. Hover over one to identify
its owner. A protected group covers its members. Protecting a call or a layer
also protects its shared function and referenced controls. A protected control
includes the response track and input mapping that drive it. Ordinary data
wires do not extend protection to every upstream node. Protect those inputs
separately if you want to preserve them too.

Check both lists before editing. Each entry has a `kind`, an `id` and an
optional function `scope` for nodes and groups.

```lua
local m = kaiju.material
local d = m.current()
return {artist=d.protections, session=d.locks, revision=d.revision}
```

`material.open`, `inspect`, `graph` and `style` expose the same lists.
`m.unlock{all=true}` clears only session locks. The artist must release
saved protections in Studio. Manual edits, patches, branch checkouts,
proposal acceptance and quality alternatives all honor the working
material's protections. Automatic variation generation skips protected
controls. Previewing a response or animating an instance can still change
the displayed values without changing the protected source.

## Controls and renderer

| Edit | Fields |
| --- | --- |
| `set` | `id` and `value` as a number or an array. Use `asset` for textures. |
| `expose` | `id` of a constant and optional function `scope`. Creates a control and replaces the constant with a parameter reference. |
| `parameter.add`, `parameter.replace` | Complete `parameter` with `id`, `type` and optional `default` array, `asset`, `label`, `group`, `description`, `range={min,max}`. |
| `parameter.remove` | `id`. Remove references in the same batch. |
| `parameter.move` | `id` and one-based `index` in the control list. |
| `settings` | A `settings` table with any of `name`, `domain`, `blend`, `twoSided`, `pbr`, `shadows`, `skinned`, `cutoff`. |

In Material Studio, open **Settings → Runtime** to change **Blend** and
**Two-sided**. Enable both faces on a thin sheet to see it from either
side. PBR lighting flips the shading normal on the back. Masked materials
already draw both faces. Each visible face contributes separately, so
enabling this on a closed glowing mesh can make it brighter.

| Blend | How the renderer combines the surface with the scene |
| --- | --- |
| `opaque` | Writes color and depth. |
| `masked` | Rejects pixels below the opacity cutoff and writes depth for the rest. |
| `transparent` | Uses weighted order-independent transparency. Supports scene color and depth reads. |
| `additive` | Adds the shader's RGB directly to scene RGB with factors One, One. Preserves destination alpha. Multiply RGB by a mask or intensity in the graph to fade the effect. |

Transparent and additive surfaces test opaque depth without writing depth,
casting solid shadows or writing motion vectors. For an additive sheet,
start with an unlit graph and change the settings together.

```lua
local m = kaiju.material
local d = m.create{preset="unlit", name="Glow"}
m.patch{revision=d.revision, edits={
    {op="settings", settings={blend="additive", twoSided=true, shadows=false}}
}}
return m.validate{}
```

## Layers and functions

| Edit | Fields |
| --- | --- |
| `layer.add` | `effect` from `m.library().effects`. Inspect `m.inspect{}.layers` for the assigned ID. |
| `layer.set` | `id` and a `layer` table with any of `name`, `enabled`, `solo`, `blend`, `amount`, `mask`. Set `mask=""` to clear the mask. |
| `layer.move` | `id` and one-based `index`, counting from the base. |
| `layer.remove`, `layer.local` | `id`. Make a local copy before changing a function used by other layers. |
| `ramp.add` | `effect="curve"` or `effect="gradient"` adds a reusable function and controls. |
| `stack.import`, `function.import` | `asset` is a project material path or ID. Include the function `id` for function import. |
| `function.add`, `function.replace` | Complete `["function"]` table with `id`, `nodes`, `output` type, `result` node ID, optional `label` and `inputs` array of `{id=...,type=...}` ports. |
| `function.remove` | Function `id`. |
| `function.collapse` | `nodes` array of IDs in one optional `scope`. Select a connected region with one outgoing result. |

## Graph and layout

Omitting `scope` edits the root. Pass a function ID in `scope` to work
inside a definition. Inspect `m.graph{scope=...}.nodes` to discover pin
names, types, sources and consumers. Use `@output` as the output card ID
and `result` as its pin inside functions.

```lua
local m = kaiju.material
local d = m.create{name="Negative"}
m.patch{revision=d.revision, edits={
    {op="expose", id="base"},
    {op="node.add", node={id="invert",op="one_minus",position={240,0}}},
    {op="connect", source="base", target="invert", pin="value"},
    {op="connect", source="invert", target="@output", pin="color"},
    {op="group.add", label="Negative", nodes={"base","invert"}},
}}
return m.graph{}
```

| Edit | Fields |
| --- | --- |
| `node.add`, `node.replace` | Complete `node` with `id`, `op`, optional `args` array of IDs in pin order, `ref`, `type`, `value` array, `label`, `role`, `position`. Replacement retains the old position. |
| `node.move` | `id`, `position={x,y}` in graph space. |
| `node.remove` | `id`. Studio bypasses unary nodes when types permit. |
| `connect`, `disconnect` | `target` ID and `pin` name. Include `source` ID for connect. |
| `route`, `unroute` | `target` ID and `pin` name. Include `position={x,y}` for a bend. |
| `group.add`, `group.remove` | Unique frame `label`. Include a `nodes` array of IDs for add. |
| `arrange` | Pass a `nodes` array of IDs to lay out just those cards to the right of the existing graph. Omit it to reposition the entire chosen scope and clear its wire bends. |

The final graph must compile, including disconnected cards. Complete
pending wires before layer operations, which also check the intermediate
graph. Run `m.validate{}` to check renderer-specific requirements.

## Review and locks

Pass locks such as `{kind="layer",id="layer.highlight"}` in
`m.lock{locks={...}}`. Kinds are `parameter`, `node`, `group`, `function`
and `layer`. Node and group locks accept a function `scope`. A group ID
is its frame label. A layer lock covers its controls, helper nodes and
shared implementation. Calling a protected function from another layer
is allowed. Editing its implementation is blocked. Ordinary incoming
wires do not lock the entire upstream graph.

Use `m.compare{variation="Frost"}` to discover available paths and
conflicts. Pass the exact selected paths to `m.accept`. Each path names
one complete declaration, for example `parameter/tint`, `node/edge`,
`output/color`, `function/Gradient`, or one renderer field such as
`blend`. The layout lists use `frames` and `routes`. Reordering uses
`parameter-order`, `node-order` and `function-order`. Include dependent
changes together. Accepting an output without its new source node fails.
Review the result before publishing it.
