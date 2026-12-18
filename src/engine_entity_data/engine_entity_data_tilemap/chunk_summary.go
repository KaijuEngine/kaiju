package engine_entity_data_tilemap

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/tilemap"
)

// ChunkSummary keeps bounds in layer-local coordinates so moving a layer
// never requires touching its cold pages.
type ChunkSummary struct {
	Coord    tilemap.Coord
	Bounds   geometry.AABB
	Count    int
	Resident bool
}

// Summary returns the layer settings without serialized cells and a snapshot
// of occupied chunks. Neither operation expands the packed cell records.
func (l *Layer) Summary() (LayerEntityData, []ChunkSummary) {
	d := l.settings
	d.Cells = ""
	chunks := make([]ChunkSummary, 0, len(l.pages))
	for _, key := range tilemap.Sorted(l.pages) {
		page := l.pages[key]
		chunks = append(chunks, ChunkSummary{Coord: key, Bounds: page.bounds, Count: len(page.records), Resident: len(page.keys) > 0})
	}
	return d, chunks
}
