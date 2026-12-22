package gilab

import (
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Keep one lighting chart per original side, even at high tessellation.
// Each chart has 2*n*n consecutive primitives with front-facing winding.
func trianglePoints(w *world, n int) []vec {
	points := make([]vec, 0, 6*n*n*len(w.faces))
	for _, f := range w.faces {
		vertex := func(x, y int) vec {
			p := f.origin
			p[f.u] += (f.end[f.u] - p[f.u]) * (scalar(x) / scalar(n))
			p[f.v] += (f.end[f.v] - p[f.v]) * (scalar(y) / scalar(n))
			if x == n {
				p[f.u] = f.end[f.u]
			}
			if y == n {
				p[f.v] = f.end[f.v]
			}
			return p
		}
		for y := range n {
			for x := range n {
				a, b, c, d := vertex(x, y), vertex(x+1, y), vertex(x+1, y+1), vertex(x, y+1)
				if f.sign < 0 {
					b, d = d, b
				}
				points = append(points, a, b, c, a, c, d)
			}
		}
	}
	return points
}

type triangleBridge struct {
	tree     *tinybvh.BVH
	faces    []face
	perFace  int
	vertices int
	build    time.Duration
}

// Only the test candidate receives this structure. The analytic reference,
// cached blocker hints, prediction and shutter tests all retain v1 semantics.
func buildTriangleBridge(t *testing.T, w *world, n int, guard bool) *triangleBridge {
	t.Helper()
	start := time.Now()
	points := trianglePoints(w, n)
	if guard {
		// TinyBVH can miss both incident triangles at an internal split
		// due to roundoff. Test a conservative coplanar proxy as a
		// separate control. Expand each subcell at most 20 micrometres
		// per axis within its parent rectangle. Silhouettes remain fixed.
		// This does not apply to arbitrary meshes or the raw control.
		for i, p := range points {
			f := &w.faces[i/(6*n*n)]
			cell := (i / 6) % (n * n)
			for _, axis := range [2]int{f.u, f.v} {
				j := cell % n
				if axis == f.v {
					j = cell / n
				}
				mid := f.origin[axis] + (f.end[axis]-f.origin[axis])*(scalar(j)+.5)/scalar(n)
				if p[axis] < mid {
					points[i][axis] = max(f.origin[axis], p[axis]-.00002)
				} else {
					points[i][axis] = min(f.end[axis], p[axis]+.00002)
				}
			}
		}
	}
	tree, err := tinybvh.New(points, nil, tinybvh.Options{Layout: tinybvh.Wide8})
	if err != nil {
		t.Fatal(err)
	}
	return &triangleBridge{tree, w.faces, 2 * n * n, storage(points), time.Since(start)}
}

func (a *triangleBridge) trace(p, d vec, limit scalar) hit {
	h, ok := a.tree.IntersectFront(tinybvh.Ray{Origin: p, Direction: d, Limit: limit}, false)
	if !ok || h.T <= 0 {
		return hit{face: -1}
	}
	id := int(h.Prim) / a.perFace
	// Once the triangle query has chosen the surface, calculate its
	// chart coordinates in v1's arithmetic order. A tiny difference in
	// the rounded t can otherwise select a neighboring 20 cm receiver.
	f := &a.faces[id]
	dist := (f.origin[f.axis] - p[f.axis]) / d[f.axis]
	pos := p.Add(d.Scale(dist))
	pos[f.axis] = f.origin[f.axis]
	return hit{face: id, pos: pos}
}

// All retained slices on a triangle BLAS, including the borrowed triangle
// soup and SIMD packing. Excludes slice headers, allocator and build scratch.
func (a *triangleBridge) bytes() int {
	return a.tree.StorageBytes() + a.vertices
}

func TestTriangleTraversal(t *testing.T) {
	for scene := range scenes {
		w := fixture(settings{scene: scene, size: .2})
		for _, n := range []int{1, 7} {
			mesh := buildTriangleBridge(t, w, n, n > 1)
			if got := mesh.tree.PrimitiveCount(); got != 2*n*n*len(w.faces) {
				t.Fatalf("triangle count %d", got)
			}
			// Non-unit rays with open endpoints, deliberately avoiding
			// ambiguous shared edges. The brute-force world has no accelerator.
			r := rng(123456)
			var disagreed int
			for range 4096 {
				p := vec{r.next() * 8, r.next() * 4, r.next() * 4}
				d := vec{2*r.next() - 1, 2*r.next() - 1, 2*r.next() - 1}
				limit := r.next() * 10
				want, got := w.trace(p, d, limit), mesh.trace(p, d, limit)
				if got.face != want.face || got.pos.Subtract(want.pos).Length() > .00001 {
					disagreed++
				}
			}
			if disagreed != 0 {
				t.Errorf("%s grid %d: %d/4096 mismatches", scenes[scene], n, disagreed)
			}
			if w.accel != nil {
				t.Fatal("triangle backend modified reference world")
			}
		}
	}
}

// Subdivide every surface equally, keeping the total close to target.
func bridgeDivisions(w *world, target int) int {
	return max(1, int(matrix.Sqrt(scalar(target)/scalar(2*len(w.faces)))+.5))
}
