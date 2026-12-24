// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"

	"kaijuengine.com/rendering/spirv"
	"kaijuengine.com/rendering/vulkan_const"
)

const uniformMapBytes = 20

// The low nibble identifies constant texture slots. Only a draw with
// the matching lattice descriptor can bypass the fragment header reads.
// A zero upper nibble keeps the ordinary spatial / fallback path.
func latticeMask(d *surfaceLatticeDraw) uint32 {
	if d == nil {
		return 0
	}
	if d.indirect {
		return 16 | 32
	}
	return 16
}

func uniformMapBlock(b *spirv.Block) bool {
	if b == nil || b.Start != 0 || b.End != uniformMapBytes || b.Unresolved || b.RuntimeStride != 0 ||
		b.Type == nil || b.Type.Kind != spirv.Struct || len(b.Type.Members) != 2 {
		return false
	}
	rgba, mask := b.Type.Members[0], b.Type.Members[1]
	word := func(t *spirv.Type) bool { return t != nil && t.Kind == spirv.Uint && t.Width == 32 }
	return !rgba.Unresolved && rgba.Offset != nil && *rgba.Offset == 0 && rgba.Extent == 16 &&
		rgba.Type != nil && rgba.Type.Kind == spirv.Vector && rgba.Type.Length == (spirv.Dimension{Value: 4}) &&
		word(rgba.Type.Element) && !mask.Unresolved && mask.Offset != nil && *mask.Offset == 16 &&
		mask.Extent == 4 && word(mask.Type)
}

// Only an explicitly cooked, interface-compatible alternate gets the private
// Vulkan push range. Keep all authoring data (including responses added after
// shader compilation) from the portable surface.
func (p *MaterialProgram) uniformSurface(surface ShaderData) (ShaderData, error) {
	alt, err := p.UniformSurface.bind(false)
	if err != nil {
		return ShaderData{}, err
	}
	base, other := surface.Compile(), alt.Compile()
	isReceiver := func(s *ShaderDataCompiled) bool {
		return s.surfaceGI && s.surfaceGIVertex && s.SelectLayout("Vertex").PushConstant == nil &&
			s.DescriptorCount(1, vulkan_const.DescriptorTypeCombinedImageSampler) == 4
	}
	if !isReceiver(&base) || !isReceiver(&other) || base.SelectLayout("Fragment").PushConstant != nil ||
		!uniformMapBlock(other.SelectLayout("Fragment").PushConstant) ||
		alt.Name != surface.Name || alt.VertexSpv != surface.VertexSpv || alt.FragmentSpv != surface.FragmentSpv ||
		!bytes.Equal(p.Surface.Vertex, p.UniformSurface.Vertex) ||
		!reflect.DeepEqual(surface.InstanceLayout, alt.InstanceLayout) ||
		!slices.Equal(surface.SamplerLabels, alt.SamplerLabels) || !sameParameterSlots(surface.Properties, alt.Properties) ||
		!sameBufferRecords(base.DrawBuffers(), other.DrawBuffers()) {
		return ShaderData{}, fmt.Errorf("%s: incompatible uniform texture program", surface.Name)
	}
	surface.LayoutGroups, surface.modules = alt.LayoutGroups, alt.modules
	surface.uniformMaps = true
	return surface, nil
}

func uniformMapWords(textures []*Texture) (words [5]uint32) {
	if len(textures) == 4 {
		for i, t := range textures {
			if v, ok := t.constantMap(); ok {
				words[i] = v
				words[4] |= 1 << i
			}
		}
	}
	return
}
