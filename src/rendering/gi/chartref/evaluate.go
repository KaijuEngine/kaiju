// Copyright (c) 2015-present Brent Farris. MIT License.

// Package chartref measures the first diffuse bounce at fixed surface
// positions for offline receiver comparisons. Every call builds a temporary
// intersection tree and traces fresh paths. No links or history are retained.
// It assumes opaque triangles, geometric normals and diffuse emission.
// Finite samples can miss small openings. The normal offset limits accuracy
// at contacts and at gaps approaching floating-point precision.
package chartref

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"math/rand/v2"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Query identifies a world-space point on the reflecting side of Face.
type Query struct {
	Face     int
	Position matrix.Vec3
}

// Estimate.RGB is linear indirect irradiance divided by pi, before applying
// receiver reflectance. StdErr estimates sampling noise from independent
// randomized replicates. It cannot bound geometric or material bias, and a
// zero estimate does not prove that a narrow light path is absent.
type Estimate struct {
	RGB, StdErr matrix.Vec3
}

type surface struct {
	normal, lift matrix.Vec3
}

type scene struct {
	Geometry
	lights          []incident.Source
	sample, emitted func(int, matrix.Float, matrix.Float) matrix.Vec3
	surfaces        []surface
}

// Evaluate returns one estimate per query in input order. sample, when
// provided, replaces Triangle.Albedo with effective linear diffuse albedo
// at donor barycentrics (1-u-v,u,v). It must be deterministic and safe for
// concurrent reads. Only hit locations are sampled. Empty lights mean black.
// The batch accepts 1..65536 faces in a +/-1e6 world, up to 32 sources and
// 1..131072 queries. Triangle and sampled albedos must lie in [0,1].
// Allow 2..65536 rays per query and at most 64 million rays including worst-case
// shadow work. An error discards the whole batch.
func Evaluate(faces []incident.Triangle, lights []incident.Source, sample func(face int, u, v matrix.Float) matrix.Vec3, queries []Query, samples int, seed uint64) ([]Estimate, error) {
	return EvaluateEmissive(faces, lights, sample, nil, queries, samples, seed)
}

// EvaluateEmissive adds outgoing linear RGB radiance from the front side of
// each visible first hit, even when lights is empty or the albedo is black.
// emitted uses the same barycentrics and concurrency contract as sample in
// Evaluate. Its channel values must lie in [0,1e12]. Nil means no emission.
func EvaluateEmissive(faces []incident.Triangle, lights []incident.Source, sample, emitted func(face int, u, v matrix.Float) matrix.Vec3, queries []Query, samples int, seed uint64) ([]Estimate, error) {
	if len(faces) == 0 || len(faces) > 65536 || len(lights) > 32 || len(queries) == 0 || len(queries) > 131072 ||
		samples < 2 || samples > 65536 || len(queries) > 64_000_000/samples/(len(lights)+1) {
		return nil, errors.New("chartref: invalid scene size or ray budget")
	}
	s := scene{Geometry: Geometry{Faces: faces}, lights: slices.Clone(lights), sample: sample, emitted: emitted, surfaces: make([]surface, len(faces))}
	for i, l := range lights {
		if !validSource(l) {
			return nil, fmt.Errorf("chartref: invalid source %d", i)
		}
		if l.Kind != incident.PointSource {
			s.lights[i].Direction = l.Direction.Normal()
		}
	}
	vertices := make([]matrix.Vec3, 0, 3*len(faces))
	for i, f := range faces {
		a, b, c := f.P[0], f.P[1], f.P[2]
		n := b.Subtract(a).Cross(c.Subtract(a))
		if !within(a, -1e6, 1e6) || !within(b, -1e6, 1e6) || !within(c, -1e6, 1e6) ||
			!(n.LengthSquared() >= 1e-20) || !within(f.Albedo, 0, 1) {
			return nil, fmt.Errorf("chartref: invalid triangle %d", i)
		}
		n.Normalize()
		scale := n.Abs().Dot(matrix.Vec3Max(a.Abs(), b.Abs(), c.Abs()))
		s.surfaces[i] = surface{n, n.Scale(max(1e-6, 16*matrix.FloatEpsilon*scale))}
		vertices = append(vertices, f.P[:]...)
	}
	for i, q := range queries {
		if q.Face < 0 || q.Face >= len(faces) || !onFace(q.Position, faces[q.Face], s.surfaces[q.Face].normal) {
			return nil, fmt.Errorf("chartref: query %d outside its source face", i)
		}
	}
	out := make([]Estimate, len(queries))
	if len(lights) == 0 && emitted == nil {
		return out, nil
	}
	workers := min(8, runtime.GOMAXPROCS(0), len(queries))
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Binary, Workers: workers})
	if err != nil {
		return nil, err
	}
	s.Tree = tree
	var invalid atomic.Bool
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for i := worker; i < len(queries) && !invalid.Load(); i += workers {
				e, ok := s.estimate(queries[i], samples, seed)
				if !ok {
					invalid.Store(true)
					return
				}
				out[i] = e
			}
		})
	}
	wg.Wait()
	if invalid.Load() {
		return nil, errors.New("chartref: invalid hit albedo, emission or non-finite result")
	}
	return out, nil
}

func within(v matrix.Vec3, lo, hi matrix.Float) bool {
	for _, x := range v {
		if !(x >= lo && x <= hi) {
			return false
		}
	}
	return true
}

func validSource(l incident.Source) bool {
	if !within(l.Position, -1e6, 1e6) || !within(l.Radiance, 0, 1e12) ||
		!within(matrix.Vec3{l.Constant, l.Linear, l.Quadratic}, 0, 1e12) ||
		!(l.ClusterRange >= 0 && l.ClusterRange <= 1e12) || !within(l.Direction, -1e6, 1e6) ||
		!(l.Cutoff >= -1 && l.Cutoff <= 1 && l.OuterCutoff >= -1 && l.OuterCutoff <= 1) {
		return false
	}
	switch l.Kind {
	case incident.PointSource:
		return true
	case incident.SpotSource:
		return l.Direction.LengthSquared() > 1e-8 && l.Cutoff >= l.OuterCutoff
	case incident.DirectionalSource:
		return l.Direction.LengthSquared() > 1e-8
	default:
		return false
	}
}

// Permit roundoff from world-space barycentric reconstruction. A query may
// lie on a shared edge. Its explicit face still supplies the shading normal.
func onFace(p matrix.Vec3, f incident.Triangle, n matrix.Vec3) bool {
	if !within(p, -1e6, 1e6) {
		return false
	}
	scale := matrix.Vec3Max(f.P[0].Abs(), f.P[1].Abs(), f.P[2].Abs())
	eps := max(1e-6, 16*matrix.FloatEpsilon*max(scale[0], scale[1], scale[2]))
	if matrix.Abs(n.Dot(p.Subtract(f.P[0]))) > eps {
		return false
	}
	for i, a := range f.P {
		e := f.P[(i+1)%3].Subtract(a)
		if e.Cross(p.Subtract(a)).Dot(n) < -eps*e.Length() {
			return false
		}
	}
	return true
}

// The scramble depends on the world query rather than task assignment or
// batch order. Each replicate jitters the radial strata and independently
// digitally shifts the base-two radical inverse for the azimuth.
func (s *scene) estimate(q Query, samples int, seed uint64) (Estimate, bool) {
	f := s.surfaces[q.Face]
	origin := q.Position.Add(f.lift)
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(f.normal[0]) > .8 {
		axis = matrix.Vec3{0, 1, 0}
	}
	t := axis.Cross(f.normal).Normal()
	b := f.normal.Cross(t)
	key := uint64(q.Face)
	for _, x := range q.Position {
		key = (key ^ math.Float64bits(float64(x))) * 0x9e3779b97f4a7c15
		key ^= key >> 32
	}
	rng := rand.NewPCG(seed, key)
	replicates := min(8, samples)
	var mean, m2 [3]float64
	total := 0
	for r := range replicates {
		count := samples / replicates
		if r < samples%replicates {
			count++
		}
		scramble := rng.Uint64()
		jitter := (float64(uint32(scramble)) + .5) / 4294967296
		var sum [3]float64
		for j := range count {
			u := (float64(j) + jitter) / float64(count)
			v := (float64(bits.Reverse32(uint32(j))^uint32(scramble>>32)) + .5) / 4294967296
			sin, cos := math.Sincos(2 * math.Pi * v)
			radius := math.Sqrt(u)
			d := t.Scale(matrix.Float(radius * cos)).Add(b.Scale(matrix.Float(radius * sin))).Add(f.normal.Scale(matrix.Float(math.Sqrt(1 - u))))
			light, ok := s.bounce(origin, d)
			if !ok {
				return Estimate{}, false
			}
			for k, x := range light {
				sum[k] += float64(x)
			}
		}
		total += count
		for k, x := range sum {
			// Cosine importance sampling cancels the receiving cosine/pi.
			// Misses and blocked samples remain in the denominator.
			value := x / float64(count)
			diff := value - mean[k]
			mean[k] += diff * float64(count) / float64(total)
			m2[k] += float64(count) * diff * (value - mean[k])
		}
	}
	var result Estimate
	for k, x := range mean {
		result.RGB[k] = matrix.Float(x)
		result.StdErr[k] = matrix.Float(math.Sqrt(max(0, m2[k]) / float64(samples*(replicates-1))))
	}
	return result, within(result.RGB, 0, matrix.FloatMax) && within(result.StdErr, 0, matrix.FloatMax)
}

func (s *scene) bounce(origin, d matrix.Vec3) (matrix.Vec3, bool) {
	h, found := s.Intersect(tinybvh.Ray{Origin: origin, Direction: d, Limit: matrix.FloatMax}, false)
	// Closest hit is deliberately two-sided. A back face terminates the
	// path even when there is a bright surface behind it.
	if !found || s.surfaces[h.Prim].normal.Dot(d) >= 0 {
		return matrix.Vec3{}, true
	}
	face := s.Faces[h.Prim]
	rho := face.Albedo
	if s.sample != nil {
		rho = s.sample(int(h.Prim), h.U, h.V)
		if !within(rho, 0, 1) {
			return matrix.Vec3{}, false
		}
	}
	var emission matrix.Vec3
	if s.emitted != nil {
		emission = s.emitted(int(h.Prim), h.U, h.V)
		if !within(emission, 0, 1e12) {
			return matrix.Vec3{}, false
		}
	}
	if rho == (matrix.Vec3{}) || len(s.lights) == 0 {
		return emission, true
	}
	var p matrix.Vec3
	for k := range p {
		p[k] = matrix.Float(float64(origin[k]) + h.T*float64(d[k]))
	}
	f := s.surfaces[h.Prim]
	var sum matrix.Vec3
	for _, l := range s.lights {
		if l.Radiance == (matrix.Vec3{}) {
			continue
		}
		ray := tinybvh.Ray{Origin: p.Add(f.lift), Direction: l.Direction.Negative(), Limit: 4e6}
		scale := matrix.Float(1)
		direction := ray.Direction
		if l.Kind != incident.DirectionalSource {
			delta := l.Position.Subtract(p)
			dist := delta.Length()
			if dist == 0 || l.ClusterRange > 0 && dist >= l.ClusterRange {
				continue
			}
			direction = delta.Shrink(dist)
			scale = 1 / max(.0001, l.Constant+l.Linear*dist+l.Quadratic*dist*dist)
			if l.ClusterRange > 0 && dist > .9*l.ClusterRange {
				w := (dist/l.ClusterRange - .9) * 10
				scale *= max(0, 1-w*w*(3-2*w))
			}
			if l.Kind == incident.SpotSource {
				theta := -direction.Dot(l.Direction)
				scale *= min(1, max(0, (theta-l.OuterCutoff)/max(.0001, l.Cutoff-l.OuterCutoff)))
			}
			ray.Direction, ray.Limit = l.Position.Subtract(ray.Origin), 1
		}
		cosine := min(1, f.normal.Dot(direction))
		if cosine > 0 && scale > 0 {
			if _, blocked := s.Intersect(ray, true); blocked {
				continue
			}
			sum.AddAssign(l.Radiance.Scale(cosine * scale))
		}
	}
	// Only the reflected analytic light passes through the donor's BRDF.
	return sum.Multiply(rho).Scale(1 / math.Pi).Add(emission), true
}
