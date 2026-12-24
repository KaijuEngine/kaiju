// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"image/color"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
)

func TestSurfaceGIBorrowedImageWrite(t *testing.T) {
	var g GPUDevice
	_, id := uniformMapFixture()
	flag := g.LogicalDevice.surfaceImages.watch(id.Image)
	alias := &Texture{TextureId: id}
	alias.Width, alias.Height = 1<<30, 1<<30
	alias.Format = gpu_types.FormatR32g32b32a32Sfloat
	requests := []GPUImageWriteRequest{
		{Region: matrix.Vec4i{0, 0, 1 << 30, 1 << 30}},
		{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: make([]byte, 16)},
	}
	epoch := currentUniformMapEpoch()
	if err := g.queueTextureWritePixels(alias, requests); err != nil {
		t.Fatal(err)
	}
	if !flag.Load() || CookUniformMaps && epoch == currentUniformMapEpoch() {
		t.Fatal("borrowed write retained owner proof")
	}
	if len(g.pendingImageWrites) != 1 || len(g.pendingImageWrites[0].requests) != 1 ||
		len(g.pendingImageWrites[0].requests[0].Pixels) != 16 {
		t.Fatal("invalid rectangle queued or valid upload lost")
	}
}

func TestSurfaceGIRawWriteLifetime(t *testing.T) {
	var g, other GPUDevice
	images := &g.LogicalDevice.surfaceImages
	d, id := uniformMapFixture()
	tex := &Texture{}
	defer tex.replacePixels(nil)
	upload := func() {
		u := textureUpload{texture: tex, generation: tex.uploadGeneration, id: id, image: newRayImage(2, 2, d.Mem)}
		if !u.publish(&g) {
			t.Fatal("failed to publish donor texture")
		}
	}
	upload()
	initial := tex.rayImage
	patch := []GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: []byte{7, 8, 9, 255}}}
	tex.WritePixels(&g, patch)
	if tex.rayImage == initial || initial.rawWrite == nil || tex.rayImage.rawWrite != initial.rawWrite {
		t.Fatal("owner-aware edit failed to preserve the allocation's shared flag")
	}
	if err := g.WriteBufferToImageRegion(id.Image, nil); err != nil {
		t.Fatal(err)
	}
	_, unrelated := uniformMapFixture()
	g.noteRawImageWrite(unrelated.Image)
	other.noteRawImageWrite(id.Image)
	if initial.rawWrite.Load() || images.revision.Load() != 0 {
		t.Fatal("empty or unrelated write rejected the donor")
	}
	// Exercise the common pre-submit path without calling the Vulkan driver.
	g.noteRawImageWrite(id.Image)
	patch[0].Pixels[0]++
	tex.WritePixels(&g, patch)
	if !initial.rawWrite.Load() || !tex.rayImage.rawWrite.Load() || images.revision.Load() != 1 {
		t.Fatal("old capture or later partial edit still eligible")
	}
	tex.replacePixels(nil)
	images.forget(id.Image)
	if len(images.writes) != 0 {
		t.Fatal("retired allocation retained in the index")
	}
	upload() // The driver recycles the same handle.
	if tex.rayImage.rawWrite.Load() || !initial.rawWrite.Load() {
		t.Fatal("handle reuse confused two generations of pixels")
	}
}

func TestSurfaceGIRawWriteRejectsCapturedScene(t *testing.T) {
	var g GPUDevice
	_, id := uniformMapFixture()
	tile := &rayImage{rawWrite: g.LogicalDevice.surfaceImages.watch(id.Image)}
	g.noteRawImageWrite(id.Image)
	for _, material := range []surfaceMaterial{{base: tile}, {orm: tile}, {emission: tile}} {
		scene := &surfaceSnapshotGI{objects: []surfacePlacement{{material: material}}}
		view := RenderViewFrame{View: &RenderView{}, surface: scene}
		view.Options.surfaceGI.Mode = SurfaceGILive
		for _, current := range []*surfaceSnapshotGI{scene, {}} {
			s := &surfaceGPU{ready: true, settings: view.Options.surfaceGI, scene: current}
			if current != scene {
				// An unrelated scene already saw this revision. Returning
				// to a previously captured pose must still check its tiles.
				s.imageRevision = g.LogicalDevice.surfaceImages.revision.Load()
			}
			state := globalUniformBufferSet{surface: s}
			g.prepareSurfaceBlocks(&state, view, LightsForRender{}, nil)
			if state.surface != nil || !strings.Contains(view.View.SurfaceGIStats().Fallback, "donor changed") {
				t.Fatal("reused transport from a stale captured donor")
			}
		}
	}
}

func TestSurfaceGIRawWriteBeforeOptIn(t *testing.T) {
	var g GPUDevice
	_, id := uniformMapFixture()
	tex := &Texture{Key: "placeholder.png"}
	defer tex.replacePixels(nil)
	g.Painter.fallbackShadowMap = tex
	g.Painter.caches = rayPipelineTestCaches{db: assets.NewMockDB(map[string][]byte{
		tex.Key: testPNG(t, []color.RGBA{{A: 255}}, 1, 1),
	})}
	u := textureUpload{texture: tex, id: id}
	if !u.publish(&g) {
		t.Fatal("failed to publish placeholder")
	}
	g.noteRawImageWrite(id.Image)
	g.EnableSurfaceGIInputs()
	if tex.rayImage == nil || tex.rayImage.rawWrite == nil || !tex.rayImage.rawWrite.Load() {
		t.Fatal("late asset decode hid an earlier raw write")
	}
}
