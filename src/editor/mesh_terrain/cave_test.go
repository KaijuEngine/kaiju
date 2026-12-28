package mesh_terrain

import (
	"fmt"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Check the actual triangle crossings through the tunnel, including both the
// ceiling and the top of the hill at the same horizontal location.
func TestTerrainCave(t *testing.T) {
	for _, resolution := range []int{0, 32, 64, 96} {
		name := "solid"
		var terrain Mesh
		if resolution == 0 {
			terrain = modifierResult(t, Mesh{}, Operation{Tool: "box", Center: matrix.Vec3{0, 3, 0}, Size: matrix.Vec3{10, 6, 10}})
		} else {
			name = fmt.Sprintf("hill%d", resolution)
			terrain = modifierResult(t, Mesh{},
				Operation{Tool: "rectangle", Size: matrix.Vec3{20, 1, 20}, Segments: resolution},
				Operation{Tool: "heightSculpt", Radius: 7, Strength: 6, Falloff: 1})
		}
		for _, shape := range []string{"box", "cylinder"} {
			for _, kind := range []string{"entrance", "through"} {
				t.Run(name+"/"+shape+"/"+kind, func(t *testing.T) {
					center := matrix.Vec3{0, 2.5, 0}
					length := matrix.Float(16)
					if kind == "entrance" {
						center[2] = -3
						length = 10
					}
					op := Operation{Tool: "boolean", Cutter: shape, Mode: "subtract", Center: center, Size: matrix.Vec3{3, 3, length}}
					if shape == "cylinder" {
						op.Size, op.Rotation, op.Segments = matrix.Vec3{3, length, 3}, matrix.Vec3{90, 0, 0}, 16
					}
					result := modifierResult(t, terrain, op)
					tree, err := tinybvh.New(result.Positions, result.Indices, tinybvh.Options{})
					if err != nil {
						t.Fatal(err)
					}
					expect := func(from, dir matrix.Vec3, want matrix.Float) {
						t.Helper()
						h, ok := tree.Intersect(tinybvh.Ray{Origin: from, Direction: dir, Limit: 20})
						if want < 0 {
							if ok {
								t.Errorf("unexpected obstruction from %v direction %v at %g", from, dir, h.T)
							}
							return
						}
						if !ok || matrix.Abs(h.T-want) > .01 {
							t.Errorf("from %v direction %v got %g (%t), want %g", from, dir, h.T, ok, want)
							return
						}
						f := result.Indices[3*h.Prim:]
						a, b, c := result.Positions[f[0]], result.Positions[f[1]], result.Positions[f[2]]
						if b.Subtract(a).Cross(c.Subtract(a)).Dot(dir) >= 0 {
							t.Errorf("wrong winding from %v toward %v", from, dir)
						}
					}
					at := matrix.Vec3{0, 2.5, .13}
					expect(at, matrix.Vec3Up(), 1.5)
					expect(at, matrix.Vec3Down(), 1.5)
					expect(at, matrix.Vec3Right(), 1.5)
					expect(matrix.Vec3{0, 9, 0}, matrix.Vec3Down(), 3)
					depth := matrix.Float(-1)
					if kind == "entrance" {
						depth = 11
					}
					expect(matrix.Vec3{.02, 2.49, -9}, matrix.Vec3PositiveZ(), depth)
					checkCaveEdges(t, result, resolution > 0)
				})
			}
		}
	}
}

func TestTerrainOffsetTunnel(t *testing.T) {
	box := DefaultOperation("box")
	box.ShapePivot = "center" // The cutter passes through the middle of the box.
	box.Size = matrix.Vec3{12, 8, 12}
	center := matrix.Vec3{.8, -.5, 0}
	result := modifierResult(t, Mesh{}, box, Operation{Tool: "boolean", Mode: "subtract", Center: center, Size: matrix.Vec3{3, 24, 3}, Rotation: matrix.Vec3{90, 0, 0}, Segments: 16})
	checkCaveEdges(t, result, false)
	tree, err := tinybvh.New(result.Positions, result.Indices, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []matrix.Float{0, .00001, -.00001} {
		query := tinybvh.Ray{Origin: center.Add(matrix.Vec3{v, 0, 0}), Direction: matrix.Vec3Down(), Limit: 20}
		h, ok := tree.IntersectFront(query, false)
		if !ok || matrix.Abs(h.T-1.5) > .001 {
			t.Errorf("ray from %v should hit the tunnel floor at distance 1.5, got %v %t", query.Origin, h, ok)
		}
	}
}

func checkCaveEdges(t *testing.T, m Mesh, open bool) {
	t.Helper()
	edges := make(map[refinementEdge][2]int)
	for i := 0; i < len(m.Indices); i += 3 {
		for j := range 3 {
			a, b := m.Indices[i+j], m.Indices[i+(j+1)%3]
			edge := refinementKey(a, b)
			count := edges[edge]
			if a < b {
				count[0]++
			} else {
				count[1]++
			}
			edges[edge] = count
		}
	}
	bad := 0
	for edge, count := range edges {
		if count == [2]int{1, 1} {
			continue
		}
		a, b := m.Positions[edge[0]], m.Positions[edge[1]]
		if open && count[0]+count[1] == 1 && matrix.Vec3Lerp(a, b, .5).Abs().LargestAxis() == 10 {
			continue
		}
		if bad < 2 {
			t.Errorf("edge %v to %v has %v directed uses", a, b, count)
		}
		bad++
	}
	t.Logf("%d vertices %d triangles %d unmatched edges", len(m.Positions), len(m.Indices)/3, bad)
}
