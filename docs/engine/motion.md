# Screen drawing with Motion

Use `kaijuengine.com/engine/motion` for screen graphics with curves, type,
images and effects. A canvas is an ordered drawing in logical pixels. It
fits inside the window without stretching, leaving the surrounding scene
visible. The origin is the top left, Y points down and angles run clockwise
in degrees. For simple world markers see [runtime drawing](runtime_drawing.md).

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
