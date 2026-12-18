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
		info := session.Args{"id": e.Id(), "x": p.X, "y": p.Y, "occupied": ok, "chunk": p.Chunk(),
			"origin": g.World(world, *p), "center": g.WorldCenter(world, *p),
			"corners": g.WorldCorners(world, *p), "neighbors": g.Neighbors(*p)}
		if ok {
			info["cell"] = c
			tile, _ := l.Tile(c.Tile)
			info["tile"], info["navigation"] = tile, tilemap.NavigationFor(tile)
		}
		return info
	}
	d, pages := l.Summary()
	chunks := make([]session.Args, 0, len(pages))
	info := session.Args{"id": e.Id(), "cellSize": g.CellSize, "origin": g.Origin, "tileset": d.Tileset, "visible": d.Visible, "locked": d.Locked, "sortingLayer": d.SortingLayer, "order": d.Order, "layerName": d.LayerName}
	info["projection"], info["orientation"], info["spacing"], info["stream"] = g.ProjectionName(), g.Orientation, g.Spacing, d.Stream
	info["stats"] = l.Stats()
	if c := l.Collider(); c != nil {
		info["tileCollider"] = c.Stats()
	}
	if e.Parent != nil {
		info["grid"] = e.Parent.Id()
	}
	var bounds geometry.AABB
	count := 0
	for i, page := range pages {
		if i == 0 {
			bounds = page.Bounds
		} else {
			bounds = geometry.AABBUnion(bounds, page.Bounds)
		}
		count += page.Count
		box := page.Bounds.Transform(world)
		chunks = append(chunks, session.Args{"x": page.Coord.X, "y": page.Coord.Y, "count": page.Count, "resident": page.Resident, "min": box.Min(), "max": box.Max()})
	}
	if count > 0 {
		info["localMin"], info["localMax"] = bounds.Min().AsVec2(), bounds.Max().AsVec2()
	}
	info["chunks"], info["count"] = chunks, count
	return info
}
