package rendering

import (
	"errors"
	"fmt"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const rayPipelineStages vk.ShaderStageFlags = vc.ShaderStageRaygenBitKHR | vc.ShaderStageMissBitKHR | vc.ShaderStageClosestHitBitKHR | vc.ShaderStageAnyHitBitKHR

// One shader group per table region. Region bases and record strides have
// independent alignment requirements and the allocation may start unaligned.
type rayBindingLayout struct {
	handle, stride, alignment, spacing uint64
}

func rayBindingLayoutFor(props *rayPipelineLimits) (rayBindingLayout, bool) {
	handle := uint64(props.ShaderGroupHandleSize)
	align, base := uint64(props.ShaderGroupHandleAlignment), uint64(props.ShaderGroupBaseAlignment)
	if handle == 0 || align == 0 || (align&(align-1)) != 0 || base == 0 || (base&(base-1)) != 0 {
		return rayBindingLayout{}, false
	}
	stride := (handle + align - 1) &^ (align - 1)
	if stride > uint64(props.MaxShaderGroupStride) {
		return rayBindingLayout{}, false
	}
	return rayBindingLayout{handle, stride, base, (stride + base - 1) &^ (base - 1)}, true
}

func (l rayBindingLayout) bytes() uint64 { return l.alignment - 1 + 2*l.spacing + l.stride }

type rayRegions struct {
	gen, miss, hit, callable vk.StridedDeviceAddressRegionKHR
}

func (l rayBindingLayout) write(addr uint64, dst, handles []byte) (rayRegions, error) {
	var r rayRegions
	if addr == 0 || uint64(len(handles)) != 3*l.handle || l.stride == 0 || l.bytes() > uint64(len(dst)) || addr > ^uint64(0)-l.bytes() {
		return r, errors.New("invalid ray shader binding table")
	}
	base := (-addr) & (l.alignment - 1)
	for i, region := range [...]*vk.StridedDeviceAddressRegionKHR{&r.gen, &r.miss, &r.hit} {
		start := base + uint64(i)*l.spacing
		copy(dst[start:start+l.handle], handles[uint64(i)*l.handle:])
		region.DeviceAddress = addr + start
		region.Stride = vk.DeviceSize(l.stride)
		region.Size = region.Stride
	}
	return r, nil
}

type rayPipeline struct {
	handle                     vk.Pipeline
	sbt                        rayBuffer
	regions                    rayRegions
	maxX, maxY, maxInvocations uint64
}

func (p *rayPipeline) supports(w, h uint32) bool {
	return p.handle != nil && w > 0 && h > 0 && uint64(w) <= p.maxX && uint64(h) <= p.maxY && uint64(w)*uint64(h) <= p.maxInvocations
}

// The caller owns the layout and drains the device before retirement.
func (p *rayPipeline) destroy(g *GPUDevice) {
	dev := vk.Device(g.LogicalDevice.Handle)
	p.sbt.free(dev)
	if p.handle != nil {
		vk.DestroyPipeline(dev, p.handle, nil)
		g.LogicalDevice.dbg.remove(unsafe.Pointer(p.handle))
	}
	*p = rayPipeline{}
}

var rayPipelineModules = [...]struct {
	name  string
	stage vc.ShaderStageFlagBits
}{
	{"ray_indirect.rgen.spv", vc.ShaderStageRaygenBitKHR},
	{"ray_indirect.rmiss.spv", vc.ShaderStageMissBitKHR},
	{"ray_indirect.rchit.spv", vc.ShaderStageClosestHitBitKHR},
	{"ray_indirect.rahit.spv", vc.ShaderStageAnyHitBitKHR},
}

func rayShaderGroups() [3]vk.RayTracingShaderGroupCreateInfoKHR {
	var groups [3]vk.RayTracingShaderGroupCreateInfoKHR
	for i := range groups {
		groups[i] = vk.RayTracingShaderGroupCreateInfoKHR{
			SType:         vc.StructureTypeRayTracingShaderGroupCreateInfoKHR,
			Type:          vc.RayTracingShaderGroupTypeGeneralKHR,
			GeneralShader: uint32(i), ClosestHitShader: vc.ShaderUnusedKHR, AnyHitShader: vc.ShaderUnusedKHR, IntersectionShader: vc.ShaderUnusedKHR,
		}
	}
	groups[2].Type = vc.RayTracingShaderGroupTypeTrianglesHitGroupKHR
	groups[2].GeneralShader = vc.ShaderUnusedKHR
	groups[2].ClosestHitShader = 2
	groups[2].AnyHitShader = 3
	return groups
}

func (p *rayPipeline) init(g *GPUDevice, layout vk.PipelineLayout) (err error) {
	props := g.LogicalDevice.rayPipelineLimits
	if props == nil || layout == nil || g.Painter.caches == nil {
		return errors.New("ray pipeline unavailable")
	}
	binding, ok := rayBindingLayoutFor(props)
	if !ok {
		return errors.New("unsupported ray shader table alignment")
	}
	dev := vk.Device(g.LogicalDevice.Handle)
	var stages [len(rayPipelineModules)]vk.PipelineShaderStageCreateInfo
	defer func() {
		for _, s := range stages {
			if s.Module != nil {
				vk.DestroyShaderModule(dev, s.Module, nil)
				g.LogicalDevice.dbg.remove(unsafe.Pointer(s.Module))
			}
		}
		if err != nil {
			p.destroy(g)
		}
	}()
	main := [...]byte{'m', 'a', 'i', 'n', 0}
	for i, m := range rayPipelineModules {
		shader := ShaderDataCompiled{Name: m.name}
		code, err := shader.readStage(g.Painter.caches.AssetDatabase(), "Ray tracing", m.name)
		if err != nil {
			return err
		}
		module, ok := g.createSpvModule(code)
		if !ok {
			return fmt.Errorf("creating ray shader %s", m.name)
		}
		stages[i] = vk.PipelineShaderStageCreateInfo{
			SType: vc.StructureTypePipelineShaderStageCreateInfo, Stage: m.stage, Module: module,
			PName: (*vk.Char)(unsafe.Pointer(&main[0])),
		}
	}
	groups := rayShaderGroups()
	info := vk.RayTracingPipelineCreateInfoKHR{
		SType: vc.StructureTypeRayTracingPipelineCreateInfoKHR, StageCount: uint32(len(stages)), PStages: &stages[0],
		GroupCount: uint32(len(groups)), PGroups: &groups[0], MaxPipelineRayRecursionDepth: 1,
		Layout: layout, BasePipelineIndex: -1,
	}
	var handle vk.Pipeline
	if res := vk.CreateRayTracingPipelinesKHR(dev, nil, 1, &info, nil, &handle); res != vc.Success {
		if handle != nil {
			vk.DestroyPipeline(dev, handle, nil)
		}
		return fmt.Errorf("creating ray tracing pipeline: %d", res)
	}
	p.handle = handle
	g.LogicalDevice.dbg.track(unsafe.Pointer(handle))
	handles := make([]byte, binding.handle*uint64(len(groups)))
	if res := vk.GetRayTracingShaderGroupHandlesKHR(dev, handle, 0, uint32(len(groups)), uintptr(len(handles)), unsafe.Pointer(&handles[0])); res != vc.Success {
		return fmt.Errorf("reading ray tracing shader handles: %d", res)
	}
	if err = p.sbt.ensure(g, vk.DeviceSize(binding.bytes()), vc.BufferUsageShaderBindingTableBitKHR, true); err != nil {
		return err
	}
	p.regions, err = binding.write(p.sbt.address, unsafe.Slice((*byte)(p.sbt.mapped), int(p.sbt.size)), handles)
	if err != nil {
		return err
	}
	l := &g.PhysicalDevice.Properties.Limits
	p.maxX = uint64(l.MaxComputeWorkGroupCount[0]) * uint64(l.MaxComputeWorkGroupSize[0])
	p.maxY = uint64(l.MaxComputeWorkGroupCount[1]) * uint64(l.MaxComputeWorkGroupSize[1])
	p.maxInvocations = uint64(props.MaxRayDispatchInvocationCount)
	return nil
}

func (p *rayPipeline) trace(cmd vk.CommandBuffer, w, h uint32) {
	r := &p.regions
	vk.CmdTraceRaysKHR(cmd, &r.gen, &r.miss, &r.hit, &r.callable, w, h, 1)
}
