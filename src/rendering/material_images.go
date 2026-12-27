// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"bytes"
	"crypto/sha256"
	"sync"

	"kaijuengine.com/rendering/textures"
)

type immutableMaterialImages struct {
	mu       sync.Mutex
	aliases  map[string]string
	byDigest map[[32]byte]string
}

// ShareImmutableMaterialImages lets packaged games share byte-identical
// PNGs across material definitions. Call before loading the scene. The
// project must treat these textures as read-only for the cache lifetime.
// Leave disabled for hot reload, editor sessions and writable images.
// The bound texture's Key is the representative asset in each group.
func (t *TextureCache) ShareImmutableMaterialImages() {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.materialImages == nil {
		t.materialImages = &immutableMaterialImages{aliases: make(map[string]string), byDigest: make(map[[32]byte]string)}
	}
}

// StreamRigidMaterialImages enables current-view visibility queries on
// Vulkan. Opt in before loading a single-view packaged scene with immutable
// PNGs and only rigid, fully opaque, undeformed basic Studio materials on
// the basic pipeline. Use separate pipelines for cutouts and transparency.
func (t *TextureCache) StreamRigidMaterialImages() {
	t.ShareImmutableMaterialImages()
	if t.device.LogicalDevice.backend == nil {
		t.device.streamMaterialImages.Store(true)
	}
}

// SetRasterImageReserve bounds Vulkan image storage kept for recently
// hidden streamed materials. Visible and pinned images do not count toward
// this optional reserve. Zero (the default) evicts immediately. Changes
// take effect at the next successful material visibility query.
func (t *TextureCache) SetRasterImageReserve(bytes uint64) {
	t.device.rasterReserve.Store(bytes)
}

func (t *TextureCache) materialTexture(key string, filter textures.Filter) (*Texture, error) {
	t.mutex.Lock()
	pool := t.materialImages
	t.mutex.Unlock()
	if pool != nil && key != "" && key != textures.GenerateUniqueTextureKey && !textures.IsEmbeddedBaked(key) {
		other := pool.representative(t, key)
		if other != key && t.contentFilter(other, filter) == t.contentFilter(key, filter) {
			key = other
		}
	}
	tex, err := t.Texture(key, filter)
	if err != nil || pool == nil || t.device == nil || !t.device.streamMaterialImages.Load() {
		return tex, err
	}
	pool.mu.Lock()
	_, png := pool.aliases[key]
	pool.mu.Unlock()
	if png {
		tex.pendingDataMutex.Lock()
		if d := tex.pendingData; tex.stream == nil && d != nil && d.Width*d.Height >= 256*256 && d.Dimensions == textures.TextureDimensions2 && d.InternalFormat == textures.TextureInputTypeRgba8 {
			tex.stream = &streamedImage{source: t.assetDatabase}
		}
		tex.pendingDataMutex.Unlock()
	}
	return tex, nil
}

func (p *immutableMaterialImages) representative(t *TextureCache, key string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, ok := p.aliases[key]; ok {
		return id
	}
	if !t.assetDatabase.Exists(key) {
		return key
	}
	raw, err := t.assetDatabase.Read(key)
	if err != nil || !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) {
		return key
	}
	digest := sha256.Sum256(raw)
	id := key
	if candidate, ok := p.byDigest[digest]; ok {
		// An index hit alone never establishes that pixels are equal.
		if data, e := t.assetDatabase.Read(candidate); e == nil && bytes.Equal(data, raw) {
			id = candidate
		}
	} else {
		p.byDigest[digest] = key
	}
	p.aliases[key] = id
	return id
}
