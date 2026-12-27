package rendering

import (
	"image"
	"log/slog"
	"slices"
	"sync"

	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// The shaders for multiple materials referencing one asset share a single
// feedback ID, residency map and physical atlas on the device.
type streamingTextures struct {
	sync.Mutex
	entries          map[string]*streamingTexture
	order            []string
	frame            uint64
	budget           streamingBudget
	compressedFormat string
}

type streamingTexture struct {
	cache                     *vt.Cache
	id                        uint16
	table, atlas, fallback    *Texture
	job                       chan streamResult
	stats                     StreamingTextureStats
	lastRequest               uint64
	priorLoaded, priorEvicted int
}

type StreamingTextureStats struct {
	vt.Stats
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Bytes      int    `json:"bytes"`
	Format     string `json:"format"`
	AtlasBytes int    `json:"atlasBytes"`
	FeedbackID uint16 `json:"feedbackId"`
	Reading    bool   `json:"reading"`
	Dormant    bool   `json:"dormant"`
	Error      string `json:"error"`
}

type streamResult struct {
	changed bool
	err     error
}

func (t *TextureCache) StreamingTextureStats() map[string]StreamingTextureStats {
	t.virtual.Lock()
	defer t.virtual.Unlock()
	out := make(map[string]StreamingTextureStats, len(t.virtual.entries))
	for key, v := range t.virtual.entries {
		s := v.stats
		s.Reading = v.job != nil
		out[key] = s
	}
	return out
}

func (t *TextureCache) streamingTexture(key string) (*streamingTexture, error) {
	t.virtual.Lock()
	defer t.virtual.Unlock()
	if v := t.virtual.entries[key]; v != nil {
		return v, nil
	}
	v, err := t.openStream(key, nil)
	if err != nil || v == nil {
		return nil, err
	}
	if t.virtual.entries == nil {
		t.virtual.entries = make(map[string]*streamingTexture)
	}
	t.virtual.entries[key] = v
	t.virtual.order = append(t.virtual.order, key)
	return v, nil
}

func (t *TextureCache) openStream(key string, prev *streamingTexture) (*streamingTexture, error) {
	product, err := vt.OpenAsset(t.assetDatabase, vt.AssetKey(key))
	if err != nil {
		return nil, err
	}
	active := t.virtual.active()
	if prev == nil || prev.stats.Dormant {
		active++
	}
	format := t.streamFormat()
	side := t.virtual.budget.sideFor(product.Width, product.Height, active, format)
	// Reimport refreshes existing bindings, but only feedback from a
	// visible sample should restore an idle texture's detail pool.
	dormant := (prev != nil && prev.stats.Dormant) || (prev == nil && !t.virtual.hasRoomFor(side, format))
	if dormant {
		side = 2
	}
	c, err := vt.NewCache(product, side)
	if err != nil {
		return nil, err
	}
	v := &streamingTexture{cache: c, lastRequest: t.virtual.frame}
	if prev != nil {
		if prev.job != nil {
			<-prev.job
			prev.job = nil
		}
		v.id = prev.id
		v.atlas, v.table, v.fallback = prev.atlas, prev.table, prev.fallback
	} else {
		v.id = t.device.RegisterVirtualTexture()
		if v.id == 0 {
			return nil, nil
		}
	}
	c.SetFeedbackID(v.id)
	fallback := c.Fallback()
	table, atlas := c.Table, c.Atlas
	v.stats = StreamingTextureStats{Stats: c.Stats(), Width: product.Width, Height: product.Height, FeedbackID: v.id}
	if dormant {
		table, atlas = dormantImages(c)
		format = textures.AtlasRGBA
		v.cache = nil
		v.stats.Dormant = true
		v.stats.Stats = vt.Stats{}
	}
	v.stats.Format = format
	v.stats.AtlasBytes = atlasBytes(format, atlas.Rect.Dx(), atlas.Rect.Dy())
	v.stats.Bytes = len(table.Pix) + v.stats.AtlasBytes + len(fallback.Pix)
	v.atlas = t.streamImageAs(v.atlas, vt.AssetKey(key)+"/atlas", atlas, textures.TextureFilterLinear, format)
	v.table = t.streamImage(v.table, vt.AssetKey(key)+"/table", table, textures.TextureFilterNearest)
	v.fallback = t.streamImage(v.fallback, vt.AssetKey(key)+"/fallback", fallback, textures.TextureFilterLinear)
	if v.fallback.stream == nil {
		v.fallback.stream = &streamImages{key, v.table, v.atlas}
	}
	return v, nil
}

func (t *TextureCache) streamImage(tex *Texture, key string, img *image.NRGBA, filter textures.Filter) *Texture {
	return t.streamImageAs(tex, key, img, filter, textures.AtlasRGBA)
}

func (t *TextureCache) streamImageAs(tex *Texture, key string, img *image.NRGBA, filter textures.Filter, format string) *Texture {
	// The cache can start decoding new pages as soon as upload completes.
	// Give the transfer queue its own immutable copy, including on reimport.
	data := textures.TextureData{BaseOnly: true, Width: img.Rect.Dx(), Height: img.Rect.Dy(), Mem: slices.Clone(img.Pix),
		InternalFormat: textures.TextureInputTypeRgba8, Format: textures.TextureColorFormatRgbaUnorm,
		Type: textures.TextureMemTypeUnsignedByte, InputType: textures.FileFormatRaw}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if tex == nil {
		// Re-enabling streaming can reuse proxies still borrowed by a
		// material instance or override from before the setting changed.
		tex = t.textures[filter][key]
	}
	if tex == nil {
		tex = &Texture{Key: key, Filter: filter}
		t.textures[filter][key] = tex
	} else {
		tex.cleanup.Stop()
		// A page may have completed in this same tick. Its staging data
		// belongs to the old extent, even if the driver recycles a handle.
		t.device.imageWriteMu.Lock()
		t.device.pendingImageWrites = slices.DeleteFunc(t.device.pendingImageWrites, func(w pendingImageWrite) bool { return w.texture == tex })
		t.device.imageWriteMu.Unlock()
		if tex.TextureId.IsValid() {
			t.pendingFree = append(t.pendingFree, tex.TextureId)
		}
		t.removePendingUploadLocked(tex)
	}
	tex.replacePixels(data)
	tex.atlasFormat = format
	tex.MipLevels = 1
	t.queuePendingLocked(tex, TextureUploadPriorityHigh)
	return tex
}

func (t *TextureCache) reloadStream(key string) error {
	t.virtual.Lock()
	defer t.virtual.Unlock()
	merged := vt.AssetKey(key) + "/merged"
	for filter := range textures.TextureFilterMax {
		if tex, ok := t.Find(merged, filter); ok && t.assetDatabase.Exists(vt.AssetKey(key)) {
			p, err := vt.OpenAsset(t.assetDatabase, vt.AssetKey(key))
			if err != nil {
				return err
			}
			img, err := p.Fallback(1024)
			if err != nil {
				return err
			}
			t.refreshPixels(merged, filter, tex, textures.TextureData{
				Mem: img.Pix, Width: img.Rect.Dx(), Height: img.Rect.Dy(),
				InternalFormat: textures.TextureInputTypeRgba8, Format: textures.TextureColorFormatRgbaUnorm,
				Type: textures.TextureMemTypeUnsignedByte, InputType: textures.FileFormatRaw,
			})
		}
	}
	if v := t.virtual.entries[key]; v != nil {
		if !t.assetDatabase.Exists(vt.AssetKey(key)) {
			// Distinguish an explicit Off setting from a missing file
			// during reimport. Preserve the last good data on I/O failure.
			if index, ok := t.assetDatabase.(interface{ VirtualTextureProduct(string) string }); ok && index.VirtualTextureProduct(key) == "" {
				if v.job != nil {
					<-v.job
					v.job = nil
				}
				// Draws may still reference these textures until material
				// replacement completes. A one-pixel table disables feedback
				// and makes the shader use its existing coarse source.
				disabled := image.NewNRGBA(image.Rect(0, 0, 1, 1))
				t.streamImage(v.table, v.table.Key, disabled, textures.TextureFilterNearest)
				t.streamImage(v.atlas, v.atlas.Key, disabled, textures.TextureFilterLinear)
				t.device.UnregisterVirtualTexture(v.id)
				delete(t.virtual.entries, key)
				t.virtual.order = slices.DeleteFunc(t.virtual.order, func(k string) bool { return k == key })
			}
			return nil
		}
		next, err := t.openStream(key, v)
		if err != nil {
			return err
		}
		t.virtual.entries[key] = next
	}
	return nil
}

func (t *TextureCache) releaseVirtualTextures() {
	t.virtual.Lock()
	defer t.virtual.Unlock()
	for _, v := range t.virtual.entries {
		if v.job != nil {
			<-v.job
		}
		t.device.UnregisterVirtualTexture(v.id)
	}
	clear(t.virtual.entries)
	t.virtual.order = nil
}

// Only the worker mutates the CPU atlas during a read. Publish the new
// mappings after all referenced texels have reached the device.
func (t *TextureCache) processVirtualTextures() {
	t.virtual.Lock()
	defer t.virtual.Unlock()
	streams := &t.virtual
	if len(streams.order) == 0 {
		return
	}
	budget := streams.budget.limit()
	active := streams.active()
	resized := false
	// Rotate the first cache considered even if one material fills the
	// complete page budget. Every visible stream can make progress.
	start := int(streams.frame % uint64(len(streams.order)))
	streams.frame++
	for i := range streams.order {
		key := streams.order[(start+i)%len(streams.order)]
		v := streams.entries[key]
		if !v.table.TextureId.IsValid() || !v.atlas.TextureId.IsValid() {
			continue
		}
		if v.job != nil {
			select {
			case result := <-v.job:
				v.job = nil
				v.updateStats()
				if result.changed {
					if err := v.atlas.WriteRegions(t.device, v.cache.Atlas, v.cache.Dirty); err != nil {
						result.err = err
					} else if err := v.table.WriteRegions(t.device, v.cache.Table, v.cache.TableDirty); err != nil {
						result.err = err
					}
				}
				if result.err != nil {
					v.stats.Error = result.err.Error()
					slog.Error("virtual texture page update failed", "asset", key, "error", result.err)
				}
			default:
				continue
			}
		}
		if v.stats.Error != "" || (v.stats.Dormant && resized) {
			continue
		}
		reqs := t.device.VirtualTextureRequests(v.id)
		if len(reqs) > 0 {
			v.lastRequest = streams.frame
		}
		if !resized {
			resized = t.balanceStream(key, v, active)
		}
		if v.stats.Dormant || v.stats.Error != "" {
			continue
		}
		for _, r := range reqs {
			v.cache.Request(vt.Page{Mip: r.Mip, X: r.X, Y: r.Y})
		}
		v.updateStats()
		if v.stats.Pending == 0 || budget <= 0 || !v.atlas.TextureId.IsValid() || !v.table.TextureId.IsValid() {
			continue
		}
		n := min(budget, v.stats.Pending, 8)
		budget -= n
		v.job = make(chan streamResult, 1)
		go func(cache *vt.Cache, done chan<- streamResult, limit int) {
			changed, err := cache.Update(limit)
			done <- streamResult{changed, err}
		}(v.cache, v.job, n)
	}
}
