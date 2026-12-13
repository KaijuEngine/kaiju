// Package offscreen runs a one-shot Vulkan compute pass for the standalone
// renderer. It does not create a surface, swapchain, or native window.
package offscreen

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	c "kaijuengine.com/rendering/vulkan_const"
)

// Run dispatches the trusted built-in compute shader's main function. Set 0,
// binding 0 is a coherent storage buffer initialized from words. On success
// words contains the output of the dispatch.
func Run(spirv []byte, words []uint32, groupsX, groupsY uint32) error {
	if len(spirv) < 20 || len(spirv)%4 != 0 || binary.LittleEndian.Uint32(spirv) != 0x07230203 {
		return errors.New("invalid SPIR-V module")
	}
	if len(words) == 0 || groupsX == 0 || groupsY == 0 {
		return errors.New("empty compute buffer or dispatch")
	}
	if err := vk.Init(); err != nil {
		return err
	}
	info := vk.InstanceCreateInfo{
		SType:            c.StructureTypeInstanceCreateInfo,
		PApplicationInfo: &vk.ApplicationInfo{SType: c.StructureTypeApplicationInfo, ApiVersion: c.ApiVersion11},
	}
	defer info.Free()
	if runtime.GOOS == "darwin" && os.Getenv("KAIJU_VULKAN_USE_LOADER") != "" {
		info.Flags = 1
		info.SetEnabledExtensionNames([]string{"VK_KHR_portability_enumeration"})
	}
	var instance vk.Instance
	if err := vk.Error(vk.CreateInstance(&info, nil, &instance)); err != nil {
		return fmt.Errorf("create offscreen instance: %w", err)
	}
	defer vk.DestroyInstance(instance, nil)
	if err := vk.InitInstance(instance); err != nil {
		return err
	}
	var n uint32
	if err := vk.Error(vk.EnumeratePhysicalDevices(instance, &n, nil)); err != nil {
		return err
	}
	physical := make([]vk.PhysicalDevice, n)
	if err := vk.Error(vk.EnumeratePhysicalDevices(instance, &n, unsafe.SliceData(physical))); err != nil {
		return err
	}
	last := errors.New("no Vulkan compute queue with sufficient storage and dispatch limits")
	for _, pd := range physical[:n] {
		var props vk.PhysicalDeviceProperties
		vk.GetPhysicalDeviceProperties(pd, &props)
		limits := props.Limits
		if uint64(len(words))*4 > uint64(limits.MaxStorageBufferRange) || groupsX > limits.MaxComputeWorkGroupCount[0] || groupsY > limits.MaxComputeWorkGroupCount[1] {
			continue
		}
		var count uint32
		vk.GetPhysicalDeviceQueueFamilyProperties(pd, &count, nil)
		families := make([]vk.QueueFamilyProperties, count)
		vk.GetPhysicalDeviceQueueFamilyProperties(pd, &count, unsafe.SliceData(families))
		for i, q := range families[:count] {
			if q.QueueCount == 0 || q.QueueFlags&vk.QueueFlags(c.QueueComputeBit) == 0 {
				continue
			}
			last = runDevice(pd, uint32(i), spirv, words, groupsX, groupsY)
			if last == nil {
				return nil
			}
			break
		}
	}
	return fmt.Errorf("offscreen compute: %w", last)
}

func runDevice(pd vk.PhysicalDevice, family uint32, spirv []byte, words []uint32, x, y uint32) error {
	priority := float32(1)
	info := vk.DeviceCreateInfo{
		SType: c.StructureTypeDeviceCreateInfo, QueueCreateInfoCount: 1,
		PQueueCreateInfos: &vk.DeviceQueueCreateInfo{
			SType: c.StructureTypeDeviceQueueCreateInfo, QueueFamilyIndex: family,
			QueueCount: 1, PQueuePriorities: &priority,
		},
	}
	defer info.Free()
	if runtime.GOOS == "darwin" {
		info.SetEnabledExtensionNames([]string{"VK_KHR_portability_subset"})
	}
	var dev vk.Device
	if err := vk.Error(vk.CreateDevice(pd, &info, nil, &dev)); err != nil {
		return err
	}
	defer vk.DestroyDevice(dev, nil)

	size := vk.DeviceSize(len(words)) * 4
	var buffer vk.Buffer
	bi := vk.BufferCreateInfo{SType: c.StructureTypeBufferCreateInfo, Size: size, Usage: vk.BufferUsageFlags(c.BufferUsageStorageBufferBit)}
	if err := vk.Error(vk.CreateBuffer(dev, &bi, nil, &buffer)); err != nil {
		return err
	}
	var memory vk.DeviceMemory
	defer func() {
		vk.DestroyBuffer(dev, buffer, nil)
		if memory != vk.NullDeviceMemory {
			vk.FreeMemory(dev, memory, nil)
		}
	}()
	var req vk.MemoryRequirements
	var props vk.PhysicalDeviceMemoryProperties
	vk.GetBufferMemoryRequirements(dev, buffer, &req)
	vk.GetPhysicalDeviceMemoryProperties(pd, &props)
	flags := vk.MemoryPropertyFlags(c.MemoryPropertyHostVisibleBit | c.MemoryPropertyHostCoherentBit)
	var index uint32
	for index < props.MemoryTypeCount {
		if req.MemoryTypeBits&(1<<index) != 0 && props.MemoryTypes[index].PropertyFlags&flags == flags {
			break
		}
		index++
	}
	if index == props.MemoryTypeCount {
		return errors.New("no host-visible coherent storage memory")
	}
	alloc := vk.MemoryAllocateInfo{SType: c.StructureTypeMemoryAllocateInfo, AllocationSize: req.Size, MemoryTypeIndex: index}
	if err := vk.Error(vk.AllocateMemory(dev, &alloc, nil, &memory)); err != nil {
		return err
	}
	if err := vk.Error(vk.BindBufferMemory(dev, buffer, memory, 0)); err != nil {
		return err
	}
	var ptr unsafe.Pointer
	if err := vk.Error(vk.MapMemory(dev, memory, 0, size, 0, &ptr)); err != nil {
		return err
	}
	defer vk.UnmapMemory(dev, memory)
	mapped := unsafe.Slice((*uint32)(ptr), len(words))
	copy(mapped, words)
	if err := runPipeline(dev, family, spirv, vk.DescriptorBufferInfo{Buffer: buffer, Range: size}, x, y); err != nil {
		return err
	}
	copy(words, mapped)
	return nil
}

func runPipeline(dev vk.Device, family uint32, spirv []byte, buffer vk.DescriptorBufferInfo, x, y uint32) error {
	const storage = c.DescriptorTypeStorageBuffer
	var layout vk.DescriptorSetLayout
	li := vk.DescriptorSetLayoutCreateInfo{
		SType: c.StructureTypeDescriptorSetLayoutCreateInfo, BindingCount: 1,
		PBindings: &vk.DescriptorSetLayoutBinding{DescriptorType: storage, DescriptorCount: 1, StageFlags: vk.ShaderStageFlags(c.ShaderStageComputeBit)},
	}
	if err := vk.Error(vk.CreateDescriptorSetLayout(dev, &li, nil, &layout)); err != nil {
		return err
	}
	defer vk.DestroyDescriptorSetLayout(dev, layout, nil)
	var pool vk.DescriptorPool
	di := vk.DescriptorPoolCreateInfo{
		SType: c.StructureTypeDescriptorPoolCreateInfo, MaxSets: 1, PoolSizeCount: 1,
		PPoolSizes: &vk.DescriptorPoolSize{Type: storage, DescriptorCount: 1},
	}
	if err := vk.Error(vk.CreateDescriptorPool(dev, &di, nil, &pool)); err != nil {
		return err
	}
	defer vk.DestroyDescriptorPool(dev, pool, nil)
	var set vk.DescriptorSet
	ai := vk.DescriptorSetAllocateInfo{SType: c.StructureTypeDescriptorSetAllocateInfo, DescriptorPool: pool, DescriptorSetCount: 1, PSetLayouts: &layout}
	if err := vk.Error(vk.AllocateDescriptorSets(dev, &ai, &set)); err != nil {
		return err
	}
	write := vk.WriteDescriptorSet{SType: c.StructureTypeWriteDescriptorSet, DstSet: set, DescriptorCount: 1, DescriptorType: storage, PBufferInfo: &buffer}
	vk.UpdateDescriptorSets(dev, 1, &write, 0, nil)

	var pl vk.PipelineLayout
	pli := vk.PipelineLayoutCreateInfo{SType: c.StructureTypePipelineLayoutCreateInfo, SetLayoutCount: 1, PSetLayouts: &layout}
	if err := vk.Error(vk.CreatePipelineLayout(dev, &pli, nil, &pl)); err != nil {
		return err
	}
	defer vk.DestroyPipelineLayout(dev, pl, nil)
	var shader vk.ShaderModule
	// Embedded shader bytes can be unaligned. Vulkan requires an aligned array.
	code := make([]uint32, len(spirv)/4)
	for i := range code {
		code[i] = binary.LittleEndian.Uint32(spirv[i*4:])
	}
	si := vk.ShaderModuleCreateInfo{SType: c.StructureTypeShaderModuleCreateInfo, CodeSize: uint(len(spirv)), PCode: &code[0]}
	if err := vk.Error(vk.CreateShaderModule(dev, &si, nil, &shader)); err != nil {
		return err
	}
	defer vk.DestroyShaderModule(dev, shader, nil)
	var pipeline vk.Pipeline
	main := []byte("main\x00")
	pi := vk.ComputePipelineCreateInfo{
		SType: c.StructureTypeComputePipelineCreateInfo, Layout: pl,
		Stage: vk.PipelineShaderStageCreateInfo{
			SType: c.StructureTypePipelineShaderStageCreateInfo, Stage: c.ShaderStageComputeBit,
			Module: shader, PName: (*vk.Char)(unsafe.Pointer(&main[0])),
		},
	}
	if err := vk.Error(vk.CreateComputePipelines(dev, vk.NullPipelineCache, 1, &pi, nil, &pipeline)); err != nil {
		return err
	}
	defer vk.DestroyPipeline(dev, pipeline, nil)
	var commands vk.CommandPool
	ci := vk.CommandPoolCreateInfo{SType: c.StructureTypeCommandPoolCreateInfo, QueueFamilyIndex: family}
	if err := vk.Error(vk.CreateCommandPool(dev, &ci, nil, &commands)); err != nil {
		return err
	}
	defer vk.DestroyCommandPool(dev, commands, nil)
	var cmd vk.CommandBuffer
	ba := vk.CommandBufferAllocateInfo{SType: c.StructureTypeCommandBufferAllocateInfo, CommandPool: commands, CommandBufferCount: 1}
	if err := vk.Error(vk.AllocateCommandBuffers(dev, &ba, &cmd)); err != nil {
		return err
	}
	if err := vk.Error(vk.BeginCommandBuffer(cmd, &vk.CommandBufferBeginInfo{SType: c.StructureTypeCommandBufferBeginInfo})); err != nil {
		return err
	}
	vk.CmdBindPipeline(cmd, c.PipelineBindPointCompute, pipeline)
	vk.CmdBindDescriptorSets(cmd, c.PipelineBindPointCompute, pl, 0, 1, &set, 0, nil)
	vk.CmdDispatch(cmd, x, y, 1)
	barrier := vk.MemoryBarrier{SType: c.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(c.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(c.AccessHostReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(c.PipelineStageComputeShaderBit), vk.PipelineStageFlags(c.PipelineStageHostBit), 0, 1, &barrier, 0, nil, 0, nil)
	if err := vk.Error(vk.EndCommandBuffer(cmd)); err != nil {
		return err
	}
	var queue vk.Queue
	vk.GetDeviceQueue(dev, family, 0, &queue)
	submit := vk.SubmitInfo{SType: c.StructureTypeSubmitInfo, CommandBufferCount: 1, PCommandBuffers: &cmd}
	if err := vk.Error(vk.QueueSubmit(queue, 1, &submit, vk.NullFence)); err != nil {
		return err
	}
	return vk.Error(vk.QueueWaitIdle(queue))
}
