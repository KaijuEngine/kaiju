package mesh_terrain

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestShapeMetricDefaults(t *testing.T) {
	for _, c := range []struct {
		id               string
		size             matrix.Vec3
		vertices, groups int
	}{
		{"box", matrix.Vec3{1, 1, 1}, 8, 6},
		{"sphere", matrix.Vec3{1, 1, 1}, 1538, 6},
		{"cylinder", matrix.Vec3{1, 2, 1}, 34, 18},
		{"capsule", matrix.Vec3{.5, 1, .5}, 242, 256},
		{"cone", matrix.Vec3{1, 2, 1}, 34, 18},
		{"torus", matrix.Vec3{1.5, .5, 1.5}, 256, 256},
		{"plane", matrix.Vec3{1, 0, 1}, 4, 1},
		{"disc", matrix.Vec3{1, 0, 1}, 17, 16},
		{"arrow", matrix.Vec3{1.2, 3.2, 1.2}, 66, 50},
		{"stairs", matrix.Vec3{1.5, 1.6, 2.4}, 50, 0},
	} {
		t.Run(c.id, func(t *testing.T) {
			op := DefaultOperation(c.id)
			legacy := Operation{Tool: c.id, Segments: 4}
			m := checkGeometryEdit(t, Mesh{}, legacy, op)
			lo, hi := shapeBounds(&m)
			if matrix.Abs(lo.Y()) > 1e-5 || hi.Subtract(lo).Distance(c.size) > 1e-5 {
				t.Fatalf("bounds %v to %v, expected base pivot and size %v", lo, hi, c.size)
			}
			if got := len(m.Positions); got != c.vertices {
				t.Fatalf("vertices %d, want %d", got, c.vertices)
			}
			if got := len(Sections(&m)); c.groups != 0 && got != c.groups {
				t.Fatalf("groups %d, want %d", got, c.groups)
			}
			if c.size.Y() > 0 {
				checkCaveEdges(t, m, false)
			}
		})
	}
}

func TestShapeLegacyAndModernTopology(t *testing.T) {
	op := DefaultOperation("cone")
	op.SegmentsY = 3
	capped := buildGeometry(t, op)
	op.ShapeVersion = 0
	legacy := buildGeometry(t, op)
	if len(capped.Positions)-len(legacy.Positions) != op.Segments {
		t.Fatal("tip ring not isolated to new shapes")
	}
	op = DefaultOperation("disc")
	op.Mode, op.ShapeSlices, op.ShapeMinorRadius = "punctured", 4, 2
	disc := buildGeometry(t, op)
	if len(disc.Positions) != 4*op.Segments || len(borderEdges(&disc)) != 2*op.Segments {
		t.Fatal("annulus ring count or clamped hole")
	}
	op = DefaultOperation("stairs")
	op.Mode = "spiral"
	stairs := buildGeometry(t, op)
	lo, hi := shapeBounds(&stairs)
	if matrix.Abs(lo.X()+hi.X()) > 1e-5 || matrix.Abs(lo.Z()+hi.Z()) > 1e-5 || matrix.Abs(hi.X()-lo.X()-3) > 1e-5 {
		t.Fatalf("spiral extent: %v, %v", lo, hi)
	}
	op = DefaultOperation("sphere")
	op.Segments = 4
	m := buildGeometry(t, op)
	// At the midpoint between an edge and a face center, a cube-mapped
	// coordinate differs from the old purely radial projection.
	want := matrix.Vec3{.5 * matrix.Sqrt(matrix.Float(.875)), .5 + .5*matrix.Sqrt(matrix.Float(.125)), 0}
	for _, p := range m.Positions {
		if p.Distance(want) < 1e-5 {
			return
		}
	}
	t.Fatal("cube-mapped sphere vertex missing")
}
