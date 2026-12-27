package rendering

import (
	"fmt"
	"image"
	"runtime"

	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// A streaming atlas is shared across all views and material instances.
// Page tables and the always-available source mip are outside the pool.
type streamingBudget struct {
	poolMiB, pages int
}

const streamingIdleFrames = 300

// Use the strictest explicit settings of the enabled scene views. An
// automatic preview view shouldn't override the game's chosen budget.
func (s *streamingTextures) configure(views []RenderViewFrame) {
	var next streamingBudget
	for i := range views {
		v := &views[i]
		if !v.Enabled || v.Destroyed || v.Options.NativeUI {
			continue
		}
		p := &v.Options.Lighting
		if n := p.StreamingPoolMiB; n > 0 && (next.poolMiB == 0 || n < next.poolMiB) {
			next.poolMiB = n
		}
		if n := p.StreamingUploadsPerFrame; n > 0 && (next.pages == 0 || n < next.pages) {
			next.pages = n
		}
	}
	s.Lock()
	s.budget = next
	s.Unlock()
}

func (b streamingBudget) limit() int {
	if b.pages > 0 {
		return b.pages
	}
	if runtime.GOOS == "android" {
		return 4
	}
	return 16
}

func (b streamingBudget) poolBytes() int64 {
	pool := b.poolMiB
	if pool <= 0 {
		pool = 128
		if runtime.GOOS == "android" {
			pool = 32
		}
	}
	return int64(pool) << 20
}

// Discrete sizes avoid reallocating all atlases on each visibility change.
// A 2x2 minimum accommodates both pinned pages and space for refinement.
func (b streamingBudget) side(width, height, active int) int {
	perImage := b.poolBytes() / int64(max(active, 1))
	side := 8
	switch longest := max(width, height); {
	case longest <= vt.TileSize:
		side = 2
	case longest <= 384:
		side = 4
	case longest > 2048 && b.poolMiB >= 256:
		side = 16
	}
	for side > 2 && int64(side*side*vt.Stride*vt.Stride*4) > perImage {
		side /= 2
	}
	return side
}

func (s *streamingTextures) active() int {
	n := 0
	for _, v := range s.entries {
		if !v.stats.Dormant {
			n++
		}
	}
	return n
}

// Material libraries may load hundreds of assets before the first frame.
// Keep excess unseen streams at their fallback until actually sampled.
func (s *streamingTextures) hasRoomFor(side int) bool {
	tiles := int64(side * side)
	for _, v := range s.entries {
		tiles += int64(v.stats.Capacity)
	}
	return tiles*vt.Stride*vt.Stride*4 <= s.budget.poolBytes()
}

func dormantImages(c *vt.Cache) (table, atlas *image.NRGBA) {
	// The header includes original dimensions and feedback ID, so the
	// first visible fragment can wake this stream from any tile or mip.
	table = image.NewNRGBA(image.Rect(0, 0, 2, 2))
	copy(table.Pix, c.Table.Pix[:8])
	return table, image.NewNRGBA(image.Rect(0, 0, 1, 1))
}

func (v *streamingTexture) updateStats() {
	v.stats.Stats = v.cache.Stats()
	v.stats.Loaded += v.priorLoaded
	v.stats.Evicted += v.priorEvicted
}

// Resize at most one idle worker's cache per tick. Keep the texture objects
// already bound by every draw. The texture upload queue retires old GPU
// handles before replacing their images at a render-resource boundary.
func (t *TextureCache) balanceStream(key string, v *streamingTexture, active int) bool {
	if v.job != nil {
		return false
	}
	age := t.virtual.frame - v.lastRequest
	if v.stats.Dormant {
		if age > 0 {
			return false
		}
		active++
	}
	side := t.virtual.budget.side(v.stats.Width, v.stats.Height, active)
	sleep := age >= streamingIdleFrames
	if !sleep && !v.stats.Dormant && v.stats.Capacity == side*side {
		return false
	}
	var table, atlas *image.NRGBA
	if sleep {
		table, atlas = dormantImages(v.cache)
		v.cache = nil
	} else {
		product, err := vt.OpenAsset(t.assetDatabase, vt.AssetKey(key))
		if err == nil && (product.Width != v.stats.Width || product.Height != v.stats.Height) {
			err = fmt.Errorf("streaming texture %s changed dimensions without reimport", key)
		}
		var cache *vt.Cache
		if err == nil {
			cache, err = vt.NewCache(product, side)
		}
		if err != nil {
			v.stats.Error = err.Error()
			return false
		}
		cache.SetFeedbackID(v.id)
		v.cache = cache
		table, atlas = cache.Table, cache.Atlas
	}
	v.priorLoaded = v.stats.Loaded
	v.priorEvicted = v.stats.Evicted + v.stats.Resident
	v.stats.Dormant = sleep
	v.stats.Stats = vt.Stats{Loaded: v.priorLoaded, Evicted: v.priorEvicted}
	if !sleep {
		v.updateStats()
	}
	v.stats.Bytes = len(table.Pix) + len(atlas.Pix) + v.fallback.Width*v.fallback.Height*4
	t.streamImage(v.atlas, v.atlas.Key, atlas, textures.TextureFilterLinear)
	t.streamImage(v.table, v.table.Key, table, textures.TextureFilterNearest)
	return true
}
