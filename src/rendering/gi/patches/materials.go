// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"errors"

	"kaijuengine.com/matrix"
)

// Tile retains the encoded RGBA8 values. The shader converts filtered
// base color and emission to linear light, while ORM stays linear.
type Tile struct {
	Width, Height int
	Pixels        []uint32
}

type Material struct {
	Base, ORM, Emissive *Tile
	Tint                matrix.Vec3
	Metal, Strength     matrix.Float
	Cutoff, Opacity     matrix.Float
}

// MappedFace stores the material index and each corner's texture
// coordinates. BVH hit barycentrics select the donor texel.
type MappedFace struct {
	UV       [3]matrix.Vec2
	Material int
}

const materialWords = 10

// MapMaterials replaces the constant donor fields with UVs. The shared
// texture pool follows the sites and is immutable for the snapshot.
func (g *Grid) MapMaterials(materials []Material, faces []MappedFace) error {
	return g.mapMaterials(materials, len(faces), func(i int) MappedFace { return faces[i] }, nil, nil)
}

func (g *Grid) mapMaterials(materials []Material, count int, get func(int) MappedFace, objects []rigidObject, layout *packing) error {
	w := g.Words
	if len(w) < LightOffset || count == 0 || count != g.triangles || w[9] != 0 {
		return errors.New("patches: invalid mapped triangle range")
	}
	if len(materials) == 0 || len(materials) > 1<<20 {
		return errors.New("patches: invalid material count")
	}
	if objects == nil {
		for i := range count {
			face := get(i)
			if face.Material < 0 || face.Material >= len(materials) {
				return errors.New("patches: invalid material reference")
			}
			for _, uv := range face.UV {
				if !(matrix.Abs(uv[0]) <= matrix.FloatMax && matrix.Abs(uv[1]) <= matrix.FloatMax) {
					return errors.New("patches: invalid UV")
				}
			}
		}
	}
	pool := make(map[*Tile]uint32)
	w = layout.pad(w)
	header := len(w)
	if objects != nil {
		w = w[:header+count]
	} else {
		w = append(w, make([]uint32, count)...)
	}
	w = layout.pad(w)
	table := len(w)
	w = append(w, make([]uint32, len(materials)*materialWords)...)
	w = layout.pad(w)
	for i, m := range materials {
		if m.Base == nil || m.ORM == nil || (m.Strength != 0 && m.Emissive == nil) {
			return errors.New("patches: missing donor map")
		}
		at := table + i*materialWords
		for j, tile := range []*Tile{m.Base, m.ORM, m.Emissive} {
			if tile == nil {
				continue
			}
			if tile.Width < 1 || tile.Height < 1 || tile.Width > 4096 || tile.Height > 4096 || tile.Width*tile.Height != len(tile.Pixels) {
				return errors.New("patches: invalid tile extent")
			}
			if pool[tile] == 0 {
				if len(w)+2+len(tile.Pixels) > 1<<30-1 {
					return errors.New("patches: texture pool exceeds storage range")
				}
				pool[tile] = uint32(len(w))
				w = append(w, uint32(tile.Width), uint32(tile.Height))
				w = layout.pixels(w, tile.Pixels)
			}
			w[at+j] = pool[tile]
		}
		for _, f := range []matrix.Float{m.Tint[0], m.Tint[1], m.Tint[2], m.Metal, m.Strength, m.Cutoff, m.Opacity} {
			if !(f >= 0 && f <= 65504) {
				return errors.New("patches: invalid donor factor")
			}
		}
		w[at+8], w[at+9] = bits(m.Cutoff), bits(m.Opacity)
		put(w[at+3:], m.Tint)
		w[at+6], w[at+7] = bits(m.Metal), bits(m.Strength)
	}
	if objects == nil {
		for i := range count {
			face := get(i)
			at := int(w[18]) + 18*i + 12
			for j, uv := range face.UV {
				w[at+2*j], w[at+2*j+1] = bits(uv[0]), bits(uv[1])
			}
			w[header+i] = uint32(table + materialWords*face.Material)
		}
	} else {
		layout.directory(w, header, table, objects)
	}
	w[9] = uint32(header)
	g.Words = w
	return nil
}
