package engine_entity_data_tilemap

import (
	"log/slog"
	"slices"

	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// Tile clips share a layer clock. Store one sequence per distinct clip and
// only index resident batches. Neither cells nor their authored tiles change.
type tileAnimation struct {
	pose    visual2d.SpriteDocument
	elapsed float64
	byTile  map[string]int
	clocks  map[string]*tileClock
	dirty   map[tilemap.Coord]bool
	cancel  func()
}

type tileClock struct {
	sequence *visual2d.FrameSequence
	tiles    []int
	resident map[tilemap.Coord]bool
}

func (l *Layer) resetTileAnimations() {
	l.stopTileAnimations()
	a := &l.animation
	for i, t := range l.doc.Tiles {
		if t.Clip == "" {
			continue
		}
		if a.clocks == nil {
			a.clocks = make(map[string]*tileClock)
			a.byTile = make(map[string]int)
			a.dirty = make(map[tilemap.Coord]bool)
			a.pose = l.doc
			a.pose.Tiles = slices.Clone(l.doc.Tiles)
		}
		c := a.clocks[t.Clip]
		if c == nil {
			seq, err := l.doc.Sequence(t.Clip)
			if err != nil {
				slog.Error("loading tile clip", "error", err)
				continue
			}
			c = &tileClock{sequence: seq, resident: make(map[tilemap.Coord]bool)}
			a.clocks[t.Clip] = c
		}
		c.tiles = append(c.tiles, i)
		a.byTile[t.ID] = i
		a.pose.Tiles[i].Region = c.sequence.Frame(0).Region
	}
	if len(a.clocks) != 0 {
		a.cancel = l.host.AddAnimationUpdate(l.advanceTileAnimations)
	}
}

func (l *Layer) stopTileAnimations() {
	if l.animation.cancel != nil {
		l.animation.cancel()
	}
	l.animation = tileAnimation{}
}

func (l *Layer) trackAnimations(key tilemap.Coord) {
	a := &l.animation
	if a.byTile == nil {
		return
	}
	changed := false
	for _, cell := range l.chunks[key].cells {
		if i, ok := a.byTile[cell.Tile]; ok {
			t := &l.doc.Tiles[i]
			a.clocks[t.Clip].resident[key] = true
			changed = changed || t.Region != a.pose.Tiles[i].Region
		}
	}
	// Newly resident batches join the current phase.
	if changed {
		l.syncTileBatch(key)
	}
}

func (l *Layer) untrackAnimations(key tilemap.Coord) {
	for _, c := range l.animation.clocks {
		delete(c.resident, key)
	}
}

func (a *tileAnimation) advance(dt float64) {
	clear(a.dirty)
	a.elapsed += dt
	for _, c := range a.clocks {
		index, _ := c.sequence.Sample(a.elapsed)
		region := c.sequence.Frame(index).Region
		if region == a.pose.Tiles[c.tiles[0]].Region {
			continue
		}
		for _, i := range c.tiles {
			a.pose.Tiles[i].Region = region
		}
		for key := range c.resident {
			a.dirty[key] = true
		}
	}
}

func (l *Layer) advanceTileAnimations(dt float64) {
	if !l.Visible() {
		return
	}
	l.animation.advance(dt)
	for key := range l.animation.dirty {
		l.syncTileBatch(key)
	}
}

func (l *Layer) syncTileBatch(key tilemap.Coord) {
	batch := l.chunks[key]
	tex := batch.draw.Material.Textures[0]
	size := matrix.Vec2i{int32(tex.Width), int32(tex.Height)}
	verts, _, err := l.grid.Geometry(l.animation.pose, size, batch.cells, matrix.ColorWhite())
	if err != nil {
		slog.Error("sampling tile clip", "error", err)
		return
	}
	// Every frame remains a quad. Keep the mesh, order, picking and material.
	l.host.MeshCache().UpdateMeshVertices(batch.draw.Mesh.Key(), verts)
}
