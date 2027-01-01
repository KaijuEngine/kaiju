// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/hex"
	"os"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
	c "kaijuengine.com/rendering/vulkan_const"
)

// The desktop counterpart supplies the shader. The compute pass can run
// while the device is locked, without an Activity or swap chain.
func TestBasisTextureAndroidASTC(t *testing.T) {
	code := os.Getenv("KAIJU_TEST_ASTC_SHADER")
	if code == "" {
		t.Skip("run the host test with KAIJU_TEST_ANDROID_ASTC=1")
	}
	spv, err := hex.DecodeString(code)
	if err != nil || len(spv) < 20 || len(spv)%4 != 0 {
		t.Fatalf("invalid compute shader (%d bytes): %v", len(spv), err)
	}
	g := astcDevice(t)
	device := vk.Device(g.LogicalDevice.Handle)
	bindings := []vk.DescriptorSetLayoutBinding{
		{Binding: 0, DescriptorType: c.DescriptorTypeCombinedImageSampler, DescriptorCount: 1, StageFlags: vk.ShaderStageFlags(c.ShaderStageComputeBit)},
		{Binding: 1, DescriptorType: c.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: vk.ShaderStageFlags(c.ShaderStageComputeBit)},
	}
	var layout vk.DescriptorSetLayout
	li := vk.DescriptorSetLayoutCreateInfo{SType: c.StructureTypeDescriptorSetLayoutCreateInfo, BindingCount: 2, PBindings: &bindings[0]}
	astcCheck(t, vk.CreateDescriptorSetLayout(device, &li, nil, &layout))
	var id ShaderId
	id.descriptorSetLayout.Handle = uint64(layout)
	defer func() { g.releaseShaderHandle(id) }()
	module, ok := g.createSpvModule(spv)
	if !ok {
		t.Fatal("cannot load compute shader")
	}
	id.compModule.Handle = uint64(module)
	if err := g.createComputePipeline(&id, ShaderPipelinePushConstantCompiled{}); err != nil {
		t.Fatal(err)
	}

	sizes := []vk.DescriptorPoolSize{
		{Type: bindings[0].DescriptorType, DescriptorCount: 1},
		{Type: bindings[1].DescriptorType, DescriptorCount: 1},
	}
	var pool vk.DescriptorPool
	pi := vk.DescriptorPoolCreateInfo{SType: c.StructureTypeDescriptorPoolCreateInfo, MaxSets: 1, PoolSizeCount: 2, PPoolSizes: &sizes[0]}
	astcCheck(t, vk.CreateDescriptorPool(device, &pi, nil, &pool))
	defer vk.DestroyDescriptorPool(device, pool, nil)
	var set vk.DescriptorSet
	ai := vk.DescriptorSetAllocateInfo{SType: c.StructureTypeDescriptorSetAllocateInfo, DescriptorPool: pool, DescriptorSetCount: 1, PSetLayouts: &layout}
	astcCheck(t, vk.AllocateDescriptorSets(device, &ai, &set))

	const size = basisChainBytes
	buf, mem, err := g.CreateBuffer(size, gpu_types.BufferUsageStorageBufferBit, gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		t.Fatal(err)
	}
	defer g.FreeMemory(mem)
	defer g.DestroyBuffer(buf)
	var mapped unsafe.Pointer
	if err := g.MapMemory(mem, 0, size, 0, &mapped); err != nil {
		t.Fatal(err)
	}
	defer g.UnmapMemory(mem)
	pixels := unsafe.Slice((*byte)(mapped), size)
	testBasisASTC(t, func(t *testing.T, data *textures.TextureData) []byte {
		tex := &Texture{Filter: textures.TextureFilterLinear}
		if err := g.SetupTexture(tex, data); err != nil {
			t.Fatal(err)
		}
		defer func() {
			tex.cleanup.Stop()
			g.LogicalDevice.FreeTexture(&tex.TextureId)
		}()
		if tex.Format != gpu_types.FormatAstc4x4UnormBlock || tex.MipLevels != 4 {
			t.Fatalf("expected ASTC 4x4 UNORM and 4 mips, got %v and %d mips", tex.Format, tex.MipLevels)
		}
		clear(pixels)
		writes := []vk.WriteDescriptorSet{
			prepareSetWriteImage(set, []vk.DescriptorImageInfo{imageInfoVk(vk.ImageView(tex.View.Handle), vk.Sampler(tex.Sampler.Handle))}, 0, false),
			prepareSetWriteBuffer(set, []vk.DescriptorBufferInfo{bufferInfo(vk.Buffer(buf.Handle), size)}, 1, c.DescriptorTypeStorageBuffer),
		}
		vk.UpdateDescriptorSets(device, 2, &writes[0], 0, nil)
		cmd := g.beginSingleTimeCommands()
		vk.CmdBindPipeline(cmd.buffer, c.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
		vk.CmdBindDescriptorSets(cmd.buffer, c.PipelineBindPointCompute, vk.PipelineLayout(id.pipelineLayout.Handle), 0, 1, &set, 0, nil)
		vk.CmdDispatch(cmd.buffer, 1, 1, 1)
		// Make shader writes visible to the host before waiting for the fence.
		barrier := vk.MemoryBarrier{
			SType:         c.StructureTypeMemoryBarrier,
			SrcAccessMask: vk.AccessFlags(c.AccessShaderWriteBit),
			DstAccessMask: vk.AccessFlags(c.AccessHostReadBit),
		}
		vk.CmdPipelineBarrier(cmd.buffer, vk.PipelineStageFlags(c.PipelineStageComputeShaderBit),
			vk.PipelineStageFlags(c.PipelineStageHostBit), 0, 1, &barrier, 0, nil, 0, nil)
		g.endSingleTimeCommands(cmd)
		if err := g.FrameError(); err != nil {
			t.Fatal(err)
		}
		return bytes.Clone(pixels)
	})
}

func astcCheck(t *testing.T, result c.Result) {
	t.Helper()
	if result != c.Success {
		t.Fatal(vk.Error(result))
	}
}

// Set up only the physical device and queue needed by the renderer's
// standard texture upload and compute paths, without a presentation surface.
func astcDevice(t *testing.T) *GPUDevice {
	t.Helper()
	if err := vk.Init(); err != nil {
		t.Fatal(err)
	}
	var instance vk.Instance
	ci := vk.InstanceCreateInfo{SType: c.StructureTypeInstanceCreateInfo}
	astcCheck(t, vk.CreateInstance(&ci, nil, &instance))
	t.Cleanup(func() { vk.DestroyInstance(instance, nil) })
	if err := vk.InitInstance(instance); err != nil {
		t.Fatal(err)
	}
	var n uint32
	astcCheck(t, vk.EnumeratePhysicalDevices(instance, &n, nil))
	devices := make([]vk.PhysicalDevice, n)
	astcCheck(t, vk.EnumeratePhysicalDevices(instance, &n, unsafe.SliceData(devices)))
	for _, pd := range devices {
		var props vk.PhysicalDeviceProperties
		var features vk.PhysicalDeviceFeatures
		vk.GetPhysicalDeviceProperties(pd, &props)
		vk.GetPhysicalDeviceFeatures(pd, &features)
		t.Logf("Vulkan adapter %s, ASTC_LDR=%d", vk.ToString(props.DeviceName[:]), features.TextureCompressionASTC_LDR)
		if features.TextureCompressionASTC_LDR == 0 || (props.DeviceType != c.PhysicalDeviceTypeIntegratedGpu && props.DeviceType != c.PhysicalDeviceTypeDiscreteGpu) {
			continue
		}
		vk.GetPhysicalDeviceQueueFamilyProperties(pd, &n, nil)
		families := make([]vk.QueueFamilyProperties, n)
		vk.GetPhysicalDeviceQueueFamilyProperties(pd, &n, unsafe.SliceData(families))
		for i, f := range families {
			family := mapQueueFamily(f, i)
			if !family.IsGraphics || !family.IsCompute {
				continue
			}
			priority := float32(1)
			qci := vk.DeviceQueueCreateInfo{SType: c.StructureTypeDeviceQueueCreateInfo, QueueCount: 1, QueueFamilyIndex: uint32(i), PQueuePriorities: &priority}
			// Enable only ASTC even if the physical GPU also advertises BC.
			enabled := vk.PhysicalDeviceFeatures{TextureCompressionASTC_LDR: 1, SamplerAnisotropy: features.SamplerAnisotropy}
			info := vk.DeviceCreateInfo{
				SType: c.StructureTypeDeviceCreateInfo, QueueCreateInfoCount: 1,
				PQueueCreateInfos: &qci, PEnabledFeatures: &enabled,
			}
			var device vk.Device
			astcCheck(t, vk.CreateDevice(pd, &info, nil, &device))
			var queue vk.Queue
			vk.GetDeviceQueue(device, uint32(i), 0, &queue)
			g := new(GPUDevice)
			g.PhysicalDevice.handle = unsafe.Pointer(pd)
			g.PhysicalDevice.Properties = mapPhysicalDeviceProperties(props)
			g.PhysicalDevice.Features = mapPhysicalDeviceFeatures(enabled)
			g.PhysicalDevice.QueueFamilies = []GPUQueueFamily{family}
			g.LogicalDevice.Handle = unsafe.Pointer(device)
			g.LogicalDevice.graphicsQueue = unsafe.Pointer(queue)
			t.Cleanup(func() {
				g.singleTimeCommandPool.All(func(cmd *CommandRecorder) {
					if cmd.buffer != vk.NullCommandBuffer {
						cmd.Destroy(g)
					}
				})
				vk.DestroyDevice(device, nil)
			})
			return g
		}
	}
	t.Fatal("no physical ASTC LDR adapter with a graphics and compute queue")
	return nil
}
