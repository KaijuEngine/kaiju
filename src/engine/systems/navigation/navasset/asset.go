// Package navasset stores Stage-owned navigation separately from authored data.
// A small checksummed index addresses independent, immutable sector products.
package navasset

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/worldstream"
)

const magic = "KNAV\x01"

type coord = worldstream.Coord
type index struct {
	Stage  string
	Mesh   *nav.Mesh
	Graph  *nav.RegionGraph
	Chunks []chunk
}
type chunk struct {
	Sector coord
	Digest [32]byte
}
type Asset struct {
	Mesh    *nav.Mesh
	Graph   *nav.RegionGraph
	Sectors []coord
	chunks  map[coord]chunk
	read    func(string) ([]byte, error)
	id      string
}

func Key(id string) string           { return "navigation/" + id + ".knav" }
func (c chunk) key(id string) string { return fmt.Sprintf("navigation/%s/%x.sector", id, c.Digest) }

// Encode leaves the baker's tile slices and compressed layer buffers untouched.
// A zero sector size stores the entire mesh in one product without a graph.
func Encode(id string, m *nav.Mesh, size int) (map[string][]byte, error) {
	if id == "" || m == nil {
		return nil, fmt.Errorf("missing stage or navigation mesh")
	}
	meta := *m
	meta.Groups = slices.Clone(m.Groups)
	idx := index{Stage: id, Mesh: &meta}
	if size != 0 {
		g, err := nav.CookRegionGraph(m, size)
		if err != nil {
			return nil, err
		}
		idx.Graph = g
	} else if _, err := nav.Open(m, nil); err != nil {
		return nil, err
	}
	products := map[string][]byte{}
	parts := map[coord][][]nav.BakedTile{}
	for i, g := range m.Groups {
		meta.Groups[i].Tiles = nil
		for _, t := range g.Tiles {
			k := sector(idx.Graph, t)
			if parts[k] == nil {
				parts[k] = make([][]nav.BakedTile, len(m.Groups))
			}
			parts[k][i] = append(parts[k][i], t)
		}
	}
	for _, k := range slices.SortedFunc(maps.Keys(parts), worldstream.Compare) {
		data, err := encodeChunk(parts[k])
		if err != nil {
			return nil, err
		}
		c := chunk{k, sha256.Sum256(data)}
		idx.Chunks = append(idx.Chunks, c)
		products[c.key(id)] = data
	}
	data, err := json.Marshal(idx)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	products[Key(id)] = append(append([]byte(magic), sum[:]...), data...)
	return products, nil
}

func sector(g *nav.RegionGraph, t nav.BakedTile) coord {
	if g == nil {
		return coord{}
	}
	return g.Sector(nav.Position{float32(t.X) * nav.TileSize, 0, float32(t.Z) * nav.TileSize})
}

// Each tile directory carries all layer metadata. Length-prefixed zlib
// buffers follow in directory order, avoiding base64 expansion or recompression.
func encodeChunk(groups [][]nav.BakedTile) ([]byte, error) {
	var payload []byte
	for _, tiles := range groups {
		for i := range tiles {
			layers := slices.Clone(tiles[i].Layers)
			tiles[i].Layers = layers
			for j, l := range layers {
				payload = binary.LittleEndian.AppendUint64(payload, uint64(len(l.Data)))
				payload = append(payload, l.Data...)
				layers[j].Data = nil
			}
		}
	}
	dir, err := json.Marshal(groups)
	if err != nil {
		return nil, err
	}
	out := binary.LittleEndian.AppendUint64(nil, uint64(len(dir)))
	return append(append(out, dir...), payload...), nil
}

func Load(read func(string) ([]byte, error), id string) (*Asset, error) {
	b, err := read(Key(id))
	if err != nil {
		return nil, fmt.Errorf("read navigation for %q: %w", id, err)
	}
	n := len(magic) + sha256.Size
	if len(b) <= n || string(b[:len(magic)]) != magic || sha256.Sum256(b[n:]) != [32]byte(b[len(magic):n]) {
		return nil, fmt.Errorf("incompatible or corrupt navigation index for %q", id)
	}
	var idx index
	if err := json.Unmarshal(b[n:], &idx); err != nil {
		return nil, err
	}
	if idx.Stage != id || idx.Mesh == nil || len(idx.Mesh.Profiles) == 0 || len(idx.Mesh.Groups) == 0 {
		return nil, fmt.Errorf("invalid navigation index for %q", id)
	}
	if g := idx.Graph; g != nil {
		if g.Size <= 0 || g.Size%nav.TileSize != 0 {
			return nil, fmt.Errorf("invalid navigation sector size")
		}
		for _, regions := range g.Profiles {
			for _, r := range regions {
				for _, e := range r.Exits {
					if e.Region < 0 || e.Region >= len(regions) {
						return nil, fmt.Errorf("invalid navigation crossing")
					}
				}
			}
		}
	}
	a := &Asset{Mesh: idx.Mesh, Graph: idx.Graph, read: read, id: id, chunks: map[coord]chunk{}}
	for _, c := range idx.Chunks {
		if _, ok := a.chunks[c.Sector]; ok {
			return nil, fmt.Errorf("duplicate navigation sector %v", c.Sector)
		}
		a.Sectors = append(a.Sectors, c.Sector)
		a.chunks[c.Sector] = c
	}
	return a, nil
}

// Detail reads only requested sectors. Nil selects all sectors. Empty areas
// within a streaming window need no product. Preserve canonical tile order
// across residency changes for Detour reference and checkpoint stability.
func (a *Asset) Detail(keys []coord) (*nav.Mesh, error) {
	m := *a.Mesh
	m.Groups = slices.Clone(m.Groups)
	if keys == nil {
		keys = a.Sectors
	}
	seen := map[coord]bool{}
	for _, k := range keys {
		c, ok := a.chunks[k]
		if !ok || seen[k] {
			continue
		}
		seen[k] = true
		b, err := a.read(c.key(a.id))
		if err != nil {
			return nil, fmt.Errorf("read navigation sector %v: %w", k, err)
		}
		if sha256.Sum256(b) != c.Digest {
			return nil, fmt.Errorf("corrupt navigation sector %v", k)
		}
		if err := decodeChunk(b, a.Graph, k, m.Groups); err != nil {
			return nil, fmt.Errorf("navigation sector %v: %w", k, err)
		}
	}
	for _, g := range m.Groups {
		slices.SortFunc(g.Tiles, func(a, b nav.BakedTile) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
	}
	return &m, nil
}

func decodeChunk(b []byte, g *nav.RegionGraph, k coord, groups []nav.BakeGroup) error {
	invalid := fmt.Errorf("invalid tile directory or layer data")
	if len(b) < 8 {
		return invalid
	}
	n := binary.LittleEndian.Uint64(b)
	if n > uint64(len(b)-8) {
		return invalid
	}
	var tiles [][]nav.BakedTile
	if err := json.Unmarshal(b[8:8+n], &tiles); err != nil || len(tiles) != len(groups) {
		return invalid
	}
	buf := bytes.NewBuffer(b[8+n:])
	for i, list := range tiles {
		for _, t := range list {
			if sector(g, t) != k {
				return invalid
			}
			for j := range t.Layers {
				if buf.Len() < 8 {
					return invalid
				}
				size := binary.LittleEndian.Uint64(buf.Next(8))
				if size == 0 || size > uint64(buf.Len()) {
					return invalid
				}
				t.Layers[j].Data = buf.Next(int(size))
			}
		}
		groups[i].Tiles = append(groups[i].Tiles, list...)
	}
	if buf.Len() != 0 {
		return invalid
	}
	return nil
}
