package engine_entity_data_tilemap

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine_entity_data/engine_entity_data_tilemap/testdata"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestProjectionFixtures(t *testing.T) {
	for _, tc := range testdata.Projections {
		t.Run(tc.Projection+"-"+tc.Orientation, func(t *testing.T) {
			p := testdata.Address
			g := GridEntityData{CellSize: matrix.Vec2{4, 2}, Origin: matrix.Vec2{-2, -1}, Spacing: matrix.Vec2{2, 2}, Projection: tc.Projection, Orientation: tc.Orientation}
			if err := g.Validate(); err != nil {
				t.Fatal(err)
			}
			if g.Center(p) != tc.Center || g.Cell(tc.Center) != p {
				t.Fatal(g.Center(p), g.Cell(tc.Center))
			}
			world := matrix.Mat4Identity()
			world.Scale(matrix.Vec3{3, 1, 2})
			world.Rotate(matrix.Vec3{30, 15, 70})
			world.Translate(matrix.Vec3{10, -5, 0})
			at := world.TransformPoint(matrix.Vec3{tc.Center[0], tc.Center[1], 0})
			eye := world.TransformPoint(matrix.Vec3{tc.Center[0], tc.Center[1], 5})
			ray := geometry.Ray{Origin: eye, Direction: at.Subtract(eye).Normal()}
			if hit, ok := g.RayCell(world, ray); !ok || hit != p {
				t.Fatal(hit, ok)
			}
			corners := g.Outline(p, p)
			if len(corners) != tc.Edges || len(g.Neighbors(p)) != tc.Edges {
				t.Fatal(corners, g.Neighbors(p))
			}
			for _, corner := range corners {
				inside := tc.Center.Add(corner.Subtract(tc.Center).Scale(.99))
				outside := tc.Center.Add(corner.Subtract(tc.Center).Scale(1.01))
				if g.Cell(inside) != p || g.Cell(outside).Valid() {
					t.Fatal(corner, g.Cell(inside), g.Cell(outside))
				}
			}
			cells := tilemap.Cells{p: {X: p.X, Y: p.Y, Tile: "t"}}
			v, ids, err := g.Geometry(testPalette(), matrix.Vec2i{16, 8}, cells, matrix.ColorWhite())
			if err != nil || len(v) != 4 || len(ids) != 6 {
				t.Fatal(v, ids, err)
			}
			lo, hi, ok := g.Bounds(testPalette(), cells)
			if !ok || lo != tc.Center.Subtract(matrix.Vec2{.5, .5}) || hi != tc.Center.Add(matrix.Vec2{.5, .5}) {
				t.Fatal(lo, hi)
			}
			for _, v := range v {
				if g.Cell(matrix.Vec2{v.Position[0], v.Position[1]}) != p {
					t.Fatal(v)
				}
			}
			cam := cameras.NewStandardCameraOrthographic(2, 2, 100, 100, matrix.Vec3{tc.Center[0], tc.Center[1], 10})
			cam.SetPositionAndLookAt(matrix.Vec3{tc.Center[0], tc.Center[1], 10}, matrix.Vec3{tc.Center[0], tc.Center[1], 0})
			box := geometry.AABBFromMinMax(matrix.Vec3{lo[0], lo[1], 0}, matrix.Vec3{hi[0], hi[1], 0})
			if !box.IntersectsFrustum(cam.Frustum()) {
				t.Fatal("culled a visible cell")
			}
			box.Center[0] += 10
			if box.IntersectsFrustum(cam.Frustum()) {
				t.Fatal("offscreen cell retained")
			}

			// Exhaust parity and chunk boundaries. Verify actual shared polygon
			// edges, compass directions and strict painter order across batches.
			g.Spacing = matrix.Vec2{}
			cells = make(tilemap.Cells)
			chunks := make(map[tilemap.Coord]tilemap.Coord)
			for x := -35; x <= 35; x++ {
				for y := -35; y <= 35; y++ {
					point := tilemap.Coord{X: x, Y: y}
					if g.Cell(g.Center(point)) != point {
						t.Fatal(point, g.Center(point))
					}
					cells[point] = tilemap.Cell{X: x, Y: y, Tile: "t"}
					key := g.BatchKey(point, true)
					if prev, ok := chunks[key]; ok && prev != point.Chunk() {
						t.Fatal("shared chunk key", prev, point, key)
					}
					chunks[key] = point.Chunk()
					if x > -31 || y > -31 {
						continue
					}
					for _, other := range g.Neighbors(point) {
						count := 0
						for _, corner := range g.Corners(point) {
							if slices.Contains(g.Corners(other), corner) {
								count++
							}
						}
						if count != 2 || !slices.Contains(g.Neighbors(other), point) {
							t.Fatal("bad adjacency", point, other)
						}
					}
					labels := g.NeighborOffsets(point)
					if len(labels) != map[int]int{4: 8, 6: 6}[tc.Edges] {
						t.Fatal(labels)
					}
					for name, other := range labels {
						delta := g.Center(other).Subtract(g.Center(point))
						want := ""
						if delta[1] > 0 {
							want = "N"
						} else if delta[1] < 0 {
							want = "S"
						}
						if delta[0] > 0 {
							want += "E"
						} else if delta[0] < 0 {
							want += "W"
						}
						if want != name {
							t.Fatal(name, other, delta)
						}
					}
				}
			}
			sorted := g.Sorted(cells)
			for i, p := range sorted[1:] {
				prior := sorted[i]
				a, b := g.Center(prior), g.Center(p)
				if a[1] == b[1] && a[0] >= b[0] || g.orthogonal() && a[1] > b[1] || !g.orthogonal() && a[1] < b[1] {
					t.Fatal("wrong row order", a, b)
				}
				first := g.DrawOrder(LayerEntityData{}, "tiles", g.BatchKey(prior, true))
				second := g.DrawOrder(LayerEntityData{}, "tiles", g.BatchKey(p, true))
				if rendering.CompareDrawOrder(&first, &second) > 0 {
					t.Fatal("batch order", prior, p, first, second)
				}
			}
		})
	}
}

func TestProjectedAnimationBounds(t *testing.T) {
	doc := testPalette()
	doc.Regions = append(doc.Regions, visual2d.Region{ID: "large", Frame: visual2d.Frame{Source: matrix.Vec4i{0, 0, 16, 16}, Size: matrix.Vec2i{16, 16}}})
	doc.Tiles[0].Clip = "anim"
	doc.Clips = []visual2d.FrameClip{{ID: "anim", Frames: []visual2d.ClipFrame{{Region: "r"}, {Region: "large"}}}}
	g := GridEntityData{CellSize: matrix.Vec2{1, 1}, Projection: "diamond"}
	lo, hi, ok := g.Bounds(doc, tilemap.Cells{{X: -1}: {X: -1, Tile: "t"}})
	if !ok || lo != (matrix.Vec2{-.5, -1.5}) || hi != (matrix.Vec2{1.5, .5}) {
		t.Fatal(lo, hi)
	}
}

func TestProjectionValidation(t *testing.T) {
	for _, g := range []GridEntityData{{Projection: "new"}, {Projection: "hexagonal", Orientation: "columns"}, {Projection: "isometric", Orientation: "flat"}, {Spacing: matrix.Vec2{0, -1}}} {
		g.CellSize = matrix.Vec2{1, 1}
		if g.Validate() == nil || g.Cell(matrix.Vec2Zero()).Valid() {
			t.Fatal(g)
		}
	}
}
