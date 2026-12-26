package rendering

import (
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/spirv"
)

// These kernels bypass .shader assets. Keep the host-side dispatch and binding
// contracts together so tests can check the exact layouts used by the driver
// against the embedded binaries without reflecting them at startup.
func newBuiltinComputeShader(path string) *Shader {
	const depthPush = uint32(unsafe.Sizeof(staticDepthPush{}))
	var name string
	var local [3]uint32
	var push uint32
	var images, imageBinding int
	var buffers []int
	switch path {
	case patchShader:
		name, local, push = "Surface patches", [3]uint32{64, 1, 1}, 32
		buffers = []int{0}
	case "firsthit.comp.spv", "firsthit_sites.comp.spv", "firsthit_resolve.comp.spv", "firsthit_assign.comp.spv", "firsthit_publish.comp.spv", "firsthit_packet.comp.spv", "firsthit_filter.comp.spv", "firsthit_secondary.comp.spv":
		name, buffers = path, []int{0}
		switch path {
		case "firsthit.comp.spv", "firsthit_packet.comp.spv", "firsthit_secondary.comp.spv":
			local = [3]uint32{64, 1, 1}
		case "firsthit_sites.comp.spv":
			local = [3]uint32{128, 1, 1}
		default:
			local = [3]uint32{8, 8, 1}
		}
	case "transfer_device.comp.spv", "packet_transfer.comp.spv", "compressed_transfer.comp.spv", "interval_transfer.comp.spv", "fresh.comp.spv", "runtime_hit.comp.spv", "balance.comp.spv", "cubature.comp.spv", "pool.comp.spv", "flexible.comp.spv":
		name, local, push = "Surface transfer", [3]uint32{64, 1, 1}, 64
		buffers = []int{0}
	case chartPublishShader:
		name, local, push = "Surface chart publication", [3]uint32{64, 1, 1}, 4
		buffers = []int{0}
	case raySkinShader:
		name, local, push = "Ray-query skinning", [3]uint32{64, 1, 1}, uint32(unsafe.Sizeof(raySkinPush{}))
	case "atmosphere.comp.spv":
		name, local, push = "Volumetric sunlight", [3]uint32{8, 8, 1}, shaftPushBytes
		images, imageBinding, buffers = 4, 1, []int{2, 3}
	case "camera.comp.spv":
		name, local, push = "Camera passes", [3]uint32{8, 8, 1}, uint32(cameraPushLayout.size)
		images, imageBinding, buffers = 4, 1, []int{2, 3}
	case "post.comp.spv":
		name, local, push = "Meter and bloom", [3]uint32{8, 8, 1}, 16
		images, buffers = 1, []int{1, 2}
	case "depth_pyramid.comp.spv":
		name, local, push = "Depth pyramid", [3]uint32{8, 8, 1}, 16
		images, buffers = 1, []int{1}
	case "temporal.comp.spv":
		name, local, push = "Temporal AA", [3]uint32{8, 8, 1}, temporalPushBytes
		images, buffers = 5, []int{1, 2}
	case "virtual_geometry.comp.spv":
		name, local, push = "Virtualized Geometry", [3]uint32{64, 1, 1}, 4
		buffers = []int{0, 1, 2}
	case "sky_visibility.comp.spv":
		name, local = "Sky visibility", [3]uint32{64, 1, 1}
		buffers = []int{0}
	case "scene_casters.comp.spv", "scene_casters_ballot.comp.spv":
		name, local = "Cascade visibility", [3]uint32{32, 1, 1}
		buffers = []int{0, 1, 2, 3}
	case "scene_cells.comp.spv", "scene_cells_hiz.comp.spv":
		name, local = "Static instance visibility", [3]uint32{64, 1, 1}
		buffers = []int{0}
		if path == "scene_cells_hiz.comp.spv" {
			push, buffers = depthPush, []int{0, 2}
		}
	case "scene_cells_paged.comp.spv", "scene_cells_ids.comp.spv",
		"scene_cells_paged_hiz.comp.spv", "scene_cells_ids_hiz.comp.spv":
		name, local = "Paged static visibility", [3]uint32{64, 1, 1}
		if path == "scene_cells_ids.comp.spv" || path == "scene_cells_ids_hiz.comp.spv" {
			local[0] = 32
		}
		buffers = []int{0, 1, 3}
		if path == "scene_cells_paged_hiz.comp.spv" || path == "scene_cells_ids_hiz.comp.spv" {
			push, buffers = depthPush, []int{0, 1, 2, 3}
		}
	default:
		index := slices.Index(vfxModules[:], path)
		if index < 0 {
			panic("unknown built-in compute shader: " + path)
		}
		k := vfxKernel(index)
		name, local = path, [3]uint32{vfxWorkgroupSize, 1, 1}
		// All simulation jobs use the same descriptor writer, including
		// the scheduler which reuses the receiving job's descriptor set.
		buffers = []int{0, 1, 2}
		if k.pushed() {
			push = 4
		}
		if k == vfxDepth {
			images, imageBinding = 1, 3
		}
	}
	group := ShaderLayoutGroup{Type: "Compute", WorkGroups: local}
	if path == "atmosphere.comp.spv" || path == "camera.comp.spv" {
		group.Layouts = append(group.Layouts, ShaderLayout{
			Binding: 0, Count: 1, Type: "UniformBufferObject", Kind: spirv.UniformBuffer, Source: "uniform", Location: -1, InputAttachment: -1,
		})
	}
	if images != 0 {
		group.Layouts = append(group.Layouts, ShaderLayout{
			Binding: imageBinding, Count: images, Type: "sampler2D", Kind: spirv.CombinedImageSampler, Source: "uniform", Location: -1, InputAttachment: -1,
		})
	}
	for _, binding := range buffers {
		group.Layouts = append(group.Layouts, ShaderLayout{
			Binding: binding, Count: 1, Type: "StorageBuffer", Kind: spirv.StorageBuffer, Source: "buffer", Location: -1, InputAttachment: -1,
		})
	}
	shader := NewShader(ShaderDataCompiled{Name: name, Compute: path, LayoutGroups: []ShaderLayoutGroup{group}})
	if push != 0 {
		shader.pipelineInfo = &ShaderPipelineDataCompiled{PushConstant: ShaderPipelinePushConstantCompiled{
			Size: push, StageFlags: gpu_enums.ShaderStageComputeBit,
		}}
	}
	return shader
}
