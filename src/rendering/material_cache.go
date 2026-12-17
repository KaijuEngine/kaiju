/******************************************************************************/
/* material_cache.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/profiler/tracing"
)

type MaterialCache struct {
	device        *GPUDevice
	assetDatabase assets.Database
	materials     map[string]*Material
	deviceCall    func(func(*GPUDevice))
	drawings      *Drawings
	mutex         sync.RWMutex
	loadMutex     sync.Mutex
}

func NewMaterialCache(device *GPUDevice, assetDatabase assets.Database) MaterialCache {
	return MaterialCache{
		device:        device,
		assetDatabase: assetDatabase,
		materials:     make(map[string]*Material),
	}
}

func (m *MaterialCache) SetDeviceCall(call func(func(*GPUDevice))) {
	m.deviceCall = call
}

// SetDrawings associates the host's frame queue with this cache at startup.
// Offline caches without a queue may only reload compatible programs.
func (m *MaterialCache) SetDrawings(drawings *Drawings) {
	m.drawings = drawings
}

func (m *MaterialCache) AddMaterial(material *Material) *Material {
	defer tracing.NewRegion("MaterialCache.AddMaterial").End()
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if found, ok := m.materials[material.Id]; !ok {
		m.materials[material.Id] = material
		return material
	} else {
		return found
	}
}

func (m *MaterialCache) RemoveMaterial(key string) {
	defer tracing.NewRegion("MaterialCache.RemoveMaterial").End()
	m.mutex.Lock()
	defer m.mutex.Unlock()
	delete(m.materials, key)
}

func (m *MaterialCache) ReplaceMaterial(key string) error {
	defer tracing.NewRegion("MaterialCache.ReplaceMaterial").End()
	_, err := m.onDevice(func(device *GPUDevice) (*Material, error) {
		return m.loadMaterial(device, key, nil, true)
	})
	return err
}

func (m *MaterialCache) FindMaterial(key string) (*Material, bool) {
	defer tracing.NewRegion("MaterialCache.FindMaterial").End()
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	material, ok := m.materials[key]
	return material, ok
}

func (m *MaterialCache) Material(key string) (*Material, error) {
	defer tracing.NewRegion("MaterialCache.Material").End()
	if material, ok := m.FindMaterial(key); ok {
		return material, nil
	}
	return m.onDevice(func(device *GPUDevice) (*Material, error) {
		return m.loadMaterial(device, key, nil, false)
	})
}

func (m *MaterialCache) Destroy() {
	defer tracing.NewRegion("MaterialCache.Destroy").End()
	m.loadMutex.Lock()
	defer m.loadMutex.Unlock()
	m.mutex.Lock()
	defer m.mutex.Unlock()
	for _, mat := range m.materials {
		mat.Destroy(m.device)
	}
	clear(m.materials)
}

// Serialize cold device work after dispatch. Holding a cache lock while
// waiting for a render thread that may itself load materials would deadlock.
// Nested prepass/override loads share this dispatch and cycle detection path.
func (m *MaterialCache) onDevice(run func(*GPUDevice) (*Material, error)) (*Material, error) {
	var mat *Material
	var err error
	call := func(device *GPUDevice) {
		m.loadMutex.Lock()
		defer m.loadMutex.Unlock()
		mat, err = run(device)
	}
	if m.deviceCall == nil {
		call(m.device)
	} else {
		m.deviceCall(call)
	}
	if err == nil && mat == nil {
		return nil, fmt.Errorf("material cache: render device unavailable")
	}
	return mat, err
}

func (m *MaterialCache) loadMaterial(device *GPUDevice, key string, path []string, replace bool) (*Material, error) {
	if slices.Contains(path, key) {
		return nil, fmt.Errorf("material dependency cycle: %s", strings.Join(append(path, key), " -> "))
	}
	old, found := m.FindMaterial(key)
	if !replace && found {
		return old, nil
	}
	if replace && !found {
		return nil, fmt.Errorf("material %q is not loaded", key)
	}
	var data MaterialData
	if err := unmarshallJsonFile(m.assetDatabase, key, &data); err != nil {
		return nil, fmt.Errorf("material %q: %w", key, err)
	}
	if replace && (old.programConfig != nil || data.Program != nil) {
		return old, m.replaceProgram(device, old, data)
	}
	path = append(path, key)
	var pre *Material
	if data.PrepassMaterial != "" {
		var err error
		pre, err = m.loadMaterial(device, data.PrepassMaterial, path, false)
		if err != nil {
			return nil, err
		}
	}
	overrides := make(map[RenderViewMode]*Material, len(data.ViewModeOverrides))
	for _, modeName := range slices.Sorted(maps.Keys(data.ViewModeOverrides)) {
		id := data.ViewModeOverrides[modeName]
		mode, ok := ParseRenderViewMode(modeName)
		if !ok {
			slog.Warn("ignoring invalid render view mode material override", "material", key, "mode", modeName, "override", id)
			continue
		}
		if mode == RenderViewModeNormal {
			continue
		}
		if id == key {
			// Self overrides are explicitly supported by the view selector.
			overrides[mode] = nil
			continue
		}
		override, err := m.loadMaterial(device, id, path, false)
		if err != nil {
			return nil, err
		}
		overrides[mode] = override
	}
	mat, err := data.Compile(m.assetDatabase, device)
	if err != nil {
		return nil, fmt.Errorf("material %q: %w", key, err)
	}
	mat.Id = key
	mat.PrepassMaterial = weak.Make(pre)
	for mode, override := range overrides {
		if override == nil {
			override = mat
			if replace {
				override = old
			}
		}
		mat.SetRenderViewModeOverride(mode, override)
	}
	if !replace {
		return m.AddMaterial(mat), nil
	}
	// The old drawing remains valid if creation of a new pipeline fails.
	if old.Shader != nil && old.Shader.RenderId.IsValid() && !mat.Shader.RenderId.IsValid() {
		device.Painter.caches.ShaderCache().CreatePending()
		if !mat.Shader.RenderId.IsValid() {
			return nil, fmt.Errorf("material %q: failed to create replacement pipeline", key)
		}
	}
	if err := old.replaceDefinition(mat); err != nil {
		return nil, err
	}
	return old, nil
}

// replaceDefinition preserves existing object identities. Pass membership and
// instance bytes were fixed when the drawings were registered. Repointing an
// incompatible material here would leave the old groups reading invalid data.
func (m *Material) replaceDefinition(next *Material) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	before, after := m.currentShaderInfo(), next.currentShaderInfo()
	if m.renderPass != next.renderPass || m.PrepassMaterial != next.PrepassMaterial ||
		m.CastsShadows != next.CastsShadows || len(m.Textures) != len(next.Textures) ||
		!before.compatibleDrawRecord(&after) || !before.RenderViewModeCompatible(after) ||
		(before.UsesProperties() && m.Shader != next.Shader) {
		return fmt.Errorf("material %q: changed render pass, bindings or instance layout require rebuilding drawings", m.Id)
	}
	m.Textures = next.Textures
	m.useDefinition(next)
	m.orderedUI = nil
	clear(m.viewModePipelineMaterials)
	for key, inst := range m.Instances {
		inst.useDefinition(next)
		tail := key.overflow
		for i := range min(len(inst.Textures), len(m.Textures)) {
			if i < len(key.textures) {
				if key.textures[i] == &inheritedTextureSlot {
					inst.Textures[i] = m.Textures[i]
				}
			} else {
				var slot string
				slot, tail, _ = strings.Cut(tail, ";")
				if slot == "default" {
					inst.Textures[i] = m.Textures[i]
				}
			}
		}
		if pre := m.PrepassMaterial.Value(); pre != nil {
			inst.PrepassMaterial = weak.Make(pre.CreateInstance(inst.Textures))
		}
	}
	return nil
}

func (m *Material) useDefinition(next *Material) {
	m.shaderInfo, m.Shader = next.shaderInfo, next.Shader
	m.renderPass, m.pipelineInfo = next.renderPass, next.pipelineInfo
	m.ViewModeOverrides = next.ViewModeOverrides
	m.IsLit, m.ReceivesShadows, m.CastsShadows = next.IsLit, next.ReceivesShadows, next.CastsShadows
	m.shadowVariants = next.shadowVariants
	m.motionVariant = next.motionVariant
}
