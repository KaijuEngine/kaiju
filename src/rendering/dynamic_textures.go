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
	bound    map[int]bool
}

// DynamicInstance creates an uncached material for a drawing whose texture
// slots will change at runtime. Ordinary draws should use CreateInstance.
func (m *Material) DynamicInstance(textures []*Texture) *Material {
	m = m.SelectRoot()
	m.mutex.Lock()
	defer m.mutex.Unlock()
	instance := m.instance(slices.Clone(textures))
	instance.dynamicTextures = &dynamicTextures{bound: make(map[int]bool), variants: make(map[*Material]*Material)}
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
	if root := m.SelectRoot(); root.programConfig != nil && slot >= len(root.Textures) {
		return nil, fmt.Errorf("no material program texture slot %d", slot)
	}
	if m.dynamicTextures.bound[slot] {
		return nil, fmt.Errorf("texture slot %d already bound", slot)
	}
	m.dynamicTextures.bound[slot] = true
	initial := m.Textures[slot]
	return func(tex *Texture) {
		if tex == nil {
			tex = initial
		}
		// Both frame backends read the slots under this mutex. Vulkan's
		// descriptor signature already includes image views and samplers.
		d.mutex.Lock()
		m.Textures[slot] = tex
		d.mutex.Unlock()
	}, nil
}
