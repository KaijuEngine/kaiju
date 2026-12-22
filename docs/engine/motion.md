# Screen drawing and animation with Motion

Use `kaijuengine.com/engine/motion` for screen graphics with curves, type,
images and effects. A canvas is an ordered drawing in logical pixels. It
fits inside the window without stretching, leaving the surrounding scene
visible. The origin is the top left, Y points down and angles run clockwise
in degrees. For simple world markers see [runtime drawing](runtime_drawing.md).

## Anatomy of a frame

The [24-second presentation](../examples/automation/motion-showcase.lua)
follows one frame from input to display. It uses an illustrative 60 fps
budget, then turns a parametric curve into a rotating trefoil. The drawing
uses a single clock. Each chapter takes four seconds.

![The six chapters from the opening title to the closing Kaiju wordmark](motion-showcase.png)

From the repository root, set `$project` to a Kaiju project directory.
This command captures the opening at 2.5 seconds without saving a project file.

```powershell
.\kaijuengine.com.exe run docs/examples/automation/motion-showcase.lua --project $project --target motion --out title.png
```

In a persistent MCP session, execute the example, then request the sheet
above with the following `capture` arguments.

```json
{"target":"motion","times":[2.5,6.5,10.5,14.5,18.5,22.5],"columns":3,"width":1152,"height":432}
```

For a headless film, run the example and append
`kaiju.motion.export{name="Anatomy.mp4",fps=30,frames=720}` in the same
script with save permission. The wireframe chapter works without a GPU.
For a shaded knot behind the transparent graphics, run the
[live Go example](../../src/integration_testing/integration_test_motion_showcase.go)
with a debug editor build. Use an existing output directory and a fresh
video path. Without the video variable the test writes six PNGs and
compares the opaque graphics with the CPU renderer.

```powershell
$env:KAIJU_MOTION_VIDEO = "$PWD/Anatomy-live.mp4"
try { .\kaijuengine.com.exe -integrationtest=motion-showcase }
finally { Remove-Item Env:KAIJU_MOTION_VIDEO }
```

See [production through MCP](motion_automation.md) for saving, validation
and export, [Go export](motion_export.md) for PNG sequences and FFmpeg,
[encoded video review](motion_review.md) and [performance](motion_performance.md) for buffer reuse and benchmarks.

## Draw from Go

Build a canvas on the host thread. Keep the shape handles and call
`Draw` again after a change or window resize. For immediate drawing,
call `Reset`, rebuild and `Draw` each frame. Reset drops the commands and
preserves the GPU buffers. Drawing an empty canvas clears the previous
frame. Call `Close` on the host thread before the host shuts down.

```go
package example

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/motion"
    "kaijuengine.com/matrix"
)

// Meter returns a redraw function and a cleanup function.
func Meter(h *engine.Host) (func(matrix.Float) error, func()) {
    c := motion.New(640, 360)
    route := new(motion.Path).MoveTo(60, 248).
        CubicTo(200, 248, 240, 80, 580, 80)

    draw := func(progress matrix.Float) error {
        c.Reset()
        c.Rect(0, 0, 640, 360).Fill("#0E172A")
        c.Path(route).Stroke("#304058", 6).RoundCaps()
        c.Path(route.Trim(0, progress)).
            StrokePaint(motion.Linear("#928BFF", "#64F5CE"), 6).
            RoundCaps().RoundJoins()
        p := route.PointAt(progress)
        c.Circle(p[0], p[1], 8).Fill("#64F5CE").Glow("#64F5CE88", 10)
        c.Text("Transfer", 26).At(60, 48).Align("left").Bold()
        return c.Draw(h)
    }
    return draw, c.Close
}
```

Call the returned function with a fraction from 0 to 1. The curve,
stroke and marker all use arc length. `TangentAt` returns a unit direction.
The [full Go example](../../src/integration_testing/integration_test_motion.go)
draws the frame budget infographic and checks the rendered pixels.

## Animate a canvas

Draw a route and move a dot along its tip. Both use the same easing
and arc-length fraction. Scrub with `player.Seek(seconds)` or advance
once per update, then draw the sampled pose on the host thread.

```go
package example

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/motion"
)

func Transfer(h *engine.Host) (func(float64) error, func()) {
    c := motion.New(640, 360).Timing(3, true, true)
    route := new(motion.Path).MoveTo(60, 260).
        CubicTo(200, 260, 300, 120, 580, 120)
    title := c.Text("Transfer", 32).At(60, 48).Align("left").Bold()
    title.Letters(.04).FadeIn(0, .35).MoveFrom(0, 18, 0, .55, motion.OutExpo)
    c.Path(route).Stroke("#64F5CE", 4).Reveal(.3, 2, motion.InOutCubic)
    c.Circle(0, 0, 8).ID("tip").Fill("#64F5CE").
        Follow(route, .3, 2, motion.InOutCubic, false)
    p := c.Player()
    p.Play()
    return func(dt float64) error {
        p.Advance(dt)
        return c.DrawAt(h, p.Time())
    }, c.Close
}
```

`Timing(duration, loop, pingPong)` sets player defaults. Omit it to play
once through the last track including stagger. An explicit duration can
hold the final pose or cut a shot short. Ping-pong adds a return leg.
Set `p.Speed` negative to play backward from a later pose. `Pause` holds
the current pose. Seeking clamps to the forward leg including its endpoint.
Only advancing the player applies looping. A player is a value, so create
a fresh one after changing the timeline.

`DrawAt(h, t)`, `PreviewAt(ctx, w, h, t)` and `AtTime(t)` accept absolute
seconds. The first two reuse the original canvas's renderer buffers.
`AtTime` gives you a static canvas with independent shape handles. Inspect
its local properties with `Snapshot()` or edit a shape with `Find(id)`.
Plain `Draw` and `Preview` still render the authored drawing. `Reset` also
clears playback settings and the procedural pass.

### Tracks and timing

Use `shape.Animate(tracks...)` for parallel tracks, `shape.Sequence(tracks...)`
to make each start relative to the previous end, and
`motion.Stagger(shapes, delay, tracks...)` to offset a collection.
`FadeIn`, `MoveFrom` and `ScaleFrom` take their end values from the shape
when called. `Count` animates integer text. Use `Words(delay)` or
`Letters(delay)` to stagger transforms after layout. On a glyph or word
track, set `Reverse: true` in Go or `reverse=true` in Lua to start with the
last unit. This retains the track duration, spread and end anchor.

Each track takes `Property`, optional `Start` and `Ease`, and either
`From`, `To`, `Duration` or a list of `Keyframes`. The keys start at zero
relative to the track and increase strictly. A single key holds its value,
so [Auto Key](../editor/motion_fx.md#move-your-first-rectangle) can record
a starting pose before the next pose exists. A key's ease controls the
segment that follows. The first and last keys hold outside the track.
For the same property and unit the most recently started track wins.
Distinct properties apply in declaration order, so avoid combining
overlapping channels such as position and x. Call `ValidateAnimation()`
after building to catch errors before playback.

| Property | Values |
| --- | --- |
| `x`, `y`, `rotation`, `scaleX`, `scaleY`, `opacity` | Scalars, degrees for rotation and 0–1 for opacity |
| `position`, `pivot`, `scale` | `matrix.Vec2` in Go or a pair in Lua |
| `width`, `height`, `radius`, `strokeWidth`, `blur` | Nonnegative logical pixels. Radius on an ellipse sets both radii |
| `fill`, `stroke` | Solid hex colors including optional alpha |
| `size`, `tracking`, `number` | Text size, letter spacing or rounded integer content |
| `trimStart`, `trimEnd` | Fractions of the authored path, line or arc |
| `follow` | Fraction along a separate path in parent coordinates. Use `orient=true` to face its tangent |

Choose `linear` (default) or combine `in`, `out` or `inOut` with
`Sine`, `Quad`, `Cubic`, `Quart`, `Quint`, `Expo`, `Circ`, `Back`,
`Elastic` or `Bounce`. For example, use `outExpo`.

### Procedural frames and saved compositions

For custom Go drawing, install `c.OnFrame(func(f *motion.Canvas, t float64) error { ... })`.
It runs after tracks on a fresh frame. Use `f.Find("tip")` to edit the
sampled pose or append new shapes. Derive the drawing from time and fixed
inputs. Reading wall time or advancing a shared random generator breaks
seek reproducibility.

Keep serializable work in a `motiondoc.Document`. The JSON schema is the
same table passed to `motion.draw` below. Edit the source, then rebuild.
Go callbacks and GPU resources stay local to the application.

```go
package example

import (
    "encoding/json"
    "kaijuengine.com/engine/motion"
    "kaijuengine.com/engine/motion/motiondoc"
)

func Retime(data []byte) (*motion.Canvas, []byte, error) {
    d, err := motiondoc.Decode(data)
    if err != nil { return nil, nil, err }
    d["duration"] = 4.0
    c, err := d.Build()
    if err != nil { return nil, nil, err }
    saved, err := json.Marshal(d)
    return c, saved, err
}
```

## Motion Content assets

A `.kmotion` file stores versioned JSON under `Content/`. Kaiju tracks its
identity in the folder manifest. The same file supplies the Content thumbnail,
Stage component and runtime canvas. To try it in a scratch project, run the
[Signal example](../examples/automation/motion-content.lua) once with save
permission. It creates `Content/Motion/Signal.kmotion`.

```powershell
kaiju run docs/examples/automation/motion-content.lua --project DIR --allow-save
kaiju eval "local m=kaiju.motion; m.open{path='Content/Motion/Signal.kmotion'}; m.seek{time=1.5}" --project DIR --target motion --out signal.png
kaiju validate --project DIR
```

In Content, **Open in editor** opens the JSON in your configured code editor.
Drop the asset into Stage to attach a screen overlay. In Details, choose
Autoplay, Speed, Start Time (seconds) and Mode (`inherit`, `once`, `loop`,
`pingpong`). For reverse playback choose a later starting pose and a
negative speed. Turn off Autoplay to inspect a specific time. The preview
shows the first Motion component on the selected entity, before material
shading, scaled to a maximum side of 512 pixels.

Choose **Output → texture** on an entity with a mesh and material. Set the
pixel dimensions and the material's zero-based texture slot. The default
is 1024 by 512 at slot 0. Check this index after reordering material inputs.
Each display gets private texture bindings. Other users of the material
keep their original textures. Check the shaded result in Play.

Number, text and color fields inherit their defaults from the asset. Edit a
field to override it for this entity or reset it to resume inheritance.
Stage owns the player and suspends it when the entity is inactive. Use
`engine_entity_data_motion.PlaybackFor(entity)` to access its runtime
parameters and events, or `PlayerFor(entity)` for just the playhead.

### Play from Go

`motiondoc.NewPlayback` loads by Content ID and starts paused. The host
advances and draws the instance. Call its methods on the host thread and
call `Close` on teardown. For example, use the Signal asset above on the
screen or on a mesh with a single texture slot.

```go
package example

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/motion/motiondoc"
    "kaijuengine.com/rendering"
)

func Overlay(h *engine.Host, id string, ready func()) (*motiondoc.Playback, error) {
    p, err := motiondoc.NewPlayback(h, id, map[string]any{"strength": 87})
    if err != nil { return nil, err }
    if err := p.OnEvent("ready", ready); err != nil {
        p.Close()
        return nil, err
    }
    p.Play()
    return p, nil
}

// Use the returned material in the mesh's rendering.Drawing.
func Display(h *engine.Host, id string, mat *rendering.Material,
    fallback *rendering.Texture) (*motiondoc.Playback, *rendering.Material, error) {
    surface := mat.DynamicInstance([]*rendering.Texture{fallback})
    bind, err := h.Drawings.BindTextureSlot(surface, 0)
    if err != nil { return nil, nil, err }
    p, err := motiondoc.NewPlayback(h, id, nil)
    if err != nil { return nil, nil, err }
    out, err := p.RenderToTexture(1024, 576)
    if err != nil {
        p.Close()
        return nil, nil, err
    }
    out.OnTextureChanged(bind)
    p.SetLoop(true)
    p.Play()
    return p, surface, nil
}
```

- `p.Set(map[string]any{"strength": 42})` updates the instance atomically.
  Check its error. `p.Parameters()` returns a copy including inherited values.
  Changes leave the source and other instances untouched.
- `Pause`, `Play`, `Restart`, `Seek(seconds)` and `SeekFrame(n)` control
  playback. Seeking is silent. Playback delivers markers in travel order,
  including crossed loops and reversals. A fresh start includes the starting
  boundary. Pass nil to `OnEvent` to remove a callback. Check `p.Err()` if a
  frame fails and playback pauses.
- Call `RenderToTexture` again to resize or `RenderToScreen` to release the
  target. The player owns the output. Each dimension must be 1–8192 with
  at most 16,777,216 pixels total. The GPU publishes the attachment after
  creation. The callback receives nil on detachment so the binding can
  restore the fallback. Do not cache a retired attachment. Use a material
  compatible with premultiplied alpha for translucent overlays.
- For a code-driven canvas, create a `motion.NewOutput`, call `Refresh`
  each update, and call `out.DrawAt(canvas, seconds)` on changes or when
  refresh requests a redraw. Call `out.Close()` when done. An unchanged
  output retains its last frame.

For a separate canvas, pass the Content ID and optional instance overrides.
Call the returned functions on the host thread, advancing once per update
and closing on teardown.

```go
package example

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/motion/motiondoc"
)

func Signal(h *engine.Host, id string) (func(float64) error, func(), error) {
    clip, err := motiondoc.Load(h.AssetDatabase(), id, map[string]any{
        "title": "LINK RESTORED", "strength": 87,
    })
    if err != nil {
        return nil, nil, err
    }
    p := clip.Canvas.Player()
    p.Play()
    draw := func(dt float64) error {
        p.Advance(dt)
        return clip.Canvas.DrawAt(h, p.Time())
    }
    return draw, clip.Canvas.Close, nil
}
```

### Version 1

Use the drawing vocabulary below with `version: 1`. Assign each authored
shape (including groups), track, moment and event a stable `id` unique in
its category. An optional `name` is for display. The logical size is required.
`fps` defaults to 60 and accepts 1–240. Use `clip.FrameTime(n)` to sample
an exact frame. Playback remains continuous in seconds.

- A parameter is a numeric shorthand or an object with `type` (`number`,
  `text` or `color`) and `default`. Numbers can specify `min` and `max`.
  Use `{"param":"accent"}` in compatible fields. Numeric `"$name"` track
  bindings remain supported. Overrides are checked when the canvas is built.
- A moment has an `id` and `time`. A track chooses one of `start`, `startAt`
  or `endAt`. The latter two reference a moment and accept a signed `offset`.
  A text track can specify `spread` instead of `stagger` to keep the delay
  between first and last starts constant as text changes. An end anchor
  includes the last unit's duration.
- Events carry `id` and either `time` or `at` (moment ID) with optional
  `offset`. Read the resolved schedule in `clip.Events` and named times in
  `clip.Moments`. Raw canvas sampling is silent. Use `Playback.OnEvent`
  for automatic dispatch.
- An instance such as `{"type":"instance","id":"left","asset":"card-id","x":50,"overrides":{"strength":30}}`
  places another composition in its own clipped logical rectangle. Children
  inherit the parent's clock and use IDs such as `left/value` when sampled.
  Only the root contributes playback settings, events and frame script.
  Linked sources must be declarative. Cycles and invalid overrides fail
  compilation. Images and instances use Content IDs. For images selected
  solely by procedural code, mark the assets for explicit export.
- Use `motiondoc.CompileAsset(data, db, overrides)` to compile bytes with a
  database. Use `motiondoc.Upgrade(data)` to make a versioned copy of an
  unversioned source. It keeps authored IDs and assigns missing ones in
  deterministic order. The original document stays untouched.

### Editing through MCP

Stage uses the same component fields as Details. For a saved Motion ID,
create a display with the following Lua. When editing one override, read
the current sparse `Parameters` table first. Assigning that field replaces
the table. Removing a key restores inheritance.

```lua
local stage = kaiju.stage.current()
local display = stage:create("cube", {name="Signal", components={motion={
    Id=id, Output="texture", Width=1024, Height=576, Slot=0,
    Parameters={title="LINK RESTORED", strength=87}
}}})
local params = display:describe().components.motion.Parameters
params.strength = 42
display.components = {motion={Parameters=params}}
```

Check for the `motion.content` capability. Open by `path` or `id`. A
`draftRevision` protects the session's source edits. A separate `revision`
protects the saved bytes and Content identity. Save last with permission.
If either revision changes, inspect or reopen and review the changes.

```lua
local m = kaiju.motion
local d = m.open{path="Content/Motion/Signal.kmotion"}
local edit = m.patch{revision=d.draftRevision, edits={
    {op="shape.update", id="heading", values={y=235}},
    {op="moment.update", id="impact", values={time=.9}}
}}
assert(m.validate{times={0,.5,.9,1.5}}.valid)
return m.save{path=d.path,revision=d.revision}
```

One patch makes one undo step. Use `motion.undo` or `motion.redo` with
`revision=m.inspect().draftRevision`. For shapes, tracks, moments and events
use `add`, `update`, `remove` or `move` after the singular kind. Supply fields
in `values`, clear optional fields with `unset`, and position additions and
moves using `parent` (group ID) and `before` (sibling ID). Omit both for the
end of the root list. Use `parameter.set` with a complete declaration,
`parameter.remove`, or `document.update` for composition fields. The final
transaction must resolve all references. `motion.set` edits defaults without
replacing typed declarations.

To migrate, open the standalone drawing with `motion.open{name="Intro"}`,
save a new copy with `motion.save{path="Content/Intro.kmotion"}` and open
that path for further edits. A fresh path without a revision also duplicates
a Content asset. Exports and standalone saves by name stay in `Motion/`.

## Drawing vocabulary

| Go | Lua shape type and fields | Local origin |
| --- | --- | --- |
| `Rect(x,y,w,h).Radius(r)` | `rect` with `width,height,radius?` | Top left |
| `Ellipse(x,y,rx,ry)`, `Circle(x,y,r)` | `ellipse` with `rx,ry` or `circle` with `radius` | Center |
| `Line(x,y,x2,y2)` | `line` with `x2,y2` in parent coordinates | First point |
| `Arc(x,y,r,start,sweep)` | `arc` with `radius,start,sweep` | Center, from positive X |
| `Path(p)` | `path` with `commands` | Local zero |
| `Text(value,size)` | `text` with `text,size` | Center of line box |
| `Image(key,x,y,w,h)` | `image` with `key,width,height` | Top left |
| `Save()` … `Restore()` or `Group(func(){…})` | `group` with `children` | Local zero |

- Use `At(x,y)`, `Pivot(px,py)`, `Scale(sx,sy)`, `Rotate(degrees)`, `Opacity(a)`
  and `Clip(x,y,w,h)` on shapes or groups. Clips use local coordinates and
  intersect through the hierarchy. Opacities multiply per child. `Order(n)`
  sorts siblings from low to high, preserving insertion order on ties.
  Lua uses `x,y,pivot,scale,rotation,opacity,clip,order` with arrays for
  pivots, scales and clips.
- Use `Fill("#RRGGBB")` and `Stroke("#RRGGBBAA",width)` on geometry.
  Colors also accept `#RGB`. Use `FillPaint` or `StrokePaint` with
  `motion.Solid(matrix.Color)`, `motion.Linear(left,right)` or
  `motion.Radial(center,edge)`. Lua accepts a color or a pair such as
  `fill={linear={"#99f","#6fd"}}`, `stroke` and `strokeWidth`.
  Text and images use fill as a tint. Rectangles and ellipses start
  filled white. Paths, lines and arcs start with a one-pixel white
  stroke and no fill. Use a zero width to disable the stroke and
  `NoFill()` or a transparent color to disable the fill.
- `RoundCaps()` and `RoundJoins()` replace flat ends and bevel joins
  on paths, arcs and lines. Lua uses `roundCaps=true,roundJoins=true`.
  `Shadow(color,x,y,blur)` or `Glow(color,blur)` adds one effect behind
  geometry. Lua uses `shadow={color="#0008FF80",x=2,y=4,blur=5}`
  or `glow={color="#64F5CE88",blur=9}`. Rectangles and ellipses use a
  Gaussian falloff. Paths sample soft disks at equal distances along
  the curve, with a limit of 65,536 samples per frame.
  `Blend` selects `Normal`, `Additive` or `Multiply`. Lua uses lowercase names.
  Multiply needs a backdrop in the UI layer.
- Build paths with `MoveTo`, `LineTo`, `QuadTo`, `CubicTo` and `Close`.
  Lua accepts `commands={{"M",0,0},{"L",8,2},{"Q",12,4,16,8},{"C",20,9,16,12,12,14},{"Z"}}`.
  Use `trim={from,to}` on paths or arcs. Fill uses even-odd parity for
  simple contours including holes. Split self-intersecting paths first.
  Curves flatten in logical units. Build at presentation scale for sharp edges.
- `Font(name)`, `Bold()`, `Tracking(spacing)`, `Align("left"|"center"|"right")`
  and newlines control text. Use `c.MeasureText(h,shape)` for logical
  dimensions and `EachGlyph(func(g *motion.Glyph){…})` to change offset,
  scale, rotation and opacity after layout. Lua accepts `font,bold,tracking,align`
  and `glyphs={{index=0,offset={0,-3},scale={1.2,1},rotation=10,opacity=.8}}`.
  Indices count visible glyphs starting at zero. Use stock faces such as
  `OpenSans-Regular` and `JetBrainsMono-Regular` in Lua.
- `UV(u0,v0,u1,v1)` crops images in normalized coordinates. Reverse an
  axis to mirror. Lua uses `uv={0,0,1,1}` with an imported texture ID
  or stock key such as `kaiju-icon.png`. Project images support PNG, JPEG
  and RGBA8 KTX, up to 32 MiB each and 16 megapixels combined.

## Draw through MCP

Inspect `session` for the `motion` capability and use `help` with
`motion.draw` for the schema. In a headless or attached editor session,
send the following Lua to `execute`.

```lua
local m=kaiju.motion
local size=m.measure{text="Frame time",size=24,bold=true}
local path={{"M",32,200},{"C",180,200,240,80,600,80}}
local tip=m.path{commands=path,t=.72}.point
m.draw{width=640,height=360,background="#101B30",shapes={
    {type="rect",x=20,y=18,width=size.width+24,height=50,radius=8,fill="#263850"},
    {type="text",text="Frame time",x=32,y=43,size=24,bold=true,align="left"},
    {type="path",commands=path,trim={0,.72},stroke="#64F5CE",strokeWidth=4},
    {type="circle",x=tip[1],y=tip[2],radius=7,fill="#64F5CE"}
}}
kaiju.render.capture{target="motion",width=1280,height=720}
```

The session keeps the last drawing after a successful script. A failed
script leaves the previous drawing intact. Retrieve the input table with
`local d=kaiju.motion.inspect().drawing`, change its fields and call
`kaiju.motion.draw(d)` again. Use the MCP `capture` tool with target
`motion` for another PNG. The session leaves Stage and project files
untouched. A capture error after commit leaves the new drawing available.

Run the [complete Lua example](../examples/automation/motion.lua) from
the repository root with a project directory containing `database/project.json`.

```powershell
.\kaijuengine.com.exe run docs/examples/automation/motion.lua --project $project --target motion --width 1280 --height 720 --out motion.png
```

Both backends use the same ordered triangle stream. The Vulkan renderer
batches adjacent draws by texture and blend mode. The CPU preview uses
bilinear image sampling, so minified images can differ from GPU mipmaps.
Transparent PNGs raise alpha where needed to represent additive light.
For CPU drawing from Go call `SetAssets(db)` before text or images and
`Preview(ctx,width,height)` for an RGBA image.

Lua permits 4,096 shapes, 16 nesting levels, 16 KiB of text and 16,384
flattened path vertices per drawing. Logical dimensions are 1–8,192.
Both renderers limit a frame to 250,000 triangles. CPU captures support
up to 4,096 pixels per axis with a 100 million pixel triangle bounding-box
budget. Reduce preview size for drawings with heavy overdraw.

## Control animation through MCP

Check for `motion.animation` in the session capabilities. Try an
[orbital title](../examples/automation/motion-title.lua), an
[animated performance chart](../examples/automation/motion-chart.lua)
or [procedural harmonics](../examples/automation/motion-harmonics.lua).
Run each like the static example above. In a persistent session, continue
editing or playing the shot with subsequent calls to `execute`.

```lua
local m = kaiju.motion
m.draw{
    width=640,height=360,background="#101B30",duration=2,
    parameters={goal=590},
    shapes={{id="dot",type="circle",radius=12,y=180,fill="#64F5CE"}},
    tracks={{target="dot",property="x",from=50,to="$goal",duration=2}}
}
m.animate{target="dot",property="radius",keyframes={
    {time=0,value=12,ease="outExpo"},{time=1,value=40},{time=2,value=12}
}}
assert(m.sample{time=1}.objects.dot.x==320)
m.set{parameters={goal=490}}
m.seek{time=1}
assert(m.sample().objects.dot.x==270)
kaiju.render.capture{target="motion"}
```

- Give each target a unique `id`, including nested groups. Use
  `unit="glyph"` or `unit="word"` with `stagger` on text transforms or
  opacity. Set `path` to a command array on a `follow` track.
- `motion.play{speed=1,loop=true,pingPong=false}` advances a private
  session clock. Read or capture to evaluate the current frame. There is
  no background render loop. `motion.pause()` freezes playback.
  `motion.seek{time=1}` pauses at an exact time. `motion.sample{time=1}`
  and MCP capture with `{"target":"motion","time":1}` evaluate absolute seconds
  even past the clip duration and leave playback intact.
- `motion.inspect()` gives the playback state and original `drawing`
  including the script and tracks. Resubmit the drawing with `motion.draw`
  to start again. The document stores playback defaults, while the current
  playhead and speed belong to the session.
- Bind numeric values or individual pair components with `"$name"`.
  `motion.set` updates declared parameters. Lua compositions allow 32
  numeric parameters, 1,024 tracks, 8,192 explicit keys and 32 text unit
  tracks. Time fields are in seconds, up to 86,400.
- A `script` is a Lua string of up to 16 KiB returning an array of extra
  shapes. Set a positive `duration`. Each sample runs in a fresh bounded
  VM with a 500 ms deadline, `time`, `width`, `height`, `parameters` and
  `math.random` initialized from `seed` (default zero). Use numeric loops
  or `ipairs`. The script has no engine calls, filesystem, reseeding or
  unordered table iteration. Generated shapes share the drawing limits.
  Their IDs can be inspected but only authored shapes can receive tracks.

For Vulkan verification build the debug editor and run
`./kaijuengine.com.exe -integrationtest=motion-animation` from the repository
root. Set `KAIJU_MOTION_OUTPUT` to an existing directory for the PNGs.
To record continuous playback instead, set `KAIJU_MOTION_VIDEO` to a local
MP4 path and provide FFmpeg on PATH.
