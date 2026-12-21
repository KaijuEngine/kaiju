package gilab

import (
	"math"

	"kaijuengine.com/matrix"
)

// The lab uses +Z into the room. Rays have unit forward depth, so projection,
// pixel picking and clipping all use the same near plane.
const near = .01

type camera struct {
	position, forward, right, up vec
	cx, cy, halfHeight           scalar
}

func preset(index int) camera {
	// Off-axis perspective fits the open front exactly in each cutaway.
	x := [...]scalar{6.6, 1.4, 4}[index]
	return camera{vec{x, 2.65, -6.5}, vec{0, 0, 1}, vec{1, 0, 0}, vec{0, 1, 0}, x / 8, 1 - 2.65/4, 2 / 6.5}
}
func perspective(pos, look vec, turn matrix.Vec2) camera {
	yaw := matrix.Atan2(look[0], look[2]) + turn[0]
	pitch := matrix.Atan2(look[1], matrix.Sqrt(look[0]*look[0]+look[2]*look[2])) + turn[1]
	const limit = math.Pi/2 - .001
	pitch = max(-limit, min(limit, pitch))
	sy, cy := matrix.Sin(yaw), matrix.Cos(yaw)
	sp, cp := matrix.Sin(pitch), matrix.Cos(pitch)
	forward, right := vec{sy * cp, sp, cy * cp}, vec{cy, 0, -sy}
	return camera{pos, forward, right, forward.Cross(right), .5, .5, .46}
}
func (c camera) direction(x, y scalar) vec {
	return c.forward.Add(c.right.Scale((x - c.cx) * 4 * c.halfHeight)).Add(c.up.Scale((c.cy - y) * 2 * c.halfHeight))
}
func (c camera) local(p vec) vec {
	v := p.Subtract(c.position)
	return vec{v.Dot(c.right), v.Dot(c.up), v.Dot(c.forward)}
}
func (c camera) uv(v vec) (scalar, scalar) {
	return c.cx + v[0]/(4*c.halfHeight*v[2]), c.cy - v[1]/(2*c.halfHeight*v[2])
}
func (w *world) project(p vec) (scalar, scalar) {
	v := w.camera.local(p)
	if v[2] < near {
		return -1, -1
	}
	return w.camera.uv(v)
}

func (w *world) pick(x, y scalar) hit {
	d := w.camera.direction(x, y)
	p := w.camera.position.Add(d.Scale(near))
	// The divider's front cut edge is black. Only mask rays that actually
	// enter through that edge, never rays from inside or behind the room.
	if w.partitionEnd > 0 && p[2] < 0 && d[2] > 0 {
		entry := p.Add(d.Scale(-p[2] / d[2]))
		if entry[0] >= 3.2 && entry[0] < w.partitionEnd && entry[1] >= 0 && entry[1] <= 4 {
			return hit{face: -1}
		}
	}
	return w.trace(p, d, matrix.FloatMax)
}

// Clip in camera space before dividing by depth. Both endpoints may be
// off screen even when a visible part of the segment crosses the viewport.
func (c camera) clip(a, b vec) (vec, vec, bool) {
	a, b = c.local(a), c.local(b)
	lo, hi := scalar(0), scalar(1)
	plane := func(p, q scalar) bool {
		if p < 0 && q < 0 {
			return false
		}
		if p < 0 {
			lo = max(lo, p/(p-q))
		} else if q < 0 {
			hi = min(hi, p/(p-q))
		}
		return lo <= hi
	}
	w, h := 4*c.halfHeight, 2*c.halfHeight
	if !plane(a[2]-near, b[2]-near) ||
		!plane(a[0]+a[2]*w*c.cx, b[0]+b[2]*w*c.cx) ||
		!plane(a[2]*w*(1-c.cx)-a[0], b[2]*w*(1-c.cx)-b[0]) ||
		!plane(a[2]*h*c.cy-a[1], b[2]*h*c.cy-b[1]) ||
		!plane(a[1]+a[2]*h*(1-c.cy), b[1]+b[2]*h*(1-c.cy)) {
		return vec{}, vec{}, false
	}
	d := b.Subtract(a)
	return a.Add(d.Scale(lo)), a.Add(d.Scale(hi)), true
}

func InViewport(x, y int) bool { return x >= vx && x < vx+vw && y >= vy && y < vy+vh }

func (l *Lab) setCamera(c camera, preview bool) {
	// A pending reference pass owns its original view and pixel samples.
	w := *l.world
	w.camera = c
	l.world = &w
	l.cameraView(preview)
}

func (l *Lab) ResetCamera() {
	l.guide = 0
	l.free = false
	l.setCamera(preset(l.cameraIndex), false)
}

// Fly takes camera-relative strafe and forward distances, world vertical
// distance (metres), and yaw and pitch increments (radians).
func (l *Lab) Fly(move vec, turn matrix.Vec2) {
	l.guide = 0
	c := l.camera
	// Keep a cutaway's off-axis lens for straight dolly moves. Switching to
	// a wider lens on the first wheel tick would make zoom-in go backwards.
	if turn != (matrix.Vec2{}) {
		c = perspective(c.position, c.direction(.5, .5), turn)
	}
	forward := c.direction(.5, .5).Normal()
	right := matrix.Vec3Up().Cross(forward).Normal()
	c.position = c.position.Add(right.Scale(move[0])).Add(forward.Scale(move[2]))
	c.position[1] += move[1]
	l.free = true
	l.setCamera(c, true)
}

func (l *Lab) Settle() bool {
	if !l.preview {
		return false
	}
	l.cameraView(false)
	return true
}

// Focus from the lit side of the selected patch. Shorten the approach in
// narrow gaps so the camera doesn't land behind an opposing wall.
func (l *Lab) Focus() {
	l.guide = 0
	h := l.origins[l.picked]
	f := l.faces[h.face]
	var n vec
	n[f.axis] = f.sign
	distance := scalar(1.35)
	if q := l.trace(f.offset(h.pos), n, distance); q.face >= 0 {
		distance = q.pos.Subtract(h.pos).Length() * .65
	}
	l.free = true
	l.setCamera(perspective(h.pos.Add(n.Scale(distance)), n.Scale(-1), matrix.Vec2{}), false)
}
