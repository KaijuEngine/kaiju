//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering_test

import (
	"bytes"
	"os"
	"runtime"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/loaders/gltfcodec"
	"kaijuengine.com/rendering/textures"
)

func TestBasisTextureVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to test BC7 uploads on a real driver")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("KAIJU_RENDERER", rendering.BackendVulkan)
	db, err := assets.NewFileDatabase("../editor/editor_embedded_content/editor_content/renderer/passes")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	w, err := windowing.NewWithOptions("Basis upload", 128, 128, 0, 0, db, nil, windowing.Options{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if err := w.InitializeGPU(db); err != nil {
		t.Fatal(err)
	}
	device := w.GpuInstance.PrimaryDevice()
	if !device.PhysicalDevice.Features.TextureCompressionBC {
		t.Skip("GPU does not support BC")
	}
	t.Log(device.PhysicalDevice.Properties.DeviceName)
	cache := rendering.NewTextureCache(device, db)
	defer cache.Destroy()
	features := &device.PhysicalDevice.Features
	bc, astc := features.TextureCompressionBC, features.TextureCompressionASTC_LDR
	for _, name := range []string{"basis_etc1s", "basis_uastc"} {
		raw, err := os.ReadFile("loaders/gltfcodec/testdata/" + name + ".ktx2")
		if err != nil {
			t.Fatal(err)
		}
		_, _, levels, err := gltfcodec.DecodeBasisBC7(raw)
		if err != nil {
			t.Fatal(err)
		}
		tex, err := cache.InsertImageTexture(name, raw, textures.TextureFilterLinear)
		if err != nil {
			t.Fatal(err)
		}
		cache.ProcessPending()
		if !tex.TextureId.IsValid() || tex.Format != gpu_types.FormatBc7UnormBlock || int(tex.MipLevels) != len(levels) {
			t.Fatalf("%s upload failed, format %v and %d levels", name, tex.Format, tex.MipLevels)
		}
		gpu, err := device.ReadBasisBlocksForTest(tex)
		if err != nil || !bytes.Equal(gpu, levels[0]) {
			t.Fatalf("%s GPU blocks differ: %v", name, err)
		}
		// Exercise fallback on the same driver by removing both optional
		// texture compression capabilities during a second texture upload.
		rgba, err := cache.InsertImageTexture(name+"-rgba", raw, textures.TextureFilterLinear)
		if err != nil {
			t.Fatal(err)
		}
		features.TextureCompressionBC, features.TextureCompressionASTC_LDR = false, false
		cache.ProcessPending()
		features.TextureCompressionBC, features.TextureCompressionASTC_LDR = bc, astc
		if !rgba.TextureId.IsValid() || rgba.Format != gpu_types.FormatR8g8b8a8Unorm {
			t.Fatalf("%s fallback format %v", name, rgba.Format)
		}
		want, err := device.TextureRead(tex)
		if err != nil {
			t.Fatal(err)
		}
		pixels, err := device.TextureRead(rgba)
		if err != nil || !bytes.Equal(pixels, want) {
			t.Fatalf("%s fallback GPU pixels differ: %v", name, err)
		}
	}
}
