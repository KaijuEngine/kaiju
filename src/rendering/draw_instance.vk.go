/******************************************************************************/
/* draw_instance.vk.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"kaijuengine.com/klib"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

type InstanceGroupSkinningData struct {
}

type ShaderBuffer struct {
	bindingId int
	size      uintptr
	buffers   [maxFramesInFlight]gpu_types.Buffer
	memories  [maxFramesInFlight]gpu_types.DeviceMemory
	stride    int
	capacity  int
}

type ComputeShaderBuffer struct {
	ShaderBuffer
	Shader     *Shader
	sets       [maxFramesInFlight]gpu_types.DescriptorSet
	pool       gpu_types.DescriptorPool
	host       *computeHost
	properties gpu_types.MemoryPropertyFlags
	lastFrame  int
}

type InstanceDriverData struct {
	descriptorPool   gpu_types.DescriptorPool
	descriptorSets   [maxFramesInFlight]gpu_types.DescriptorSet
	descriptorLayout gpu_types.DescriptorSetLayout
	instanceBuffer   ShaderBuffer
	instanceStream   staticSlice
	imageInfos       []gpu_types.DescriptorImageInfo
	boundBuffers     []ShaderBuffer
	instanceCapacity InstanceBufferCapacity
	descriptorCache  DescriptorWriteCache
	generatedSets    bool
}

// Small groups share a mapped buffer. Each view owns one range split
// into independent frame slots, so a retained upload can survive a wrap.
func (d *InstanceDriverData) instanceOffset(frame int) vk.DeviceSize {
	if d.instanceStream.block == nil {
		return 0
	}
	return d.instanceStream.offset + vk.DeviceSize(frame*d.instanceCapacity.Capacity())*vk.DeviceSize(d.instanceBuffer.size)
}

// Drop borrowed handles before the caller retires any dedicated buffers.
// The arena owns the memory mapping and fences reuse of the whole range.
func (ld *GPULogicalDevice) retireInstanceStream(state *DrawInstanceViewState) {
	if state.instanceStream.block != nil {
		ld.instanceArena.retire(state.instanceStream)
		state.instanceStream = staticSlice{}
		clear(state.instanceBuffer.buffers[:])
		clear(state.rawData.byteMapping[:])
	}
}

func (b *ComputeShaderBuffer) Initialize(device *GPUDevice, size uintptr, usage gpu_types.BufferUsageFlags, properties gpu_types.MemoryPropertyFlags) error {
	if device.LogicalDevice.backend != nil {
		return b.initFrameCompute(size)
	}
	b.size, b.properties = size, properties
	var err error
	for i := range b.buffers {
		b.buffers[i], b.memories[i], err = device.CreateBuffer(size, usage, properties)
		if err != nil {
			return err
		}
	}
	b.sets, b.pool, err = device.createDescriptorSet(b.Shader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		return err
	}
	return nil
}

func (b *ComputeShaderBuffer) WriteDescriptors(device *GPUDevice) {
	if device.LogicalDevice.backend != nil {
		return // Direct3D binds its UAV when dispatching the captured job.
	}
	bufferInfo := vk.DescriptorBufferInfo{
		Buffer: vk.Buffer(b.buffers[device.Painter.currentFrame].Handle),
		Offset: 0,
		Range:  vk.DeviceSize(vulkan_const.WholeSize),
	}
	write := vk.WriteDescriptorSet{
		SType:           vulkan_const.StructureTypeWriteDescriptorSet,
		DstSet:          vk.DescriptorSet(b.sets[device.Painter.currentFrame].Handle),
		DstBinding:      0,
		DstArrayElement: 0,
		DescriptorCount: 1,
		DescriptorType:  vulkan_const.DescriptorTypeStorageBuffer,
		PBufferInfo:     &bufferInfo,
	}
	vk.UpdateDescriptorSets(vk.Device(device.LogicalDevice.Handle), 1, &write, 0, nil)
}

func (d *DrawInstanceGroup) generateInstanceDriverData(device *GPUDevice, material *Material, state *DrawInstanceViewState) error {
	if !state.generatedSets {
		layout := material.Shader.RenderId.descriptorSetLayout
		sets, pool, err := device.createDescriptorSet(layout, 0)
		if err != nil {
			return err
		}
		state.descriptorSets, state.descriptorPool = sets, pool
		state.descriptorLayout = layout
		state.imageInfos = make([]gpu_types.DescriptorImageInfo, len(d.MaterialInstance.Textures))
		state.generatedSets = true
		state.instanceBuffer.bindingId = 1
		state.boundBuffers = nil
		for _, b := range material.drawBuffers() {
			if len(state.boundBuffers) <= b.Binding {
				state.boundBuffers = klib.SliceSetLen(state.boundBuffers, b.Binding+1)
			}
			state.boundBuffers[b.Binding] = ShaderBuffer{bindingId: b.Binding, stride: b.Stride()}
		}
	}
	return nil
}

func (d *DrawInstanceGroup) instanceDescriptorLayoutChanged(material *Material, state *DrawInstanceViewState) bool {
	return state.generatedSets &&
		material != nil &&
		material.Shader != nil &&
		state.descriptorLayout.Handle != material.Shader.RenderId.descriptorSetLayout.Handle
}

func (d *DrawInstanceGroup) bindInstanceDriverData(state *DrawInstanceViewState) {
}
