/******************************************************************************/
/* vk_config.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"os"
	"unsafe"

	"kaijuengine.com/build"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// Allow explicit driver-cost comparisons with the same debug binary.
var useValidationLayers = build.Debug && os.Getenv("KAIJU_VULKAN_VALIDATION") != "0"

const (
	BytesInPixel         = 4
	MaxCommandPools      = 5
	MaxSecondaryCommands = 25
	maxFramesInFlight    = 10
	oitSuffix            = ".oit.spv"
)

func validationLayers() []string {
	if useValidationLayers {
		return []string{"VK_LAYER_KHRONOS_validation\x00"}
	} else {
		return []string{}
	}
}

func requiredDeviceExtensions() []string {
	return append([]string{vulkan_const.KhrSwapchainExtensionName + "\x00"}, vkDeviceExtensions()...)
}

func vertexGetBindingDescription(shader *Shader) []vk.VertexInputBindingDescription {
	desc := []vk.VertexInputBindingDescription{
		{
			Binding:   0,
			Stride:    uint32(unsafe.Sizeof(gpuVertex{})),
			InputRate: vulkan_const.VertexInputRateVertex,
		},
	}
	if shader.DriverData.Stride > 0 {
		desc = append(desc, vk.VertexInputBindingDescription{
			Binding:   1,
			Stride:    shader.DriverData.Stride,
			InputRate: vulkan_const.VertexInputRateInstance,
		})
	}
	return desc
}

var meshInputTypes = [baseVertexAttributeCount]string{"vec3", "vec3", "vec4", "vec2", "vec4", "ivec4", "vec4", "vec3"}

func vertexGetAttributeDescription(shader *Shader) []vk.VertexInputAttributeDescription {
	// Preserve the eight mesh slots even for optimized shaders. Static,
	// paged and packed shadow paths rewrite them by location.
	offsets := [baseVertexAttributeCount]uintptr{
		unsafe.Offsetof(gpuVertex{}.Position), unsafe.Offsetof(gpuVertex{}.Normal),
		unsafe.Offsetof(gpuVertex{}.Tangent), unsafe.Offsetof(gpuVertex{}.UV0),
		unsafe.Offsetof(gpuVertex{}.Color), unsafe.Offsetof(gpuVertex{}.JointIds),
		unsafe.Offsetof(gpuVertex{}.JointWeights), unsafe.Offsetof(gpuVertex{}.MorphTarget),
	}
	instance := shader.DriverData.AttributeDescriptions
	attrs := make([]vk.VertexInputAttributeDescription, baseVertexAttributeCount, baseVertexAttributeCount+len(instance))
	for i, typ := range meshInputTypes {
		attrs[i] = vk.VertexInputAttributeDescription{Binding: 0, Location: uint32(i), Format: defTypes[typ].format, Offset: uint32(offsets[i])}
	}
	return append(attrs, instance...)
}

func (s *ShaderDataCompiled) staticPBR() bool {
	return s.Vertex == "pbr.vert.spv" &&
		(s.Fragment == "pbr.frag.spv" || s.Fragment == "pbr_opaque.frag.spv" || s.Fragment == "pbr_masked.frag.spv")
}

// staticPBRBindings rewrites the temporary vertex input descriptions after
// the ordinary pipeline has been created. All placements share the material
// and light IDs. Only the model matrix advances with the instance index.
func staticPBRBindings(shader *Shader, bindings []vk.VertexInputBindingDescription, attributes []vk.VertexInputAttributeDescription) []vk.VertexInputBindingDescription {
	if !shader.data.staticPBR() ||
		len(bindings) != 2 || len(attributes) != baseVertexAttributeCount+11 {
		return nil
	}
	instance := attributes[baseVertexAttributeCount:]
	// mat4, color, material factors, flags, four light IDs
	offsets := [...]uint32{0, 16, 32, 48, 64, 80, 96, 100, 104, 108, 112}
	for i, a := range instance {
		format := vulkan_const.FormatR32g32b32a32Sfloat
		if i == 6 {
			format = vulkan_const.FormatR32Uint
		} else if i > 6 {
			format = vulkan_const.FormatR32Sint
		}
		if a.Binding != 1 || a.Location != uint32(baseVertexAttributeCount+i) || a.Offset != offsets[i] || a.Format != format {
			return nil
		}
	}
	bindings[1].Stride = 64
	for i := 4; i < len(instance); i++ {
		instance[i].Binding = 2
		instance[i].Offset -= 64
	}
	return append(bindings, vk.VertexInputBindingDescription{Binding: 2, Stride: 0, InputRate: vulkan_const.VertexInputRateInstance})
}
