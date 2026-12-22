// Package gilab is a self-contained light transport experiment for Kaiju's
// integration runner. All fixtures are analytic test geometry, in metres.
package gilab

import "kaijuengine.com/matrix"

type vec = matrix.Vec3
type scalar = matrix.Float

var scenes = [...]string{"Two rooms", "Cornell box", "Flashlight", "Hidden emitter", "Sun shaft", "Moving figure", "Thin wall"}
var paints = [...]string{"Coral", "Teal", "Chalk"}
var colors = [...]vec{{.8, .075, .035}, {.04, .6, .56}, {.79, .79, .79}}
var plaster = vec{.76, .74, .7}

type settings struct {
	columns       int
	scene, paint  int
	step          scalar
	closed, stale bool
	size          scalar
	samples       int
}

// Each face owns its grid. Opposing sides of thin geometry can never
// accidentally share patch IDs, even when closer than one grid cell.
type face struct {
	name             string
	origin, end, rho vec
	axis, u, v       int
	sign, du, dv     scalar
	cols, rows, base int
}

func (f face) offset(p vec) vec {
	p[f.axis] += f.sign * .0002
	return p
}
func (f face) coords(p vec) (scalar, scalar) {
	return (p[f.u] - f.origin[f.u]) / f.du, (p[f.v] - f.origin[f.v]) / f.dv
}
func (f face) index(x, y int) int {
	return f.base + min(max(y, 0), f.rows-1)*f.cols + min(max(x, 0), f.cols-1)
}
func (f face) center(i int) vec {
	i -= f.base
	p := f.origin
	p[f.u] += (scalar(i%f.cols) + .5) * f.du
	p[f.v] += (scalar(i/f.cols) + .5) * f.dv
	return p
}

type hit struct {
	face int
	pos  vec
}

type emitter struct {
	center, normal, power vec
	u, v                  int
	width, height         scalar
	spot                  bool
}

type world struct {
	accel        *faceBVH
	shutter      shutter
	faces        []face
	solids       [][2]vec
	count        int
	light        emitter
	camera       camera
	partitionEnd scalar
	doorStart    int
}

func (s settings) emitter() emitter {
	x := s.step * .5
	light := emitter{vec{4 + x, 3.999, 1.45}, vec{0, -1, 0}, vec{14, 13.3, 12.6}, 0, 2, 1.8, 1.2, false}
	switch s.scene {
	case 0, 6:
		light.center = vec{1.6 + x*.35, 3.999, 1}
	case 2:
		light = emitter{vec{4 + x, 2.4, 0}, vec{.14 * x, -.18, 1}.Normal(), vec{3000, 2800, 2450}, 0, 1, .16, .16, true}
	case 3:
		light = emitter{vec{4 + x, 2.4, 0}, vec{0, 0, 1}, vec{14, 8, 4}, 0, 1, 1.6, 1.2, false}
	case 4:
		light = emitter{vec{.001, 3, 2 + x*.48}, vec{1, -.5, 0}.Normal(), vec{64, 51, 33}, 2, 1, 1.2, 1.1, true}
	case 5:
		light.center[0] = 2
	}
	return light
}

func fixture(s settings) *world {
	paint := colors[s.paint]
	x := scalar(s.step) * .5
	w := &world{camera: preset(2), doorStart: -1}
	wall := func(name string, lo, hi vec, axis int, sign scalar, rho vec) {
		u, v := (axis+1)%3, (axis+2)%3
		a, b := hi[u]-lo[u], hi[v]-lo[v]
		nx, ny := int(matrix.Ceil(a/s.size-.001)), int(matrix.Ceil(b/s.size-.001))
		w.faces = append(w.faces, face{name, lo, hi, rho, axis, u, v, sign, a / scalar(nx), b / scalar(ny), nx, ny, w.count})
		w.count += nx * ny
	}
	box := func(name string, lo, hi, rho vec) {
		w.solids = append(w.solids, [2]vec{lo, hi})
		for axis := range 3 {
			a, b := lo, hi
			a[axis] = hi[axis]
			b[axis] = lo[axis]
			if lo[axis] > 0 {
				wall(name, lo, b, axis, -1, rho)
			}
			if hi[axis] < (vec{8, 4, 4})[axis] {
				wall(name, a, hi, axis, 1, rho)
			}
		}
	}
	slab := func(a, b scalar) {
		wall("Floor", vec{a, 0, 0}, vec{b, 0, 4}, 1, 1, vec{.63, .62, .59})
		wall("Ceiling", vec{a, 4, 0}, vec{b, 4, 4}, 1, -1, plaster)
	}
	wall("Painted wall", vec{}, vec{0, 4, 4}, 0, 1, paint)
	right := plaster
	if s.scene == 1 {
		right = vec{.09, .57, .22}
	}
	wall("Right wall", vec{8, 0, 0}, vec{8, 4, 4}, 0, -1, right)
	w.light = s.emitter()
	if s.scene == 0 || s.scene == 6 {
		w.camera = preset(0)
		t := scalar(.2)
		if s.scene == 6 {
			t = .02
		}
		w.partitionEnd = 3.2 + t
		slab(0, 3.2)
		slab(3.2+t, 8)
		wall("Threshold", vec{3.2, 0, 1.6}, vec{3.2 + t, 0, 3.8}, 1, 1, plaster)
		wall("Painted wall", vec{0, 0, 4}, vec{3.2, 4, 4}, 2, -1, paint)
		wall("Far wall", vec{3.2 + t, 0, 4}, vec{8, 4, 4}, 2, -1, plaster)
		box("Plinth", vec{.6, 0, 1.4}, vec{1.8, 1.2, 2.6}, plaster)
		box("Tall block", vec{5.6, 0, 2.2}, vec{7, 2.2, 3.4}, plaster)
		box("Low block", vec{4.8, 0, 1}, vec{6, 1, 2.2}, plaster)
		box("Step", vec{6, 0, 1}, vec{7, .6, 2.2}, plaster)
		box("Partition", vec{3.2, 0, 0}, vec{3.2 + t, 4, 1.6}, plaster)
		box("Lintel", vec{3.2, 3, 1.6}, vec{3.2 + t, 4, 3.8}, plaster)
		box("Frame", vec{3.2, 0, 3.8}, vec{3.2 + t, 4, 4}, plaster)
		if s.closed {
			w.doorStart = len(w.faces)
			box("Door", vec{3.2, 0, 1.6}, vec{3.2 + t, 3, 3.8}, plaster)
		}
		return w
	}
	slab(0, 8)
	wall("Back wall", vec{0, 0, 4}, vec{8, 4, 4}, 2, -1, plaster)
	if s.columns > 0 {
		n := s.columns
		for i := range n * n {
			x, z := scalar(i%n), scalar(i/n)
			x = (x + .5) * 8 / scalar(n)
			z = (z + .5) * 4 / scalar(n)
			h := scalar(.4) + scalar((i*7+i/n*3)%13)*.2
			box("Column", vec{x - .18, 0, z - .095}, vec{x + .18, h, z + .095}, colors[i%3])
		}
		return w
	}
	if s.scene == 5 {
		p := 4 + x
		box("Head", vec{p - .25, 1.65, 1.5}, vec{p + .25, 2.15, 2}, paint)
		box("Torso", vec{p - .4, .75, 1.5}, vec{p + .4, 1.65, 2}, plaster)
		for _, d := range []scalar{-.35, .1} {
			box("Leg", vec{p + d, 0, 1.5}, vec{p + d + .25, .75, 2}, plaster)
		}
		return w
	}
	box("Tall block", vec{1.5, 0, 2}, vec{3.2, 2.5, 3.6}, plaster)
	box("Low block", vec{4.4, 0, .8}, vec{6.4, 1.25, 2.8}, plaster)
	return w
}

// Adjacent boxes can cover a tile's center, e.g. the floor underneath a
// plinth. Such a point cannot be a light source or receive illumination.
func (w *world) covered(h hit) bool {
	p := w.faces[h.face].offset(h.pos)
	for _, box := range w.solids {
		a, b := box[0], box[1]
		if p[0] >= a[0] && p[0] <= b[0] && p[1] >= a[1] && p[1] <= b[1] && p[2] >= a[2] && p[2] <= b[2] {
			return true
		}
	}
	return false
}

// Rays start inside the open cutaway. Only front-facing rectangles can be
// first hits. A shadow segment ends at t=1. The opening leads to black.
func (w *world) trace(p, d vec, limit scalar) hit {
	if w.accel != nil {
		return w.accel.trace(w.faces, p, d, limit)
	}
	id := -1
	var pos vec
	for i := range w.faces {
		f := &w.faces[i]
		if d[f.axis]*f.sign >= 0 {
			continue
		}
		t := (f.origin[f.axis] - p[f.axis]) / d[f.axis]
		if t <= 0 || t >= limit {
			continue
		}
		u := p[f.u] + d[f.u]*t
		if u < f.origin[f.u] || u > f.end[f.u] {
			continue
		}
		v := p[f.v] + d[f.v]*t
		if v < f.origin[f.v] || v > f.end[f.v] {
			continue
		}
		limit, id = t, i
		pos[f.u], pos[f.v], pos[f.axis] = u, v, f.origin[f.axis]
	}
	return hit{id, pos}
}
func (w *world) patch(h hit) int {
	if h.face < 0 {
		return -1
	}
	f := w.faces[h.face]
	x, y := f.coords(h.pos)
	return f.index(int(x), int(y))
}
