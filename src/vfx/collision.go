package vfx

import (
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Collision sweeps particle centers over one simulation tick. A plane faces
// Normal (default +Y) through Center. Spheres and axis-aligned boxes are solid.
// Only entry contacts fire, so a particle can escape an initial overlap.
type Collision struct {
	Shape       string       `json:"shape,omitempty"`
	Response    string       `json:"response,omitempty"`
	Center      matrix.Vec3  `json:"center,omitzero"`
	Normal      matrix.Vec3  `json:"normal,omitzero"`
	HalfExtents matrix.Vec3  `json:"halfExtents,omitzero"`
	Radius      matrix.Float `json:"radius,omitempty"`
	Restitution matrix.Float `json:"restitution,omitempty"`
	Friction    matrix.Float `json:"friction,omitempty"`
}

// Hit describes the first surface crossing along a segment. Fraction is zero
// at the start and one at the end. Normal faces out of the collider.
type Hit struct {
	Position, Normal matrix.Vec3
	Fraction         matrix.Float
}

// CollisionQuery supplies a segment cast for "scene" and CPU fallback for
// "depth", for example against the game's physics world. A nil query leaves
// the layer unobstructed. GPU depth contacts always use rendered geometry.
type CollisionQuery func(from, to matrix.Vec3) (Hit, bool)

func (c Collision) validate() error {
	if c == (Collision{}) {
		return nil
	}
	switch c.Response {
	case "", "kill", "bounce", "slide":
	default:
		return localization.Errorf("unknown collision.response %q", c.Response)
	}
	if !(c.Restitution >= 0 && c.Restitution <= 1 && c.Friction >= 0 && c.Friction <= 1) {
		return localization.Errorf("collision.restitution and friction must be in [0,1]")
	}
	if !validVector(c.Center) || !validVector(c.Normal) || !validVector(c.HalfExtents) || !finite(c.Radius) {
		return localization.Errorf("collision dimensions must be finite")
	}
	if c.Normal != (matrix.Vec3{}) && c.Shape != "plane" {
		return localization.Errorf("collision.normal requires a plane")
	}
	if c.HalfExtents != (matrix.Vec3{}) && c.Shape != "box" {
		return localization.Errorf("collision.halfExtents requires a box")
	}
	if c.Radius != 0 && c.Shape != "sphere" {
		return localization.Errorf("collision.radius requires a sphere")
	}
	switch c.Shape {
	case "plane":
		if n := c.Normal.LengthSquared(); !finite(n) || (n == 0 && c.Normal != (matrix.Vec3{})) {
			return localization.Errorf("collision.normal cannot be normalized")
		}
	case "sphere":
		if c.Radius <= 0 || !finite(c.Radius*c.Radius) || c.Radius*c.Radius == 0 {
			return localization.Errorf("collision.radius must be positive with finite nonzero square")
		}
	case "box":
		if min(c.HalfExtents[0], c.HalfExtents[1], c.HalfExtents[2]) <= 0 {
			return localization.Errorf("collision.halfExtents must be positive on every axis")
		}
	case "scene", "depth":
		if c.Center != (matrix.Vec3{}) {
			return localization.Errorf("collision.center requires a plane, sphere or box")
		}
	default:
		return localization.Errorf("unknown collision.shape %q", c.Shape)
	}
	return nil
}

func (c Collision) sweep(from, to matrix.Vec3, query CollisionQuery) (Hit, bool) {
	if from == to {
		return Hit{}, false
	}
	switch c.Shape {
	case "plane":
		n := c.Normal
		if n == (matrix.Vec3{}) {
			n = matrix.Vec3Up()
		}
		a, b := from.Subtract(c.Center).Dot(n), to.Subtract(c.Center).Dot(n)
		if !(b <= 0 && b < a) {
			return Hit{}, false
		}
		// A previous tangent step can end a few ulps below a slope. Treat
		// that as contact, while ignoring genuine back-side starts.
		if a < 0 {
			tolerance := 4 * matrix.FloatEpsilon * from.Abs().Add(c.Center.Abs()).Dot(n.Abs())
			if a < -tolerance {
				return Hit{}, false
			}
			a = 0
		}
		t := a / (a - b)
		if n != matrix.Vec3Up() {
			n = n.Normal()
		}
		p := matrix.Vec3Lerp(from, to, t)
		// Snap to the plane to keep a resting particle on the visible side.
		p = p.Subtract(n.Scale(p.Subtract(c.Center).Dot(n)))
		return Hit{p, n, t}, true
	case "sphere":
		v := to.Subtract(from)
		origin := from.Subtract(c.Center)
		d := -origin.Dot(v)
		r2 := c.Radius * c.Radius
		if d <= 0 || origin.LengthSquared() < r2 {
			return Hit{}, false
		}
		// Closest approach avoids losing the radius to cancellation in the
		// quadratic discriminant on long, fast sweeps across small spheres.
		speed2 := v.LengthSquared()
		closest := d / speed2
		perp := origin.Add(v.Scale(closest))
		chord2 := r2 - perp.LengthSquared()
		if !(chord2 > 0) {
			return Hit{}, false
		}
		half := matrix.Sqrt(chord2 / speed2)
		t := max(0, closest-half)
		if !(t <= 1) {
			return Hit{}, false
		}
		n := perp.Subtract(v.Scale(half)).Normal()
		return Hit{c.Center.Add(n.Scale(c.Radius)), n, t}, true
	case "box":
		lo, hi := c.Center.Subtract(c.HalfExtents), c.Center.Add(c.HalfExtents)
		var n matrix.Vec3
		entry, exit := matrix.Float(0), matrix.Float(1)
		for i, d := range to.Subtract(from) {
			if d == 0 {
				if from[i] < lo[i] || from[i] > hi[i] {
					return Hit{}, false
				}
				continue
			}
			a, b := (lo[i]-from[i])/d, (hi[i]-from[i])/d
			sign := matrix.Float(-1)
			if d < 0 {
				a, b, sign = b, a, 1
			}
			if a >= entry {
				entry, n = a, matrix.Vec3{}
				n[i] = sign
			}
			exit = min(exit, b)
			if exit < entry {
				return Hit{}, false
			}
		}
		if n != (matrix.Vec3{}) {
			p := matrix.Vec3Lerp(from, to, entry)
			for i, sign := range n {
				if sign != 0 {
					p[i] = c.Center[i] + sign*c.HalfExtents[i]
				}
			}
			return Hit{p, n, entry}, true
		}
	case "scene", "depth":
		if query != nil {
			h, ok := query(from, to)
			if ok && h.Fraction >= 0 && h.Fraction <= 1 && validVector(h.Position) {
				if n := h.Normal.Length(); n > 0 && finite(n) {
					h.Normal = h.Normal.Shrink(n)
					return h, true
				}
			}
		}
	}
	return Hit{}, false
}

// respond returns true for a killed particle. Friction removes a fraction
// of the tangential speed, restitution preserves a fraction of normal speed.
func (c Collision) respond(b *Sprite, hit Hit) bool {
	b.Position = hit.Position
	if c.Response == "" || c.Response == "kill" {
		return true
	}
	speed := min(0, b.Velocity.Dot(hit.Normal))
	tangent := b.Velocity.Subtract(hit.Normal.Scale(speed))
	b.Velocity = tangent.Scale(1 - c.Friction)
	if c.Response == "bounce" {
		b.Velocity.SubtractAssign(hit.Normal.Scale(speed * c.Restitution))
	} else {
		// Consume the remaining tangent motion. Otherwise gravity can pin
		// a particle to the same point on every subsequent tick.
		b.Position.AddAssign(b.Velocity.Scale((1 - hit.Fraction) * Tick))
	}
	return false
}

// HeightField borrows a row-major grid of terrain vertices. Heights are
// relative to Origin.Y, and CellSize gives the vertex spacing along +X, +Z.
// The two triangles of a cell share its (+X,0) to (0,+Z) diagonal.
type HeightField struct {
	Width, Height int
	Heights       []matrix.Float
	Origin        matrix.Vec3
	CellSize      matrix.Vec2
}

// Sweep implements CollisionQuery. Holes can be represented by NaN samples.
func (h *HeightField) Sweep(from, to matrix.Vec3) (Hit, bool) {
	scale := matrix.Vec3{h.CellSize[0], 1, h.CellSize[1]}
	if !(scale[0] > 0 && scale[2] > 0) || !validVector(scale) {
		return Hit{}, false
	}
	grid := collisionGrid{h.Width, h.Height, h.Heights, false}
	hit, ok := grid.sweep(from.Subtract(h.Origin).Divide(scale), to.Subtract(h.Origin).Divide(scale))
	if !ok {
		return Hit{}, false
	}
	hit.Position = matrix.Vec3Lerp(from, to, hit.Fraction)
	hit.Normal = hit.Normal.Divide(scale).Normal()
	return hit, validVector(hit.Normal)
}

// DepthBuffer borrows a CPU-readable Vulkan depth image and its matching
// matrix.Mat4Multiply(view, projection). Depth is row-major, top to bottom,
// in [0,1], with 1 for background. No GPU synchronization or readback occurs.
type DepthBuffer struct {
	Width, Height  int
	Depth          []matrix.Float
	ViewProjection matrix.Mat4
}

// Sweep intersects the visible surface reconstructed between pixel centers.
// Both endpoints must be in front of the eye. Adjacent depth samples form a
// continuous surface, so silhouettes can produce spurious steep faces.
func (d *DepthBuffer) Sweep(from, to matrix.Vec3) (Hit, bool) {
	a := matrix.Mat4MultiplyVec4(d.ViewProjection, from.AsVec4())
	b := matrix.Mat4MultiplyVec4(d.ViewProjection, to.AsVec4())
	if !(a[3] > 0 && b[3] > 0) {
		return Hit{}, false
	}
	w, h := matrix.Float(d.Width)*.5, matrix.Float(d.Height)*.5
	// Use negative depth as height so visible surfaces face the eye.
	project := func(p matrix.Vec4) matrix.Vec3 {
		return matrix.Vec3{(p[0]/p[3]+1)*w - .5, -p[2] / p[3], (p[1]/p[3]+1)*h - .5}
	}
	grid := collisionGrid{d.Width, d.Height, d.Depth, true}
	hit, ok := grid.sweep(project(a), project(b))
	if !ok {
		return Hit{}, false
	}
	// Transform the grid plane back as a covector (transpose of the
	// world-to-clip transform), then undo perspective interpolation.
	n := hit.Normal
	plane := matrix.Vec4{n[0] * w, n[2] * h, -n[1], n[0]*(w-.5) + n[2]*(h-.5) - n.Dot(hit.Position)}
	hit.Normal = matrix.Vec4MultiplyMat4(plane, d.ViewProjection).AsVec3().Normal()
	u := hit.Fraction
	hit.Fraction = u * a[3] / ((1-u)*b[3] + u*a[3])
	hit.Position = matrix.Vec3Lerp(from, to, hit.Fraction)
	return hit, validVector(hit.Normal) && validVector(hit.Position)
}

type collisionGrid struct {
	width, height int
	values        []matrix.Float
	depth         bool
}

// Clip to the grid footprint, then visit only the cells the segment crosses,
// in order. This catches a high ridge even if both endpoints clear terrain.
func (g collisionGrid) sweep(from, to matrix.Vec3) (Hit, bool) {
	if g.width < 2 || g.height < 2 || len(g.values)/g.width < g.height {
		return Hit{}, false
	}
	v := to.Subtract(from)
	if !validVector(from) || !validVector(v) {
		return Hit{}, false
	}
	start, end := matrix.Float(0), matrix.Float(1)
	limit := [2]int{g.width - 1, g.height - 1}
	var step, cell [2]int
	var next, dt [2]matrix.Float
	for j, maxCell := range limit {
		p, delta := from[2*j], v[2*j]
		if delta == 0 {
			if p < 0 || p > matrix.Float(maxCell) {
				return Hit{}, false
			}
			next[j] = matrix.Inf(1)
			continue
		}
		lo, hi := -p/delta, (matrix.Float(maxCell)-p)/delta
		start = max(start, min(lo, hi))
		end = min(end, max(lo, hi))
		if start > end {
			return Hit{}, false
		}
	}
	for j, maxCell := range limit {
		p, delta := from[2*j], v[2*j]
		cell[j] = min(maxCell-1, max(0, int(p+delta*start)))
		if delta != 0 {
			boundary := cell[j]
			step[j] = -1
			if delta > 0 {
				step[j] = 1
				boundary++
			}
			next[j] = (matrix.Float(boundary) - p) / delta
			dt[j] = 1 / matrix.Abs(delta)
		}
	}
	for {
		x, z := cell[0], cell[1]
		i := z*g.width + x
		a, b, c, d := g.values[i], g.values[i+1], g.values[i+g.width], g.values[i+g.width+1]
		if g.depth {
			a, b, c, d = -a, -b, -c, -d
		}
		// Test both faces and keep the first front-facing intersection.
		var best Hit
		found := false
		for side := range 2 {
			if side == 1 {
				a, b, c = d, c, b
			}
			if g.depth && (min(a, b, c) <= -1 || max(a, b, c) > 0) {
				continue
			}
			sign := matrix.Float(1 - 2*side)
			corner := matrix.Vec3{matrix.Float(x + side), a, matrix.Float(z + side)}
			n := matrix.Vec3{(a - b) * sign, 1, (a - c) * sign}
			slope := -v.Dot(n)
			if !(slope > 0) {
				continue
			}
			t := from.Subtract(corner).Dot(n) / slope
			if !(t >= 0 && t <= 1) || (found && t >= best.Fraction) {
				continue
			}
			p := from.Add(v.Scale(t))
			u, w := (p[0]-corner[0])*sign, (p[2]-corner[2])*sign
			if u >= 0 && w >= 0 && u+w <= 1 {
				best, found = Hit{p, n, t}, true
			}
		}
		if found {
			return best, true
		}
		if min(next[0], next[1]) > end {
			return Hit{}, false
		}
		j := 0
		if next[1] < next[0] {
			j = 1
		}
		cell[j] += step[j]
		if cell[j] < 0 || cell[j] >= limit[j] {
			return Hit{}, false
		}
		next[j] += dt[j]
	}
}
