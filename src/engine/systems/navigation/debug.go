package navigation

import (
	"context"

	"kaijuengine.com/recastnavigation/detour"
	tc "kaijuengine.com/recastnavigation/detour_tile_cache"
	"kaijuengine.com/recastnavigation/recast"
)

// DebugLayer is borrowed by VisitDebugLayers. Do not retain or mutate its mesh.
// An entirely carved layer has no tile, but still has its original bounds.
type DebugLayer struct {
	Mesh          *detour.NavMesh
	Tile          *detour.MeshTile
	Coord         TileCoord
	Origin, Limit Position
	Dirty         bool
	group         *runtimeGroup
	layer         *layerState
}

func (w *WorldMesh) VisitDebugLayers(profile string, lo, hi Position, visit func(DebugLayer)) {
	g := w.groups[profile]
	if g == nil || !validPoint(lo) || !validPoint(hi) || visit == nil {
		return
	}
	g.visitBounds(bounds{lo, hi}, 0, func(l *layerState) {
		b := l.baked
		if b.Origin[1] > hi[1] || b.Limit[1] < lo[1] {
			return
		}
		t := g.nav.GetTileAt(l.key.X, l.key.Z, b.Layer)
		visit(DebugLayer{&g.nav, t, l.key, b.Origin, b.Limit, w.dirty[l], g, l})
	})
}

type debugSearch struct {
	job   *search
	query *detour.NavMeshQuery
}

// SetDebugSearch retains at most one completed node pool for visual inspection.
// Completed queries are normally discarded immediately, even on a single step.
func SetDebugSearch(rt Runtime, enabled bool) {
	if stream, ok := rt.(*StreamRuntime); ok {
		rt = stream.Runtime
	}
	if w, ok := rt.(*WorldMesh); ok {
		if !enabled {
			w.debugSearch = nil
		} else if w.debugSearch == nil {
			w.debugSearch = new(debugSearch)
		}
	}
}

// VisitSearches exposes node pools only for the duration of the callback.
func (w *WorldMesh) VisitSearches(profile string, visit func(*detour.NavMeshQuery)) {
	for _, j := range w.jobs {
		if j.key.profile == profile && j.query != nil {
			visit(j.query)
		} else if j.key.profile == profile && w.debugSearch != nil && w.debugSearch.job == j {
			visit(w.debugSearch.query)
		}
	}
}

const (
	DebugCellSize   = cellSize
	DebugCellHeight = cellHeight
)

// Cache rebuilds diagnostic regions and contours from a private copy of the
// current tile cache, including the pending silhouette and water edits.
func (d DebugLayer) Cache() (*tc.TileCacheLayer, *tc.TileCacheContourSet, error) {
	var decoder layerDecoder
	l := d.layer
	raw, err := decoder.unpack(l.baked)
	if err != nil {
		return nil, nil, err
	}
	h, a, c := raw[:layerCells], raw[layerCells:2*layerCells], raw[2*layerCells:3*layerCells]
	paintLayer(d.group, l, h, a)
	t := &tc.TileCacheLayer{Header: &tc.TileCacheLayerHeader{Tlayer: l.baked.Layer, Width: width, Height: width, Maxx: width - 1, Maxy: width - 1, Bmin: d.Origin, Bmax: d.Limit}, Heights: h, Areas: a, Cons: c, Regs: make([]byte, layerCells)}
	climb := voxelClimb(d.group.profile)
	if err := tc.BuildTileCacheRegions(layerAlloc{}, t, climb); err != nil {
		return nil, nil, err
	}
	contours, err := tc.BuildTileCacheContours(layerAlloc{}, t, climb, .6)
	return t, contours, err
}

// InspectHeightfields repeats the baker's rasterization for a single tile of
// an already validated geometry source. Intermediate fields aren't archived.
func InspectHeightfields(source Source, k TileCoord, p Profile, visit func(*recast.Heightfield, *recast.CompactHeightfield)) error {
	if err := p.Validate(); err != nil {
		return err
	}
	var input tileInput
	pad := p.Radius + 4*cellSize
	for i, f := range source.Faces {
		b := bounds{f.Points[0], f.Points[0]}
		for _, v := range f.Points {
			b.add(v)
		}
		if tileOverlaps(k, b, pad) {
			input.faces = append(input.faces, i)
		}
	}
	if len(input.faces) == 0 {
		return nil
	}
	for i, c := range source.Cuts {
		if tileOverlaps(k, c.oriented().bounds, pad) {
			input.cuts = append(input.cuts, i)
		}
	}
	_, err := buildTile(context.Background(), k, &input, Geometry(source), p, visit)
	return err
}
