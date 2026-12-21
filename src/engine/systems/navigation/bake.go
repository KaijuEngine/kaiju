package navigation

import (
	"bytes"
	"cmp"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"

	"kaijuengine.com/recastnavigation/detour"
	tc "kaijuengine.com/recastnavigation/detour_tile_cache"
	"kaijuengine.com/recastnavigation/recast"
)

type TerrainBaker struct{}
type tileInput struct {
	faces []int
	cuts  []int
	links []Link
}

const width = TileSize * 8
const layerCells = width * width

func coord(x float32) int32 { return int32(math.Floor(float64(x) / TileSize)) }
func lessCoord(a, b TileCoord) int {
	if v := cmp.Compare(a.Z, b.Z); v != 0 {
		return v
	}
	return cmp.Compare(a.X, b.X)
}
func eachCoord(b bounds, pad float32, visit func(TileCoord)) {
	for z := coord(b.lo[2] - pad); z <= coord(b.hi[2]+pad); z++ {
		for x := coord(b.lo[0] - pad); x <= coord(b.hi[0]+pad); x++ {
			visit(TileCoord{x, z})
		}
	}
}
func groupFor(p Profile) BakeGroup {
	return BakeGroup{Radius: p.Radius, Height: p.Height, Step: p.Step, Grade: p.Grade}
}
func (g BakeGroup) matches(p Profile) bool {
	return g.Radius == p.Radius && g.Height == p.Height && g.Step == p.Step && g.Grade == p.Grade
}
func (m *Mesh) group(p Profile) *BakeGroup {
	if m != nil && m.Version == meshVersion {
		for i := range m.Groups {
			if m.Groups[i].matches(p) {
				return &m.Groups[i]
			}
		}
	}
	return nil
}
func (TerrainBaker) Bake(ctx context.Context, source GeometrySource, profiles []Profile, old *Mesh) (*Mesh, error) {
	return BakeTiles(ctx, source, profiles, old, nil)
}

// BakeTiles restricts a recook to selected coordinates while still sampling
// neighboring geometry needed by erosion and cross-tile portals.
func BakeTiles(ctx context.Context, source GeometrySource, profiles []Profile, old *Mesh, include func(TileCoord) bool) (*Mesh, error) {
	geo, err := source.NavigationGeometry()
	if err != nil {
		return nil, err
	}
	m := &Mesh{SourceDigest: GeometryDigest(geo, profiles), Version: meshVersion, Profiles: slices.Clone(profiles)}
	slices.SortFunc(m.Profiles, func(a, b Profile) int { return cmp.Compare(a.Name, b.Name) })
	if len(profiles) == 0 {
		return nil, fmt.Errorf("select a navigation profile")
	}
	var pad float32
	for i, p := range m.Profiles {
		if err := p.Validate(); err != nil {
			return nil, err
		}
		if i > 0 && p.Name == m.Profiles[i-1].Name {
			return nil, fmt.Errorf("duplicate navigation profile %q", p.Name)
		}
		pad = max(pad, p.Radius+4*cellSize)
	}
	bins := map[TileCoord]*tileInput{}
	for i, f := range geo.Faces {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		b := bounds{f.Points[0], f.Points[0]}
		for _, v := range f.Points {
			if !validPoint(v) {
				return nil, fmt.Errorf("invalid navigation vertex")
			}
			b.add(v)
		}
		if f.Area == Swim {
			for _, depth := range f.Depth {
				if !finite(depth) || depth < 0 {
					return nil, fmt.Errorf("invalid navigation water depth")
				}
			}
		}
		if f.Area > Swim {
			return nil, fmt.Errorf("invalid navigation surface")
		}
		if (int64(coord(b.hi[0])-coord(b.lo[0]))+2)*(int64(coord(b.hi[2])-coord(b.lo[2]))+2) > 1<<20 {
			return nil, fmt.Errorf("navigation face covers too many tiles")
		}
		eachCoord(b, pad, func(k TileCoord) {
			if include != nil && !include(k) {
				return
			}
			v := bins[k]
			if v == nil {
				v = &tileInput{}
				bins[k] = v
			}
			v.faces = append(v.faces, i)
		})
	}
	for i, b := range geo.Cuts {
		if !b.Valid() {
			return nil, fmt.Errorf("invalid navigation cut %d", i)
		}
		bb := b.oriented().bounds
		// Huge authored cuts may cover an otherwise sparse world.
		if int64(coord(bb.hi[0])-coord(bb.lo[0])+3)*int64(coord(bb.hi[2])-coord(bb.lo[2])+3) > int64(len(bins)) {
			for k, v := range bins {
				if tileOverlaps(k, bb, pad) {
					v.cuts = append(v.cuts, i)
				}
			}
		} else {
			eachCoord(bb, pad, func(k TileCoord) {
				if v := bins[k]; v != nil {
					v.cuts = append(v.cuts, i)
				}
			})
		}
	}
	for _, link := range geo.Links {
		if err := link.Validate(); err != nil {
			return nil, err
		}
		k := TileCoord{coord(link.Start[0]), coord(link.Start[2])}
		if t := bins[k]; t != nil {
			t.links = append(t.links, link)
		}
	}
	keys := make([]TileCoord, 0, len(bins))
	for k := range bins {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, lessCoord)
	for _, p := range m.Profiles {
		if m.group(p) != nil {
			continue
		}
		g := groupFor(p)
		cached := map[TileCoord]*BakedTile{}
		if prev := old.group(p); prev != nil {
			for i := range prev.Tiles {
				tile := &prev.Tiles[i]
				cached[tile.TileCoord] = tile
			}
		}
		for _, k := range keys {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			v := bins[k]
			h := sha256.New()
			for _, i := range v.faces {
				writeFace(h, geo.Faces[i])
			}
			for _, i := range v.cuts {
				_ = binary.Write(h, binary.LittleEndian, geo.Cuts[i])
			}
			writeLinks(h, v.links)
			t := BakedTile{TileCoord: k}
			copy(t.Fingerprint[:], h.Sum(nil))
			if prev := cached[k]; prev != nil && prev.Fingerprint == t.Fingerprint && validLayerDigests(prev.Layers) {
				g.Tiles = append(g.Tiles, *prev)
				continue
			}
			t.Layers, err = bakeTile(ctx, k, v, geo, p)
			if err != nil {
				return nil, fmt.Errorf("navigation tile (%d,%d): %w", k.X, k.Z, err)
			}
			if len(t.Layers) > 0 {
				g.Tiles = append(g.Tiles, t)
			}
		}
		m.Groups = append(m.Groups, g)
	}
	return m, nil
}
func tileOverlaps(k TileCoord, b bounds, pad float32) bool {
	return float32(k.X+1)*TileSize >= b.lo[0]-pad && float32(k.X)*TileSize <= b.hi[0]+pad && float32(k.Z+1)*TileSize >= b.lo[2]-pad && float32(k.Z)*TileSize <= b.hi[2]+pad
}
func bakeTile(ctx context.Context, k TileCoord, input *tileInput, g Geometry, p Profile) ([]BakedLayer, error) {
	return buildTile(ctx, k, input, g, p, nil)
}

// A diagnostic client can stop after erosion, before the transient heightfields
// are converted to tile-cache layers and discarded.
func buildTile(ctx context.Context, k TileCoord, input *tileInput, g Geometry, p Profile, inspect func(*recast.Heightfield, *recast.CompactHeightfield)) ([]BakedLayer, error) {
	border := int(math.Ceil(float64(p.Radius/cellSize))) + 3
	loY, hiY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for _, i := range input.faces {
		for _, v := range g.Faces[i].Points {
			loY = min(loY, v[1])
			hiY = max(hiY, v[1])
		}
	}
	loY = float32(math.Floor(float64((loY-p.Height)/cellHeight))) * cellHeight
	if hiY-loY > float32(recast.SpanMaxHeight)*cellHeight {
		return nil, fmt.Errorf("height range exceeds Recast span precision")
	}
	pad := float32(border) * cellSize
	lo := [3]float32{float32(k.X)*TileSize - pad, loY, float32(k.Z)*TileSize - pad}
	hi := [3]float32{float32(k.X+1)*TileSize + pad, hiY + p.Height, float32(k.Z+1)*TileSize + pad}
	solid := recast.CreateHeightfield(ctx, width+2*border, width+2*border, lo, hi, cellSize, cellHeight)
	climb := voxelClimb(p)
	height := int(math.Ceil(float64(p.Height / cellHeight)))
	for _, i := range input.faces {
		f := g.Faces[i]
		a, b, c := f.Points[0], f.Points[1], f.Points[2]
		area := f.Area
		if area == Swim {
			if err := rasterWater(ctx, solid, f, p, climb); err != nil {
				return nil, err
			}
			continue
		}
		n := b.Subtract(a).Cross(c.Subtract(a))
		if n[1] <= 0 || n[0]*n[0]+n[2]*n[2] > p.Grade*p.Grade*n[1]*n[1] {
			area = Solid
		}
		if err := recast.RasterizeTriangle(ctx, a, b, c, area, solid, climb); err != nil {
			return nil, err
		}
	}
	recast.FilterLedgeSpans(ctx, height, 2*climb, solid)
	recast.FilterWalkableLowHeightSpans(ctx, height, solid)
	chf, err := recast.BuildCompactHeightfield(ctx, height, climb, solid)
	if err != nil {
		return nil, err
	}
	if chf.SpanCount == 0 {
		if inspect != nil {
			inspect(solid, chf)
		}
		return nil, nil
	}
	if hiY-loY > p.Height+cellHeight {
		refineClearance(chf, g, input, p)
	}
	for _, i := range input.cuts {
		cut := g.Cuts[i].oriented()
		for z := 0; z < chf.Height; z++ {
			for x := 0; x < chf.Width; x++ {
				cell := chf.Cells[x+z*chf.Width]
				for s := int(cell.Index); s < int(cell.Index)+int(cell.Count); s++ {
					v := Position{lo[0] + (float32(x)+.5)*cellSize, lo[1] + float32(chf.Spans[s].Y)*cellHeight, lo[2] + (float32(z)+.5)*cellSize}
					if cut.intersects(v, v, Profile{Height: p.Height, Radius: cellSize * .71}) {
						chf.Areas[s] = 0
					}
				}
			}
		}
	}
	if err := recast.ErodeWalkableArea(ctx, int(math.Ceil(float64(p.Radius/cellSize))), chf); err != nil {
		return nil, err
	}
	if inspect != nil {
		inspect(solid, chf)
		return nil, nil
	}
	var layers recast.HeightfieldLayerSet
	if err := recast.BuildHeightfieldLayers(ctx, chf, border, height, &layers); err != nil {
		return nil, err
	}
	out := make([]BakedLayer, 0, len(layers.Layers))
	for j, l := range layers.Layers {
		b := BakedLayer{Origin: l.Bmin, Limit: l.Bmax, Layer: int32(j)}
		poly, err := buildLayer(k, b, l.Heights, l.Areas, l.Cons, p, input.links)
		if err != nil {
			return nil, err
		}
		if len(poly) == 0 {
			continue
		}
		var packed bytes.Buffer
		w, _ := zlib.NewWriterLevel(&packed, zlib.BestSpeed)
		for _, v := range [][]byte{l.Heights, l.Areas, l.Cons, poly} {
			if _, err = w.Write(v); err != nil {
				return nil, err
			}
		}
		if err = w.Close(); err != nil {
			return nil, err
		}
		b.Data = packed.Bytes()
		b.DecodedBytes = uint32(len(l.Heights) + len(l.Areas) + len(l.Cons) + len(poly))
		b.Digest = b.checksum()
		out = append(out, b)
	}
	return out, nil
}

// Clip the surface where buoyancy takes over, joining the bed continuously.
func rasterWater(ctx context.Context, solid *recast.Heightfield, f Face, p Profile, climb int) error {
	type vertex struct {
		pos   Position
		depth float32
	}
	var poly [4]Position
	n := 0
	threshold := float32(.73) * p.Height
	prev := vertex{f.Points[2], f.Depth[2]}
	for i, v := range f.Points {
		cur := vertex{v, f.Depth[i]}
		if (prev.depth >= threshold) != (cur.depth >= threshold) {
			t := (threshold - prev.depth) / (cur.depth - prev.depth)
			poly[n] = prev.pos.Add(cur.pos.Subtract(prev.pos).Scale(t))
			n++
		}
		if cur.depth >= threshold {
			poly[n] = v
			n++
		}
		prev = cur
	}
	for i := 0; i < n; i++ {
		poly[i][1] -= threshold
	}
	for i := 2; i < n; i++ {
		if err := recast.RasterizeTriangle(ctx, poly[0], poly[i-1], poly[i], Swim, solid, climb); err != nil {
			return err
		}
	}
	return nil
}
func voxelClimb(p Profile) int {
	return int(math.Ceil(float64(max(p.Step, p.Grade*cellSize) / cellHeight)))
}

type layerAlloc struct{}

func (layerAlloc) Reset()             {}
func (layerAlloc) Alloc(n int) []byte { return make([]byte, n) }
func (layerAlloc) Free([]byte)        {}
func buildLayer(k TileCoord, b BakedLayer, heights, areas, cons []byte, p Profile, links []Link) ([]byte, error) {
	l := tc.TileCacheLayer{Header: &tc.TileCacheLayerHeader{Width: width, Height: width, Bmin: b.Origin, Bmax: b.Limit}, Heights: heights, Areas: areas, Cons: cons, Regs: make([]byte, layerCells)}
	a := layerAlloc{}
	climb := voxelClimb(p)
	if err := tc.BuildTileCacheRegions(a, &l, climb); err != nil {
		return nil, err
	}
	contours, err := tc.BuildTileCacheContours(a, &l, climb, .6)
	if err != nil {
		return nil, err
	}
	mesh, err := tc.BuildTileCachePolyMesh(a, contours)
	if err != nil {
		return nil, err
	}
	if mesh.NPolys == 0 {
		return nil, nil
	}
	prepareTilePolygons(mesh)
	if mesh.NPolys == 0 {
		return nil, nil
	}
	params := detour.NavMeshCreateParams{Verts: mesh.Verts, VertCount: mesh.NVerts, Polys: mesh.Polys, PolyCount: mesh.NPolys, PolyAreas: mesh.Areas, PolyFlags: mesh.Flags, Nvp: mesh.Nvp, TileX: k.X, TileY: k.Z, TileLayer: b.Layer, Bmin: b.Origin, Bmax: b.Limit, Cs: cellSize, Ch: cellHeight, WalkableHeight: p.Height, WalkableRadius: p.Radius, WalkableClimb: float32(voxelClimb(p)) * cellHeight, BuildBvTree: true}
	for _, link := range links {
		link.add(&params)
	}
	data, _, ok := detour.CreateNavMeshData(&params)
	if !ok {
		return nil, fmt.Errorf("could not encode navigation polygons")
	}
	return data, nil
}

func prepareTilePolygons(mesh *tc.TileCachePolyMesh) {
	// Strip degenerate polygons (< 3 vertices) that tilecache can emit on steep terrain,
	// remapping neighbor links so Detour receives a consistent polygon graph.
	stride := mesh.Nvp * 2
	oldNPolys := mesh.NPolys
	remap := make([]uint16, oldNPolys)
	valid := 0
	for i := 0; i < oldNPolys; i++ {
		p := mesh.Polys[i*stride : (i+1)*stride]
		nv := 0
		for nv < mesh.Nvp && p[nv] != detour.MeshNullIdx {
			nv++
		}
		if nv < 3 {
			remap[i] = detour.MeshNullIdx
			continue
		}
		remap[i] = uint16(valid)
		if valid != i {
			copy(mesh.Polys[valid*stride:(valid+1)*stride], p)
			mesh.Areas[valid] = mesh.Areas[i]
		}
		mesh.Flags[valid] = 1 << mesh.Areas[valid]
		valid++
	}
	if valid != oldNPolys {
		for i := 0; i < valid; i++ {
			adj := mesh.Polys[i*stride+mesh.Nvp : (i+1)*stride]
			for j := 0; j < mesh.Nvp; j++ {
				if adj[j] != detour.MeshNullIdx && int(adj[j]) < oldNPolys {
					adj[j] = remap[adj[j]]
				}
			}
		}
	}
	mesh.NPolys = valid
}

func validLayerDigests(layers []BakedLayer) bool {
	for _, l := range layers {
		if l.checksum() != l.Digest {
			return false
		}
	}
	return true
}

const maxLayerBytes = 8 << 20

// Older maps hashed the compressed bytes alone. New bakes bind the forecast
// size to the same payload, so an edited size cannot silently change admission.
func (b BakedLayer) checksum() [sha256.Size]byte {
	payload := sha256.Sum256(b.Data)
	if b.DecodedBytes == 0 {
		return payload
	}
	var description [sha256.Size + 4]byte
	copy(description[:], payload[:])
	binary.LittleEndian.PutUint32(description[sha256.Size:], b.DecodedBytes)
	return sha256.Sum256(description[:])
}

type layerDecoder struct {
	input  bytes.Reader
	stream io.ReadCloser
	raw    bytes.Buffer
}

func (d *layerDecoder) unpack(b BakedLayer) ([]byte, error) {
	if b.checksum() != b.Digest {
		return nil, fmt.Errorf("navigation layer checksum mismatch")
	}
	d.input.Reset(b.Data)
	var err error
	if d.stream == nil {
		d.stream, err = zlib.NewReader(&d.input)
	} else {
		err = d.stream.(zlib.Resetter).Reset(&d.input, nil)
	}
	if err != nil {
		return nil, err
	}
	defer d.stream.Close()
	d.raw.Reset()
	if _, err = d.raw.ReadFrom(io.LimitReader(d.stream, maxLayerBytes+1)); err != nil {
		return nil, err
	}
	n := d.raw.Len()
	if n <= 3*layerCells || n > maxLayerBytes || b.DecodedBytes != 0 && b.DecodedBytes != uint32(n) {
		return nil, fmt.Errorf("invalid navigation layer length %d", n)
	}
	return d.raw.Bytes(), nil
}
