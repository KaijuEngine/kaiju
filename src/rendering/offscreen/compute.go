// Package offscreen runs Vulkan compute passes for the standalone
// renderer. It does not create a surface, swapchain, or native window.
package offscreen

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"unsafe"

	"kaijuengine.com/rendering/internal/gpuid"
	vk "kaijuengine.com/rendering/vulkan"
	c "kaijuengine.com/rendering/vulkan_const"
)

// Run dispatches the trusted built-in compute shader's main function. Set 0,
// binding 0 is a coherent storage buffer initialized from words. On success
// words contains the output of the dispatch.
func Run(spirv []byte, words []uint32, groupsX, groupsY uint32) error {
	return RunSequence([]Pass{{spirv, groupsX, groupsY}}, words, nil)
}

// RunBindings dispatches a trusted compute shader with one storage buffer
// per slice at consecutive bindings of set 0. All bindings are copied back
// on success, so callers can inspect results and replay persistent state.
func RunBindings(spirv []byte, bindings [][]uint32, groupsX, groupsY uint32) error {
	return runSequence([]Pass{{spirv, groupsX, groupsY}}, bindings, len(bindings), nil, nil)
}

// RunFloatKernel dispatches a trusted kernel with output at set 0 binding 0
// and read-only inputs at consecutive bindings starting at 1. Preserve the
// native float representation and avoid reading entire texture pyramids and
// geometry buffers back across the bus after a material bake.
func RunFloatKernel(spirv []byte, output []float32, inputs [][]float32, groupsX, groupsY uint32) error {
	bindings := append([][]float32{output}, inputs...)
	return runSequence([]Pass{{spirv, groupsX, groupsY}}, bindings, 1, nil, nil)
}

// RunBindingsPushed dispatches ordered passes sharing the storage buffers
// from RunBindings. Each pass receives one uint32 compute push constant at
// offset zero. Shader writes become visible to the next pass before it runs.
func RunBindingsPushed(passes []Pass, bindings [][]uint32, pushes []uint32) error {
	if len(pushes) == 0 || len(pushes) != len(passes) {
		return errors.New("expected one compute push constant per pass")
	}
	return runSequence(passes, bindings, len(bindings), pushes, nil)
}

// Pass supplies one compute shader and its dispatch size. All passes share
// the same storage bindings at set 0.
type Pass struct {
	SPIRV            []byte
	GroupsX, GroupsY uint32
}

// Replay runs synchronously on the calling goroutine. Call submit once per
// frame, returning any error. Do not retain submit after Replay returns.
type Replay func(submit func() error) error

// RunSequence records ordered passes with compute-to-compute dependencies.
// A nil replay submits once. Each submission waits for completion.
// words is uploaded once before replay and read back once after the last frame.
func RunSequence(passes []Pass, words []uint32, replay Replay) error {
	return runSequence(passes, [][]uint32{words}, 1, nil, replay)
}

func runSequence[T uint32 | float32](passes []Pass, bindings [][]T, readback int, pushes []uint32, replay Replay) error {
	return runKernel(passes, bindings, readback, pushes, replay, nil)
}

func runKernel[T uint32 | float32](passes []Pass, bindings [][]T, readback int, pushes []uint32, replay Replay, batch *batchKernel) error {
	if len(bindings) == 0 || len(passes) == 0 {
		return errors.New("empty compute buffer or dispatch")
	}
	var largest uint64
	for _, words := range bindings {
		if len(words) == 0 {
			return errors.New("empty compute buffer or dispatch")
		}
		largest = max(largest, uint64(len(words))*4)
	}
	var groupsX, groupsY uint32
	for _, pass := range passes {
		if len(pass.SPIRV) < 20 || len(pass.SPIRV)%4 != 0 || binary.LittleEndian.Uint32(pass.SPIRV) != 0x07230203 {
			return errors.New("invalid SPIR-V module")
		}
		if pass.GroupsX == 0 || pass.GroupsY == 0 {
			return errors.New("empty compute dispatch")
		}
		groupsX, groupsY = max(groupsX, pass.GroupsX), max(groupsY, pass.GroupsY)
	}
	requested, err := gpuid.Requested()
	if err != nil {
		return err
	}
	if err := vk.Init(); err != nil {
		return err
	}
	info := vk.InstanceCreateInfo{
		SType:            c.StructureTypeInstanceCreateInfo,
		PApplicationInfo: &vk.ApplicationInfo{SType: c.StructureTypeApplicationInfo, ApiVersion: c.ApiVersion11},
	}
	queries := batch != nil && len(batch.vertices) != 0
	if queries {
		if unsafe.Sizeof(uintptr(0)) != 8 || !vk.LoaderSupports12() {
			return errors.New("hardware ray queries require a 64-bit Vulkan 1.2 loader")
		}
		info.PApplicationInfo.ApiVersion = c.ApiVersion12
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
	if err := vk.InitInstanceWithRayQueries(instance, queries); err != nil {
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
	matched := false
	// Try other devices only for setup errors. A user callback can have
	// side effects and must never be replayed on another device.
	started := false
	if replay != nil {
		run := replay
		replay = func(submit func() error) error {
			started = true
			return run(submit)
		}
	}
	for _, pd := range physical[:n] {
		var props vk.PhysicalDeviceProperties
		vk.GetPhysicalDeviceProperties(pd, &props)
		id := gpuid.ID{Vendor: props.VendorID, Device: props.DeviceID}
		if batch != nil {
			if props.DeviceType == c.PhysicalDeviceTypeCpu {
				continue
			}
			batch.adapter = vk.ToString(props.DeviceName[:]) + " (" + id.String() + ")"
		}
		if requested != nil && (id != *requested || props.DeviceType == c.PhysicalDeviceTypeCpu) {
			continue
		}
		matched = true
		if queries && (props.ApiVersion < c.ApiVersion12 || !vk.HasRayQueryCommands(pd)) {
			last = errors.New("hardware ray query extensions unavailable")
			continue
		}
		limits := props.Limits
		if largest > uint64(limits.MaxStorageBufferRange) || groupsX > limits.MaxComputeWorkGroupCount[0] || groupsY > limits.MaxComputeWorkGroupCount[1] ||
			len(bindings) > int(min(limits.MaxPerStageDescriptorStorageBuffers, limits.MaxDescriptorSetStorageBuffers)) {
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
			last = runDevice(pd, uint32(i), passes, bindings, readback, limits.MinStorageBufferOffsetAlignment, pushes, replay, batch)
			if requested != nil && last == nil {
				slog.Info("Completed Vulkan compute", "adapter", vk.ToString(props.DeviceName[:]), "gpuID", id.String())
			}
			if last == nil || started || (batch != nil && batch.started) {
				return last
			}
			break
		}
	}
	if requested != nil {
		if !matched {
			return fmt.Errorf("offscreen compute: no Vulkan hardware adapter for KAIJU_GPU_ID=%s", requested)
		}
		return fmt.Errorf("offscreen compute for KAIJU_GPU_ID=%s: %w", requested, last)
	}
	return fmt.Errorf("offscreen compute: %w", last)
}

func runDevice[T uint32 | float32](pd vk.PhysicalDevice, family uint32, passes []Pass, bindings [][]T, readback int, alignment vk.DeviceSize, pushes []uint32, replay Replay, batch *batchKernel) error {
	priority := float32(1)
	info := vk.DeviceCreateInfo{
		SType: c.StructureTypeDeviceCreateInfo, QueueCreateInfoCount: 1,
		PQueueCreateInfos: &vk.DeviceQueueCreateInfo{
			SType: c.StructureTypeDeviceQueueCreateInfo, QueueFamilyIndex: family,
			QueueCount: 1, PQueuePriorities: &priority,
		},
	}
	defer info.Free()
	var acceleration rayScene
	queries := batch != nil && len(batch.vertices) != 0
	if queries {
		if err := acceleration.enableQueries(pd, &info, len(batch.vertices)/9); err != nil {
			return err
		}
	} else if runtime.GOOS == "darwin" {
		info.SetEnabledExtensionNames([]string{"VK_KHR_portability_subset"})
	}
	var dev vk.Device
	if err := vk.Error(vk.CreateDevice(pd, &info, nil, &dev)); err != nil {
		return err
	}
	defer vk.DestroyDevice(dev, nil)
	if queries {
		defer acceleration.destroy(dev)
		if err := acceleration.build(dev, pd, family, batch.vertices); err != nil {
			return err
		}
	}

	// Keep a single coherent allocation and align each binding's range.
	infos := make([]vk.DescriptorBufferInfo, len(bindings))
	var size vk.DeviceSize
	for i, words := range bindings {
		size = (size + alignment - 1) &^ (alignment - 1)
		infos[i] = vk.DescriptorBufferInfo{Offset: size, Range: vk.DeviceSize(len(words)) * 4}
		size += infos[i].Range
	}
	var buffer vk.Buffer
	bi := vk.BufferCreateInfo{SType: c.StructureTypeBufferCreateInfo, Size: size, Usage: vk.BufferUsageFlags(c.BufferUsageStorageBufferBit)}
	if batch != nil {
		bi.Usage |= vk.BufferUsageFlags(c.BufferUsageIndirectBufferBit)
	}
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
	// The software traversal tree is read repeatedly and benefits from a
	// device-local heap. Ray queries already keep the BLAS/TLAS there, so
	// prefer cached memory for the CPU's per-ray hit readback instead.
	preferred := vk.MemoryPropertyFlags(c.MemoryPropertyDeviceLocalBit)
	if queries {
		preferred = vk.MemoryPropertyFlags(c.MemoryPropertyHostCachedBit)
	}
	index := props.MemoryTypeCount
	for i := uint32(0); i < props.MemoryTypeCount; i++ {
		properties := props.MemoryTypes[i].PropertyFlags
		if req.MemoryTypeBits&(1<<i) == 0 || properties&flags != flags {
			continue
		}
		if index == props.MemoryTypeCount {
			index = i
		}
		if (replay == nil && batch == nil) || properties&preferred != 0 {
			index = i
			break
		}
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
	mapped := unsafe.Slice((*T)(ptr), size/4)
	for i, words := range bindings {
		infos[i].Buffer = buffer
		copy(mapped[infos[i].Offset/4:], words)
	}
	if batch != nil {
		replay = func(submit func() error) error {
			batch.started = true
			work := unsafe.Slice((*uint32)(ptr), len(bindings[0]))
			return batch.run(batch.adapter, work[3:], func(x uint32) error {
				if x == 0 || x > passes[0].GroupsX {
					return errors.New("batch exceeds dispatch limit")
				}
				work[0], work[1], work[2] = x, 1, 1
				return submit()
			})
		}
	}
	if err := runPipeline(dev, family, passes, infos, pushes, replay, batch != nil, acceleration.top); err != nil {
		return err
	}
	for i, words := range bindings[:readback] {
		copy(words, mapped[infos[i].Offset/4:])
	}
	return nil
}

func runPipeline(dev vk.Device, family uint32, passes []Pass, infos []vk.DescriptorBufferInfo, pushes []uint32, replay Replay, indirect bool, tlas vk.AccelerationStructureKHR) error {
	const storage = c.DescriptorTypeStorageBuffer
	n := uint32(len(infos))
	bindings := make([]vk.DescriptorSetLayoutBinding, n)
	for i := range bindings {
		bindings[i] = vk.DescriptorSetLayoutBinding{Binding: uint32(i), DescriptorType: storage, DescriptorCount: 1, StageFlags: vk.ShaderStageFlags(c.ShaderStageComputeBit)}
	}
	poolSizes := []vk.DescriptorPoolSize{{Type: storage, DescriptorCount: n}}
	if tlas != 0 {
		bindings = append(bindings, vk.DescriptorSetLayoutBinding{Binding: n, DescriptorType: c.DescriptorTypeAccelerationStructureKHR, DescriptorCount: 1, StageFlags: vk.ShaderStageFlags(c.ShaderStageComputeBit)})
		poolSizes = append(poolSizes, vk.DescriptorPoolSize{Type: c.DescriptorTypeAccelerationStructureKHR, DescriptorCount: 1})
	}
	var layout vk.DescriptorSetLayout
	li := vk.DescriptorSetLayoutCreateInfo{
		SType: c.StructureTypeDescriptorSetLayoutCreateInfo, BindingCount: uint32(len(bindings)), PBindings: &bindings[0],
	}
	if err := vk.Error(vk.CreateDescriptorSetLayout(dev, &li, nil, &layout)); err != nil {
		return err
	}
	defer vk.DestroyDescriptorSetLayout(dev, layout, nil)
	var pool vk.DescriptorPool
	di := vk.DescriptorPoolCreateInfo{
		SType: c.StructureTypeDescriptorPoolCreateInfo, MaxSets: 1, PoolSizeCount: uint32(len(poolSizes)),
		PPoolSizes: &poolSizes[0],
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
	writes := make([]vk.WriteDescriptorSet, n)
	for i := range writes {
		writes[i] = vk.WriteDescriptorSet{SType: c.StructureTypeWriteDescriptorSet, DstSet: set, DstBinding: uint32(i), DescriptorCount: 1, DescriptorType: storage, PBufferInfo: &infos[i]}
	}
	if tlas != 0 {
		as := vk.WriteDescriptorSetAccelerationStructureKHR{SType: c.StructureTypeWriteDescriptorSetAccelerationStructureKHR, AccelerationStructureCount: 1, PAccelerationStructures: &tlas}
		writes = append(writes, vk.WriteDescriptorSet{SType: c.StructureTypeWriteDescriptorSet, PNext: unsafe.Pointer(&as), DstSet: set, DstBinding: n, DescriptorCount: 1, DescriptorType: c.DescriptorTypeAccelerationStructureKHR})
	}
	vk.UpdateDescriptorSets(dev, uint32(len(writes)), &writes[0], 0, nil)

	var pl vk.PipelineLayout
	pli := vk.PipelineLayoutCreateInfo{SType: c.StructureTypePipelineLayoutCreateInfo, SetLayoutCount: 1, PSetLayouts: &layout}
	const computeStage = vk.ShaderStageFlags(c.ShaderStageComputeBit)
	if pushes != nil {
		pli.PushConstantRangeCount = 1
		pli.PPushConstantRanges = &vk.PushConstantRange{StageFlags: computeStage, Size: 4}
	}
	if err := vk.Error(vk.CreatePipelineLayout(dev, &pli, nil, &pl)); err != nil {
		return err
	}
	defer vk.DestroyPipelineLayout(dev, pl, nil)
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
	vk.CmdBindDescriptorSets(cmd, c.PipelineBindPointCompute, pl, 0, 1, &set, 0, nil)
	compute := vk.PipelineStageFlags(c.PipelineStageComputeShaderBit)
	barrier := vk.MemoryBarrier{SType: c.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(c.AccessShaderWriteBit),
		DstAccessMask: vk.AccessFlags(c.AccessShaderReadBit | c.AccessShaderWriteBit)}
	for i, pass := range passes {
		var pipeline vk.Pipeline
		if err := createPipeline(dev, pl, pass.SPIRV, &pipeline); err != nil {
			return err
		}
		defer vk.DestroyPipeline(dev, pipeline, nil)
		if i > 0 {
			vk.CmdPipelineBarrier(cmd, compute, compute, 0, 1, &barrier, 0, nil, 0, nil)
		}
		vk.CmdBindPipeline(cmd, c.PipelineBindPointCompute, pipeline)
		if pushes != nil {
			vk.CmdPushConstants(cmd, pl, computeStage, 0, 4, unsafe.Pointer(&pushes[i]))
		}
		if indirect {
			vk.CmdDispatchIndirect(cmd, infos[0].Buffer, infos[0].Offset)
		} else {
			vk.CmdDispatch(cmd, pass.GroupsX, pass.GroupsY, 1)
		}
	}
	// Make earlier writes available both for host readback and the next replay.
	barrier.DstAccessMask |= vk.AccessFlags(c.AccessHostReadBit)
	vk.CmdPipelineBarrier(cmd, compute, compute|vk.PipelineStageFlags(c.PipelineStageHostBit), 0, 1, &barrier, 0, nil, 0, nil)
	if err := vk.Error(vk.EndCommandBuffer(cmd)); err != nil {
		return err
	}
	var queue vk.Queue
	vk.GetDeviceQueue(dev, family, 0, &queue)
	submit := vk.SubmitInfo{SType: c.StructureTypeSubmitInfo, CommandBufferCount: 1, PCommandBuffers: &cmd}
	frame := func() error {
		if err := vk.Error(vk.QueueSubmit(queue, 1, &submit, vk.NullFence)); err != nil {
			return err
		}
		return vk.Error(vk.QueueWaitIdle(queue))
	}
	if replay != nil {
		return replay(frame)
	}
	return frame()
}

func createPipeline(dev vk.Device, pl vk.PipelineLayout, spirv []byte, pipeline *vk.Pipeline) error {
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
	main := []byte("main\x00")
	pi := vk.ComputePipelineCreateInfo{
		SType: c.StructureTypeComputePipelineCreateInfo, Layout: pl,
		Stage: vk.PipelineShaderStageCreateInfo{
			SType: c.StructureTypePipelineShaderStageCreateInfo, Stage: c.ShaderStageComputeBit,
			Module: shader, PName: (*vk.Char)(unsafe.Pointer(&main[0])),
		},
	}
	return vk.Error(vk.CreateComputePipelines(dev, vk.NullPipelineCache, 1, &pi, nil, pipeline))
}
