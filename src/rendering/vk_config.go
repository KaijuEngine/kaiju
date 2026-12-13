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

// MaskedShadingEnabled opts into building the single-sun masked PBR variant
// at startup. Each view still has to meet its lighting requirements.
func MaskedShadingEnabled() bool { return os.Getenv("KAIJU_MASKED_SHADING") == "1" }

// VegetationOrderingEnabled lets scenes opt static foliage fields into
// front-to-back ordering at registration, independently of the shader.
func VegetationOrderingEnabled() bool { return os.Getenv("KAIJU_VEGETATION_ORDER") == "1" }

// MaskedPrepassMode is a startup option. Both enabled modes build the same
// pipelines. The scene chooses which static instance groups to mark for replay.
func MaskedPrepassMode() string {
	switch mode := os.Getenv("KAIJU_MASKED_PREPASS"); mode {
	case "selective", "all":
		return mode
	default:
		return "off"
	}
}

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
			Stride:    uint32(unsafe.Sizeof(*(*Vertex)(nil))),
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

func vertexGetAttributeDescription(shader *Shader) []vk.VertexInputAttributeDescription {
	var desc [8]vk.VertexInputAttributeDescription
	desc[0].Binding = 0
	desc[0].Location = 0
	desc[0].Format = vulkan_const.FormatR32g32b32Sfloat
	desc[0].Offset = uint32(unsafe.Offsetof((*Vertex)(nil).Position))
	desc[1].Binding = 0
	desc[1].Location = 1
	desc[1].Format = vulkan_const.FormatR32g32b32Sfloat
	desc[1].Offset = uint32(unsafe.Offsetof((*Vertex)(nil).Normal))
	desc[2].Binding = 0
	desc[2].Location = 2
	desc[2].Format = vulkan_const.FormatR32g32b32a32Sfloat
	desc[2].Offset = uint32(unsafe.Offsetof((*Vertex)(nil).Tangent))
	desc[3].Binding = 0
	desc[3].Location = 3
	desc[3].Format = vulkan_const.FormatR32g32Sfloat
	desc[3].Offset = uint32(unsafe.Offsetof((*Vertex)(nil).UV0))
	desc[4].Binding = 0
	desc[4].Location = 4
	desc[4].Format = vulkan_const.FormatR32g32b32a32Sfloat
	desc[4].Offset = uint32(unsafe.Offsetof((*Vertex)(nil).Color))
	desc[5].Binding = 0
	desc[5].Location = 5
	desc[5].Format = vulkan_const.FormatR32g32b32a32Sint
	desc[5].Offset = uint32(unsafe.Offsetof((*Vertex)(nil).JointIds))
	desc[6].Binding = 0
	desc[6].Location = 6
	desc[6].Format = vulkan_const.FormatR32g32b32a32Sfloat
	desc[6].Offset = uint32(unsafe.Offsetof((*Vertex)(nil).JointWeights))
	desc[7].Binding = 0
	desc[7].Location = 7
	desc[7].Format = vulkan_const.FormatR32g32b32Sfloat
	desc[7].Offset = uint32(unsafe.Offsetof((*Vertex)(nil).MorphTarget))
	uniformDescriptions := shader.DriverData.AttributeDescriptions
	descriptions := make([]vk.VertexInputAttributeDescription, 0, len(uniformDescriptions)+len(desc))
	descriptions = append(descriptions, desc[:]...)
	descriptions = append(descriptions, uniformDescriptions...)
	return descriptions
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
