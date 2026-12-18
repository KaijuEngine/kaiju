// Package engine_entity_data_tilemap binds projected tile layers to Stage entities.
package engine_entity_data_tilemap

import (
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
)

type GridEntityData struct {
	CellSize    matrix.Vec2 `default:"1,1" tip:"Width and height of each cell in layer-local units."`
	Origin      matrix.Vec2 `tip:"Lower left of the bounding box of cell (0,0), relative to each layer."`
	Projection  string      `tip:"Orthogonal (default), isometric, diamond, staggered or hexagonal."`
	Orientation string      `tip:"Isometric or diamond: right or left. Staggered: rows or columns. Hexagonal: pointy or flat."`
	Spacing     matrix.Vec2 `tip:"Extra space in each grid pitch. Gaps do not pick a cell."`
}

type LayerEntityData struct {
	Material           content_id.Material `tip:"Optional Material Studio sprite material for this tile layer."`
	MaterialParameters string              `tip:"Optional Material Studio controls as JSON, e.g. {\"tint\":[1,0.5,0.25]}."`
	MaterialResponses  string              `tip:"Optional Material Studio response values as JSON, e.g. {\"fade\":0.25}."`
	Tileset            content_id.Sprite   `tip:"Choose a Sprite Studio definition with a tile palette."`
	Cells              string              `visible:"false"`
	SortingLayer       int32               `tip:"Higher layers draw later, including relative to sprites."`
	LayerName          string              `tip:"Names sort alphabetically for equal layer numbers."`
	Order              int32               `tip:"Order within the sorting layer, from back to front."`
	Visible            bool                `default:"true" tip:"Display tiles in Stage and the game."`
	Locked             bool                `tip:"Prevent painting this layer in Stage."`
	Stream             bool                `tip:"Load visible chunks on demand. Keep distant chunks encoded until needed."`
}

func init() {
	engine.RegisterEntityData(GridEntityData{})
	engine.RegisterEntityData(LayerEntityData{})
}

func GridBindingKey() string  { return pod.QualifiedNameForLayout(GridEntityData{}) }
func LayerBindingKey() string { return pod.QualifiedNameForLayout(LayerEntityData{}) }

func (g GridEntityData) Validate() error {
	if g.Orientation != "" {
		valid := false
		switch g.Projection {
		case "isometric", "diamond":
			valid = g.Orientation == "right" || g.Orientation == "left"
		case "staggered":
			valid = g.Orientation == "rows" || g.Orientation == "columns"
		case "hexagonal":
			valid = g.Orientation == "pointy" || g.Orientation == "flat"
		}
		if !valid {
			return fmt.Errorf("invalid orientation %q for projection %q", g.Orientation, g.Projection)
		}
	}
	switch g.Projection {
	case "", "orthogonal", "isometric", "diamond", "staggered", "hexagonal":
	default:
		return fmt.Errorf("unknown grid projection %q", g.Projection)
	}
	for i, s := range g.CellSize {
		if !(s > 0) || !(g.Spacing[i] >= 0) || matrix.IsNaN(g.Origin[i]) || matrix.IsInf(matrix.Abs(g.Origin[i])+(s+g.Spacing[i])*(tilemap.MaxCoordinate+1), 0) {
			return errors.New("cell size must be positive, spacing nonnegative and grid coordinates finite")
		}
	}
	return nil
}

func (g GridEntityData) Local(p tilemap.Coord) matrix.Vec2 {
	x, y := g.position(p)
	return g.Origin.Add(matrix.Vec2{matrix.Float(x) / 4 * (g.CellSize[0] + g.Spacing[0]), matrix.Float(y) / 4 * (g.CellSize[1] + g.Spacing[1])})
}

func (g GridEntityData) World(world matrix.Mat4, p tilemap.Coord) matrix.Vec3 {
	v := g.Local(p)
	return world.TransformPoint(matrix.Vec3{v[0], v[1], 0})
}

func (g GridEntityData) WorldCenter(world matrix.Mat4, p tilemap.Coord) matrix.Vec3 {
	v := g.Center(p)
	return world.TransformPoint(matrix.Vec3{v[0], v[1], 0})
}

// RayCell intersects the actual layer plane, including its parent transform.
func (g GridEntityData) RayCell(world matrix.Mat4, ray geometry.Ray) (tilemap.Coord, bool) {
	inv := world
	inv.Inverse()
	origin := inv.TransformPoint(ray.Origin)
	dir := inv.TransformPoint(ray.Origin.Add(ray.Direction)).Subtract(origin)
	if dir[2] == 0 {
		return tilemap.Coord{}, false
	}
	t := -origin[2] / dir[2]
	if !(t >= 0) {
		return tilemap.Coord{}, false
	}
	point := origin.Add(dir.Scale(t))
	p := g.Cell(matrix.Vec2{point[0], point[1]})
	return p, p.Valid()
}

func (d LayerEntityData) Resolve(read func(string) ([]byte, error)) (visual2d.SpriteDocument, tilemap.Cells, error) {
	var doc visual2d.SpriteDocument
	if d.Tileset == "" {
		return doc, nil, errors.New("choose a tileset")
	}
	raw, err := read(string(d.Tileset))
	if err != nil {
		return doc, nil, err
	}
	doc, err = visual2d.DecodeSprite(raw, string(d.Tileset))
	if err != nil {
		return doc, nil, err
	}
	cells, err := tilemap.Decode(d.Cells)
	if err == nil {
		err = cells.Validate(doc)
	}
	return doc, cells, err
}

func (g GridEntityData) Init(e *engine.Entity, _ *engine.Host) {
	if err := g.Validate(); err != nil {
		slog.Error("initializing grid", "entity", e.Name(), "error", err)
		return
	}
	e.AddNamedData(GridBindingKey(), &g)
}

func GridFor(e *engine.Entity) *GridEntityData {
	if e != nil {
		for _, data := range e.NamedData(GridBindingKey()) {
			if g, ok := data.(*GridEntityData); ok {
				return g
			}
		}
	}
	return nil
}
