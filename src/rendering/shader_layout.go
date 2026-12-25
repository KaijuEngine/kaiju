/******************************************************************************/
/* shader_layout.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"unsafe"

	"kaijuengine.com/rendering/spirv"
	"kaijuengine.com/rendering/vulkan_const"
)

const (
	mat4Size       = 16 * floatSize
	mat3Size       = 9 * floatSize
	QuaternionSize = vec4Size
	vec2Size       = 2 * floatSize
	vec3Size       = 3 * floatSize
	vec4Size       = 4 * floatSize
	int32Size      = int(unsafe.Sizeof(int32(0)))
	floatSize      = int(unsafe.Sizeof(float32(0)))
	uint32Size     = int(unsafe.Sizeof(uint32(0)))
)

var (
	arrStringReg = regexp.MustCompile(`\[(\d+)\]`)
)

type ShaderLayoutStructField struct {
	Type string // float, vec3, mat4, etc.
	Name string
}

type ShaderLayout struct {
	Location        int    // -1 if not set
	Binding         int    // -1 if not set
	Count           int    // 1 if not set
	Set             int    // -1 if not set
	InputAttachment int    // -1 if not set
	Type            string // float, vec3, mat4, etc.
	Name            string
	Source          string                    // in, out, uniform, buffer
	Fields          []ShaderLayoutStructField `json:",omitempty"` // legacy assets only
	Kind            spirv.DescriptorKind      `json:",omitempty"`
	Block           *spirv.Block              `json:",omitempty"`
	Image           *spirv.Image              `json:",omitempty"`
	Dimensions      []uint32                  `json:",omitempty"`
	Locations       uint32                    `json:",omitempty"`
	Component       uint32                    `json:",omitempty"`
	Index           uint32                    `json:",omitempty"`
	Patch           bool                      `json:",omitempty"`
	Flat            bool                      `json:",omitempty"`
	NonWritable     bool                      `json:",omitempty"`
	NonReadable     bool                      `json:",omitempty"`
}

type ShaderLayoutGroup struct {
	Type         string
	WorkGroups   [3]uint32
	Layouts      []ShaderLayout
	SHA256       string       `json:",omitempty"`
	PushConstant *spirv.Block `json:",omitempty"`
}

type shaderFieldType struct {
	size   uint32
	format vulkan_const.Format
	repeat int
}

func fieldSize(fieldType, fieldName string) int {
	size := 0
	switch fieldType {
	case "mat4":
		size = mat4Size
	case "vec4":
		size = vec4Size
	case "ivec4":
		size = vec4Size
	case "vec3":
		size = vec4Size // Using vec4Size for alignment
	case "vec2":
		size = vec2Size
	case "float":
		size = floatSize
	case "int":
		size = int32Size
	case "uint":
		size = uint32Size
	default:
		slog.Error("shader layout field of type not found", "type", fieldType)
		size = vec4Size
	}
	multiplier := 1
	if strings.Contains(fieldName, "[") {
		matches := arrStringReg.FindAllStringSubmatch(fieldName, -1)
		for i := range matches {
			v, _ := strconv.Atoi(matches[i][1])
			multiplier *= v
		}
	}
	return size * multiplier
}

func (l *ShaderLayout) FullName() string {
	if l.Name != "" {
		return l.Name
	}
	return l.Type
}

// Binding 4 is a runtime uvec4 stream. Each visible instance has a header
// followed, after the header table, by its column-major matrix data.
func isJointBlock(b *spirv.Block) bool {
	if b == nil || b.RuntimeOffset != 0 || b.RuntimeStride != jointHeaderSize ||
		b.Type == nil || b.Type.Kind != spirv.Struct || len(b.Type.Members) != 1 {
		return false
	}
	m := b.Type.Members[0]
	outer := m.Type
	if m.Offset == nil || *m.Offset != 0 || m.RowMajor || m.MatrixStride != 0 ||
		outer == nil || outer.Kind != spirv.Array || !outer.Length.Runtime || uint64(outer.ArrayStride) != b.RuntimeStride {
		return false
	}
	word := outer.Element
	return word != nil && word.Kind == spirv.Vector && word.Length.Value == 4 &&
		word.Element != nil && word.Element.Kind == spirv.Uint && word.Element.Width == 32
}

const (
	skyProbeBinding       = 8
	postDataBinding       = 9
	surfaceGIBinding      = 12
	surfaceGIAtlasBinding = 13
	materialTexelsBinding = 14
)

func (l *ShaderLayout) isSurfaceGI() bool {
	return l.isViewBuffer(surfaceGIBinding, "surfaceGI")
}

// The view owns this sampler. Match the reflected type even when a compiler
// strips names. A shadow sampler or an integer sampler also reflects as 2D.
func (l *ShaderLayout) isSurfaceGIAtlas() bool {
	return l.Binding == surfaceGIAtlasBinding && l.Count == 1 && len(l.Dimensions) == 0 && l.isFloatSampler2D()
}

func (l *ShaderLayout) isFloatSampler2D() bool {
	im := l.Image
	return l.Set == 0 && l.Source == "uniform" && l.Kind == spirv.CombinedImageSampler &&
		l.Type == "sampler2D" && !l.NonReadable && im != nil && im.Dim == "2D" &&
		!im.Arrayed && !im.Multisampled && im.Depth == 0 && im.Sampled == 1 &&
		im.Scalar != nil && im.Scalar.Kind == spirv.Float && im.Scalar.Width == 32
}

// The renderer owns the texel mirror. Only a reflected readonly uint[] can
// opt in. There is no legacy, name-only spelling of this binding.
func (l *ShaderLayout) isMaterialTexels() bool {
	return l.Set == 0 && l.Kind == spirv.StorageBuffer && l.Type == "StorageBuffer" &&
		!l.NonReadable && len(l.Dimensions) == 0 && l.Image == nil &&
		l.isViewBuffer(materialTexelsBinding, "") && !l.Block.Unresolved &&
		l.Block.Type.Kind == spirv.Struct && !l.Block.Type.Members[0].NonReadable
}

func (l *ShaderLayout) isSkyField() bool {
	return l.isViewBuffer(skyProbeBinding, "skyProbes")
}

func (l *ShaderLayout) isPostField() bool {
	return l.isViewBuffer(postDataBinding, "postData")
}

// Optimized modules can strip both block and variable names. Identify
// view-owned data by binding and the reflected readonly uint[] layout.
func (l *ShaderLayout) isViewBuffer(binding int, legacyName string) bool {
	if l.Binding != binding || l.Set > 0 || l.Source != "buffer" {
		return false
	}
	if l.Kind == "" {
		return l.Name == legacyName
	}
	b := l.Block
	if l.Kind != spirv.StorageBuffer || !l.NonWritable || l.Count != 1 || b == nil ||
		b.RuntimeOffset != 0 || b.RuntimeStride != 4 || b.Type == nil || len(b.Type.Members) != 1 {
		return false
	}
	m := b.Type.Members[0]
	a := m.Type
	return m.Offset != nil && *m.Offset == 0 && a != nil && a.Kind == spirv.Array && a.Length.Runtime &&
		a.ArrayStride == 4 && a.Element != nil && a.Element.Kind == spirv.Uint && a.Element.Width == 32
}

func (l *ShaderLayout) IsBuffer() bool {
	if l.Kind != "" {
		return l.Kind == spirv.StorageBuffer && l.Set == 0 && l.Binding == jointBinding && isJointBlock(l.Block)
	}
	// Preserve legacy serialized field lists.
	if l.isSkyField() || l.isPostField() || l.isSurfaceGI() {
		return false
	}
	if l.Type == "StorageBuffer" || l.Source == "buffer" {
		return true
	}
	if l.Location < 0 || l.Type == "UniformBufferObject" {
		return false
	}
	return len(l.Fields) > 0
}

func (l *ShaderLayout) Stride() int {
	if l.Block != nil {
		if l.Block.RuntimeStride != 0 {
			return int(l.Block.RuntimeStride)
		}
		return int(l.Block.End)
	}
	stride := 0
	for i := range l.Fields {
		stride += fieldSize(l.Fields[i].Type, l.Fields[i].Name)
	}
	return stride
}

func (l *ShaderLayout) Capacity() int {
	if l.Block != nil {
		// A runtime array has no declared element limit. The draw owns its capacity.
		if l.Block.RuntimeStride != 0 {
			return 0
		}
		return 1
	}
	return l.Stride()
}

func (l *ShaderLayout) DescriptorType() vulkan_const.DescriptorType {
	switch l.Kind {
	case spirv.UniformBuffer:
		return vulkan_const.DescriptorTypeUniformBuffer
	case spirv.StorageBuffer:
		return vulkan_const.DescriptorTypeStorageBuffer
	case spirv.CombinedImageSampler:
		return vulkan_const.DescriptorTypeCombinedImageSampler
	case spirv.InputAttachment:
		return vulkan_const.DescriptorTypeInputAttachment
	case spirv.Sampler:
		return vulkan_const.DescriptorTypeSampler
	case spirv.SampledTexture:
		return vulkan_const.DescriptorTypeSampledImage
	case spirv.StorageImage:
		return vulkan_const.DescriptorTypeStorageImage
	case spirv.UniformTexelBuffer:
		return vulkan_const.DescriptorTypeUniformTexelBuffer
	case spirv.StorageTexelBuffer:
		return vulkan_const.DescriptorTypeStorageTexelBuffer
	}
	if l.Type == "StorageBuffer" || l.Source == "buffer" {
		return vulkan_const.DescriptorTypeStorageBuffer
	}
	switch l.Type {
	case "subpassInput":
		return vulkan_const.DescriptorTypeInputAttachment
	case "sampler2D", "samplerCube":
		return vulkan_const.DescriptorTypeCombinedImageSampler
	default:
		if l.Source == "uniform" {
			return vulkan_const.DescriptorTypeUniformBuffer
		}
		slog.Error("unknown descriptor type", slog.String("DescriptorType", l.Type))
		return vulkan_const.DescriptorTypeUniformBuffer
	}
}

func (g *ShaderLayoutGroup) DescriptorFlag() vulkan_const.ShaderStageFlagBits {
	flags := vulkan_const.ShaderStageFlagBits(0)
	switch g.Type {
	case "Vertex":
		flags |= vulkan_const.ShaderStageVertexBit
	case "TessellationControl":
		flags |= vulkan_const.ShaderStageTessellationControlBit
	case "TessellationEvaluation":
		flags |= vulkan_const.ShaderStageTessellationEvaluationBit
	case "Geometry":
		flags |= vulkan_const.ShaderStageGeometryBit
	case "Fragment":
		flags |= vulkan_const.ShaderStageFragmentBit
	case "Compute":
		flags |= vulkan_const.ShaderStageComputeBit
	case "AllGraphics":
		flags |= vulkan_const.ShaderStageAllGraphics
	case "All":
		flags |= vulkan_const.ShaderStageAll
	case "Raygen":
		flags |= vulkan_const.ShaderStageRaygenBitNvx
	case "AnyHit":
		flags |= vulkan_const.ShaderStageAnyHitBitNvx
	case "ClosestHit":
		flags |= vulkan_const.ShaderStageClosestHitBitNvx
	case "Miss":
		flags |= vulkan_const.ShaderStageMissBitNvx
	case "Intersection":
		flags |= vulkan_const.ShaderStageIntersectionBitNvx
	case "Callable":
		flags |= vulkan_const.ShaderStageCallableBitNvx
	case "Task":
		flags |= vulkan_const.ShaderStageTaskBitNv
	case "Mesh":
		flags |= vulkan_const.ShaderStageMeshBitNv
	default:
		slog.Error("unknown shader stage flag", slog.String("flag", g.Type))
	}
	return flags
}
