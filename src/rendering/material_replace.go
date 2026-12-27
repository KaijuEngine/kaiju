// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"slices"
	"strings"
	"weak"
)

// ReplaceProgram replaces an installed material under its original cache key.
// Call during update, before frame capture, while the simulation owns the
// instances. The host dispatches device work synchronously to the render thread.
func (m *MaterialCache) ReplaceProgram(key string, data MaterialData) error {
	_, err := m.onDevice(func(device *GPUDevice) (*Material, error) {
		old, ok := m.FindMaterial(key)
		if !ok {
			return nil, fmt.Errorf("material %q is not loaded", key)
		}
		return old, m.replaceProgram(device, old, data)
	})
	return err
}

func (m *MaterialCache) replaceProgram(device *GPUDevice, old *Material, data MaterialData) error {
	if old.programConfig == nil || data.Program == nil {
		return fmt.Errorf("material %q: cannot convert between native and compiled drawings", old.Id)
	}
	cache := device.Painter.caches.ShaderCache()
	// Keep the cheap path for code and default edits. In particular, no
	// group scan or instance allocation is needed for a compatible reload.
	if m.drawings == nil {
		return old.ReloadProgram(cache, data)
	}
	if old.matchesProgram(data) {
		if batch, err := old.reloadBatch(data); err == nil && old.Shader.data.compatibleDrawRecord(&batch[0]) {
			return cache.replaceCompatible(batch)
		}
	}
	if old.programConfig.prepass != "" || len(old.programConfig.overrides) != 0 ||
		data.PrepassMaterial != "" || len(data.ViewModeOverrides) != 0 {
		return fmt.Errorf("material %q: structural replacement requires a self-contained program and a host drawing queue", old.Id)
	}
	// Compile privately: even the first successfully created cascade must
	// remain invisible if a later pipeline or a drawing cannot migrate.
	next, err := data.CompileExt(m.assetDatabase, device, true)
	if err != nil {
		return fmt.Errorf("material %q: %w", old.Id, err)
	}
	next.Id = old.Id
	for _, tex := range next.Textures {
		tex.DelayedCreate(device)
		if tex.native == nil && !textureDescriptorReady(tex) {
			return fmt.Errorf("material %q: replacement texture %q failed to upload", old.Id, tex.Key)
		}
	}
	m.mutex.RLock()
	for _, other := range m.materials {
		if other != old && other.Shader == old.Shader {
			m.mutex.RUnlock()
			return fmt.Errorf("material %q: program also belongs to %q", old.Id, other.Id)
		}
	}
	m.mutex.RUnlock()
	return m.drawings.replaceProgram(device, cache, old, next)
}

// The material cache already dispatched this call to the device thread.
// Report driver failures to Studio, and leave unrelated queued edits alone.
func (s *ShaderCache) replaceCompatible(batch []ShaderDataCompiled) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	staged := make(map[string]ShaderDataCompiled, len(batch))
	for _, data := range batch {
		if err := s.validateReload(data); err != nil {
			return err
		}
		staged[data.Name] = data
	}
	if err := s.commitReloads(staged); err != nil {
		return err
	}
	for name := range staged {
		delete(s.reloads, name)
	}
	return nil
}

func (m *Material) programShaders() []*Shader {
	out := []*Shader{m.Shader}
	if m.pickingVariant != nil {
		out = append(out, m.pickingVariant.Shader)
	}
	if m.selectionVariant != nil {
		out = append(out, m.selectionVariant.Shader)
	}
	if m.motionVariant != nil {
		out = append(out, m.motionVariant.Shader)
	}
	for _, v := range m.shadowVariants {
		if v != nil {
			out = append(out, v.Shader)
		}
	}
	return out
}

// exchangeProgram holds the cache lock from the identity check through
// publication. A previous, queued code reload must not overwrite the new ABI.
func (s *ShaderCache) exchangeProgram(before, after []*Shader, publish func()) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	for _, shader := range after {
		for other := range s.targets(shader.data.Name) {
			if !slices.Contains(before, other) {
				return fmt.Errorf("%q: replacement conflicts with another loaded shader", shader.data.Name)
			}
		}
	}
	for i, shader := range after {
		if err := s.device.CreateShader(shader, s.assetDatabase); err != nil {
			for _, created := range after[:i] {
				s.releaseShaderTree(created, s.device.releaseShaderHandle)
			}
			return fmt.Errorf("creating replacement %q: %w", shader.data.Name, err)
		}
	}
	s.device.LogicalDevice.WaitIdle()
	publish()
	s.pendingShaders = slices.DeleteFunc(s.pendingShaders, func(shader *Shader) bool {
		return slices.Contains(before, shader)
	})
	for _, old := range before {
		name := old.data.Name
		delete(s.reloads, name)
		targets := slices.DeleteFunc(s.variants[name], func(shader *Shader) bool { return shader == old })
		if len(targets) == 0 {
			delete(s.variants, name)
		} else {
			s.variants[name] = targets
		}
		s.releaseShaderTree(old, s.device.releaseShaderHandle)
	}
	for _, shader := range after {
		name := shader.data.Name
		s.variants[name] = append(s.variants[name], shader)
	}
	return nil
}

// Keep the inherited slot markers when moving overrides. Comparing texture
// pointers alone loses an override as soon as a default happens to equal it.
func remapTextures(key MaterialInstanceKey, instance, next *Material) ([]*Texture, MaterialInstanceKey) {
	textures := slices.Clone(next.Textures)
	defaults := slices.Clone(next.Textures)
	tail := key.overflow
	for i, label := range instance.shaderInfo.SamplerLabels {
		if i >= len(instance.Textures) {
			break
		}
		if i < len(key.textures) {
			if key.textures[i] == &inheritedTextureSlot {
				continue
			}
		} else {
			var slot string
			slot, tail, _ = strings.Cut(tail, ";")
			if slot == "default" {
				continue
			}
		}
		if j := slices.Index(next.shaderInfo.SamplerLabels, label); j >= 0 {
			textures[j] = instance.Textures[i]
			defaults[j] = nil
		}
	}
	textures = next.resolveVirtualSlots(textures)
	return textures, newMaterialInstanceKey(textures, defaults)
}

type dynamicReplacement struct {
	instance *Material
	textures []*Texture
	slots    []dynamicTextureSlot
}

// A live callback addresses a slot by index. Moving that slot would silently
// redirect an atlas or a video frame to an unrelated sampler. Unbound private
// textures (for example preview weight maps) follow their labels instead.
func prepareDynamicReplacement(instance, next *Material) (dynamicReplacement, error) {
	change := dynamicReplacement{
		instance: instance, textures: slices.Clone(next.Textures),
		slots: dynamicSlots(next.Textures, next.Textures),
	}
	for i, slot := range instance.dynamicTextures.slots {
		if root := instance.SelectRoot(); root.programConfig != nil && i >= len(root.Textures)-2*len(root.programConfig.virtual) && len(root.programConfig.virtual) > 0 {
			// Private table and atlas slots follow the public override.
			continue
		}
		if i >= len(instance.shaderInfo.SamplerLabels) {
			// Stage supplies a white fallback for a shader without samplers.
			if slot.bound {
				return dynamicReplacement{}, fmt.Errorf("material %q: bound dynamic sampler at slot %d has no label", instance.Id, i)
			}
			continue
		}
		label := instance.shaderInfo.SamplerLabels[i]
		j := slices.Index(next.shaderInfo.SamplerLabels, label)
		if slot.bound && i != j {
			return dynamicReplacement{}, fmt.Errorf("material %q: dynamic sampler %q must stay at slot %d while bound", instance.Id, label, i)
		}
		if j < 0 || j >= len(change.slots) {
			if !slot.inherited || slot.bound {
				return dynamicReplacement{}, fmt.Errorf("material %q: cannot remove dynamic sampler %q while in use", instance.Id, label)
			}
			continue
		}
		if slot.inherited {
			slot.fallback = next.Textures[j]
		}
		change.slots[j], change.textures[j] = slot, slot.fallback
		if slot.active {
			change.textures[j] = instance.Textures[i]
		}
	}
	change.textures = next.resolveVirtualSlots(change.textures)
	return change, nil
}

// Rebind the existing variants before swapping roots. All passes must share
// the new private texture slice, including passes holding the old pointers.
func (change dynamicReplacement) publish(old, next *Material) {
	inst := change.instance
	s := inst.dynamicTextures
	s.mutex.Lock()
	defer s.mutex.Unlock()
	inst.useDefinition(next)
	inst.Textures, s.slots = change.textures, change.slots
	rebind := func(before, after *Material) {
		v := s.variants[before]
		if v == nil {
			return
		}
		delete(s.variants, before)
		if after != nil {
			v.useDefinition(after)
			v.Root, v.Textures = weak.Make(after), inst.Textures
			s.variants[after] = v
		}
	}
	rebind(old.pickingVariant, next.pickingVariant)
	rebind(old.selectionVariant, next.selectionVariant)
	rebind(old.motionVariant, next.motionVariant)
	for i, shadow := range old.shadowVariants {
		rebind(shadow, next.shadowVariants[i])
	}
}

func (m *Material) adoptProgram(next *Material) {
	instances := make(map[MaterialInstanceKey]*Material, len(m.Instances))
	var aliases map[weak.Pointer[Material]]MaterialInstanceKey
	update := func(key MaterialInstanceKey, inst *Material) {
		tex, k := remapTextures(key, inst, next)
		inst.useDefinition(next)
		inst.Textures = tex
		if instances[k] == nil {
			instances[k] = inst
		} else {
			if aliases == nil {
				aliases = make(map[weak.Pointer[Material]]MaterialInstanceKey)
			}
			aliases[weak.Make(inst)] = k
		}
	}
	for key, inst := range m.Instances {
		update(key, inst)
	}
	for ptr, key := range m.aliases {
		if inst := ptr.Value(); inst != nil {
			update(key, inst)
		}
	}
	m.useDefinition(next)
	m.aliases = aliases
	m.Instances, m.Textures = instances, next.Textures
	m.pickingVariant, m.programConfig = next.pickingVariant, next.programConfig
	m.selectionVariant = next.selectionVariant
	clear(m.viewModePipelineMaterials)
}
