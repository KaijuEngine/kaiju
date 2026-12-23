// Copyright (c) 2015-present Brent Farris. MIT License.
package gi

import (
	"errors"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Lighting is expressed in linear outgoing-radiance units. SunDirection
// points toward the sun. Sky is constant over unoccluded escape directions.
// Emission is outgoing radiance on the reflective side, one entry per face
// including absent slots, or nil. It is never multiplied by emitter albedo.
type Lighting struct {
	Points                 []Light
	SunDirection, Sun, Sky matrix.Vec3
	Emission               []matrix.Vec3
}

// Dynamic pairs a persistent visibility graph with the lighting accumulated
// for its current geometry. Serial use only. It does not retain caller slices.
type Dynamic struct {
	motion *Motion
	lights Lighting
	valid  bool
}

// NewDynamic reserves fixed triangle slots for the scene lifetime. Only the
// suffix starting at fixed may change position. Zero triangles in that suffix
// are absent. Rebuild=true is an exhaustive control for visibility repair.
func NewDynamic(tris []Triangle, fixed, n, dirs int, rebuild bool) (*Dynamic, error) {
	m, err := NewMotion(tris, fixed, n, dirs, rebuild)
	if err != nil {
		return nil, err
	}
	return &Dynamic{motion: m, lights: Lighting{Points: make([]Light, 0, 32), Emission: make([]matrix.Vec3, 0, len(tris))}}, nil
}

func (d *Dynamic) Bytes() int {
	return d.motion.Bytes() + int(unsafe.Sizeof(*d)) + cap(d.lights.Points)*int(unsafe.Sizeof(Light{})) + cap(d.lights.Emission)*int(unsafe.Sizeof(matrix.Vec3{}))
}

func (d *Dynamic) Repaired() int { return d.motion.Repaired() }

func (l Lighting) validFor(count int) bool {
	if len(l.Points) > 32 || len(l.Emission) != 0 && len(l.Emission) != count || !validRGB(l.Sky, 1e12) || !validRGB(l.Sun, 1e12) || !validPosition(l.SunDirection) {
		return false
	}
	if l.Sun != (matrix.Vec3{}) && l.SunDirection.LengthSquared() < 1e-12 {
		return false
	}
	for _, v := range l.Emission {
		if !validRGB(v, 1e12) {
			return false
		}
	}
	for _, p := range l.Points {
		if !validRGB(p.Power, 1e12) || !validPosition(p.Position) {
			return false
		}
	}
	return true
}

func (l Lighting) equal(r Lighting) bool {
	return l.SunDirection == r.SunDirection && l.Sun == r.Sun && l.Sky == r.Sky && slices.Equal(l.Points, r.Points) && slices.Equal(l.Emission, r.Emission)
}

// Update returns borrowed linear samples and whether new samples need upload.
// Invalid input leaves the last valid frame intact. Direct mode (zero orders)
// includes visible emission, sun, sky and point lights and skips propagation.
// Each edit starts a new temporal pair. A camera cut needs no invalidation.
func (d *Dynamic) Update(tris []Triangle, l Lighting, orders int) ([]Sample, bool, error) {
	if !l.validFor(len(tris)) || orders < 0 || orders > 5 {
		return nil, false, errors.New("gi: invalid lighting or order count")
	}
	changed, err := d.motion.SetGeometry(tris)
	if err != nil {
		return nil, false, err
	}
	s := d.motion.s
	dirty := changed || !d.valid || s.orders != orders || !l.equal(d.lights)
	if dirty {
		points := append(d.lights.Points[:0], l.Points...)
		emission := append(d.lights.Emission[:0], l.Emission...)
		d.lights = l
		d.lights.Points, d.lights.Emission = points, emission
		d.valid = true
		s.orders, s.processed, s.filterValid = orders, 0, false
		d.illuminate()
		if orders == 0 {
			s.processed = s.directions
		}
	}
	if s.processed < s.directions {
		s.filterValid = false
		s.gather()
		dirty = true
	}
	return s.samples, dirty, nil
}

// Filtered returns the optional display reconstruction for the last update.
func (d *Dynamic) Filtered() []Sample { return d.motion.s.Filtered() }

func (d *Dynamic) illuminate() {
	m, l := d.motion, d.lights
	s := m.s
	clear(s.samples)
	stride := len(s.samples) / len(s.faces)
	sun := matrix.Vec3{}
	if l.Sun != (matrix.Vec3{}) {
		sun = l.SunDirection.Normal()
	}
	for f, face := range s.faces {
		if face.normal == (matrix.Vec3{}) {
			continue
		}
		var radiance matrix.Vec3
		if len(l.Emission) > 0 {
			radiance = l.Emission[f]
		}
		beam := face.normal.Dot(sun)
		for i := f * stride; i < (f+1)*stride; i++ {
			p := s.origins[i]
			incident := l.Sky.Scale(matrix.Float(m.sky[i]) / matrix.Float(s.directions))
			if beam > 0 && !m.blocked(tinybvh.Ray{Origin: p, Direction: sun, Limit: matrix.FloatMax}) {
				incident.AddAssign(l.Sun.Scale(min(1, beam)))
			}
			for _, source := range l.Points {
				delta := source.Position.Subtract(p)
				dot := face.normal.Dot(delta)
				r2 := delta.LengthSquared()
				if dot <= 0 || r2 <= 0 || m.blocked(tinybvh.Ray{Origin: p, Direction: delta, Limit: 1}) {
					continue
				}
				cosine := min(1, dot/matrix.Sqrt(r2))
				incident.AddAssign(source.Power.Scale(cosine / max(.04, r2)))
			}
			s.samples[i].Direct = radiance.Add(face.albedo.Multiply(incident))
		}
	}
}
