/******************************************************************************/
/* texture_cache_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
	"image/color"
	"sync"
	"testing"
	"time"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

type filterDatabase struct {
	assets.Database
	filter string
}

func (d *filterDatabase) ContentFilter(string) string { return d.filter }

func TestTextureFilterReflectsReimport(t *testing.T) {
	db := &filterDatabase{filter: "Nearest"}
	cache := NewTextureCache(nil, db)
	if cache.contentFilter("wall", textures.TextureFilterLinear) != textures.TextureFilterNearest {
		t.Fatal("missing database filter")
	}
	db.filter = "Linear"
	if cache.contentFilter("wall", textures.TextureFilterNearest) != textures.TextureFilterLinear {
		t.Fatal("cached a stale asset setting")
	}
}

func TestTextureCacheConcurrentRequestsShareSingleLoad(t *testing.T) {
	db := &countingTextureDatabase{
		files: map[string][]byte{
			"tex.png": testPNG(t, []color.RGBA{{R: 1, G: 2, B: 3, A: 255}}, 1, 1),
		},
		delay: 20 * time.Millisecond,
	}
	cache := NewTextureCache(nil, db)
	const workers = 16
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers)
	allTextures := make([]*Texture, workers)
	errs := make([]error, workers)
	for i := range workers {
		go func(i int) {
			defer wg.Done()
			<-start
			allTextures[i], errs[i] = cache.Texture("tex.png", textures.TextureFilterLinear)
		}(i)
	}
	close(start)
	wg.Wait()

	for i := range errs {
		if errs[i] != nil {
			t.Fatalf("Texture worker %d returned error: %v", i, errs[i])
		}
		if allTextures[i] != allTextures[0] {
			t.Fatalf("Texture worker %d returned %p, want shared %p", i, allTextures[i], allTextures[0])
		}
	}
	if got := db.ReadCount(); got != 1 {
		t.Fatalf("asset reads = %d, want 1", got)
	}
}

func TestTextureCacheTexturePixelsReadsPendingCachedImage(t *testing.T) {
	cache := NewTextureCache(nil, assets.NewMockDB(nil))
	pngData := testPNG(t, []color.RGBA{{R: 11, G: 22, B: 33, A: 255}}, 1, 1)
	if _, err := cache.InsertImageTexture("generated.png", pngData, textures.TextureFilterLinear); err != nil {
		t.Fatal(err)
	}
	data, err := cache.TexturePixels("generated.png", textures.TextureFilterLinear)
	if err != nil {
		t.Fatal(err)
	}
	if data.Width != 1 || data.Height != 1 || len(data.Mem) < 4 ||
		data.Mem[0] != 11 || data.Mem[1] != 22 || data.Mem[2] != 33 || data.Mem[3] != 255 {
		t.Fatalf("unexpected pending texture pixels: %+v", data)
	}
}

func TestTextureCacheUploadBudgetPrioritizesHighPriority(t *testing.T) {
	cache := NewTextureCache(nil, assets.NewMockDB(map[string][]byte{}))
	cache.SetUploadBudget(TextureUploadBudget{MaxCreatesPerFrame: 2})
	lowA := testPendingTexture("low-a", 1)
	high := testPendingTexture("high", 1)
	lowB := testPendingTexture("low-b", 1)

	cache.mutex.Lock()
	cache.queuePendingLocked(lowA, TextureUploadPriorityNormal)
	cache.queuePendingLocked(high, TextureUploadPriorityHigh)
	cache.queuePendingLocked(lowB, TextureUploadPriorityNormal)
	selected := cache.takePendingUploadsLocked()
	remaining := append([]pendingTextureUpload(nil), cache.pendingTextures...)
	cache.mutex.Unlock()

	if len(selected) != 2 {
		t.Fatalf("selected uploads = %d, want 2", len(selected))
	}
	if selected[0].texture != high {
		t.Fatalf("first selected = %s, want high", selected[0].texture.Key)
	}
	if selected[1].texture != lowA {
		t.Fatalf("second selected = %s, want oldest normal priority", selected[1].texture.Key)
	}
	if len(remaining) != 1 || remaining[0].texture != lowB {
		t.Fatalf("remaining uploads = %#v, want low-b", remaining)
	}
}

func testPendingTexture(key string, bytes int) *Texture {
	return &Texture{
		Key: key,
		pendingData: &textures.TextureData{
			Mem: make([]byte, bytes),
		},
	}
}

var testReadyTextureHandle byte

func testReadyTextureID() TextureId {
	ptr := unsafe.Pointer(&testReadyTextureHandle)
	return TextureId{Image: gpu_types.Image{gpu_types.GpuHandle{Handle: ptr}}}
}

func TestTextureCacheForceRemoveQueuesUploadedTextureForFree(t *testing.T) {
	cache := NewTextureCache(nil, assets.NewMockDB(map[string][]byte{}))
	tex := &Texture{Key: "tex", Filter: textures.TextureFilterLinear, TextureId: testReadyTextureID()}
	cache.mutex.Lock()
	cache.textures[textures.TextureFilterLinear][tex.Key] = tex
	cache.mutex.Unlock()

	cache.ForceRemoveTexture("tex", textures.TextureFilterLinear)

	if _, ok := cache.Find("tex", textures.TextureFilterLinear); ok {
		t.Fatalf("ForceRemoveTexture did not remove texture from cache")
	}
	if len(cache.pendingFree) != 1 {
		t.Fatalf("pendingFree = %d, want 1", len(cache.pendingFree))
	}
	if !cache.pendingFree[0].IsValid() {
		t.Fatalf("pendingFree handle is not valid")
	}
}

func TestTextureCacheForceRemoveDropsPendingUpload(t *testing.T) {
	cache := NewTextureCache(nil, assets.NewMockDB(map[string][]byte{}))
	// Texture inserted but not yet uploaded: no valid RenderId, still queued.
	tex := testPendingTexture("tex", 1)
	tex.Filter = textures.TextureFilterLinear
	cache.mutex.Lock()
	cache.textures[textures.TextureFilterLinear][tex.Key] = tex
	cache.queuePendingLocked(tex, TextureUploadPriorityNormal)
	cache.mutex.Unlock()

	cache.ForceRemoveTexture("tex", textures.TextureFilterLinear)

	if _, ok := cache.Find("tex", textures.TextureFilterLinear); ok {
		t.Fatalf("ForceRemoveTexture did not remove texture from cache")
	}
	if len(cache.pendingTextures) != 0 {
		t.Fatalf("pendingTextures = %d, want 0 after removal", len(cache.pendingTextures))
	}
	if len(cache.pendingFree) != 0 {
		t.Fatalf("pendingFree = %d, want 0 for a never-uploaded texture", len(cache.pendingFree))
	}
}

func TestTextureCacheForceRemoveMissingTextureIsNoop(t *testing.T) {
	cache := NewTextureCache(nil, assets.NewMockDB(map[string][]byte{}))
	cache.ForceRemoveTexture("nope", textures.TextureFilterLinear)
	if len(cache.pendingFree) != 0 {
		t.Fatalf("pendingFree = %d, want 0", len(cache.pendingFree))
	}
}

type countingTextureDatabase struct {
	files map[string][]byte
	delay time.Duration
	mutex sync.Mutex
	reads int
}

func (d *countingTextureDatabase) PostWindowCreate(assets.PostWindowCreateHandle) error { return nil }
func (d *countingTextureDatabase) Cache(string, []byte)                                 {}
func (d *countingTextureDatabase) CacheRemove(string)                                   {}
func (d *countingTextureDatabase) CacheClear()                                          {}
func (d *countingTextureDatabase) Close()                                               {}

func (d *countingTextureDatabase) Exists(key string) bool {
	_, ok := d.files[key]
	return ok
}

func (d *countingTextureDatabase) Read(key string) ([]byte, error) {
	d.mutex.Lock()
	d.reads++
	d.mutex.Unlock()
	if d.delay > 0 {
		time.Sleep(d.delay)
	}
	if data, ok := d.files[key]; ok {
		return data, nil
	}
	return nil, errors.New("missing test asset")
}

func (d *countingTextureDatabase) ReadText(key string) (string, error) {
	data, err := d.Read(key)
	return string(data), err
}

func (d *countingTextureDatabase) ReadCount() int {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return d.reads
}
