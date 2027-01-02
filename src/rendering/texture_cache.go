/******************************************************************************/
/* texture_cache.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/textures"
)

type TextureUploadPriority int

const (
	TextureUploadPriorityNormal TextureUploadPriority = iota
	TextureUploadPriorityHigh
)

type TextureUploadBudget struct {
	MaxCreatesPerFrame int
	MaxBytesPerFrame   uintptr
}

type pendingTextureUpload struct {
	texture  *Texture
	priority TextureUploadPriority
	sequence uint64
}

type textureLoadCall struct {
	done    chan struct{}
	texture *Texture
	err     error
}

type textureFilterSource interface{ ContentFilter(string) string }

type TextureCache struct {
	virtual         streamingTextures
	device          *GPUDevice
	assetDatabase   assets.Database
	filterSource    textureFilterSource
	textures        [textures.TextureFilterMax]map[string]*Texture
	loading         [textures.TextureFilterMax]map[string]*textureLoadCall
	variants        [textures.TextureFilterMax]map[string][]string
	pendingTextures []pendingTextureUpload
	pendingFree     []TextureId
	uploadBudget    TextureUploadBudget
	uploadSequence  uint64
	mutex           sync.Mutex
}

func NewTextureCache(device *GPUDevice, assetDatabase assets.Database) TextureCache {
	defer tracing.NewRegion("rendering.NewTextureCache").End()
	// Database capabilities are fixed. The filter itself can change on
	// reimport, so still query it for every key.
	filterSource, _ := assetDatabase.(textureFilterSource)
	return TextureCache{
		device:          device,
		assetDatabase:   assetDatabase,
		filterSource:    filterSource,
		textures:        newTextureFilterMaps[*Texture](),
		loading:         newTextureFilterMaps[*textureLoadCall](),
		variants:        newTextureFilterMaps[[]string](),
		pendingTextures: make([]pendingTextureUpload, 0),
		pendingFree:     make([]TextureId, 0),
	}
}

func newTextureFilterMaps[T any]() [textures.TextureFilterMax]map[string]T {
	var maps [textures.TextureFilterMax]map[string]T
	for i := range maps {
		maps[i] = make(map[string]T)
	}
	return maps
}

func (t *TextureCache) SetUploadBudget(budget TextureUploadBudget) {
	t.mutex.Lock()
	t.uploadBudget = budget
	t.mutex.Unlock()
}

func (t *TextureCache) Find(textureKey string, filter textures.Filter) (*Texture, bool) {
	filter = t.contentFilter(textureKey, filter)
	t.mutex.Lock()
	defer t.mutex.Unlock()
	texture, ok := t.textures[filter][textureKey]
	return texture, ok
}

// TexturePixels returns decoded CPU pixels from a pending cached texture when
// available, falling back to the cache's asset database. This allows generated
// textures to consume content before its GPU upload.
func (t *TextureCache) TexturePixels(textureKey string, filter textures.Filter) (textures.TextureData, error) {
	filter = t.contentFilter(textureKey, filter)
	textureKey = selectKey(textureKey)
	t.mutex.Lock()
	texture := t.textures[filter][textureKey]
	t.mutex.Unlock()
	if texture != nil {
		texture.pendingDataMutex.Lock()
		if texture.pendingData != nil {
			data := *texture.pendingData
			texture.pendingDataMutex.Unlock()
			return data, nil
		}
		encoded := texture.encodedImage
		texture.pendingDataMutex.Unlock()
		if encoded != nil {
			return textures.ReadImage(encoded, textures.InferFileFormat(textureKey, encoded))
		}
	}
	return TexturePixelsFromAsset(t.assetDatabase, textureKey)
}

func (t *TextureCache) Texture(textureKey string, filter textures.Filter) (*Texture, error) {
	return t.TextureWithPriority(textureKey, filter, TextureUploadPriorityNormal)
}

// SVG requests a raster at a specific pixel size. Use a zero dimension to
// preserve aspect ratio. With both zero, use the normal Texture cache entry.
// Only the source key belongs in project files.
func (t *TextureCache) SVG(key string, width, height int, filter textures.Filter) (*Texture, error) {
	if key == "" || width < 0 || height < 0 {
		return nil, errors.New("expected an SVG asset and non-negative dimensions")
	}
	if width != 0 || height != 0 {
		key = svgSizePrefix + strconv.Itoa(width) + "x" + strconv.Itoa(height) + "/" + key
	}
	return t.Texture(key, filter)
}

const svgSizePrefix = "#svg/"
const premultipliedPrefix = "#premul/"

// PremultipliedTexture keeps a separately filtered copy of decoded RGBA8
// images. Generated raw textures must already be premultiplied and are
// shared so subsequent pixel writes remain visible.
func (t *TextureCache) PremultipliedTexture(key string, filter textures.Filter) (*Texture, error) {
	original, ok := t.Find(key, filter)
	if ok && original.UsesRawPixels() {
		return original, nil
	}
	tex, err := t.Texture(premultipliedPrefix+key, filter)
	if err != nil && ok {
		// A directly inserted GPU texture may have no CPU source.
		return original, nil
	}
	return tex, err
}

func textureSource(key string) string {
	key = strings.TrimPrefix(key, premultipliedPrefix)
	source, _, _, _ := svgSizeKey(key)
	return source
}

func svgSizeKey(key string) (string, int, int, bool) {
	if size, ok := strings.CutPrefix(key, svgSizePrefix); ok {
		dims, source, ok := strings.Cut(size, "/")
		x, y, _ := strings.Cut(dims, "x")
		width, ex := strconv.Atoi(x)
		height, ey := strconv.Atoi(y)
		if ok && ex == nil && ey == nil {
			return source, width, height, true
		}
	}
	return key, 0, 0, false
}

func (t *TextureCache) TextureWithPriority(textureKey string, filter textures.Filter, priority TextureUploadPriority) (*Texture, error) {
	filter = t.contentFilter(textureKey, filter)
	defer tracing.NewRegion("TextureCache.Texture").End()
	textureKey = selectKey(textureKey)
	t.mutex.Lock()
	if texture, ok := t.textures[filter][textureKey]; ok {
		t.promotePendingLocked(texture, priority)
		t.mutex.Unlock()
		return texture, nil
	}
	if call, ok := t.loading[filter][textureKey]; ok {
		t.mutex.Unlock()
		<-call.done
		if call.texture != nil {
			t.mutex.Lock()
			t.promotePendingLocked(call.texture, priority)
			t.mutex.Unlock()
		}
		return call.texture, call.err
	}
	call := &textureLoadCall{done: make(chan struct{})}
	t.loading[filter][textureKey] = call
	source := textureSource(textureKey)
	variant := source != textureKey
	if variant {
		t.variants[filter][source] = append(t.variants[filter][source], textureKey)
	}
	t.mutex.Unlock()

	texture, err := t.loadTexture(textureKey, filter)

	t.mutex.Lock()
	if err == nil {
		if cached, ok := t.textures[filter][textureKey]; ok {
			texture = cached
			t.promotePendingLocked(texture, priority)
		} else {
			t.textures[filter][textureKey] = texture
			t.queuePendingLocked(texture, priority)
		}
	}
	if variant && err != nil {
		t.removeVariantLocked(textureKey, filter)
	}
	call.texture = texture
	call.err = err
	delete(t.loading[filter], textureKey)
	close(call.done)
	t.mutex.Unlock()
	return texture, err
}

func (t *TextureCache) loadTexture(key string, filter textures.Filter) (*Texture, error) {
	source, ok := strings.CutPrefix(key, premultipliedPrefix)
	if !ok {
		return NewTexture(t.assetDatabase, key, filter)
	}
	data, err := t.TexturePixels(source, filter)
	if err != nil {
		return nil, err
	}
	tex := &Texture{Key: key, Filter: filter}
	tex.replacePixels(data.PremultipliedRGBA())
	return tex, nil
}

// ReloadTexture refreshes live textures in place, including derived variants.
// A failed decode leaves the last successfully uploaded texture intact.
func (t *TextureCache) ReloadTexture(textureKey string, filter textures.Filter) error {
	if err := t.reloadStream(textureKey); err != nil {
		return err
	}
	filter = t.contentFilter(textureKey, filter)
	t.mutex.Lock()
	keys := slices.Clone(t.variants[filter][textureKey])
	t.mutex.Unlock()
	if len(keys) == 0 {
		return t.reloadOne(textureKey, filter)
	}
	var failures []error
	for _, key := range append(keys, textureKey) {
		if err := t.reloadOne(key, filter); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (t *TextureCache) reloadOne(textureKey string, filter textures.Filter) error {
	t.mutex.Lock()
	// A thumbnail may still be rasterizing the previous source revision.
	if call := t.loading[filter][textureKey]; call != nil {
		t.mutex.Unlock()
		<-call.done
		t.mutex.Lock()
	}
	texture, ok := t.textures[filter][textureKey]
	if !ok {
		t.mutex.Unlock()
		return nil
	}
	t.mutex.Unlock()

	data, err := TexturePixelsFromAsset(t.assetDatabase, textureKey)
	if err != nil {
		return err
	}

	t.refreshPixels(textureKey, filter, texture, data)
	return nil
}

// PreviewPixels updates existing bindings for the editor's temporary A/B
// comparison. ReloadTexture restores the latest asset on leaving preview.
func (t *TextureCache) PreviewPixels(key string, data textures.TextureData) error {
	filter := t.contentFilter(key, textures.TextureFilterLinear)
	texture, err := t.Texture(key, filter)
	if err != nil {
		return err
	}
	if data.Width <= 0 || data.Height <= 0 || len(data.Mem) != data.Width*data.Height*4 {
		return errors.New("expected decoded RGBA8 pixels")
	}
	t.refreshPixels(key, filter, texture, data)
	variantKey := premultipliedPrefix + key
	if variant, ok := t.Find(variantKey, filter); ok {
		t.refreshPixels(variantKey, filter, variant, data.PremultipliedRGBA())
	}
	return nil
}

func (t *TextureCache) refreshPixels(textureKey string, filter textures.Filter, texture *Texture, data textures.TextureData) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.textures[filter][textureKey] != texture {
		return
	}
	renderId := texture.TextureId
	texture.cleanup.Stop()
	texture.replacePixels(data)
	if renderId.IsValid() {
		t.pendingFree = append(t.pendingFree, renderId)
	}
	t.removePendingUploadLocked(texture)
	t.queuePendingLocked(texture, TextureUploadPriorityHigh)
}

func (t *TextureCache) InsertTexture(tex *Texture) {
	t.InsertTextureWithPriority(tex, TextureUploadPriorityNormal)
}

func (t *TextureCache) InsertTextureWithPriority(tex *Texture, priority TextureUploadPriority) {
	defer tracing.NewRegion("TextureCache.InsertTexture").End()
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if _, ok := t.textures[tex.Filter][tex.Key]; ok {
		return
	}
	t.queuePendingLocked(tex, priority)
	t.textures[tex.Filter][tex.Key] = tex
}

// InsertRawTexture creates a texture directly from raw data and caches it without needing to read from the asset database
// This is useful for dynamically generated textures or when the raw data is already available in memory, caching without redundant file I/O.
func (t *TextureCache) InsertRawTexture(key string, data []byte, width, height int, filter textures.Filter) (*Texture, error) {
	return t.InsertRawTextureWithPriority(key, data, width, height, filter, TextureUploadPriorityNormal)
}

func (t *TextureCache) InsertRawTextureWithPriority(key string, data []byte, width, height int, filter textures.Filter, priority TextureUploadPriority) (*Texture, error) {
	defer tracing.NewRegion("TextureCache.InsertTexture").End()
	key = selectKey(key)
	t.mutex.Lock()
	if texture, ok := t.textures[filter][key]; ok {
		t.promotePendingLocked(texture, priority)
		t.mutex.Unlock()
		return texture, nil
	}
	t.mutex.Unlock()
	tex, err := NewTextureFromMemory(key, data, width, height, filter)
	if err != nil {
		return nil, err
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if texture, ok := t.textures[filter][key]; ok {
		t.promotePendingLocked(texture, priority)
		return texture, nil
	}
	t.queuePendingLocked(tex, priority)
	t.textures[filter][key] = tex
	return tex, nil
}

// InsertRawLinearTextureWithPriority creates a raw RGBA8 UNORM (non-sRGB) texture
// directly from memory so linear data/SDF/normal maps are sampled without hardware gamma warping.
func (t *TextureCache) InsertRawLinearTextureWithPriority(key string, data []byte, width, height int, filter textures.Filter, priority TextureUploadPriority) (*Texture, error) {
	defer tracing.NewRegion("TextureCache.InsertRawLinearTextureWithPriority").End()
	key = selectKey(key)
	t.mutex.Lock()
	if texture, ok := t.textures[filter][key]; ok {
		t.promotePendingLocked(texture, priority)
		t.mutex.Unlock()
		return texture, nil
	}
	t.mutex.Unlock()
	tex, err := NewTextureFromMemory(key, data, width, height, filter)
	if err != nil {
		return nil, err
	}
	tex.SetPendingColorFormat(textures.TextureColorFormatRgbaUnorm)
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if texture, ok := t.textures[filter][key]; ok {
		t.promotePendingLocked(texture, priority)
		return texture, nil
	}
	t.queuePendingLocked(tex, priority)
	t.textures[filter][key] = tex
	return tex, nil
}

// InsertImageTexture creates a texture from raw image data and caches it efficiently
func (t *TextureCache) InsertImageTexture(key string, imageData []byte, filter textures.Filter) (*Texture, error) {
	return t.InsertImageTextureWithPriority(key, imageData, filter, TextureUploadPriorityNormal)
}

func (t *TextureCache) InsertImageTextureWithPriority(key string, imageData []byte, filter textures.Filter, priority TextureUploadPriority) (*Texture, error) {
	defer tracing.NewRegion("TextureCache.InsertImageTexture").End()
	key = selectKey(key)
	t.mutex.Lock()
	if texture, ok := t.textures[filter][key]; ok {
		t.promotePendingLocked(texture, priority)
		t.mutex.Unlock()
		return texture, nil
	}
	t.mutex.Unlock()
	tex, err := NewTextureFromMemory(key, imageData, 0, 0, filter)
	if err != nil {
		return nil, err
	}
	// These images have no asset to decode again after GPU upload.
	if !tex.UsesRawPixels() {
		tex.encodedImage = slices.Clone(imageData)
	}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if texture, ok := t.textures[filter][key]; ok {
		t.promotePendingLocked(texture, priority)
		return texture, nil
	}
	t.queuePendingLocked(tex, priority)
	t.textures[filter][key] = tex
	return tex, nil
}

// ForceRemoveTexture evicts a texture from the cache and reclaims its GPU
// memory. The texture's RenderId (if it has already been uploaded) is queued
// into pendingFree so ProcessPending frees it on the next frame, and any
// still-queued upload for the texture is dropped so an evicted texture is
// never uploaded after removal.
func (t *TextureCache) ForceRemoveTexture(key string, filter textures.Filter) {
	filter = t.contentFilter(key, filter)
	t.mutex.Lock()
	defer t.mutex.Unlock()
	t.removeTextureLocked(premultipliedPrefix+key, filter)
	t.removeTextureLocked(key, filter)
}

func (t *TextureCache) removeTextureLocked(key string, filter textures.Filter) {
	texture, ok := t.textures[filter][key]
	if !ok {
		return
	}
	if texture.TextureId.IsValid() {
		texture.cleanup.Stop()
		t.pendingFree = append(t.pendingFree, texture.TextureId)
	}
	t.removePendingUploadLocked(texture)
	delete(t.textures[filter], key)
	t.removeVariantLocked(key, filter)
}

func (t *TextureCache) removeVariantLocked(key string, filter textures.Filter) {
	if id := textureSource(key); id != key {
		variants := t.variants[filter]
		keys := variants[id]
		if i := slices.Index(keys, key); i >= 0 {
			variants[id] = slices.Delete(keys, i, i+1)
			if len(variants[id]) == 0 {
				delete(variants, id)
			}
		}
	}
}

func (t *TextureCache) ProcessPending() {
	t.processVirtualTextures()
	defer tracing.NewRegion("TextureCache.CreatePending").End()
	t.mutex.Lock()
	pendingFree := append([]TextureId(nil), t.pendingFree...)
	t.pendingFree = klib.WipeSlice(t.pendingFree)
	pendingTextures := t.takePendingUploadsLocked()
	t.mutex.Unlock()
	for i := range pendingFree {
		t.device.LogicalDevice.FreeTexture(&pendingFree[i])
	}
	if len(pendingTextures) == 0 {
		return
	}
	batch := t.device.BeginTextureUploadBatch()
	if batch == nil {
		for _, pending := range pendingTextures {
			pending.texture.DelayedCreate(t.device)
		}
		return
	}
	for _, pending := range pendingTextures {
		pending.texture.DelayedCreateInBatch(t.device, batch)
	}
	batch.End()
}

// Destroy frees all textures in the cache and clears the decoded texture data cache to release GPU and memory resources when the texture cache is no longer needed.
// This should be called when the application is shutting down or when the texture cache needs to be reset to ensure proper cleanup of resources.
func (t *TextureCache) Destroy() {
	t.releaseVirtualTextures()
	defer tracing.NewRegion("TextureCache.Destroy").End()
	for i := range t.pendingFree {
		if t.device != nil && t.device.LogicalDevice.IsValid() {
			t.device.LogicalDevice.FreeTexture(&t.pendingFree[i])
		} else if id := t.pendingFree[i]; id.native != nil {
			id.native.Close()
		}
	}
	t.pendingFree = klib.WipeSlice(t.pendingFree)
	t.pendingTextures = klib.WipeSlice(t.pendingTextures)
	for i := range t.textures {
		for _, tex := range t.textures[i] {
			tex.cleanup.Stop()
			t.device.LogicalDevice.FreeTexture(&tex.TextureId)
		}
		t.textures[i] = make(map[string]*Texture)
		clear(t.variants[i])
	}
}

func (t *TextureCache) queuePendingLocked(texture *Texture, priority TextureUploadPriority) {
	t.uploadSequence++
	t.pendingTextures = append(t.pendingTextures, pendingTextureUpload{
		texture:  texture,
		priority: priority,
		sequence: t.uploadSequence,
	})
}

// removePendingUploadLocked drops any queued upload referencing the given
// texture so a texture that is evicted before its deferred upload runs is not
// uploaded after removal.
func (t *TextureCache) removePendingUploadLocked(texture *Texture) {
	for i := 0; i < len(t.pendingTextures); {
		if t.pendingTextures[i].texture == texture {
			t.pendingTextures = klib.RemoveUnordered(t.pendingTextures, i)
		} else {
			i++
		}
	}
}

func (t *TextureCache) promotePendingLocked(texture *Texture, priority TextureUploadPriority) {
	if priority <= TextureUploadPriorityNormal || texture == nil {
		return
	}
	for i := range t.pendingTextures {
		if t.pendingTextures[i].texture == texture && t.pendingTextures[i].priority < priority {
			t.pendingTextures[i].priority = priority
		}
	}
}

func (t *TextureCache) takePendingUploadsLocked() []pendingTextureUpload {
	if len(t.pendingTextures) == 0 {
		return nil
	}
	budget := t.uploadBudget
	if budget.MaxCreatesPerFrame <= 0 && budget.MaxBytesPerFrame <= 0 {
		pending := append([]pendingTextureUpload(nil), t.pendingTextures...)
		t.pendingTextures = klib.WipeSlice(t.pendingTextures)
		return pending
	}
	selected := make([]pendingTextureUpload, 0, len(t.pendingTextures))
	remaining := make([]pendingTextureUpload, 0, len(t.pendingTextures))
	var bytes uintptr
	for len(t.pendingTextures) > 0 {
		idx := t.nextPendingUploadIndexLocked()
		pending := t.pendingTextures[idx]
		t.pendingTextures = klib.RemoveUnordered(t.pendingTextures, idx)
		uploadBytes := pendingTextureUploadBytes(pending.texture)
		if textureUploadBudgetExceeded(budget, len(selected), bytes, uploadBytes) {
			remaining = append(remaining, pending)
			continue
		}
		selected = append(selected, pending)
		bytes += uploadBytes
	}
	t.pendingTextures = remaining
	return selected
}

func (t *TextureCache) nextPendingUploadIndexLocked() int {
	best := 0
	for i := 1; i < len(t.pendingTextures); i++ {
		if t.pendingTextures[i].priority > t.pendingTextures[best].priority ||
			(t.pendingTextures[i].priority == t.pendingTextures[best].priority &&
				t.pendingTextures[i].sequence < t.pendingTextures[best].sequence) {
			best = i
		}
	}
	return best
}

func pendingTextureUploadBytes(texture *Texture) uintptr {
	if texture == nil {
		return 0
	}
	return texture.pendingDataSize()
}

func textureUploadBudgetExceeded(budget TextureUploadBudget, selected int, bytes, uploadBytes uintptr) bool {
	if budget.MaxCreatesPerFrame > 0 && selected >= budget.MaxCreatesPerFrame {
		return true
	}
	if budget.MaxBytesPerFrame > 0 && selected > 0 && bytes+uploadBytes > budget.MaxBytesPerFrame {
		return true
	}
	return false
}

func (t *TextureCache) contentFilter(key string, filter textures.Filter) textures.Filter {
	key = textureSource(key)
	// A data bake owns its filter. Avoid querying the project database with
	// a potentially large embedded payload or a namespaced publication ID.
	if textures.IsEmbeddedBaked(key) || strings.HasPrefix(key, textures.BakedData) {
		return filter
	}
	if db := t.filterSource; db != nil {
		switch db.ContentFilter(key) {
		case "Nearest":
			return textures.TextureFilterNearest
		case "Linear":
			return textures.TextureFilterLinear
		}
	}
	return filter
}
