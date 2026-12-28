// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"image"

	"kaijuengine.com/rendering/textures"
)

// CreateVirtualPair initializes a new, single-level runtime page pool and
// its integer lookup table on the render thread. Both textures must exist
// before the first compute dispatch. With no device, leave the owned pixel
// copies pending so headless callers can patch them through WriteRegions.
func (t *TextureCache) CreateVirtualPair(device *GPUDevice, key string, table, atlas *image.NRGBA, compressed bool) (*Texture, *Texture, error) {
	if table == nil || table.Rect.Empty() || table.Stride != table.Rect.Dx()*4 || len(table.Pix) != table.Stride*table.Rect.Dy() {
		return nil, nil, errors.New("invalid virtual page table image")
	}
	pool, err := t.InsertVirtualAtlas(key+"-atlas", atlas, compressed)
	if err != nil {
		return nil, nil, err
	}
	lookup := t.streamImageAs(nil, key+"-table", table, textures.TextureFilterNearest, textures.AtlasRGBA)
	if device != nil {
		// Bypass the ordinary deferred upload budget for this interdependent
		// pair. No later pending upload may replace a written atlas.
		t.mutex.Lock()
		t.removePendingUploadLocked(pool)
		t.removePendingUploadLocked(lookup)
		t.mutex.Unlock()
		pool.DelayedCreate(device)
		lookup.DelayedCreate(device)
		if !pool.TextureId.IsValid() || !lookup.TextureId.IsValid() {
			t.ForceRemoveTexture(lookup.Key, textures.TextureFilterNearest)
			t.ForceRemoveTexture(pool.Key, textures.TextureFilterLinear)
			return nil, nil, errors.New("could not create runtime virtual texture images")
		}
	}
	return lookup, pool, nil
}
