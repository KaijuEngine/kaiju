// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// Run against a real graphics queue without a window, swapchain or game.
// Read back the image written by the runtime and inspect the same storage
// descriptor and mapped bytes prepared for an ordinary material draw.
func TestMaterialTexelEditVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for live texture edits")
	}
	if err := vk.Init(); err != nil {
		t.Fatal(err)
	}
	check := func(code vulkan_const.Result) {
		t.Helper()
		if code != vulkan_const.Success {
			t.Fatal(vk.Error(code))
		}
	}
	app := vk.ApplicationInfo{SType: vulkan_const.StructureTypeApplicationInfo, ApiVersion: vulkan_const.ApiVersion11}
	ci := vk.InstanceCreateInfo{SType: vulkan_const.StructureTypeInstanceCreateInfo, PApplicationInfo: &app}
	if runtime.GOOS == "darwin" && os.Getenv("KAIJU_VULKAN_USE_LOADER") != "" {
		ci.Flags = 1
		ci.SetEnabledExtensionNames([]string{"VK_KHR_portability_enumeration"})
	}
	var inst vk.Instance
	check(vk.CreateInstance(&ci, nil, &inst))
	defer vk.DestroyInstance(inst, nil)
	if err := vk.InitInstance(inst); err != nil {
		t.Fatal(err)
	}
	var count uint32
	check(vk.EnumeratePhysicalDevices(inst, &count, nil))
	adapters := make([]vk.PhysicalDevice, count)
	check(vk.EnumeratePhysicalDevices(inst, &count, unsafe.SliceData(adapters)))
	tested := 0
	for _, pd := range adapters {
		var features vk.PhysicalDeviceFeatures
		vk.GetPhysicalDeviceFeatures(pd, &features)
		if features.SamplerAnisotropy == vulkan_const.False {
			continue // required by Kaiju's ordinary linear sampler
		}
		var props vk.PhysicalDeviceProperties
		vk.GetPhysicalDeviceProperties(pd, &props)
		g := &GPUDevice{PhysicalDevice: GPUPhysicalDevice{handle: unsafe.Pointer(pd), Properties: mapPhysicalDeviceProperties(props)}}
		vk.GetPhysicalDeviceQueueFamilyProperties(pd, &count, nil)
		families := make([]vk.QueueFamilyProperties, count)
		vk.GetPhysicalDeviceQueueFamilyProperties(pd, &count, unsafe.SliceData(families))
		for i, f := range families {
			g.PhysicalDevice.QueueFamilies = append(g.PhysicalDevice.QueueFamilies, mapQueueFamily(f, i))
		}
		family := g.PhysicalDevice.FindGraphicsFamiliy()
		if !family.IsValid() || !family.IsCompute {
			continue
		}
		priority := float32(1)
		q := vk.DeviceQueueCreateInfo{SType: vulkan_const.StructureTypeDeviceQueueCreateInfo,
			QueueFamilyIndex: uint32(family.Index), QueueCount: 1, PQueuePriorities: &priority}
		enabled := vk.PhysicalDeviceFeatures{SamplerAnisotropy: features.SamplerAnisotropy,
			GeometryShader: features.GeometryShader, TessellationShader: features.TessellationShader}
		info := vk.DeviceCreateInfo{SType: vulkan_const.StructureTypeDeviceCreateInfo,
			QueueCreateInfoCount: 1, PQueueCreateInfos: &q, PEnabledFeatures: &enabled}
		var device vk.Device
		check(vk.CreateDevice(pd, &info, nil, &device))
		defer vk.DestroyDevice(device, nil)
		var queue vk.Queue
		vk.GetDeviceQueue(device, q.QueueFamilyIndex, 0, &queue)
		g.LogicalDevice.Handle = unsafe.Pointer(device)
		g.LogicalDevice.graphicsQueue = unsafe.Pointer(queue)
		t.Run(vk.ToString(props.DeviceName[:]), func(t *testing.T) {
			defer func() {
				g.LogicalDevice.WaitIdle()
				g.destroyImageWriteRing()
				g.LogicalDevice.materialTexels.destroy(g)
				g.singleTimeCommandPool.All(func(cmd *CommandRecorder) {
					if cmd.buffer != vk.NullCommandBuffer {
						cmd.Destroy(g)
					}
				})
			}()
			t.Run("queued", func(t *testing.T) { testMaterialTexelEdit(t, g, false) })
			t.Run("raw", func(t *testing.T) { testMaterialTexelEdit(t, g, true) })
		})
		tested++
	}
	if tested == 0 {
		t.Skip("no graphics and compute queue with anisotropic filtering")
	}
}

func testMaterialTexelEdit(t *testing.T, g *GPUDevice, raw bool) {
	const key, filter = "dynamic.png", textures.TextureFilterLinear
	const width, height = 8, 4
	db := assets.NewMockDB(make(map[string][]byte))
	asset := func(c color.RGBA) []byte {
		pixels := make([]color.RGBA, width*height)
		for i := range pixels {
			pixels[i] = c
		}
		db.AddFile(key, testPNG(t, pixels, width, height))
		return bytes.Repeat([]byte{c.R, c.G, c.B, c.A}, len(pixels))
	}
	g.EnableMaterialTexels()
	base := g.MaterialTexelStats()
	p := &g.LogicalDevice.materialTexels
	cache := NewTextureCache(g, db)
	defer cache.Destroy()
	original := asset(color.RGBA{R: 17, G: 131, B: 227, A: 255})
	tex, err := cache.Texture(key, filter)
	if err != nil {
		t.Fatal(err)
	}
	upload := func() {
		t.Helper()
		tex.SetPendingColorFormat(textures.TextureColorFormatRgbaUnorm)
		cache.ProcessPending()
		if !textureDescriptorReady(tex) || tex.MipLevels != 4 || !g.MaterialTexelActive(tex) {
			t.Fatalf("expected a promoted full mip chain, got %+v and %+v", tex.TextureId, g.MaterialTexelStats())
		}
	}
	read := func(want []byte) {
		t.Helper()
		got, err := g.TextureRead(tex) // also drains normal queued region writes
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("level zero readback %x, want %x, error %v", got, want, err)
		}
	}
	var descriptors DescriptorWriteCache
	bind := func(want []byte) {
		t.Helper()
		img := imageInfo(vk.ImageView(tex.View.Handle), vk.Sampler(tex.Sampler.Handle))
		info, ok := g.materialTexelDescriptor([]*Texture{tex}, []gpu_types.DescriptorImageInfo{img})
		if !ok || !textureDescriptorReady(tex) || tex.Layout != img.ImageLayout || info.Buffer != vk.Buffer(p.block.buffer.Handle) {
			t.Fatal("incomplete image or storage descriptor")
		}
		sig := NewDescriptorWriteSignature()
		addMaterialTexelSignature(&sig, info)
		if !descriptors.ShouldWrite(0, sig) || descriptors.ShouldWrite(0, sig) {
			t.Fatal("material storage change did not invalidate the cached descriptor exactly once")
		}
		data := p.block.mapped[info.Offset : info.Offset+info.Range]
		if want == nil {
			if info.Offset != 0 || !bytes.Equal(data, make([]byte, materialHeaderBytes)) || g.MaterialTexelActive(tex) {
				t.Fatal("edited texture retained a storage override")
			}
			return
		}
		start := int(binary.LittleEndian.Uint32(data)) * 4
		if start < materialHeaderBytes || start > len(data)-len(want) || !bytes.Equal(data[start:start+len(want)], want) ||
			binary.LittleEndian.Uint32(data[4:]) != width || binary.LittleEndian.Uint32(data[8:]) != height {
			t.Fatal("promoted descriptor did not address the entire original upload")
		}
	}
	upload()
	read(original)
	bind(original)
	id, generation := tex.TextureId, tex.uploadGeneration
	edit := []GPUImageWriteRequest{{Region: matrix.Vec4i{3, 2, 2, 1}, Pixels: []byte{7, 2, 18, 200, 91, 42, 3, 105}}}
	changed := bytes.Clone(original)
	copy(changed[4*(2*width+3):], edit[0].Pixels)
	if raw {
		g.TransitionImageLayout(&tex.TextureId, gpu_types.ImageLayoutTransferDstOptimal, gpu_types.ImageAspectColorBit, gpu_types.AccessTransferWriteBit, nil)
		if err := g.WriteBufferToImageRegion(tex.Image, edit); err != nil {
			t.Fatal(err)
		}
		if err := g.GenerateMipMaps(&tex.TextureId, tex.Format, width, height, tex.MipLevels, gpu_types.FilterLinear); err != nil {
			t.Fatal(err)
		}
	} else {
		g.TextureWritePixels(tex, edit)
	}
	bind(nil)
	read(changed)
	if tex.TextureId != id || tex.uploadGeneration != generation || g.MaterialTexelActive(tex) {
		t.Fatal("partial write replaced the original image, view, sampler or generation, or retained the mirror")
	}
	if s := g.MaterialTexelStats(); s.Invalidations != base.Invalidations+1 || s.Images != 0 || s.CapturedBytes != 0 || s.ImageSlots != base.ImageSlots+1 {
		t.Fatalf("incorrect fallback statistics %+v", s)
	}
	// An outstanding edit must not reach a replacement even when the
	// allocator reuses the same image handle and storage offsets.
	g.TextureWritePixels(tex, edit)
	reloaded := asset(color.RGBA{R: 203, G: 61, B: 113, A: 255})
	if err := cache.ReloadTexture(key, filter); err != nil {
		t.Fatal(err)
	}
	if tex.IsValid() || tex.uploadGeneration == generation || len(p.images) != 1 || len(p.headers) != 1 {
		t.Fatal("old upload must be withdrawn but retained until retirement")
	}
	upload()
	read(reloaded)
	bind(reloaded)
	s := g.MaterialTexelStats()
	if len(p.images) != 1 || s.Images != 1 || s.Headers != 1 || s.CapturedBytes != len(reloaded) || s.GPUBytes <= 0 ||
		s.GPUBytes > materialTexelLimit || s.Invalidations != base.Invalidations+1 || s.ActiveSlots != base.ActiveSlots+2 || s.Rejected != 0 {
		t.Fatalf("bad reload statistics %+v", s)
	}
	cache.ForceRemoveTexture(key, filter)
	cache.ProcessPending()
	if tex.IsValid() || len(p.images) != 0 || len(p.headers) != 0 || len(p.block.free) != 1 || p.block.free[0].size != p.block.capacity-p.headerEnd {
		t.Fatal("retired image retained an allocation")
	}
	t.Logf("verified %d bytes before and after edit and reload, descriptor selection before eviction %+v", len(original), s)
}
