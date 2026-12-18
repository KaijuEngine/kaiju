package engine_entity_data_tilemap

import (
	"kaijuengine.com/engine/systems/physics2d"
	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/matrix"
	"testing"
)

func collisionFixture(t *testing.T) *Layer {
	t.Helper()
	l := dormantLayer()
	l.doc.Tiles[0].Collision = "solid"
	l.doc.Tiles[1].Collision = "missing"
	if err := l.ConfigureCollider(&TileColliderEntityData{Layer: 1, Mask: ^uint32(0), CollisionOnly: true}); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestTileCollisionRingAcrossChunks(t *testing.T) {
	l := collisionFixture(t)
	cells := tilemap.Cells{}
	hole := tilemap.Coord{X: 32, Y: 0}
	for x := 30; x <= 34; x++ {
		for y := -2; y <= 2; y++ {
			c := tilemap.Cell{X: x, Y: y, Tile: "a"}
			if c.Coord() != hole {
				cells[c.Coord()] = c
			}
		}
	}
	if err := l.ReplaceCells(cells); err != nil {
		t.Fatal(err)
	}
	c := l.Collider()
	first := c.Stats()
	if first.Chunks != 4 || first.Rebuilt != 4 || first.Edges != 8 || first.Holes != 1 || first.Contours != 2 || first.Cells != 24 || !first.CollisionOnly || len(l.Drawings()) != 0 {
		t.Fatal(first)
	}
	var w physics2d.World
	world := matrix.Mat4Identity()
	world.Translate(matrix.Vec3{8, 3, 0})
	world.Rotate(matrix.Vec3{0, 0, 90})
	world.Scale(matrix.Vec3{-2, 3, 1})
	point := func(x matrix.Float) bool {
		return len(w.Point(world.TransformPoint(matrix.Vec3{x, .5, 0}).AsVec2(), 1)) == 1
	}
	body, err := w.Add("ring", physics2d.DefaultSettings(), transformContours(c.Outlines(), world))
	if err != nil {
		t.Fatal(err)
	}
	c.body, c.world = body, world
	if !point(31.5) || point(32.5) || point(15) {
		t.Fatal("mirrored collider lost its hole or orientation")
	}
	if err := l.SetCell(tilemap.Cell{X: 32, Tile: "b"}); err == nil || c.Stats() != first || point(32.5) || len(l.Cells()) != 24 {
		t.Fatal("invalid stroke was accepted", err)
	}
	if err := l.SetCell(tilemap.Cell{X: 32, Tile: "a"}); err != nil {
		t.Fatal(err)
	}
	if s := c.Stats(); s.Rebuilt != 5 || s.Holes != 0 || s.Edges != 4 || s.Contours != 1 || !point(32.5) {
		t.Fatal(s)
	}
	if err := l.Erase(hole); err != nil {
		t.Fatal(err)
	}
	if s := c.Stats(); s.Rebuilt != 6 || s.Holes != 1 || s.Edges != 8 || point(32.5) {
		t.Fatal(s)
	}
}

func TestTileCollisionBodyCrossesSeam(t *testing.T) {
	l := collisionFixture(t)
	cells := tilemap.Cells{}
	for x := 25; x < 40; x++ {
		cells[tilemap.Coord{X: x}] = tilemap.Cell{X: x, Tile: "a"}
	}
	if err := l.ReplaceCells(cells); err != nil {
		t.Fatal(err)
	}
	var w physics2d.World
	s := physics2d.DefaultSettings()
	s.Friction = 0
	c := l.Collider()
	ground, err := w.Add("ground", s, c.Outlines())
	if err != nil {
		t.Fatal(err)
	}
	c.body, c.world = ground, matrix.Mat4Identity()
	s.Kind = "dynamic"
	s.Velocity = matrix.Vec2{2, 0}
	actor, err := w.Add("actor", s, []physics2d.Contour{{Closed: true, Points: []matrix.Vec2{{-.25, -.25}, {.25, -.25}, {.25, .25}, {-.25, .25}}}})
	if err != nil {
		t.Fatal(err)
	}
	actor.Position = matrix.Vec2{30, 1.25}
	for range 120 {
		w.Step(1.0 / 60)
	}
	if !actor.Grounded() || actor.Position[0] < 33.95 || matrix.Abs(actor.Position[1]-1.25) > .001 {
		t.Fatal(actor.Position, actor.Contacts())
	}
	actor.Velocity = matrix.Vec2{}
	for x := 33; x <= 34; x++ {
		if err := l.Erase(tilemap.Coord{X: x}); err != nil {
			t.Fatal(err)
		}
	}
	for range 60 {
		w.Step(1.0 / 60)
	}
	if actor.Grounded() || actor.Position[1] >= 0 {
		t.Fatal("edited gap did not open", actor.Position)
	}
}

func TestTileCollisionShapes(t *testing.T) {
	l := collisionFixture(t)
	l.doc.TileShapes = map[string]shape2d.Shape{"half": {Kind: "rectangle", Size: matrix.Vec2{1, .5}, Center: matrix.Vec2{0, -.25}}, "edge": {Kind: "edge", Points: []matrix.Vec2{{-.5, .5}, {.5, .5}}}}
	l.doc.Tiles[1].Collision = "half"
	pair := func(x, y int, id string) ColliderStats {
		t.Helper()
		cells := tilemap.Cells{{X: -1}: {X: -1, Tile: "a"}, {X: x, Y: y}: {X: x, Y: y, Tile: id}}
		if err := l.ReplaceCells(cells); err != nil {
			t.Fatal(err)
		}
		return l.Collider().Stats()
	}
	if s := pair(0, 1, "a"); s.Contours != 2 || s.Edges != 8 {
		t.Fatal(s)
	}
	if s := pair(0, 0, "b"); s.Contours != 1 || s.Edges != 6 {
		t.Fatal(s)
	}
	l.doc.Tiles[0].Collision = "half"
	shape, err := l.grid.TileOutline(l.doc, tilemap.Cell{Tile: "a", FlipY: true, Rotation: 90})
	if err != nil || signedArea(shape.Points) != .5 {
		t.Fatal(shape, err)
	}
	for _, p := range shape.Points {
		if p[0] < .5 {
			t.Fatal("flip before turn", p)
		}
	}
	if err := l.ReplaceCells(nil); err != nil {
		t.Fatal(err)
	}
	l.doc.Tiles[0].Collision = "edge"
	if s := pair(0, 0, "a"); s.Contours != 1 || s.Edges != 1 || l.Collider().Outlines()[0].Closed {
		t.Fatal(s)
	}
}

func TestTileCollisionProjectedSeams(t *testing.T) {
	for _, projection := range []string{"orthogonal", "isometric", "diamond", "staggered", "hexagonal"} {
		l := collisionFixture(t)
		l.grid.Projection = projection
		l.grid.CellSize = matrix.Vec2{.91, .61}
		l.grid.Origin = matrix.Vec2{.12, -.3}
		a := tilemap.Coord{X: -33, Y: 31}
		for _, b := range l.grid.Neighbors(a) {
			cells := tilemap.Cells{a: {X: a.X, Y: a.Y, Tile: "a"}, b: {X: b.X, Y: b.Y, Tile: "a"}}
			if err := l.ReplaceCells(cells); err != nil {
				t.Fatal(projection, err)
			}
			if s := l.Collider().Stats(); s.Contours != 1 || s.Holes != 0 || s.Edges > 2*len(l.grid.Corners(a))-2 {
				t.Fatal(projection, b, s)
			}
		}
	}
}
