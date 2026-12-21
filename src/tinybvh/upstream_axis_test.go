// Port of TinyBVH 58439efd tests/tiny_bvh_axis_ray_test.cpp.
// Jacco Bikker / Breda University of Applied Sciences (MIT).
package tinybvh

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

const (
	axisPlateDistance   = 2
	axisPlateExtent     = 4
	axisPlateResolution = 16
	axisInstanceSpacing = 20
)

// Subdivide each of the six square plates into a 16 by 16 grid of quads.
func axisPlates() []matrix.Vec3 {
	const step = 2.0 * axisPlateExtent / axisPlateResolution
	verts := make([]matrix.Vec3, 0, 6*axisPlateResolution*axisPlateResolution*6)
	for axis := range 3 {
		u, v := (axis+1)%3, (axis+2)%3
		for _, side := range []matrix.Float{-1, 1} {
			for i := range axisPlateResolution {
				for j := range axisPlateResolution {
					var c [4]matrix.Vec3
					for k := range c {
						c[k][axis] = side * axisPlateDistance
						c[k][u] = -axisPlateExtent + step*matrix.Float(i+(k&1))
						c[k][v] = -axisPlateExtent + step*matrix.Float(j+(k>>1))
					}
					verts = append(verts, c[0], c[1], c[2], c[1], c[3], c[2])
				}
			}
		}
	}
	return verts
}

// Upstream computes the rays and analytic plate distances in single
// precision, even for double-precision traversal.
func axisReference(o, d matrix.Vec3T[float32]) float32 {
	best := float32(1e30)
	for axis := range 3 {
		if d[axis] == 0 {
			continue
		}
		for _, side := range []float32{-1, 1} {
			dist := (side*axisPlateDistance - o[axis]) / d[axis]
			if dist <= 0 || dist >= best {
				continue
			}
			u, v := (axis+1)%3, (axis+2)%3
			if matrix.Abs(o[u]+dist*d[u]) <= axisPlateExtent && matrix.Abs(o[v]+dist*d[v]) <= axisPlateExtent {
				best = dist
			}
		}
	}
	return best
}

func axisCheckRays(t *testing.T, tree *BVH, instances int) {
	t.Helper()
	origins := [...]matrix.Vec3T[float32]{{.1, .2, .35}, {-.3, .25, -.15}, {}}
	component := [...]float32{-1, float32(math.Copysign(0, -1)), 0, 1}
	for inst := range instances {
		for _, o := range origins {
			world := o
			world[2] += float32(inst * axisInstanceSpacing)
			for i := range 64 {
				d := matrix.Vec3T[float32]{component[i&3], component[(i>>2)&3], component[i>>4]}
				if d == (matrix.Vec3T[float32]{}) || (d[0] != 0 && d[1] != 0 && d[2] != 0) {
					continue
				}
				d = d.Normal()
				want := axisReference(o, d)
				ray := Ray{Origin: matrix.Vec3FromArray(world), Direction: matrix.Vec3FromArray(d), Limit: 1e30}
				h, ok := tree.Intersect(ray)
				if !ok || !(matrix.Abs(h.T-matrix.Float(want)) <= matrix.Float(1e-4*want)) {
					t.Fatalf("instance %d, ray %+v: hit %+v (%v), want distance %g", inst, ray, h, ok, want)
				}
				if instances > 1 && h.Instance != uint32(inst) {
					t.Fatalf("ray %+v: hit instance %d, want %d", ray, h.Instance, inst)
				}
				if !tree.IsOccluded(ray) {
					t.Fatalf("instance %d, ray %+v: expected occlusion at %g", inst, ray, want)
				}
				ray.Limit = matrix.Float(want * .99)
				if tree.IsOccluded(ray) {
					t.Fatalf("instance %d, ray %+v: reported occlusion before %g", inst, ray, want)
				}
			}
		}
	}
}

// The plates are invariant under a quarter turn around any principal axis.
// Use exact zeros in the rotation matrices to exercise parallel ray slabs.
func axisCheckInstances(t *testing.T, mesh *BVH) {
	t.Helper()
	var inst [4]Instance
	for i := range inst {
		m := matrix.Mat4Identity()
		if i > 0 {
			u, v := i%3, (i+1)%3
			m[4*u+u], m[4*v+v] = 0, 0
			m[4*v+u], m[4*u+v] = -1, 1
		}
		m[14] = matrix.Float(i * axisInstanceSpacing)
		inst[i] = Instance{BLAS: mesh, Transform: m}
	}
	scene, err := NewTLAS(inst[:], Options{})
	if err != nil {
		t.Fatal(err)
	}
	axisCheckRays(t, scene, len(inst))
}

func TestUpstreamAxisRays(t *testing.T) {
	verts := axisPlates()
	for _, tc := range builderCases {
		t.Run(tc.name, func(t *testing.T) {
			mesh, err := New(verts, nil, Options{Builder: tc.builder})
			if err != nil {
				t.Fatal(err)
			}
			for layout, name := range []string{"Binary", "Wide4", "Wide8"} {
				t.Run(name, func(t *testing.T) {
					if err := mesh.SetLayout(Layout(layout)); err != nil {
						t.Fatal(err)
					}
					axisCheckRays(t, mesh, 1)
					axisCheckInstances(t, mesh)
				})
			}
		})
	}
}
