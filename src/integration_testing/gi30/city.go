// Copyright (c) 2015-present Brent Farris. MIT License.
package gi30

import (
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
)

// This transient integration fixture exercises the renderer with bounded
// spatial residency. A route column contains a pair of opposite buildings.
// Logical column order snakes along streets and around the ends. Stable room
// IDs refer to the whole city, not the four reusable pairs of mesh slots.
const (
	citySlots      = 8
	cityRooms      = 16
	cityActors     = 32
	cityPitch      = 14
	cityFaces      = 76
	cityActorFaces = 8
	cityTotal      = citySlots*cityFaces + cityActors*cityActorFaces
)

type CityStats struct {
	Buildings, Rooms, Candidates       int // one light and mover pair per room
	Checked, Resident, Loaded, Evicted int // last frame
	Loads, Evictions                   int // cumulative building traffic
	Bytes, IndexBytes, Triangles       int // Bytes includes IndexBytes
	Lights, Movers, Changed            int // Changed counts pairs with animation enabled
}

type cityCandidate struct {
	id       int
	distance matrix.Float
	center   matrix.Vec3
}

type City struct {
	side     int
	rooms    []uint16 // per-room animation offset, tint and light spectrum
	resident [citySlots]int
	mesh     [cityTotal]gi.Triangle
	active   [cityActors]cityCandidate
	points   [cityActors]gi.Light
	stats    CityStats
}

// NewCity reserves geometry for eight buildings regardless of city size.
// Streets run between pairs of building rows, so round odd dimensions up.
func NewCity(side int) *City {
	side = max(8, min(side, 256))
	side += side % 2
	n := side * side * cityRooms
	c := &City{side: side, rooms: make([]uint16, n)}
	for i := range c.resident {
		c.resident[i] = -1
	}
	for i := range c.rooms {
		x := uint32(i+1) * 0x9e3779b9
		x ^= x >> 16
		x *= 0x85ebca6b
		c.rooms[i] = uint16(x >> 16)
	}
	c.stats = CityStats{Buildings: side * side, Rooms: n, Candidates: n, Resident: citySlots,
		IndexBytes: n * 2, Bytes: int(unsafe.Sizeof(*c)) + n*2, Triangles: cityTotal, Lights: cityActors, Movers: cityActors}
	return c
}

func (c *City) Stats() CityStats { return c.stats }

// End is the last camera distance, opposite the last pair of buildings.
func (c *City) End() matrix.Float { return matrix.Float(c.side/2*(c.side+3) - 3) }

func (c *City) route(distance matrix.Float) (int, raster.Camera) {
	type F = matrix.Float
	type V = matrix.Vec3
	d := matrix.Clamp(distance, 0, c.End())
	if matrix.IsNaN(d) {
		d = 0
	}
	t := max(F(0), d-1)
	lane := int(t) / (c.side + 3)
	u := t - F(lane*(c.side+3))
	end := F(c.side - 1)
	// Turn in the cross streets outside the end buildings.
	x := min(u, end+1) - max(0, u-end-3)
	z := 2*F(lane) + matrix.Clamp(u-end-1, 0, 2)
	yaw := matrix.Clamp((d-.5)*2, 0, 1) - matrix.Clamp(u-end-.5, 0, 1) - matrix.Clamp(u-end-2.5, 0, 1)
	yaw *= 1.57079632679
	if lane%2 == 1 {
		x = end - x
		yaw = -yaw
	}
	// Look into a frontage while travelling, keeping the far boundary
	// off the center of the screen. Start inside the third ground-floor bay.
	yaw *= .65
	eye := V{x*cityPitch + 1.5*max(0, 1-2*max(d-.5, 0)), 1.62, z*cityPitch - 10*max(0, 1-d)}
	cam := raster.Camera{Eye: eye, Target: eye.Add(V{matrix.Sin(yaw), .095, matrix.Cos(yaw)}), FovY: 59}
	// The four-pitch turn spans a single logical column boundary.
	column := lane*c.side + int(min(u, end)+matrix.Clamp((u-end)/4, 0, 1)+.5)
	return max(0, min(column-1, c.side*c.side/2-4)), cam
}

// Frame borrows its output slices until the next call. Distance 0 starts
// indoors, .5 is the door, 1 is outdoors and each subsequent unit is a
// building pitch. Moving selects how many nearest pairs to animate.
func (c *City) Frame(distance, phase matrix.Float, moving int) ([]gi.Triangle, gi.Lighting, raster.Camera) {
	start, cam := c.route(distance)
	if matrix.IsNaN(phase) || matrix.IsInf(phase, 0) {
		phase = 0
	}
	s := &c.stats
	s.Loaded, s.Evicted, s.Checked = 0, 0, 0
	s.Changed = max(0, min(moving, cityActors))
	for i := range c.active {
		c.active[i].distance = matrix.FloatMax
	}
	for id := start * 2; id < start*2+citySlots; id++ {
		slot := id % citySlots
		lane, col := id/(c.side*2), id/2%c.side
		if lane%2 == 1 {
			col = c.side - 1 - col
		}
		x, z := matrix.Float(col*cityPitch), matrix.Float(lane*2*cityPitch)
		side := matrix.Float(2*(id%2) - 1)
		if c.resident[slot] != id {
			if c.resident[slot] >= 0 {
				s.Evicted++
			}
			c.resident[slot] = id
			s.Loaded++
			c.build(slot, id, x, z, side)
		}
		for room := range cityRooms {
			s.Checked++
			center := matrix.Vec3{x - 4.5 + matrix.Float(room%4)*3, 1.28 + matrix.Float(room/4)*3.25, z + side*5.9}
			entry := cityCandidate{id*cityRooms + room, center.Subtract(cam.Eye).LengthSquared(), center}
			// Stable tie order follows the ascending logical room ID.
			j := len(c.active)
			for j > 0 && entry.distance < c.active[j-1].distance {
				j--
			}
			if j < len(c.active) {
				copy(c.active[j+1:], c.active[j:])
				c.active[j] = entry
			}
		}
	}
	s.Loads += s.Loaded
	s.Evictions += s.Evicted
	for i, room := range c.active {
		t := matrix.Float(0)
		if i < s.Changed {
			t = phase
		}
		c.actor(i, room, t)
	}
	return c.mesh[:], gi.Lighting{Points: c.points[:], SunDirection: matrix.Vec3{-.48, .87, -.31}, Sun: matrix.Vec3{1.9, 1.61, 1.21}, Sky: matrix.Vec3{.32, .43, .67}}, cam
}

func (c *City) build(slot, id int, x, z, side matrix.Float) {
	type V = matrix.Vec3
	type F = matrix.Float
	mesh := c.mesh[slot*cityFaces : (slot+1)*cityFaces]
	// The shader treats walls as two-sided sheets. Local +Z points
	// away from the street. Floors and doors line up across all bays.
	pt := func(a, b, d F) V { return V{x + a, b, z + side*d} }
	quad := func(a, b, e, f, color V) {
		mesh[0] = gi.Triangle{P: [3]V{a, b, e}, Albedo: color}
		mesh[1] = gi.Triangle{P: [3]V{a, e, f}, Albedo: color}
		mesh = mesh[2:]
	}
	horiz := func(a, b, h, d0, d1 F, color V) {
		quad(pt(a, h, d0), pt(b, h, d0), pt(b, h, d1), pt(a, h, d1), color)
	}
	front := func(a, b, h, h1, d F, color V) {
		quad(pt(a, h, d), pt(b, h, d), pt(b, h1, d), pt(a, h1, d), color)
	}
	warm := V{.73, .64, .51}
	stone := V{.55, .55, .54}
	trim := V{.11, .14, .18}
	accent := [...]V{{.62, .24, .14}, {.13, .43, .44}, {.72, .46, .19}, {.37, .29, .5}}
	color := accent[c.rooms[id*cityRooms]%4]
	lo, hi := F(-7), F(7)
	if x == 0 {
		lo = -21
	}
	if x == F((c.side-1)*cityPitch) {
		hi = 21
	}
	// Four ground strips. The street extends past both ends to link rows.
	horiz(lo, hi, -.05, 0, 3.25, V{.16, .17, .2})
	horiz(lo, hi, -.05, 3.25, 14, stone)
	horiz(-5, 5, -.04, .08, .16, warm)
	horiz(-6, 6, -.04, 3.2, 3.3, warm)
	front(-6, 6, 0, 13, 12, color)
	for i := range 5 {
		a := F(i)*3 - 6
		h := F(i) * 3.25
		horiz(-6, 6, h, 5, 12, stone)
		quad(pt(a, 0, 5), pt(a, 13, 5), pt(a, 13, 12), pt(a, 0, 12), warm)
		front(a-.18, a+.18, 0, 13, 5, trim)
		// Slim returns give the front columns physical depth.
		quad(pt(a-.18, 0, 5), pt(a-.18, 13, 5), pt(a-.18, 13, 4.7), pt(a-.18, 0, 4.7), color)
		quad(pt(a+.18, 0, 5), pt(a+.18, 13, 5), pt(a+.18, 13, 4.7), pt(a+.18, 0, 4.7), color)
	}
	for i := 1; i <= 4; i++ {
		h := F(i) * 3.25
		front(-6.18, 6.18, h-.59, h, 4.69, color)
		horiz(-6.18, 6.18, h-.59, 4.02, 5, trim)
	}
	if len(mesh) != 0 {
		panic("city mesh slot mismatch")
	}
}

func (c *City) actor(index int, room cityCandidate, phase matrix.Float) {
	type V = matrix.Vec3
	code := c.rooms[room.id]
	a := phase + matrix.Float(code&255)*(.024543693)
	sn, cs := matrix.Sin(a), matrix.Cos(a)
	palette := [...]V{{1, .44, .19}, {.19, .67, 1}, {.98, .72, .3}, {.4, 1, .62}}
	tint := palette[(code>>8)%4]
	c.points[index] = gi.Light{Position: room.center.Add(V{.85 * sn, 1.06, .41 * cs}), Power: tint.Scale(2.35)}
	center := room.center.Add(V{.79 + .21*cs, -.25 + .31*sn, 0})
	top, base := center.Add(V{0, .61, 0}), center.Subtract(V{0, .51, 0})
	u, v := V{cs * .38, 0, sn * .38}, V{-sn * .38, 0, cs * .38}
	belt := [4]V{center.Add(u), center.Add(v), center.Subtract(u), center.Subtract(v)}
	col := tint.Scale(.76)
	offset := citySlots*cityFaces + index*cityActorFaces
	for k, p := range belt {
		q := belt[(k+1)%4]
		c.mesh[offset+2*k] = gi.Triangle{P: [3]V{p, top, q}, Albedo: col}
		c.mesh[offset+2*k+1] = gi.Triangle{P: [3]V{p, q, base}, Albedo: col}
	}
}
