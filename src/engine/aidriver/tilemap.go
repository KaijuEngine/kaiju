package aidriver

import (
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/tilemap"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
)

func (b *batch) inspectTiles(h *engine.Host, name string, data []byte) (any, error) {
	var q struct {
		ID   string
		X, Y *int
	}
	if err := json.Unmarshal(data, &q); err != nil {
		return nil, err
	}
	var p *tilemap.Coord
	if name == "game.tile" {
		if q.X == nil || q.Y == nil {
			return nil, errors.New("game.tile requires integer x and y")
		}
		p = &tilemap.Coord{X: *q.X, Y: *q.Y}
		if !p.Valid() {
			return nil, errors.New("tile coordinate outside supported range")
		}
	}
	type result struct {
		info session.Args
		err  error
	}
	r, err := dispatch(b.ctx, h, func(ch chan result) {
		e, err := lookupEntity(h, q.ID)
		if err != nil {
			ch <- result{nil, err}
			return
		}
		l := grid.LayerFor(e)
		if l == nil {
			ch <- result{nil, fmt.Errorf("entity %q has no tile layer", q.ID)}
			return
		}
		ch <- result{tileInfo(e, l, p), nil}
	})
	if err != nil {
		return nil, err
	}
	return r.info, r.err
}

func tileInfo(e *engine.Entity, l *grid.Layer, p *tilemap.Coord) session.Args {
	g, world := l.Grid(), e.Transform.WorldMatrix()
	if p != nil {
		c, ok := l.Cell(*p)
		center := g.Local(*p).Add(g.CellSize.Scale(.5))
		info := session.Args{"id": e.Id(), "x": p.X, "y": p.Y, "occupied": ok, "chunk": p.Chunk(), "origin": g.World(world, *p), "center": world.TransformPoint(matrix.Vec3{center[0], center[1], 0})}
		if ok {
			info["cell"] = c
			info["tile"], _ = l.Tile(c.Tile)
		}
		return info
	}
	d := l.Settings()
	cells := l.Cells()
	groups := cells.Chunks()
	chunks := make([]session.Args, 0, len(groups))
	info := session.Args{"id": e.Id(), "count": len(cells), "cellSize": g.CellSize, "origin": g.Origin, "tileset": d.Tileset, "visible": d.Visible, "locked": d.Locked, "sortingLayer": d.SortingLayer, "order": d.Order, "layerName": d.LayerName}
	if e.Parent != nil {
		info["grid"] = e.Parent.Id()
	}
	for _, key := range tilemap.Sorted(groups) {
		lo, hi, ok := l.Bounds(groups[key])
		if !ok {
			continue
		}
		box := geometry.AABBFromMinMax(matrix.Vec3{lo[0], lo[1], 0}, matrix.Vec3{hi[0], hi[1], 0}).Transform(world)
		chunks = append(chunks, session.Args{"x": key.X, "y": key.Y, "count": len(groups[key]), "min": box.Min(), "max": box.Max()})
	}
	if lo, hi, ok := l.Bounds(cells); ok {
		info["localMin"], info["localMax"] = lo, hi
	}
	info["chunks"] = chunks
	return info
}
