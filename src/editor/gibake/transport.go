// Copyright (c) 2015-present Brent Farris. MIT License.

package gibake

import (
	"context"
	"math"

	"kaijuengine.com/matrix"
)

// Incident is an incoming radiance sample times its solid-angle weight
// divided by pi. A white Lambertian surface receives Energy * max(N.L, 0).
// The analytic direct, sky bounce and surface terms stay distinguishable
// until the consumer accumulates them.
type Incident struct {
	Direction, Energy matrix.Vec3
	Source            Source
}

type Source uint8

const (
	Direct Source = iota
	SurfaceLight
	SkyBounce
)

// The solver deals exclusively in directional samples at world positions.
// Neither the ray backends nor transport need to know the output layout.
type receiver func(index int, sample Incident)

type pathState struct {
	index                 int
	direction, throughput matrix.Vec3
	sequence              uint32
}

type shadowSample struct {
	index    int
	incident Incident
}

type transport struct {
	*geometry
	query    queryBuffers
	rays     []Ray
	paths    []pathState
	hits     []intersection
	shadows  []Ray
	pending  []shadowSample
	blockers []intersection
	emit     receiver
	batch    int
}

// randomUnit converts the upper 24 bits to [0,1). Each path owns its
// sequence, independent of worker scheduling, compaction or adapter.
func randomUnit(state *uint32) matrix.Float {
	*state += 0x9e3779b9
	x := *state
	x = (x ^ (x >> 16)) * 0x7feb352d
	x = (x ^ (x >> 15)) * 0x846ca68b
	x ^= x >> 16
	return matrix.Float(x>>8) * (1.0 / (1 << 24))
}

// A stratified sphere shared across receivers reduces seams and guarantees
// matching samples when independently baking two adjacent regions.
func directions(count int, seed uint32) []matrix.Vec3 {
	out := make([]matrix.Vec3, count)
	phase := randomUnit(&seed)
	for i := range out {
		y := 1 - (matrix.Float(i)+.5)*2/matrix.Float(count)
		r := matrix.Sqrt(max(0, 1-y*y))
		theta := matrix.Float(2*math.Pi) * (phase + matrix.Float(matrix.Mod(float64(i)*.3819660112501051, 1.0)))
		out[i] = matrix.Vec3{r * matrix.Cos(theta), y, r * matrix.Sin(theta)}
	}
	return out
}

func cosineDirection(normal matrix.Vec3, seed *uint32) matrix.Vec3 {
	u := randomUnit(seed)
	theta := 2 * math.Pi * randomUnit(seed)
	r := matrix.Sqrt(u)
	tangent := normal.Orthogonal().Normal()
	return normal.Scale(matrix.Sqrt(1 - u)).
		Add(tangent.Scale(r * matrix.Cos(theta))).
		Add(normal.Cross(tangent).Scale(r * matrix.Sin(theta)))
}

// Match pbrDistanceAttenuation and the smooth range and cone falloffs in
// pbr_lighting.glsl. The light direction points away from its source.
func incidentLight(l *Light, p matrix.Vec3) (Ray, matrix.Vec3) {
	ray := Ray{Origin: p, Limit: matrix.FloatMax}
	atten := max(l.Intensity, 0)
	if l.Type == "directional" {
		if l.Direction.LengthSquared() == 0 {
			return Ray{}, matrix.Vec3{}
		}
		ray.Direction = l.Direction.Normal().Negative()
	} else {
		delta := l.Position.Subtract(p)
		d := delta.Length()
		if d <= rayOffset || l.Range > 0 && d >= l.Range {
			return Ray{}, matrix.Vec3{}
		}
		ray.Direction = delta.Shrink(d)
		ray.Limit = d - rayOffset
		if l.Range > 0 {
			t := max(0, 10*(d/l.Range-.9))
			atten *= 1 - t*t*(3-2*t)
		}
		atten /= max(.0001, l.Constant+l.Linear*d+l.Quadratic*d*d)
		if l.Type == "spot" {
			if l.Direction.LengthSquared() == 0 {
				return Ray{}, matrix.Vec3{}
			}
			c := -l.Direction.Normal().Dot(ray.Direction)
			atten *= min(1, max(0, (c-l.OuterCutoff)/max(.0001, l.Cutoff-l.OuterCutoff)))
		}
	}
	return ray, l.Color.Scale(atten / math.Pi)
}

// Evaluate delta lights explicitly. Camera-independent paths would almost
// surely miss a point source if it were sampled only by random direction.
func (t *transport) light(ctx context.Context, p, n matrix.Vec3, path pathState, direct bool) error {
	for i := range t.scene.Lights {
		l := &t.scene.Lights[i]
		if l.Mode != "baked" && (direct || l.Mode != "mixed") {
			continue
		}
		ray, power := incidentLight(l, p)
		if power == (matrix.Vec3{}) {
			continue
		}
		s := Incident{Direction: ray.Direction, Energy: power, Source: Direct}
		if !direct {
			cos := n.Dot(ray.Direction)
			if cos <= 0 {
				continue
			}
			s = Incident{Direction: path.direction, Energy: power.Multiply(path.throughput).Scale(cos), Source: SurfaceLight}
		}
		if !l.CastsShadows {
			t.emit(path.index, s)
			continue
		}
		t.shadows = append(t.shadows, ray)
		t.pending = append(t.pending, shadowSample{path.index, s})
		if len(t.shadows) >= t.batch {
			if err := t.flushShadows(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *transport) flushShadows(ctx context.Context) error {
	if len(t.shadows) == 0 {
		return nil
	}
	t.blockers = resizeSlice(t.blockers, len(t.shadows))
	if err := t.query.trace(ctx, t.geometry, t.shadows, t.blockers, true); err != nil {
		return err
	}
	for i, b := range t.blockers {
		if b.distance == matrix.FloatMax {
			s := t.pending[i]
			t.emit(s.index, s.incident)
		}
	}
	t.pending = t.pending[:0]
	t.shadows = t.shadows[:0]
	return nil
}

func (t *transport) integrate(ctx context.Context, positions, dirs []matrix.Vec3, bounces int, seed uint32) error {
	t.rays = t.rays[:0]
	t.paths = t.paths[:0]
	// 1/(pi * sample count * uniform-sphere PDF).
	weight := matrix.Vec3One().Scale(4 / matrix.Float(len(dirs)))
	for i, p := range positions {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := t.light(ctx, p, matrix.Vec3{}, pathState{index: i}, true); err != nil {
			return err
		}
		for j, d := range dirs {
			t.rays = append(t.rays, Ray{Origin: p, Direction: d, Limit: matrix.FloatMax})
			t.paths = append(t.paths, pathState{index: i, direction: d, throughput: weight, sequence: seed ^ uint32(j)})
		}
	}
	// One extra segment sees emission or the sky after the final permitted
	// reflection. A miss on the first segment belongs to the live sky.
	for depth := 0; depth <= bounces && len(t.rays) > 0; depth++ {
		t.hits = resizeSlice(t.hits, len(t.rays))
		if err := t.query.trace(ctx, t.geometry, t.rays, t.hits, false); err != nil {
			return err
		}
		live := 0
		for i, h := range t.hits {
			if i%256 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			path := t.paths[i]
			ray := t.rays[i]
			if h.distance == matrix.FloatMax {
				if depth > 0 {
					t.emit(path.index, Incident{path.direction, t.scene.Sky.Multiply(path.throughput), SkyBounce})
				}
				continue
			}
			s := h.surface
			if s.Emission != (matrix.Vec3{}) {
				t.emit(path.index, Incident{path.direction, s.Emission.Multiply(path.throughput), SurfaceLight})
			}
			if depth == bounces || s.Metallic >= 1 || s.Normal.LengthSquared() == 0 {
				continue
			}
			// Lambertian BRDF times cos(theta) / cosine-weighted PDF is
			// just diffuse reflectance. No second cosine or pi here.
			diffuse := matrix.Vec3Max(matrix.Vec3{}, matrix.Vec3Min(s.Albedo, matrix.Vec3One()))
			path.throughput.MultiplyAssign(diffuse.Scale(1 - max(0, s.Metallic)))
			if path.throughput == (matrix.Vec3{}) {
				continue
			}
			face, n := h.face, s.Normal
			if face.Dot(ray.Direction) > 0 {
				face, n = face.Negative(), n.Negative()
			}
			p := ray.Origin.Add(ray.Direction.Scale(h.distance)).Add(face.Scale(rayOffset))
			if err := t.light(ctx, p, n, path, false); err != nil {
				return err
			}
			next := cosineDirection(n, &path.sequence)
			if next.Dot(face) <= 0 {
				continue
			}
			t.rays[live] = Ray{Origin: p, Direction: next, Limit: matrix.FloatMax}
			t.paths[live] = path
			live++
		}
		t.paths = t.paths[:live]
		t.rays = t.rays[:live]
		if err := t.flushShadows(ctx); err != nil {
			return err
		}
	}
	return ctx.Err()
}
