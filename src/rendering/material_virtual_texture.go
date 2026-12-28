package rendering

import (
	"fmt"
	"reflect"
	"slices"

	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
	"kaijuengine.com/rendering/vulkan_const"
)

type streamImages struct {
	key          string
	table, atlas *Texture
}

func (d *MaterialData) feedbackSurface() (ShaderData, error) {
	p := d.Program
	if p.VirtualFeedback == nil {
		return ShaderData{}, fmt.Errorf("missing virtual feedback variant")
	}
	f, err := p.VirtualFeedback.bind(false)
	if err != nil {
		return f, err
	}
	s := p.Surface.Shader
	fc, sc := f.Compile(), s.Compile()
	// Runtime volumes bind table and atlas as regular material slots.
	// They share the feedback buffer without any streaming-product bindings.
	runtimeSlots := len(d.Textures) >= 2 && d.Textures[0].Label == "vt0Table" && d.Textures[1].Label == "vt1Atlas" &&
		d.Textures[0].Filter == "Nearest" && d.Textures[1].Filter == "Linear"
	if (len(p.VirtualTextures) == 0 && (!runtimeSlots || !fc.virtualFeedback)) ||
		f.Name != s.Name || !reflect.DeepEqual(f.InstanceLayout, s.InstanceLayout) ||
		!slices.Equal(f.SamplerLabels, s.SamplerLabels) || !sameParameterSlots(f.Properties, s.Properties) ||
		!sameBufferRecords(fc.DrawBuffers(), sc.DrawBuffers()) ||
		fc.DescriptorCount(1, vulkan_const.DescriptorTypeCombinedImageSampler) != sc.DescriptorCount(1, vulkan_const.DescriptorTypeCombinedImageSampler) {
		return ShaderData{}, fmt.Errorf("%s: incompatible virtual feedback program", s.Name)
	}
	f.modules.ray = p.RaySurface
	f.modules.rvt = p.RVTWriter
	return f, nil
}

func (d *MaterialData) validateVirtualTextures(s ShaderData) error {
	p := d.Program
	count := len(d.Textures) - 2*len(p.VirtualTextures)
	if count < 0 || s.Compile().virtualFeedback {
		return fmt.Errorf("%s: invalid virtual texture count", s.Name)
	}
	used := make(map[int]bool)
	for _, b := range p.VirtualTextures {
		if b.Slot < 0 || b.Slot >= count || b.Table < count || b.Atlas < count || b.Atlas == b.Table ||
			b.Table >= len(d.Textures) || b.Atlas >= len(d.Textures) || used[b.Slot] || used[b.Table] || used[b.Atlas] ||
			d.Textures[b.Table].Filter != "Nearest" || d.Textures[b.Atlas].Filter != "Linear" {
			return fmt.Errorf("%s: invalid virtual texture bindings for slot %d", s.Name, b.Slot)
		}
		used[b.Slot], used[b.Table], used[b.Atlas] = true, true, true
	}
	if p.VirtualFeedback != nil {
		_, err := d.feedbackSurface()
		return err
	}
	return nil
}

func (m *Material) bindVirtualTextures(t *TextureCache, d *MaterialData) error {
	sentinel, err := t.InsertRawLinearTextureWithPriority("#svt/disabled", make([]byte, 4), 1, 1, textures.TextureFilterNearest, TextureUploadPriorityHigh)
	if err != nil {
		return err
	}
	m.programConfig = &materialProgramConfig{sentinel: sentinel}
	for _, b := range d.Program.VirtualTextures {
		slot := d.Textures[b.Slot]
		m.Textures[b.Table], m.Textures[b.Atlas] = sentinel, sentinel
		if !b.Resident && d.Program.VirtualFeedback != nil && t.device.SupportsVirtualTextureFeedback() {
			v, err := t.streamingTexture(slot.Texture)
			if err != nil {
				return fmt.Errorf("streaming texture %s: %w", slot.Texture, err)
			}
			if v != nil {
				m.Textures[b.Slot], m.Textures[b.Table], m.Textures[b.Atlas] = v.fallback, v.table, v.atlas
				continue
			}
		}
		if b.UDIMCols > 1 || b.UDIMRows > 1 {
			// A 2x1 marker preserves the grid transform when all tiles
			// are represented by one bounded, fully resident mip.
			m.Textures[b.Table], err = t.InsertRawLinearTextureWithPriority("#svt/udim", make([]byte, 8), 2, 1, textures.TextureFilterNearest, TextureUploadPriorityHigh)
			if err != nil {
				return err
			}
			m.Textures[b.Slot], err = t.udimFallback(slot.Texture, slot.FilterToVK())
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *TextureCache) udimFallback(id string, filter textures.Filter) (*Texture, error) {
	key := vt.AssetKey(id) + "/merged"
	if tex, ok := t.Find(key, filter); ok {
		return tex, nil
	}
	product, err := vt.OpenAsset(t.assetDatabase, vt.AssetKey(id))
	if err != nil {
		return nil, err
	}
	pixels, err := product.Fallback(1024)
	if err != nil {
		return nil, err
	}
	return t.InsertRawLinearTextureWithPriority(key, pixels.Pix, pixels.Rect.Dx(), pixels.Rect.Dy(), filter, TextureUploadPriorityHigh)
}

// Instance overrides address artist slots only. Never sample a default atlas
// through the UVs of a different texture, including after a material reload.
func (m *Material) resolveVirtualSlots(in []*Texture) []*Texture {
	c := m.programConfig
	if c == nil || len(c.virtual) == 0 {
		return in
	}
	out := slices.Clone(m.Textures)
	copy(out, in)
	for _, b := range c.virtual {
		out[b.Table], out[b.Atlas] = m.Textures[b.Table], m.Textures[b.Atlas]
		if out[b.Slot] != m.Textures[b.Slot] {
			out[b.Table], out[b.Atlas] = c.sentinel, c.sentinel
			if t := out[b.Slot]; !b.Resident && t != nil && t.stream != nil {
				out[b.Table], out[b.Atlas] = t.stream.table, t.stream.atlas
			}
		}
	}
	return out
}

// VirtualOverride resolves the original asset or a compatible replacement
// without decoding the source. A nil result selects the normal sampler path.
func (m *Material) VirtualOverride(cache *TextureCache, slot int, id string) (*Texture, error) {
	if t := m.VirtualDefault(slot, id); t != nil {
		return t, nil
	}
	c := m.SelectRoot().programConfig
	if c == nil || !c.feedback {
		return nil, nil
	}
	for _, b := range c.virtual {
		// UDIM coordinates are compiled into the sampler's UV transform.
		if b.Resident || b.Slot != slot || b.UDIMCols > 1 || b.UDIMRows > 1 || !cache.assetDatabase.Exists(vt.AssetKey(id)) {
			continue
		}
		v, err := cache.streamingTexture(id)
		if err != nil || v == nil {
			return nil, err
		}
		return v.fallback, nil
	}
	return nil, nil
}

// VirtualDefault avoids decoding the full source when a serialized Stage
// explicitly repeats the default texture ID of a streaming material.
func (m *Material) VirtualDefault(slot int, id string) *Texture {
	root := m.SelectRoot()
	if c := root.programConfig; c != nil {
		for _, b := range c.virtual {
			if slot == b.Slot && c.textures[slot].Texture == id {
				return root.Textures[slot]
			}
		}
	}
	return nil
}
