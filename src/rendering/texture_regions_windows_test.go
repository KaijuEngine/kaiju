//go:build windows && amd64

package rendering_test

import (
	"bytes"
	"image"
	"os"
	"runtime"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func TestVirtualTextureRegionsDriver(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to test virtual texture updates on a real driver")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("KAIJU_RENDERER", rendering.BackendVulkan)
	db, err := assets.NewFileDatabase("../editor/editor_embedded_content/editor_content/renderer/passes")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	w, err := windowing.NewWithOptions("Texture page test", 128, 128, 0, 0, db, nil, windowing.Options{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if err := w.InitializeGPU(db); err != nil {
		t.Fatal(err)
	}
	device := w.GpuInstance.PrimaryDevice()
	if device.Backend() != rendering.BackendVulkan {
		t.Fatal("expected Vulkan device")
	}
	t.Log(device.PhysicalDevice.Properties.DeviceName, "fragment feedback", device.SupportsVirtualTextureFeedback())
	cache := rendering.NewTextureCache(device, db)
	defer cache.Destroy()
	tex, err := cache.InsertRawLinearTextureWithPriority("vt-test", make([]byte, 12*8*4), 12, 8, textures.TextureFilterNearest, rendering.TextureUploadPriorityHigh)
	if err != nil {
		t.Fatal(err)
	}
	tex.MipLevels = 1
	src := image.NewNRGBA(image.Rect(0, 0, 12, 8))
	for i := range src.Pix {
		src.Pix[i] = byte(i + 23)
	}
	want := make([]byte, len(src.Pix))
	write := func(dirty ...image.Rectangle) {
		t.Helper()
		if err := tex.WriteRegions(device, src, dirty); err != nil {
			t.Fatal(err)
		}
		for _, r := range dirty {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				i := src.PixOffset(r.Min.X, y)
				copy(want[i:], src.Pix[i:i+4*r.Dx()])
			}
		}
	}
	write(image.Rect(0, 0, 3, 2))
	cache.ProcessPending()
	if tex.MipLevels != 1 || !tex.TextureId.IsValid() {
		t.Fatal("single-mip atlas upload failed")
	}
	write(image.Rect(2, 3, 7, 6), image.Rect(11, 7, 12, 8))
	clear(src.Pix)
	got, err := device.TextureRead(tex)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("Vulkan readback did not preserve all dirty and untouched regions")
	}
}
