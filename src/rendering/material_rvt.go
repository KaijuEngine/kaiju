// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sync"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
	"kaijuengine.com/rendering/textures"
)

// RVTFingerprint includes only writer dependencies. Numeric inputs are the
// resolved instance values. Texture keys are deliberately excluded because
// preview and runtime slots can refer to the same data through different IDs.
func (m *Material) RVTFingerprint(draw *PropertyDrawInstance, db assets.Database) ([32]byte, error) {
	var result [32]byte
	if m == nil || m.Shader == nil || m.Shader.data.modules == nil || m.Shader.data.modules.rvt == nil {
		return result, nil
	}
	p := m.Shader.data.modules.rvt
	if err := p.Validate(len(m.Textures)); err != nil {
		return result, err
	}
	h := sha256.New()
	encode := json.NewEncoder(h)
	if err := encode.Encode(p); err != nil {
		return result, err
	}
	seen := map[int]bool{}
	for index, op := range p.Instructions {
		if op.Op == "param" && op.Type != materials.Sampler && op.Type != materials.Texture2D && op.Type != materials.ColorTexture {
			if draw == nil {
				return result, fmt.Errorf("RVT Output needs %q", op.Name)
			}
			value, ok := draw.Property(op.Name)
			if !ok {
				return result, fmt.Errorf("RVT Output missing %q", op.Name)
			}
			if err := encode.Encode(value); err != nil {
				return result, err
			}
		}
		slot, ok := p.Samples[index]
		if !ok || seen[slot] {
			continue
		}
		seen[slot] = true
		stream, err := m.rvtStream(db, slot)
		if err != nil {
			return result, err
		}
		if stream.product != nil {
			if err := encode.Encode([]any{slot, stream.cols, stream.rows, stream.nearest, stream.product.PageFingerprint()}); err != nil {
				return result, err
			}
			continue
		}
		img, nearest, err := m.rvtPixels(db, slot)
		if err != nil {
			return result, err
		}
		if img.Blocks != nil {
			img.Mem = img.Blocks.Pixels(0)
			img.InternalFormat = textures.TextureInputTypeRgba8
		}
		if err := encode.Encode([]any{slot, img.Width, img.Height, img.InternalFormat, img.Format, img.BaseOnly, nearest, sha256.Sum256(img.Mem)}); err != nil {
			return result, err
		}
	}
	copy(result[:], h.Sum(nil))
	return result, nil
}

func (m *Material) rvtPixels(db assets.Database, slot int) (textures.TextureData, bool, error) {
	if slot < 0 || slot >= len(m.Textures) || m.Textures[slot] == nil {
		return textures.TextureData{}, false, fmt.Errorf("RVT Output missing texture slot %d", slot)
	}
	t := m.Textures[slot]
	key := t.Key
	nearest := t.Filter == int(textures.TextureFilterNearest)
	if cfg := m.SelectRoot().programConfig; cfg != nil && slot < len(cfg.textures) {
		def := cfg.textures[slot]
		if t.stream != nil {
			key, nearest = t.stream.key, def.Filter == "Nearest"
		} else if m.VirtualDefault(slot, def.Texture) == t {
			// A streaming proxy is a GPU binding. If only the source is
			// available, preserve the original sampler's filter.
			key, nearest = def.Texture, def.Filter == "Nearest"
		}
	}
	// A terrain preview can supply transient linear weight pages which
	// have no disk asset until the artist publishes the surface.
	if key == t.Key && len(t.TexturePixelCache) > 0 {
		return textures.TextureData{Mem: t.TexturePixelCache, Width: t.Width, Height: t.Height, InternalFormat: textures.TextureInputTypeRgba8, Format: textures.TextureColorFormatRgbaUnorm}, nearest, nil
	}
	pixels, err := TexturePixelsFromAsset(db, key)
	if err != nil {
		return pixels, nearest, fmt.Errorf("RVT Output slot %d: %w", slot, err)
	}
	return pixels, nearest, nil
}

// RVTWriter uses the same instance overrides and texture slots as the visible
// surface. A material without RVT output pins keeps the mesh attributes.
func (m *Material) RVTWriter(db assets.Database, draw *PropertyDrawInstance) (terrainvt.Writer, error) {
	w, _, err := m.rvtWriters(db, draw, false)
	return w, err
}

// RVTWriters snapshots both projections together. Instance properties, UV
// grids and filter selection therefore agree on compute and CPU pages.
func (m *Material) RVTWriters(db assets.Database, draw *PropertyDrawInstance) (terrainvt.Writer, *terrainvt.GPUWriter, error) {
	return m.rvtWriters(db, draw, true)
}

func (m *Material) rvtWriters(db assets.Database, draw *PropertyDrawInstance, gpu bool) (terrainvt.Writer, *terrainvt.GPUWriter, error) {
	if m == nil || m.Shader == nil || m.Shader.data.modules == nil || m.Shader.data.modules.rvt == nil {
		return nil, nil, nil
	}
	p := m.Shader.data.modules.rvt
	if err := p.Validate(len(m.Textures)); err != nil {
		return nil, nil, err
	}
	var images []terrainvt.GPUWriterTexture
	if gpu {
		images = make([]terrainvt.GPUWriterTexture, len(m.Textures))
	}
	samplers := make([]terrainvt.TextureSample, len(m.Textures))
	for id := range p.Instructions {
		slot, ok := p.Samples[id]
		if !ok {
			continue
		}
		if samplers[slot] != nil {
			continue
		}
		stream, err := m.rvtStream(db, slot)
		if err != nil {
			return nil, nil, err
		}
		if stream.product != nil {
			samplers[slot], err = stream.sampler()
			if err != nil {
				return nil, nil, fmt.Errorf("RVT Output virtual slot %d: %w", slot, err)
			}
			if gpu {
				images[slot] = terrainvt.GPUWriterTexture{Width: stream.product.Width, Height: stream.product.Height, Cols: stream.cols, Rows: stream.rows, Nearest: stream.nearest}
			}
			continue
		}
		pixels, nearest, err := m.rvtPixels(db, slot)
		if err != nil {
			return nil, nil, err
		}
		sample, err := rvtSampler(pixels, nearest)
		if err != nil {
			return nil, nil, fmt.Errorf("RVT Output slot %d: %w", slot, err)
		}
		if gpu {
			img := terrainvt.GPUWriterTexture{Width: pixels.Width, Height: pixels.Height, Nearest: nearest, BaseOnly: pixels.BaseOnly}
			if pixels.InternalFormat == textures.TextureInputTypeRgba8 && pixels.Blocks == nil {
				img.RGBA8 = pixels.Mem
			} else {
				img.Float = true
			}
			images[slot] = img
		}
		samplers[slot] = sample
	}
	var parameter func(string) (any, bool)
	if draw != nil {
		parameter = draw.Property
	}
	return terrainvt.CompileWriters(p, parameter, samplers, images)
}

type rvtMip struct {
	w, h int
	at   func(x, y int) matrix.Vec4
}

func rvtSampler(d textures.TextureData, nearest bool) (terrainvt.TextureSample, error) {
	return NewBakeTextureSampler(d, nearest)
}

// NewBakeTextureSampler shares the page writer's repeat addressing, filtering
// and thread-safe, lazy mip levels with offline surface lighting jobs.
func NewBakeTextureSampler(d textures.TextureData, nearest bool) (terrainvt.TextureSample, error) {
	texel, err := d.ColorReader()
	if err != nil {
		return nil, err
	}
	base := rvtMip{d.Width, d.Height, func(x, y int) matrix.Vec4 { return matrix.Vec4FromArray(texel(y*d.Width + x)) }}
	levels := []func() rvtMip{func() rvtMip { return base }}
	// Keep a base-level sample inexpensive, including for large source images.
	// Build and retain extra levels only when a writer selects a nonzero LOD.
	for side := max(d.Width, d.Height); side > 1 && !d.BaseOnly; side /= 2 {
		previous := levels[len(levels)-1]
		levels = append(levels, sync.OnceValue(func() rvtMip { return previous().downsample() }))
	}
	return rvtFilter(levels, nearest), nil
}

func rvtFilter(levels []func() rvtMip, nearest bool) terrainvt.TextureSample {
	return func(uv matrix.Vec2, level matrix.Float) matrix.Vec4 {
		if uv.IsNaN() || uv.IsInf(0) || matrix.IsNaN(level) {
			return matrix.Vec4{}
		}
		lod := min(max(level, 0), matrix.Float(len(levels)-1))
		if nearest {
			return levels[int(lod+.5)]().sample(uv, true)
		}
		n := int(lod)
		a := levels[n]().sample(uv, false)
		if lod == matrix.Float(n) {
			return a
		}
		return rvtMix(a, levels[n+1]().sample(uv, false), lod-matrix.Float(n))
	}
}

func rvtMix(a, b matrix.Vec4, f matrix.Float) matrix.Vec4 { return a.Add(b.Subtract(a).Scale(f)) }

func (m rvtMip) sample(uv matrix.Vec2, nearest bool) matrix.Vec4 {
	x := (uv[0] - matrix.Floor(uv[0])) * matrix.Float(m.w)
	y := (uv[1] - matrix.Floor(uv[1])) * matrix.Float(m.h)
	if nearest {
		return m.at(int(x)%m.w, int(y)%m.h)
	}
	x, y = x-.5, y-.5
	x0, y0 := matrix.Floor(x), matrix.Floor(y)
	i, j := (int(x0)+m.w)%m.w, (int(y0)+m.h)%m.h
	nextI, nextJ := (i+1)%m.w, (j+1)%m.h
	return rvtMix(rvtMix(m.at(i, j), m.at(nextI, j), x-x0), rvtMix(m.at(i, nextJ), m.at(nextI, nextJ), x-x0), y-y0)
}

func (m rvtMip) downsample() rvtMip {
	w, h := max(1, m.w/2), max(1, m.h/2)
	p := make([]matrix.Vec4, w*h)
	for y := range h {
		for x := range w {
			uv := matrix.Vec2{(matrix.Float(x) + .5) / matrix.Float(w), (matrix.Float(y) + .5) / matrix.Float(h)}
			p[y*w+x] = m.sample(uv, false)
		}
	}
	return rvtMip{w, h, func(x, y int) matrix.Vec4 { return p[y*w+x] }}
}
