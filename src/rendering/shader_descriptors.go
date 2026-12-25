package rendering

import (
	"cmp"
	"fmt"
	"slices"

	"kaijuengine.com/rendering/spirv"
	"kaijuengine.com/rendering/vulkan_const"
)

type descriptorSlot struct{ set, binding uint32 }

// Combined samplers consume both sampler and sampled-image limits. A shared
// binding counts once for the whole layout and once in each visible stage.
func (s DescriptorSetLayoutStructure) validateSamplerLimits(l *GPUPhysicalDeviceLimits) error {
	totalLimit := min(l.MaxDescriptorSetSamplers, l.MaxDescriptorSetSampledImages)
	stageLimit := min(l.MaxPerStageDescriptorSamplers, l.MaxPerStageDescriptorSampledImages)
	var total uint64
	var perStage [len(shaderStages)]uint64
	for _, b := range s.Types {
		if b.Type != vulkan_const.DescriptorTypeCombinedImageSampler {
			continue
		}
		total += uint64(b.Count)
		if total > uint64(totalLimit) {
			return fmt.Errorf("binding %d requires %d combined samplers across the layout, device limit %d", b.Binding, total, totalLimit)
		}
		for i, stage := range shaderStages {
			group := ShaderLayoutGroup{Type: stage.name}
			if b.Flags&group.DescriptorFlag() == 0 {
				continue
			}
			perStage[i] += uint64(b.Count)
			if perStage[i] > uint64(stageLimit) {
				return fmt.Errorf("binding %d requires %d combined samplers in %s, device limit %d", b.Binding, perStage[i], stage.name, stageLimit)
			}
		}
	}
	return nil
}

// Validate before unioning visibility. Set -1 is the legacy spelling for
// an implicit set zero. Paged draws create their own second descriptor set.
func mergeDescriptorLayouts(groups []ShaderLayoutGroup) (DescriptorSetLayoutStructure, error) {
	var result DescriptorSetLayoutStructure
	type declaration struct {
		stage  string
		layout *ShaderLayout
		index  int
	}
	seen := make(map[descriptorSlot]declaration)
	var atlas, vertexGI, fragmentGI bool
	var fragment *ShaderLayoutGroup
	for i := range groups {
		g := &groups[i]
		// Compile reads renderer-owned resources from SelectLayout's first
		// matching stage. Never combine a partial pair across groups.
		if g.Type == "Fragment" && fragment == nil {
			fragment = g
		}
		for j := range g.Layouts {
			l := &g.Layouts[j]
			if l.Binding < 0 {
				continue
			}
			// Check each pair before stage visibility is merged. Legacy
			// layouts skip draw validation but still pass through here.
			if l.Binding == materialTexelsBinding {
				if g != fragment || !l.isMaterialTexels() {
					return DescriptorSetLayoutStructure{}, fmt.Errorf("%s: binding %d requires one readonly fragment uint[] storage buffer in set 0", g.Type, materialTexelsBinding)
				}
				if !slices.ContainsFunc(g.Layouts, func(m ShaderLayout) bool {
					return m.Binding == 1 && m.Count == 4 && len(m.Dimensions) == 1 && m.Dimensions[0] == 4 && m.isFloatSampler2D()
				}) {
					return DescriptorSetLayoutStructure{}, fmt.Errorf("material texels require fragment sampler2D[4] at set 0 binding 1")
				}
			}
			if l.Binding == surfaceGIAtlasBinding {
				if g.Type != "Fragment" || !l.isSurfaceGIAtlas() {
					return DescriptorSetLayoutStructure{}, fmt.Errorf("%s: binding %d requires one fragment sampler2D in set 0", g.Type, surfaceGIAtlasBinding)
				}
				atlas = true
			}
			if l.Binding == surfaceGIBinding && l.Set == 0 && l.Kind == spirv.StorageBuffer &&
				!l.NonReadable && len(l.Dimensions) == 0 && l.isSurfaceGI() {
				vertexGI = vertexGI || g.Type == "Vertex"
				fragmentGI = fragmentGI || g.Type == "Fragment"
			}
			key := descriptorSlot{uint32(max(0, l.Set)), uint32(l.Binding)}
			count := uint32(max(1, l.Count))
			kind := l.DescriptorType()
			if prev, ok := seen[key]; ok {
				a := &result.Types[prev.index]
				if prev.stage == g.Type || a.Flags&g.DescriptorFlag() != 0 ||
					a.Type != kind || a.Count != count || !compatibleResources(prev.layout, l) {
					return DescriptorSetLayoutStructure{}, fmt.Errorf("set %d binding %d conflicts between %s (%s x%d) and %s (%s x%d)", key.set, key.binding, prev.stage, prev.layout.Type, a.Count, g.Type, l.Type, count)
				}
				a.Flags |= g.DescriptorFlag()
				// Prefix compatibility is not transitive. Compare subsequent
				// stages against the longest global declaration seen so far.
				if l.Kind == spirv.UniformBuffer && l.Block != nil && l.Block.Type != nil &&
					prev.layout.Block != nil && prev.layout.Block.Type != nil &&
					len(l.Block.Type.Members) > len(prev.layout.Block.Type.Members) {
					seen[key] = declaration{g.Type, l, prev.index}
				}
				continue
			}
			seen[key] = declaration{g.Type, l, len(result.Types)}
			result.Types = append(result.Types, DescriptorSetLayoutStructureType{Set: key.set, Binding: key.binding, Count: count, Type: kind, Flags: g.DescriptorFlag()})
		}
	}
	if atlas && !(vertexGI && fragmentGI) {
		return DescriptorSetLayoutStructure{}, fmt.Errorf("surface atlas requires the view buffer at binding %d in both vertex and fragment stages", surfaceGIBinding)
	}
	slices.SortFunc(result.Types, func(a, b DescriptorSetLayoutStructureType) int {
		return cmp.Or(cmp.Compare(a.Set, b.Set), cmp.Compare(a.Binding, b.Binding))
	})
	return result, nil
}

func compatibleResources(a, b *ShaderLayout) bool {
	if a.Image != nil || b.Image != nil {
		if a.Image == nil || b.Image == nil {
			return false
		}
		x, y := *a.Image, *b.Image
		if !compatibleType(x.Scalar, y.Scalar, false) {
			return false
		}
		x.Scalar, y.Scalar = nil, nil
		return x == y && a.InputAttachment == b.InputAttachment
	}
	if a.Block == nil || b.Block == nil {
		return a.Block == b.Block && a.Type == b.Type
	}
	return a.Block.RuntimeOffset == b.Block.RuntimeOffset && a.Block.RuntimeStride == b.Block.RuntimeStride &&
		compatibleType(a.Block.Type, b.Block.Type, a.Binding == 0 && a.Kind == spirv.UniformBuffer)
}

// Compiler IDs and debug names are module-local. Older global blocks can
// describe a prefix of GlobalShaderData; arrays and nested records must agree.
func compatibleType(a, b *spirv.Type, allowPrefix bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || a.Width != b.Width || a.ArrayStride != b.ArrayStride ||
		a.Length.Runtime != b.Length.Runtime || a.Length.Value != b.Length.Value ||
		!compatibleType(a.Element, b.Element, false) {
		return false
	}
	if !allowPrefix && len(a.Members) != len(b.Members) {
		return false
	}
	for i := range min(len(a.Members), len(b.Members)) {
		x, y := &a.Members[i], &b.Members[i]
		if x.Offset == nil || y.Offset == nil || *x.Offset != *y.Offset || x.MatrixStride != y.MatrixStride ||
			x.RowMajor != y.RowMajor || !compatibleType(x.Type, y.Type, false) {
			return false
		}
	}
	return true
}

// DescriptorCount returns zero when optimization removed a resource.
func (sd *ShaderDataCompiled) DescriptorCount(binding uint32, kind vulkan_const.DescriptorType) int {
	for _, d := range sd.ToDescriptorSetLayoutStructure().Types {
		if d.Set == 0 && d.Binding == binding && d.Type == kind {
			return int(d.Count)
		}
	}
	return 0
}

// DrawBuffers contains one record per instance-owned buffer across stages.
func (sd *ShaderDataCompiled) DrawBuffers() []ShaderLayout {
	if sd.drawBuffers != nil {
		return sd.drawBuffers
	}
	out := []ShaderLayout{}
	for _, g := range sd.LayoutGroups {
		if g.Type == "Compute" {
			continue
		}
		for _, l := range g.Layouts {
			if l.Set <= 0 && l.IsBuffer() && !slices.ContainsFunc(out, func(prev ShaderLayout) bool { return prev.Binding == l.Binding }) {
				out = append(out, l)
			}
		}
	}
	return out
}

func (m *Material) drawBuffers() []ShaderLayout {
	if m.Shader != nil && m.Shader.data.LayoutGroups != nil {
		return m.Shader.data.DrawBuffers()
	}
	return m.shaderInfo.DrawBuffers()
}
