package rendering

import (
	"fmt"
	"slices"
	"sync"
	"weak"
)

// A private surface owns its texture slice. Derived depth and picking draws
// borrow that slice. Keep the prepass alive without using the global cache.
type dynamicTextures struct {
	mutex    sync.Mutex
	variants map[*Material]*Material
	slots    []dynamicTextureSlot
}

// Keep the artist's binding separate from the transient frame. An explicit
// override can temporarily point at the same texture as a material default.
type dynamicTextureSlot struct {
	fallback                 *Texture
	inherited, bound, active bool
}

func dynamicSlots(textures, defaults []*Texture) []dynamicTextureSlot {
	slots := make([]dynamicTextureSlot, len(textures))
	for i, tex := range textures {
		slots[i] = dynamicTextureSlot{fallback: tex, inherited: i < len(defaults) && tex == defaults[i]}
	}
	return slots
}

// HasTextureSlot checks the compiled shader's sampler order before
// overriding any of the artist's default textures.
func (m *Material) HasTextureSlot(slot int, label string) bool {
	return m != nil && slot >= 0 && slot < len(m.Textures) &&
		slot < len(m.shaderInfo.SamplerLabels) && m.shaderInfo.SamplerLabels[slot] == label
}

// HasTexturePair checks the shader contract before a preview allocates
// private sampler storage.
func (m *Material) HasTexturePair(first, second string) bool {
	return m.HasTextureSlot(0, first) && m.HasTextureSlot(1, second)
}

// BindTexturePair reserves two named samplers together. A page table must
// never switch independently of the atlas it addresses.
func (d *Drawings) BindTexturePair(m *Material, first, second string) (set func(*Texture, *Texture), release func(), err error) {
	if !m.HasTexturePair(first, second) || m.dynamicTextures == nil {
		return nil, nil, fmt.Errorf("material requires %q and %q in the first two sampler slots", first, second)
	}
	s := m.dynamicTextures
	if s.slots[0].bound || s.slots[1].bound {
		return nil, nil, fmt.Errorf("dynamic material sampler pair already bound")
	}
	s.slots[0].bound, s.slots[1].bound = true, true
	released := false
	set = func(x, y *Texture) {
		if released {
			return
		}
		d.mutex.Lock()
		active := x != nil && y != nil
		if !active {
			x, y = s.slots[0].fallback, s.slots[1].fallback
		}
		s.slots[0].active, s.slots[1].active = active, active
		m.Textures[0], m.Textures[1] = x, y
		d.mutex.Unlock()
	}
	release = func() {
		if released {
			return
		}
		set(nil, nil)
		released = true
		s.slots[0].bound, s.slots[1].bound = false, false
	}
	return set, release, nil
}

// DynamicInstance creates an uncached material for a drawing whose texture
// slots will change at runtime. Ordinary draws should use CreateInstance.
func (m *Material) DynamicInstance(textures []*Texture) *Material {
	m = m.SelectRoot()
	m.mutex.Lock()
	defer m.mutex.Unlock()
	textures = m.resolveVirtualSlots(textures)
	instance := m.instance(slices.Clone(textures))
	instance.dynamicTextures = &dynamicTextures{slots: dynamicSlots(textures, m.Textures), variants: make(map[*Material]*Material)}
	if m.programConfig != nil {
		if len(m.dynamicInstances) == cap(m.dynamicInstances) {
			m.dynamicInstances = slices.DeleteFunc(m.dynamicInstances, func(ref weak.Pointer[Material]) bool {
				return ref.Value() == nil
			})
		}
		m.dynamicInstances = append(m.dynamicInstances, weak.Make(instance))
	}
	if pre := m.PrepassMaterial.Value(); pre != nil {
		p := instance.variantInstance(pre, instance.Textures)
		instance.PrepassMaterial = weak.Make(p)
	}
	return instance
}

func (m *Material) variantInstance(variant *Material, textures []*Texture) *Material {
	if m.dynamicTextures == nil {
		return variant.CreateInstance(textures)
	}
	// Picking verifies the variant identity again when the drawing is
	// registered. Keep a stable binding for the lifetime of this surface.
	s := m.dynamicTextures
	s.mutex.Lock()
	defer s.mutex.Unlock()
	root := variant.SelectRoot()
	if inst := s.variants[root]; inst != nil {
		return inst
	}
	instance := root.instance(textures)
	instance.dynamicTextures = s
	s.variants[root] = instance
	return instance
}

// BindTextureSlot claims one sampler of a DynamicInstance for its lifetime.
// The callback is for the host thread. Pass nil to restore the original.
func (d *Drawings) BindTextureSlot(m *Material, slot int) (func(*Texture), error) {
	if m == nil || m.dynamicTextures == nil || slot < 0 || slot >= len(m.Textures) {
		return nil, fmt.Errorf("no dynamic material texture slot %d", slot)
	}
	// Stage supplies a fallback texture even for materials with no samplers.
	// Only declared slots are writable on a Material Studio program.
	if root := m.SelectRoot(); root.programConfig != nil && slot >= len(root.Textures)-2*len(root.programConfig.virtual) {
		return nil, fmt.Errorf("no material program texture slot %d", slot)
	}
	s := m.dynamicTextures
	if s.slots[slot].bound {
		return nil, fmt.Errorf("texture slot %d already bound", slot)
	}
	s.slots[slot].bound = true
	return func(tex *Texture) {
		// Both frame backends read the slots under this mutex. Vulkan's
		// descriptor signature already includes image views and samplers.
		d.mutex.Lock()
		s.slots[slot].active = tex != nil
		if tex == nil {
			tex = s.slots[slot].fallback
		}
		m.Textures[slot] = tex
		root := m.SelectRoot()
		if c := root.programConfig; c != nil && len(c.virtual) > 0 {
			copy(m.Textures, root.resolveVirtualSlots(m.Textures))
		}
		d.mutex.Unlock()
	}, nil
}
