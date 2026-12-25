// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
)

// Tile contains the original opaque stock / Studio PBR level-zero RGBA8
// pixels in row order. Red occupies the low byte. No resizing, mip
// selection or gamma conversion takes place when packing the source.
type Tile struct {
	Width, Height int
	Pixels        []uint32
}

// Material contains the authored factors and maps affecting diffuse
// reflectance or outgoing emission. Only active emission needs a tile.
type Material struct {
	Tint                matrix.Vec3
	Metal, Strength     matrix.Float
	Base, ORM, Emission *Tile
}

// MaterialFace is in original triangle order. Paint is absolute linear
// vertex RGB, so an unpainted corner is white. The material and its tiles
// must remain immutable while sampled or packed.
type MaterialFace struct {
	Material *Material
	UV       [3]matrix.Vec2
	Paint    [3]matrix.Vec3
}

const (
	MaxMaterialWords  = 1 << 20 // 4 MiB of the replay buffer
	materialFaceWords = 16
	materialWords     = 8
	materialMaxTiles  = 1024
	materialMaxSets   = 4096
)

func materialRange(rgb matrix.Vec3, upper matrix.Float) bool {
	for _, x := range rgb {
		if !(x >= 0 && x <= upper) {
			return false
		}
	}
	return true
}

// ConstantFace constructs a synthetic control through the same PBR path.
// Rho must be in [0,.96]. Emission channels must be zero or share a
// common positive strength. Unsupported inputs produce a face rejected by
// PackMaterials. Share a returned face when repeating the same control.
func ConstantFace(rho, emission matrix.Vec3) MaterialFace {
	if !materialRange(rho, .96) || !materialRange(emission, 1e12) {
		return MaterialFace{}
	}
	white := &Tile{1, 1, []uint32{0xffffffff}}
	m := &Material{Base: white, ORM: white, Strength: max(emission[0], emission[1], emission[2])}
	word := uint32(0xff000000)
	for k, x := range emission {
		m.Tint[k] = rho[k] / .96
		if x > 0 {
			if x != m.Strength {
				return MaterialFace{}
			}
			word |= 255 << (8 * k)
		}
	}
	if m.Strength > 0 {
		m.Emission = &Tile{1, 1, []uint32{word}}
	}
	return MaterialFace{Material: m, Paint: [3]matrix.Vec3{matrix.Vec3One(), matrix.Vec3One(), matrix.Vec3One()}}
}

// PackMaterials returns an independent SSBO section for firsthit_material.glsl.
// All offsets are in words relative to this section. The caller must use
// the original face index after any acceleration-structure reordering.
// Preflight bounds the output and the two temporary pointer tables. Share
// pointers to upload each tile and material only once across placements.
func PackMaterials(faces []MaterialFace) ([]uint32, error) {
	layout, err := planMaterials(faces)
	if err != nil {
		return nil, err
	}
	words := make([]uint32, layout.size)
	layout.fill(words, faces)
	return words, nil
}

type materialLayout struct {
	size  int
	sets  map[*Material]uint32
	tiles map[*Tile]uint32
}

func planMaterials(faces []MaterialFace) (*materialLayout, error) {
	if len(faces) == 0 || len(faces) > MaxMaterialWords/materialFaceWords {
		return nil, errors.New("invalid first-hit material face count")
	}
	size := len(faces) * materialFaceWords
	sets := make(map[*Material]uint32)
	tiles := make(map[*Tile]uint32)
	for i := range faces {
		f := &faces[i]
		for k, uv := range f.UV {
			if !(matrix.Abs(uv[0]) <= 65536 && matrix.Abs(uv[1]) <= 65536) || !materialRange(f.Paint[k], 1) {
				return nil, errors.New("unsupported first-hit vertex UV or paint")
			}
		}
		m := f.Material
		if _, seen := sets[m]; seen {
			continue
		}
		if m == nil || !materialRange(m.Tint, 1) || !(m.Metal >= 0 && m.Metal <= 1) ||
			!(m.Strength >= 0 && m.Strength <= 1e12) || m.Strength > 0 && m.Emission == nil {
			return nil, errors.New("unsupported first-hit material factors or missing active emission")
		}
		if len(sets) == materialMaxSets || size > MaxMaterialWords-materialWords {
			return nil, errors.New("first-hit material table exceeds budget")
		}
		sets[m] = uint32(size)
		size += materialWords
		for k, tile := range [...]*Tile{m.Base, m.ORM, m.Emission} {
			if k == 2 && m.Strength == 0 {
				continue
			}
			if _, seen := tiles[tile]; seen {
				continue
			}
			if tile == nil || tile.Width < 1 || tile.Height < 1 || tile.Width > 128 || tile.Height > 128 ||
				len(tile.Pixels) != tile.Width*tile.Height {
				return nil, errors.New("invalid or oversized first-hit RGBA8 tile")
			}
			if len(tiles) == materialMaxTiles || size > MaxMaterialWords-2-len(tile.Pixels) {
				return nil, errors.New("first-hit tile table exceeds budget")
			}
			tiles[tile] = uint32(size)
			size += 2 + len(tile.Pixels)
		}
	}
	return &materialLayout{size, sets, tiles}, nil
}

func (layout *materialLayout) fill(words []uint32, faces []MaterialFace) {
	sets, tiles := layout.sets, layout.tiles
	bits := func(v matrix.Float) uint32 { return math.Float32bits(float32(v)) }
	for i := range faces {
		f := &faces[i]
		at := i * materialFaceWords
		words[at] = sets[f.Material]
		for k, uv := range f.UV {
			p := f.Paint[k]
			pos := at + 1 + 5*k
			words[pos], words[pos+1] = bits(uv[0]), bits(uv[1])
			words[pos+2], words[pos+3], words[pos+4] = bits(p[0]), bits(p[1]), bits(p[2])
		}
	}
	for m, at := range sets {
		words[at], words[at+1], words[at+2] = bits(m.Tint[0]), bits(m.Tint[1]), bits(m.Tint[2])
		words[at+3], words[at+4] = bits(m.Metal), bits(m.Strength)
		words[at+5], words[at+6] = tiles[m.Base], tiles[m.ORM]
		words[at+7] = 0
		if m.Strength > 0 {
			words[at+7] = tiles[m.Emission]
		}
	}
	for tile, at := range tiles {
		words[at], words[at+1] = uint32(tile.Width), uint32(tile.Height)
		copy(words[at+2:], tile.Pixels)
	}
}

func (t *Tile) sample(uv matrix.Vec2) matrix.Vec3 {
	axis := func(s matrix.Float, n int) (int, int, matrix.Float) {
		p := (s-matrix.Floor(s))*matrix.Float(n) - .5
		i := int(matrix.Floor(p))
		return (i + n) % n, (i + 1) % n, p - matrix.Float(i)
	}
	x, right, u := axis(uv[0], t.Width)
	y, below, v := axis(uv[1], t.Height)
	var rgb matrix.Vec3
	for k := range rgb {
		channel := func(i, j int) matrix.Float {
			return matrix.Float(t.Pixels[j*t.Width+i]>>(8*k)&255) / 255
		}
		rgb[k] = (channel(x, y)*(1-u)+channel(right, y)*u)*(1-v) +
			(channel(x, below)*(1-u)+channel(right, below)*u)*v
	}
	return rgb
}

func materialLinear(rgb matrix.Vec3) matrix.Vec3 {
	for k, x := range rgb {
		if x <= .04045 {
			rgb[k] = x / 12.92
		} else {
			rgb[k] = matrix.Pow((x+.055)/1.055, 2.4)
		}
	}
	return rgb
}

// Sample evaluates a face validated by PackMaterials for CPU comparisons.
// U and V weight corners one and two, matching the ray intersection.
func (f *MaterialFace) Sample(u, v matrix.Float) (rho, emission matrix.Vec3) {
	m := f.Material
	uv := f.UV[0].Scale(1 - u - v).Add(f.UV[1].Scale(u)).Add(f.UV[2].Scale(v))
	metal := min(1, max(0, m.Metal*m.ORM.sample(uv)[2]))
	for k, x := range materialLinear(m.Base.sample(uv)) {
		a, b, c := f.Paint[0][k]-1, f.Paint[1][k]-1, f.Paint[2][k]-1
		paint := 1 + a + (b-a)*u + (c-a)*v
		rho[k] = min(1, max(0, x*m.Tint[k]*paint)) * .96 * (1 - metal)
	}
	if m.Strength > 0 {
		emission = materialLinear(m.Emission.sample(uv)).Scale(m.Strength)
	}
	return
}
