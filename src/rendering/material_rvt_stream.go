// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"fmt"
	"log/slog"
	"sync"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

type rvtStreamSource struct {
	product    *vt.Product
	cols, rows int
	nearest    bool
}

// Resolve a CPU projection against the same public slot and grid as the
// shader. A plain instance override retains ordinary repeating UVs.
func (m *Material) rvtStream(db assets.Database, slot int) (rvtStreamSource, error) {
	var src rvtStreamSource
	cfg := m.SelectRoot().programConfig
	if db == nil || cfg == nil || slot < 0 || slot >= len(cfg.textures) || slot >= len(m.Textures) || m.Textures[slot] == nil {
		return src, nil
	}
	t := m.Textures[slot]
	for _, binding := range cfg.virtual {
		if binding.Slot != slot {
			continue
		}
		def := cfg.textures[slot]
		key := def.Texture
		if t.stream != nil {
			key = t.stream.key
		} else if m.VirtualDefault(slot, key) != t {
			return src, nil
		}
		src.cols, src.rows = max(1, binding.UDIMCols), max(1, binding.UDIMRows)
		src.nearest = def.Filter == "Nearest"
		if !db.Exists(vt.AssetKey(key)) && src.cols == 1 && src.rows == 1 {
			return src, nil
		}
		product, err := vt.OpenAsset(db, vt.AssetKey(key))
		if err != nil {
			return src, fmt.Errorf("RVT Output slot %d opening SVT: %w", slot, err)
		}
		src.product = product
		return src, nil
	}
	return src, nil
}

func (src rvtStreamSource) sampler() (terrainvt.TextureSample, error) {
	// Four adjacent pages at each of two mip levels may contribute to one
	// trilinear sample, in addition to the cache's two pinned fallback pages.
	cache, err := vt.NewCache(src.product, 4)
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	var failed bool
	fallback := src.product.Levels - 1
	levels := make([]func() rvtMip, src.product.Levels)
	for mip := range levels {
		l := rvtMip{w: max(1, src.product.Width>>mip), h: max(1, src.product.Height>>mip)}
		l.at = func(x, y int) matrix.Vec4 {
			var texel [4]byte
			if !failed {
				var readErr error
				texel, readErr = cache.ReadPixel(mip, x, y)
				if readErr != nil {
					slog.Warn("RVT writer switching to the pinned SVT fallback", "error", readErr)
					failed = true
				}
			}
			if failed {
				texel, _ = cache.ReadPixel(fallback, 0, 0)
			}
			return matrix.Vec4{matrix.Float(texel[0]), matrix.Float(texel[1]), matrix.Float(texel[2]), matrix.Float(texel[3])}.Scale(1.0 / 255)
		}
		levels[mip] = func() rvtMip { return l }
	}
	filter := rvtFilter(levels, src.nearest)
	return func(uv matrix.Vec2, lod matrix.Float) matrix.Vec4 {
		uv[0] /= matrix.Float(src.cols)
		uv[1] = (uv[1] + matrix.Float(src.rows-1)) / matrix.Float(src.rows)
		mu.Lock()
		result := filter(uv, lod)
		mu.Unlock()
		return result
	}, nil
}
