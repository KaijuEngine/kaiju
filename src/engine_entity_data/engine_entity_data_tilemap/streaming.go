package engine_entity_data_tilemap

import (
	"cmp"
	"errors"
	"iter"
	"log/slog"
	"maps"
	"slices"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// StreamStats counts storage chunks independently of projected row batches.
// Bytes describe payload, excluding Go map buckets and GPU allocator padding.
// Cumulative counters are reset by Close.
type StreamStats struct {
	Chunks       int `json:"chunks"`
	Resident     int `json:"resident"`
	Batches      int `json:"batches"`
	Loaded       int `json:"loaded"`
	Evicted      int `json:"evicted"`
	Rebuilt      int `json:"rebuilt"`
	EncodedBytes int `json:"encodedBytes"`
	MeshBytes    int `json:"meshBytes"`
}

// Each cold chunk keeps local indices and a tileset index. No Cell maps,
// entity children, decoded strings or drawing resources live on cold pages.
type packedCell struct {
	tile  uint32
	slot  uint16
	turns uint8
	flips uint8
}

type chunkPage struct {
	records []packedCell
	bounds  geometry.AABB
	keys    []tilemap.Coord // nonempty only when resident
}

// Deletions only appear in an incoming sparse patch, never in storage.
const deleteTile = ^uint32(0)

// Merge sorted edits directly into the packed representation. This avoids
// expanding, validating and sorting an entire cold page for a one-cell edit.
func mergeRecords(before, patch []packedCell) []packedCell {
	records := make([]packedCell, 0, min(tilemap.ChunkSize*tilemap.ChunkSize, len(before)+len(patch)))
	i := 0
	for _, r := range patch {
		for i < len(before) && before[i].slot < r.slot {
			records = append(records, before[i])
			i++
		}
		if i < len(before) && before[i].slot == r.slot {
			i++
		}
		if r.tile != deleteTile {
			records = append(records, r)
		}
	}
	records = append(records, before[i:]...)
	if len(records) < cap(records)/2 {
		return slices.Clone(records)
	}
	return records
}

func slotOf(p tilemap.Coord) uint16 {
	const mask = tilemap.ChunkSize - 1
	return uint16((p.Y&mask)*tilemap.ChunkSize + (p.X & mask))
}
func packPages(cells tilemap.Cells, doc visual2d.SpriteDocument) map[tilemap.Coord]*chunkPage {
	indices := make(map[string]uint32, len(doc.Tiles))
	for i, t := range doc.Tiles {
		indices[t.ID] = uint32(i)
	}
	pages := make(map[tilemap.Coord]*chunkPage)
	for p, c := range cells {
		key := p.Chunk()
		page := pages[key]
		if page == nil {
			page = &chunkPage{}
			pages[key] = page
		}
		record := packedCell{tile: indices[c.Tile], slot: slotOf(p), turns: uint8(c.Rotation / 90)}
		if c.Tile == "" {
			record.tile = deleteTile
		}
		if c.FlipX {
			record.flips |= 1
		}
		if c.FlipY {
			record.flips |= 2
		}
		page.records = append(page.records, record)
	}
	for _, page := range pages {
		slices.SortFunc(page.records, func(a, b packedCell) int { return cmp.Compare(a.slot, b.slot) })
	}
	return pages
}
func (r packedCell) unpack(key tilemap.Coord, doc visual2d.SpriteDocument) tilemap.Cell {
	return tilemap.Cell{
		X: key.X*tilemap.ChunkSize + int(r.slot)%tilemap.ChunkSize, Y: key.Y*tilemap.ChunkSize + int(r.slot)/tilemap.ChunkSize,
		Tile: doc.Tiles[r.tile].ID, Rotation: int(r.turns) * 90, FlipX: r.flips&1 != 0, FlipY: r.flips&2 != 0,
	}
}
func (p *chunkPage) iter(key tilemap.Coord, doc visual2d.SpriteDocument) iter.Seq2[tilemap.Coord, tilemap.Cell] {
	return func(yield func(tilemap.Coord, tilemap.Cell) bool) {
		for _, r := range p.records {
			cell := r.unpack(key, doc)
			if !yield(cell.Coord(), cell) {
				return
			}
		}
	}
}
func (l *Layer) Cell(at tilemap.Coord) (tilemap.Cell, bool) {
	page := l.pages[at.Chunk()]
	if page != nil {
		i, ok := slices.BinarySearchFunc(page.records, slotOf(at), func(r packedCell, s uint16) int { return cmp.Compare(r.slot, s) })
		if ok {
			return page.records[i].unpack(at.Chunk(), l.doc), true
		}
	}
	return tilemap.Cell{}, false
}
func (l *Layer) Navigation(at tilemap.Coord) (tilemap.Navigation, bool) {
	if c, ok := l.Cell(at); ok {
		t, _ := l.Tile(c.Tile)
		return tilemap.NavigationFor(t), true
	}
	return tilemap.Navigation{}, false
}
func (l *Layer) Cells() tilemap.Cells {
	out := make(tilemap.Cells)
	for key, page := range l.pages {
		maps.Insert(out, page.iter(key, l.doc))
	}
	return out
}

func (l *Layer) Stats() StreamStats {
	s := l.counts
	s.Chunks, s.Batches = len(l.pages), len(l.chunks)
	for _, p := range l.pages {
		s.EncodedBytes += len(p.records) * int(unsafe.Sizeof(packedCell{}))
		if len(p.keys) > 0 {
			s.Resident++
			s.MeshBytes += len(p.records) * (4*int(unsafe.Sizeof(rendering.Vertex{})) + 6*4)
		}
	}
	return s
}
func (l *Layer) Resident(key tilemap.Coord) bool {
	page := l.pages[key]
	return page != nil && len(page.keys) > 0
}

type streamView struct {
	world  matrix.Mat4
	frusta []geometry.Frustum
}

func (l *Layer) view(d LayerEntityData) streamView {
	var v streamView
	if !d.Stream || !d.Visible || l.isolated || l.collisionOnly() || !l.entity.IsActive() {
		return v
	}
	v.world = l.entity.Transform.WorldMatrix()
	// Include split panes and pinned cameras, but never UI-only views.
	l.views = l.host.RenderViews.AppendFrameViews(l.views[:0])
	l.planes = l.planes[:0]
	for _, view := range l.views {
		if !view.IsEnabled() || view.LayerMask()&rendering.RenderLayerWorld == 0 {
			continue
		}
		camera := view.Camera()
		if view.Name() == rendering.DefaultRenderViewName {
			camera = l.host.PrimaryCamera()
		}
		if c, ok := camera.(interface{ Frustum() geometry.Frustum }); ok {
			l.planes = append(l.planes, c.Frustum())
		}
	}
	clear(l.views)
	v.frusta = l.planes
	return v
}
func (v streamView) intersects(local geometry.AABB) bool {
	if len(v.frusta) == 0 {
		return false
	}
	world := local.Transform(v.world)
	for _, f := range v.frusta {
		if world.IntersectsFrustum(f) {
			return true
		}
	}
	return false
}

// Stream after component and camera updates, before capturing draw data.
// Scheduling a fresh callback here avoids racing concurrent manual updaters.
func (l *Layer) beforeRender() {
	if !l.streaming {
		l.scheduled = false
		return
	}
	l.host.RunBeforeRender(l.beforeRender)
	v := l.view(l.settings)
	if v.world == l.lastView.world && slices.Equal(v.frusta, l.lastView.frusta) {
		return
	}
	if err := l.reconcile(l.pages, l.grid, l.settings, l.doc, true, v); err != nil {
		slog.Warn("streaming tile chunks", "entity", l.id, "error", err)
	}
}

// reconcile first stages every incoming mesh. An error discards all staged
// resources and leaves the old layer, including cold edits, intact.
func (l *Layer) reconcile(next map[tilemap.Coord]*chunkPage, g GridEntityData, d LayerEntityData, doc visual2d.SpriteDocument, reuse bool, v streamView) error {
	inputs, err := d.Overrides(doc)
	if err != nil {
		return err
	}
	// The overhang rule depends on the palette and grid, never on the view.
	rows := l.rows
	if !reuse {
		rows = g.needsRows(doc)
	}
	changed := make(map[tilemap.Coord]chunk)
	replacing := make(map[tilemap.Coord]*chunkPage)
	rollback := func() {
		for _, batch := range changed {
			sprite.ReleaseDrawing(l.host, batch.draw)
		}
	}
	drops := make(map[tilemap.Coord]bool)
	loaded, evicted := 0, 0
	for key, prev := range l.pages {
		if next[key] == nil && len(prev.keys) > 0 {
			for _, k := range prev.keys {
				drops[k] = true
			}
			evicted++
		}
	}
	for key, page := range next {
		prev := l.pages[key]
		same := reuse && prev != nil && (prev == page || slices.Equal(prev.records, page.records))
		if same {
			page = prev
		} else if page.bounds == (geometry.AABB{}) && !page.measure(key, g, doc) {
			rollback()
			return errors.New("missing tile bounds")
		}
		want := !l.collisionOnly() && (!d.Stream || v.intersects(page.bounds))
		was := prev != nil && len(prev.keys) > 0
		if same && want == was {
			if next[key] != prev {
				replacing[key] = prev
			}
			continue
		}
		updated := *page
		updated.keys = nil
		replacing[key] = &updated
		if was {
			for _, k := range prev.keys {
				drops[k] = true
			}
		}
		if !want {
			if was {
				evicted++
			}
			continue
		}
		if !was {
			loaded++
		}
		groups := make(map[tilemap.Coord]tilemap.Cells)
		if !rows {
			cells := make(tilemap.Cells, len(page.records))
			maps.Insert(cells, page.iter(key, doc))
			groups[key] = cells
		} else {
			for p, c := range page.iter(key, doc) {
				k := g.BatchKey(p, rows)
				if groups[k] == nil {
					groups[k] = make(tilemap.Cells)
				}
				groups[k][p] = c
			}
		}
		for batch, cells := range groups {
			for run, group := range g.materialRuns(cells, inputs) {
				k, order := batch, g.DrawOrder(d, l.id, batch)
				if inputs.HasParts() {
					const stride = tilemap.ChunkSize * tilemap.ChunkSize
					k.X = k.X*stride + run.index
					order.Part = order.Part*stride + run.index
				}
				updated.keys = append(updated.keys, k)
				delete(drops, k)
				if reuse && maps.Equal(l.chunks[k].cells, group) {
					continue
				}
				draw, err := g.draw(l.host, l.entity, order, doc, group, matrix.ColorWhite(), string(d.Material), inputs, run.key)
				if err != nil {
					rollback()
					return err
				}
				changed[k] = chunk{cells: group, draw: draw}
			}
		}
	}
	if l.collider != nil {
		previous := l.pages
		if !reuse {
			previous = nil
		}
		if err := l.collider.rebuild(next, previous, g, doc); err != nil {
			rollback()
			return err
		}
	}
	l.counts.Rebuilt += len(changed)
	l.counts.Loaded += loaded
	l.counts.Evicted += evicted
	maps.Copy(next, replacing)
	l.pages = next
	l.grid, l.settings, l.doc, l.rows = g, d, doc, rows
	l.lastView.world = v.world
	l.lastView.frusta = append(l.lastView.frusta[:0], v.frusta...)
	if !reuse {
		l.resetTileAnimations()
	}
	for k := range drops {
		l.replace(k, chunk{})
	}
	for k, c := range changed {
		l.replace(k, c)
	}
	if len(drops) > 0 || len(changed) > 0 {
		if l.DrawingsChanged != nil {
			l.DrawingsChanged()
		}
	}
	return nil
}

type materialRun struct {
	index int
	key   string
}

// Split only at changes in override key along the existing projected draw
// order. Coalescing non-adjacent runs would reorder overlapping tiles.
func (g GridEntityData) materialRuns(cells tilemap.Cells, inputs sprite.Overrides) iter.Seq2[materialRun, tilemap.Cells] {
	return func(yield func(materialRun, tilemap.Cells) bool) {
		if !inputs.HasParts() {
			yield(materialRun{}, cells)
			return
		}
		var run materialRun
		var group tilemap.Cells
		for i, p := range g.Sorted(cells) {
			key := inputs.Key(cells[p].Tile)
			if i == 0 || key != run.key {
				if i > 0 && !yield(run, group) {
					return
				}
				run = materialRun{i, key}
				group = make(tilemap.Cells)
			}
			group[p] = cells[p]
		}
		if len(group) > 0 {
			yield(run, group)
		}
	}
}
