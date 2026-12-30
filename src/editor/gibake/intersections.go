// Copyright (c) 2015-present Brent Farris. MIT License.

package gibake

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Use the same world-space offset for all ray paths. Discard hits on the
// receiver plane by lifting the origin along the geometric normal.
const rayOffset = matrix.Float(0.001)

type geometry struct {
	scene        *Scene
	tracer       Tracer
	normalMatrix []matrix.Mat4
}

func newGeometry(s *Scene, t Tracer) (*geometry, error) {
	if s == nil || t == nil {
		return nil, errors.New("GI: tracing requires a scene and backend")
	}
	g := &geometry{scene: s, tracer: t, normalMatrix: make([]matrix.Mat4, len(s.Instances))}
	for i := range s.Instances {
		m := s.Instances[i].Model
		m.Inverse()
		g.normalMatrix[i] = m.Transpose()
	}
	return g, nil
}

// A normal transformed with the inverse transpose retains the mesh's
// definition of "outside" through both nonuniform and negative scales.
func worldNormal(m matrix.Mat4, n matrix.Vec3) matrix.Vec3 {
	x := matrix.Mat4MultiplyVec4(m, matrix.Vec4{n[0], n[1], n[2], 0})
	v := matrix.Vec3{x[0], x[1], x[2]}
	if v.LengthSquared() > 0 {
		return v.Normal()
	}
	return matrix.Vec3{}
}

type intersection struct {
	surface  Surface
	face     matrix.Vec3
	distance matrix.Float
}

// InspectSurface evaluates the first triangle's centroid. Match ray hit
// interpolation, instance overrides, normal transforms and texture lookups.
func InspectSurface(obj Instance) (Surface, error) {
	ids := []uint32{0, 1, 2}
	if len(obj.Indices) > 0 {
		ids = obj.Indices
	}
	if len(ids) < 3 || uint64(max(ids[0], ids[1], ids[2])) >= uint64(len(obj.Vertices)) {
		return Surface{}, fmt.Errorf("GI entity %q has no complete first triangle", obj.ID)
	}
	var pos matrix.Vec3
	for _, id := range ids[:3] {
		pos = pos.Add(obj.Vertices[id].Position.Scale(1.0 / 3))
	}
	g := geometry{scene: &Scene{Instances: []Instance{obj}}, normalMatrix: []matrix.Mat4{obj.Model.Inverted().Transpose()}}
	h, err := g.resolve(Ray{Origin: obj.Model.TransformPoint(pos)}, Hit{U: 1.0 / 3, V: 1.0 / 3})
	return h.surface, err
}

// Resolve on the host after traversal. All three paths see the same
// instance values and linear texture samples, including for shadow rays.
func (g *geometry) resolve(ray Ray, h Hit) (intersection, error) {
	if int64(h.Instance) >= int64(len(g.scene.Instances)) || !(h.T >= 0 && h.T <= ray.Limit) {
		return intersection{}, errors.New("GI: invalid hit returned by tracing backend")
	}
	obj := &g.scene.Instances[h.Instance]
	n := len(obj.Indices)
	if n == 0 {
		n = len(obj.Vertices)
	}
	if int64(h.Prim) >= int64(n/3) {
		return intersection{}, fmt.Errorf("GI entity %q: invalid triangle %d", obj.ID, h.Prim)
	}
	a, b, c := h.Prim*3, h.Prim*3+1, h.Prim*3+2
	if len(obj.Indices) > 0 {
		a, b, c = obj.Indices[a], obj.Indices[b], obj.Indices[c]
	}
	if int64(max(a, b, c)) >= int64(len(obj.Vertices)) {
		return intersection{}, fmt.Errorf("GI entity %q: invalid vertex index", obj.ID)
	}
	v0, v1, v2 := &obj.Vertices[a], &obj.Vertices[b], &obj.Vertices[c]
	m := g.normalMatrix[h.Instance]
	face := worldNormal(m, v1.Position.Subtract(v0.Position).Cross(v2.Position.Subtract(v0.Position)))
	w, u, v := 1-h.U-h.V, h.U, h.V
	normal := worldNormal(m, v0.Normal.Scale(w).Add(v1.Normal.Scale(u)).Add(v2.Normal.Scale(v)))
	if normal.IsZero() {
		normal = face
	}
	material := &obj.Material
	s := material.Surface
	if material.Sample != nil {
		in := Inputs{Position: ray.Origin.Add(ray.Direction.Scale(h.T)), Normal: normal}
		for i := range in.UV {
			in.UV[i] = v0.UV0[i]*w + v1.UV0[i]*u + v2.UV0[i]*v
		}
		for i := range in.Color {
			in.Color[i] = v0.Color[i]*float32(w) + v1.Color[i]*float32(u) + v2.Color[i]*float32(v)
		}
		s = material.Sample(in)
	}
	if !finite(s.Albedo) || !finite(s.Emission) || !finite(s.Normal) ||
		matrix.IsNaN(s.Opacity) || matrix.IsNaN(s.Metallic) || matrix.IsInf(s.Opacity, 0) || matrix.IsInf(s.Metallic, 0) {
		return intersection{}, fmt.Errorf("GI entity %q: non-finite material value", obj.ID)
	}
	if s.Normal.LengthSquared() > 0 {
		normal = s.Normal.Normal()
	}
	if normal.Dot(face) < 0 {
		normal = normal.Negative()
	}
	s.Normal = normal
	return intersection{s, face, h.T}, nil
}

// Compact just the rejected cutout rays for another query. Distances in
// the final result always refer to the original caller's world-space ray.
type queryBuffers struct {
	rays    []Ray
	hits    []Hit
	ids     []int
	offsets []matrix.Float
}

func resizeSlice[T any](s []T, n int) []T { return slices.Grow(s[:0], n)[:n] }

func (q *queryBuffers) trace(ctx context.Context, g *geometry, rays []Ray, out []intersection, shadow bool) error {
	q.rays = resizeSlice(q.rays, len(rays))
	q.hits = resizeSlice(q.hits, len(rays))
	q.ids = resizeSlice(q.ids, len(rays))
	q.offsets = resizeSlice(q.offsets, len(rays))
	clear(q.offsets)
	copy(q.rays, rays)
	for i := range rays {
		q.ids[i] = i
	}
	for n := len(rays); n > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := g.tracer.Trace(ctx, q.rays[:n], q.hits[:n]); err != nil {
			return err
		}
		retry := 0
		for i, h := range q.hits[:n] {
			j := q.ids[i]
			if h.Prim == tinybvh.NoPrimitive {
				out[j] = intersection{distance: matrix.FloatMax}
				continue
			}
			if shadow && int64(h.Instance) < int64(len(g.scene.Instances)) && g.scene.Instances[h.Instance].Material.Cutoff <= 0 {
				out[j] = intersection{distance: h.T + q.offsets[i]}
				continue
			}
			ray := q.rays[i]
			hit, err := g.resolve(ray, h)
			if err != nil {
				return err
			}
			hit.distance += q.offsets[i]
			cutoff := g.scene.Instances[h.Instance].Material.Cutoff
			if cutoff <= 0 || hit.surface.Opacity >= cutoff {
				out[j] = hit
				continue
			}
			offset := hit.distance + rayOffset
			if offset >= rays[j].Limit {
				out[j] = intersection{distance: matrix.FloatMax}
				continue
			}
			next := rays[j]
			next.Origin = next.Origin.Add(next.Direction.Scale(offset))
			next.Limit -= offset
			if next.Origin == ray.Origin || offset <= q.offsets[i] {
				return fmt.Errorf("GI: cutout traversal lost precision at %v", ray.Origin)
			}
			q.rays[retry], q.ids[retry], q.offsets[retry] = next, j, offset
			retry++
		}
		n = retry
	}
	return nil
}
