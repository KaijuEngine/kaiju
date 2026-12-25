// Copyright (c) 2015-present Brent Farris. MIT License.

package chartref

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

func referenceScene(t *testing.T, faces []incident.Triangle) Geometry {
	t.Helper()
	var verts []matrix.Vec3
	for _, f := range faces {
		verts = append(verts, f.P[:]...)
	}
	tree, err := tinybvh.New(verts, nil, tinybvh.Options{Layout: tinybvh.Binary})
	if err != nil {
		t.Fatal(err)
	}
	return Geometry{Tree: tree, Faces: faces}
}

func TestReferenceContact(t *testing.T) {
	// Reduced FP32 miss. Near a corner, each triangle independently
	// rounded one barycentric negative. The ray went through the diagonal
	// to a donor several metres away. Mirror and reverse the near wall too.
	for _, sign := range []matrix.Float{-1, 1} {
		x := sign * .99999994
		near := quad(matrix.Vec3{x, .45, -1.14}, matrix.Vec3{x, 0, -1.14},
			matrix.Vec3{x, 0, -.26}, matrix.Vec3{x, .45, -.26}, matrix.Vec3{})
		farX := sign * -4
		far := quad(matrix.Vec3{farX, 5, -5}, matrix.Vec3{farX, 0, -5},
			matrix.Vec3{farX, 0, 0}, matrix.Vec3{farX, 5, 0}, matrix.Vec3{})
		r := tinybvh.Ray{Origin: matrix.Vec3{sign * 1.0000119, 1e-6, -.26001406},
			Direction: matrix.Vec3{-sign * .80179864, .54245543, -.250721}, Limit: 10}
		want := (float64(x) - float64(r.Origin[0])) / float64(r.Direction[0])
		for range 2 {
			s := referenceScene(t, append(far, near...))
			h, hit := s.Intersect(r, false)
			if !hit || h.Prim < 2 || math.Abs(h.T-want) > 1e-16 {
				t.Fatalf("near wall missed: hit=%v %+v want distance %.12g", hit, h, want)
			}
			segment := r
			segment.Limit = 1
			if _, blocked := s.Intersect(segment, true); !blocked {
				t.Fatal("shadow ray crossed near wall")
			}
			rClear := r
			rClear.Origin[1] = -.00002
			if h, hit := s.Intersect(rClear, false); !hit || h.Prim >= 2 || h.T < 6 {
				t.Fatal("clear ray lost distant donor", h, hit)
			}
			rClear.Limit = 1
			if _, blocked := s.Intersect(rClear, true); blocked {
				t.Fatal("false shadow outside near wall")
			}
			for i := range near {
				p := &near[i].P
				p[1], p[2] = p[2], p[1]
			}
		}
	}
}

func TestReferenceEdges(t *testing.T) {
	s := referenceScene(t, quad(matrix.Vec3{-1, -1, 0}, matrix.Vec3{1, -1, 0},
		matrix.Vec3{1, 1, 0}, matrix.Vec3{-1, 1, 0}, matrix.Vec3{}))
	for _, side := range []matrix.Float{-1, 1} {
		r := tinybvh.Ray{Origin: matrix.Vec3{0, 0, side}, Direction: matrix.Vec3{0, 0, -side}, Limit: 1}
		if _, blocked := s.Intersect(r, true); blocked {
			t.Fatal("occluder at excluded endpoint")
		}
		r.Limit = 2
		if h, hit := s.Intersect(r, false); !hit || h.T != 1 || h.Prim != 0 || h.U != 0 || h.V != .5 {
			t.Fatal("shared diagonal", h, hit)
		}
		for _, edge := range []matrix.Float{-1, 1} {
			for _, offset := range []matrix.Float{-0x1p-23, 0, 0x1p-23} {
				r.Origin[0] = edge * (1 + offset)
				if _, hit := s.Intersect(r, false); hit != (offset <= 0) {
					t.Fatal("edge widened or lost", r, hit)
				}
			}
		}
	}
}
