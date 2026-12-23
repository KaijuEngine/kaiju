// Package motion draws layered 2D graphics in logical pixels. A canvas owns
// one ordered display list. Build it once or Reset and rebuild each frame.
// Draw and Close on the host thread. A canvas is not safe for concurrent use.
package motion

import (
	"context"
	"errors"
	"image"
	"strconv"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

type Canvas struct {
	width, height   matrix.Float
	root            Shape
	current         *Shape
	media           mediaCache
	gpu             gpuRenderer
	tris            []triangle
	planes          []plane
	clipIn, clipOut []vertex
	timing          Player
	onFrame         func(context.Context, *Canvas, float64) error
}

// New fits a logical canvas uniformly inside the target, centering it.
func New(width, height matrix.Float) *Canvas {
	c := &Canvas{width: width, height: height}
	c.Reset()
	return c
}

// Size returns the logical width and height before fitting to a target.
func (c *Canvas) Size() (matrix.Float, matrix.Float) { return c.width, c.height }

// Reset drops all shapes and groups but retains renderer buffers.
func (c *Canvas) Reset() {
	c.timing, c.onFrame = Player{}, nil
	c.root = Shape{kind: iGroup, opacity: 1, scale: matrix.Vec2{1, 1}}
	c.current = &c.root
}

// Hide removes the last drawing from the UI pass. Draw or DrawAt shows it
// again, reusing the canvas and its GPU buffers. Call on the host thread.
func (c *Canvas) Hide() {
	for i := range c.gpu.batches {
		c.gpu.batches[i].instance.Deactivate()
	}
}

// ReuseRenderer takes ownership of the previous canvas's screen drawing
// and scratch buffers when replacing a composition. The last submitted
// frame stays visible until the next draw. Call on the host thread.
func (c *Canvas) ReuseRenderer(previous *Canvas) {
	if c == previous {
		return
	}
	c.gpu.close()
	c.gpu, previous.gpu = previous.gpu, gpuRenderer{}
	c.tris, previous.tris = previous.tris, nil
	c.planes, previous.planes = previous.planes, nil
	c.clipIn, previous.clipIn = previous.clipIn, nil
	c.clipOut, previous.clipOut = previous.clipOut, nil
}

// Close removes the canvas from the UI pass and releases its dynamic meshes.
func (c *Canvas) Close() {
	c.gpu.close()
	*c = Canvas{width: c.width, height: c.height}
	c.Reset()
}

// Draw updates this canvas in the UI pass. Call again after changes or a
// window resize. The last successful drawing stays visible until replaced.
func (c *Canvas) Draw(h *engine.Host) error {
	if h == nil || !h.HasRenderer() {
		return errors.New("motion: Draw needs a rendering host")
	}
	if err := c.compile(h, h.Window.Width(), h.Window.Height()); err != nil {
		return err
	}
	return c.gpu.draw(h, c.tris)
}

// Preview rasterizes without a GPU. Use SetAssets for text and images.
func (c *Canvas) Preview(ctx context.Context, w, h int) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := c.compile(nil, w, h); err != nil {
		return nil, err
	}
	return raster(ctx, w, h, c.tris)
}

// SetHiddenIDs replaces the preview visibility filter. Hiding a group hides
// its entire subtree independently of animated opacity. Pass nil to reset.
func (c *Canvas) SetHiddenIDs(hidden map[string]bool) {
	for s := range c.root.descendants {
		s.hidden = hidden[s.id]
	}
}

type Shape struct {
	hidden                bool
	id                    string
	tracks                []trackChannel
	trackErr              error
	kind                  int
	parent                *Shape
	children              []*Shape
	x, y, w, h, radius    matrix.Float
	path                  *Path
	text                  textStyle
	image                 imageStyle
	fill, stroke          Paint
	width                 matrix.Float
	roundCaps, roundJoins bool
	opacity, rotation     matrix.Float
	scale, pivot          matrix.Vec2
	clip                  *[4]matrix.Float
	order                 int
	blend                 Blend
	effect                Paint
	offset                matrix.Vec2
	blur                  matrix.Float
}

func (c *Canvas) newShape(kind int) *Shape {
	s := &Shape{kind: kind, parent: c.current, scale: matrix.Vec2{1, 1}, opacity: 1, fill: Solid(matrix.ColorWhite())}
	c.current.children = append(c.current.children, s)
	return s
}

// Save pushes a group. Its transforms, clip and opacity apply to all children.
func (c *Canvas) Save() *Shape {
	c.current = c.newShape(iGroup)
	return c.current
}
func (c *Canvas) Restore() {
	if c.current != &c.root {
		c.current = c.current.parent
	}
}

// Group scopes a Save/Restore pair.
func (c *Canvas) Group(build func()) *Shape {
	parent := c.current
	defer func() { c.current = parent }()
	s := c.Save()
	build()
	return s
}

func (c *Canvas) Rect(x, y, w, h matrix.Float) *Shape {
	s := c.newShape(iRect)
	s.x, s.y, s.w, s.h = x, y, w, h
	return s
}

// Ellipse is centered at (x,y) with the specified radii.
func (c *Canvas) Ellipse(x, y, rx, ry matrix.Float) *Shape {
	s := c.newShape(iEllipse)
	s.x, s.y, s.w, s.h = x, y, rx*2, ry*2
	return s
}
func (c *Canvas) Circle(x, y, r matrix.Float) *Shape { return c.Ellipse(x, y, r, r) }
func (c *Canvas) Path(p *Path) *Shape {
	s := c.newShape(iMesh)
	s.path = p
	s.fill = Paint{}
	s.stroke = Solid(matrix.ColorWhite())
	s.width = 1
	return s
}
func (c *Canvas) Line(x, y, x2, y2 matrix.Float) *Shape {
	return c.Path(new(Path).MoveTo(0, 0).LineTo(x2-x, y2-y)).At(x, y)
}
func (c *Canvas) Arc(x, y, r, start, sweep matrix.Float) *Shape {
	return c.Path(ArcPath(0, 0, r, start, sweep)).At(x, y)
}

// At positions the local origin in parent coordinates. Rotation is clockwise
// in degrees about Pivot, which defaults to the local origin.
func (s *Shape) At(x, y matrix.Float) *Shape         { s.x, s.y = x, y; return s }
func (s *Shape) Pivot(x, y matrix.Float) *Shape      { s.pivot = matrix.Vec2{x, y}; return s }
func (s *Shape) Rotate(degrees matrix.Float) *Shape  { s.rotation = degrees; return s }
func (s *Shape) Scale(x, y matrix.Float) *Shape      { s.scale = matrix.Vec2{x, y}; return s }
func (s *Shape) Opacity(a matrix.Float) *Shape       { s.opacity = matrix.Clamp(a, 0, 1); return s }
func (s *Shape) Clip(x, y, w, h matrix.Float) *Shape { s.clip = &[4]matrix.Float{x, y, w, h}; return s }

// Order sorts among siblings, with insertion order breaking ties.
func (s *Shape) Order(n int) *Shape           { s.order = n; return s }
func (s *Shape) Radius(r matrix.Float) *Shape { s.radius = max(0, r); return s }
func (s *Shape) RoundCaps() *Shape            { s.roundCaps = true; return s }
func (s *Shape) RoundJoins() *Shape           { s.roundJoins = true; return s }
func (s *Shape) Blend(b Blend) *Shape         { s.blend = b; return s }

// Paint uses normalized object bounds. Linear runs left to right and Radial
// runs from center to edge. Solid takes an existing Kaiju color.
type Paint struct {
	a, b matrix.Color
	kind int
	err  error
}

func Solid(color matrix.Color) Paint { return Paint{a: color} }
func hex(str string) Paint {
	str = strings.TrimPrefix(str, "#")
	n, err := strconv.ParseUint(str, 16, 32)
	if err != nil || (len(str) != 3 && len(str) != 6 && len(str) != 8) {
		return Paint{err: errors.New("motion: expected RGB, RRGGBB or RRGGBBAA")}
	}
	// Avoid fmt scanning on the immediate-mode path.
	if len(str) == 3 {
		return Solid(matrix.Color8{byte(n>>8) * 17, byte(n>>4&15) * 17, byte(n&15) * 17, 255}.AsColor())
	}
	if len(str) == 6 {
		n = n<<8 | 255
	}
	return Solid(matrix.Color8{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}.AsColor())
}
func Linear(a, b string) Paint {
	p, q := hex(a), hex(b)
	p.kind, p.b, p.err = 1, q.a, errors.Join(p.err, q.err)
	return p
}
func Radial(a, b string) Paint            { p := Linear(a, b); p.kind = 2; return p }
func (s *Shape) Fill(color string) *Shape { return s.FillPaint(hex(color)) }
func (s *Shape) FillPaint(p Paint) *Shape { s.fill = p; return s }
func (s *Shape) NoFill() *Shape           { return s.FillPaint(Paint{}) }
func (s *Shape) Stroke(color string, width matrix.Float) *Shape {
	return s.StrokePaint(hex(color), width)
}
func (s *Shape) StrokePaint(p Paint, width matrix.Float) *Shape {
	s.stroke, s.width = p, width
	return s
}

// Shadow draws a soft silhouette behind a rectangle, ellipse or path.
func (s *Shape) Shadow(color string, x, y, blur matrix.Float) *Shape {
	s.effect, s.offset, s.blur = hex(color), matrix.Vec2{x, y}, max(0, blur)
	return s
}
func (s *Shape) Glow(color string, blur matrix.Float) *Shape { return s.Shadow(color, 0, 0, blur) }
