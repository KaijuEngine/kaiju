package engine

import (
	"sync"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Canvas batches unlit colored geometry on a horizontal world plane or in
// window pixels. Obtain one from Host.WorldDraw or Host.ScreenDraw. The value
// can be copied. Submissions from concurrent updates are serialized per list.
type Canvas struct {
	renderer         *primitiveRenderer
	screen, retained bool
	y                matrix.Float
}

// WorldDraw places primitives on the XZ plane at height y. The transparent
// world pass depth tests against opaque geometry. Lift overlays off the floor.
func (h *Host) WorldDraw(y matrix.Float) Canvas { return Canvas{renderer: &h.primitives, y: y} }

// ScreenDraw draws in window pixels from the top left, positive Y down.
func (h *Host) ScreenDraw() Canvas { return Canvas{renderer: &h.primitives, screen: true} }

// Persistent appends to the host's retained list for this space. Call Clear
// on that list before replacing it. By default shapes last one Host.Update.
func (c Canvas) Persistent() Canvas { c.retained = true; return c }

func (c Canvas) list() *primitiveList {
	if c.retained {
		if c.screen {
			return &c.renderer.savedScreen
		}
		return &c.renderer.savedWorld
	}
	if c.screen {
		return &c.renderer.screen
	}
	return &c.renderer.world
}

// Clear removes every submission to this list, including other world heights.
func (c Canvas) Clear() {
	l := c.list()
	l.Lock()
	l.reset()
	l.Unlock()
}

type primitiveList struct {
	sync.Mutex
	batches    []*primitiveBatch
	used       int
	labels     []canvasLabel
	billboards []canvasBillboard
}

func (l *primitiveList) reset() {
	l.used = 0
	clear(l.labels)
	l.labels = l.labels[:0]
	l.billboards = l.billboards[:0]
}

type canvasLabel struct {
	position matrix.Vec3
	text     string
	size     matrix.Float
	color    matrix.Color
}

type canvasBillboard struct {
	position matrix.Vec3
	size     matrix.Vec2
	color    matrix.Color
}

// Each slot holds two triangles. A single triangle repeats the last point.
// All slots share an immutable index pattern. Unused slots are degenerate.
const quadsPerBatch = 128

type primitiveBatch struct {
	vertices [4 * quadsPerBatch]rendering.Vertex
	used     int
	dirty    bool
	key      string
	shader   rendering.DrawInstance
}

func (l *primitiveList) quad(points [4]matrix.Vec3, colors [4]matrix.Color) {
	n := l.used / quadsPerBatch
	if n == len(l.batches) {
		l.batches = append(l.batches, new(primitiveBatch))
	}
	batch := l.batches[n]
	at := l.used % quadsPerBatch * 4
	// Track the highest slot written, even when Clear precedes this frame's
	// first upload. A shorter replacement must erase its abandoned tail.
	batch.used = max(batch.used, at/4+1)
	l.used++
	for i, p := range points {
		v := &batch.vertices[at+i]
		if v.Position != p || v.Color != colors[i] {
			v.Position = p
			v.Color = colors[i]
			v.UV0 = matrix.Vec2{.5, .5}
			v.Normal = matrix.Vec3Up()
			batch.dirty = true
		}
	}
}

func (c Canvas) point(v matrix.Vec2) matrix.Vec3 {
	if c.screen {
		return matrix.Vec3{v[0], -v[1], 0}
	}
	return matrix.Vec3{v[0], c.y, v[1]}
}

// Normalize winding for world back-face culling. The diagonal is 0 to 2.
func (c Canvas) quad(p [4]matrix.Vec2, colors [4]matrix.Color) {
	a, b := p[1].Subtract(p[0]), p[2].Subtract(p[0])
	if a[0]*b[1] > a[1]*b[0] {
		p[1], p[3] = p[3], p[1]
		colors[1], colors[3] = colors[3], colors[1]
	}
	c.list().quad([4]matrix.Vec3{c.point(p[0]), c.point(p[1]), c.point(p[2]), c.point(p[3])}, colors)
}

// Quad accepts a convex perimeter in either direction, with one color per corner.
func (c Canvas) Quad(points [4]matrix.Vec2, colors [4]matrix.Color) {
	l := c.list()
	l.Lock()
	defer l.Unlock()
	c.quad(points, colors)
}

// Triangle draws a filled triangle with one color per corner.
func (c Canvas) Triangle(a, b, d matrix.Vec2, ca, cb, cd matrix.Color) {
	c.Quad([4]matrix.Vec2{a, b, d, d}, [4]matrix.Color{ca, cb, cd, cd})
}

// Fan fills adjacent pairs in perimeter, including the last-to-first pair only
// when the first point is repeated.
func (c Canvas) Fan(center matrix.Vec2, perimeter []matrix.Vec2, inner, outer matrix.Color) {
	l := c.list()
	l.Lock()
	defer l.Unlock()
	for i := 1; i < len(perimeter); i++ {
		c.quad([4]matrix.Vec2{center, perimeter[i-1], perimeter[i], perimeter[i]}, [4]matrix.Color{inner, outer, outer, outer})
	}
}

func (c Canvas) line(a, b matrix.Vec2, width matrix.Float, color matrix.Color) {
	d := b.Subtract(a)
	length := d.Length()
	if !(length > 0 && width > 0) {
		return
	}
	n := matrix.Vec2{-d[1], d[0]}.Scale(width / (2 * length))
	c.quad([4]matrix.Vec2{a.Subtract(n), a.Add(n), b.Add(n), b.Subtract(n)}, [4]matrix.Color{color, color, color, color})
}

// Line draws a straight stroke with flat ends.
func (c Canvas) Line(a, b matrix.Vec2, width matrix.Float, color matrix.Color) {
	l := c.list()
	l.Lock()
	defer l.Unlock()
	c.line(a, b, width, color)
}

// Polyline draws consecutive flat-ended strokes, ignoring repeated points.
func (c Canvas) Polyline(points []matrix.Vec2, width matrix.Float, color matrix.Color) {
	l := c.list()
	l.Lock()
	defer l.Unlock()
	for i := 1; i < len(points); i++ {
		c.line(points[i-1], points[i], width, color)
	}
}

// DashedLine clips the final dash to b. The gap may be zero.
func (c Canvas) DashedLine(a, b matrix.Vec2, width, dash, gap matrix.Float, color matrix.Color) {
	l := c.list()
	l.Lock()
	defer l.Unlock()
	d := b.Subtract(a)
	length := d.Length()
	if !(dash > 0 && gap >= 0 && length > 0 && width > 0) || matrix.IsInf(length, 0) {
		return
	}
	if gap == 0 {
		c.line(a, b, width, color)
		return
	}
	direction := d.Scale(1 / length)
	// Limit pathological requests (for example subnormal dash spacing).
	count := int(min(65536, matrix.Ceil(length/(dash+gap))))
	for i := range count {
		offset := matrix.Float(i) * (dash + gap)
		c.line(a.Add(direction.Scale(offset)), a.Add(direction.Scale(min(length, offset+dash))), width, color)
	}
}

// Disc draws a filled circle.
func (c Canvas) Disc(center matrix.Vec2, radius matrix.Float, color matrix.Color) {
	c.Sector(center, radius, 0, 360, color, color)
}

// Ring strokes inward from radius.
func (c Canvas) Ring(center matrix.Vec2, radius, width matrix.Float, color matrix.Color) {
	c.Arc(center, radius, width, 0, 360, color)
}

// Arc strokes inward from radius. Angles are in degrees, from the positive
// first axis toward the positive second axis. Negative sweeps reverse direction.
func (c Canvas) Arc(center matrix.Vec2, radius, width, start, sweep matrix.Float, color matrix.Color) {
	if width > 0 {
		c.curve(center, max(0, radius-width), radius, start, sweep, color, color)
	}
}

// Sector fills a pie slice using the same angles as Arc. A full sweep with
// transparent edge color makes a soft radial shadow.
func (c Canvas) Sector(center matrix.Vec2, radius, start, sweep matrix.Float, inner, outer matrix.Color) {
	c.curve(center, 0, radius, start, sweep, inner, outer)
}

func (c Canvas) curve(center matrix.Vec2, r0, r1, start, sweep matrix.Float, inner, outer matrix.Color) {
	if !(r1 > 0) || sweep == 0 || matrix.IsNaN(sweep) || matrix.IsInf(r1, 0) {
		return
	}
	l := c.list()
	l.Lock()
	defer l.Unlock()
	sweep = matrix.Clamp(sweep, -360, 360)
	steps := max(1, int(matrix.Ceil(matrix.Abs(sweep)/5)))
	unit := func(i int) matrix.Vec2 {
		a := matrix.Deg2Rad(start + sweep*matrix.Float(i)/matrix.Float(steps))
		return matrix.Vec2{matrix.Cos(a), matrix.Sin(a)}
	}
	first := unit(0)
	prev := first
	for i := 1; i <= steps; i++ {
		next := unit(i)
		if i == steps && matrix.Abs(sweep) == 360 {
			next = first
		}
		c.quad([4]matrix.Vec2{center.Add(prev.Scale(r0)), center.Add(prev.Scale(r1)), center.Add(next.Scale(r1)), center.Add(next.Scale(r0))}, [4]matrix.Color{inner, outer, outer, inner})
		prev = next
	}
}

// Billboard centers a camera-facing rectangle at p. World billboards face the
// host's primary camera. Size uses the canvas units.
func (c Canvas) Billboard(p, size matrix.Vec2, color matrix.Color) {
	if !(size[0] > 0 && size[1] > 0) {
		return
	}
	l := c.list()
	l.Lock()
	defer l.Unlock()
	l.billboards = append(l.billboards, canvasBillboard{c.point(p), size, color})
}

// Text centers a single line of UI text at p. World positions are projected
// from the primary camera. Labels always use pixel sizes and ignore scene depth.
func (c Canvas) Text(p matrix.Vec2, text string, pixels matrix.Float, color matrix.Color) {
	if !(pixels > 0) || text == "" {
		return
	}
	l := c.list()
	l.Lock()
	defer l.Unlock()
	l.labels = append(l.labels, canvasLabel{c.point(p), text, pixels, color})
}
