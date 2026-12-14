/******************************************************************************/
/* shader_cache.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"log/slog"
	"reflect"
	"sync"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
)

type ShaderCache struct {
	device         *GPUDevice
	assetDatabase  assets.Database
	shaders        map[string]*Shader
	pendingShaders []*Shader
	pendingDestroy []ShaderId
	reloads        map[*Shader]ShaderDataCompiled
	mutex          sync.Mutex
}

func NewShaderCache(device *GPUDevice, assetDatabase assets.Database) ShaderCache {
	return ShaderCache{
		device:         device,
		assetDatabase:  assetDatabase,
		shaders:        make(map[string]*Shader),
		pendingShaders: make([]*Shader, 0),
		pendingDestroy: make([]ShaderId, 0),
		mutex:          sync.Mutex{},
	}
}

func (s *ShaderCache) Shader(shaderData ShaderDataCompiled) (shader *Shader, isNew bool) {
	defer tracing.NewRegion("ShaderCache.Shader").End()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if shader, ok := s.shaders[shaderData.Name]; ok {
		return shader, false
	} else {
		shader := NewShader(shaderData)
		s.queuePendingShader(shader)
		s.shaders[shader.data.Name] = shader
		return shader, true
	}
}

func (s *ShaderCache) AddShader(shader *Shader) {
	defer tracing.NewRegion("ShaderCache.Shader").End()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if _, ok := s.shaders[shader.data.Name]; ok {
		return
	}
	s.queuePendingShader(shader)
	s.shaders[shader.data.Name] = shader
}

// ValidateReload runs before publishing new assets. Existing draws own
// the host record and cannot be resized by swapping a pipeline.
func (s *ShaderCache) ValidateReload(next ShaderDataCompiled) error {
	if err := next.validateInterface(); err != nil {
		return err
	}
	if s == nil {
		return nil
	}
	if s.device != nil && s.device.PhysicalDevice.IsValid() {
		if err := next.ToDescriptorSetLayoutStructure().validateSamplerLimits(&s.device.PhysicalDevice.Properties.Limits); err != nil {
			return fmt.Errorf("%s: %w", next.Name, err)
		}
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	old := s.shaders[next.Name]
	if old == nil {
		return nil
	}
	if old.data.IsCompute() != next.IsCompute() || old.data.DrawInstanceDataName() != next.DrawInstanceDataName() ||
		old.data.PropertyVersion != next.PropertyVersion ||
		old.data.Stride() != next.Stride() || old.data.InstanceLayout != nil && !reflect.DeepEqual(old.data.InstanceLayout, next.InstanceLayout) ||
		!sameBufferRecords(old.data.DrawBuffers(), next.DrawBuffers()) {
		return fmt.Errorf("%s: live shader has an incompatible draw record", next.Name)
	}
	return next.validateTarget(old.pipelineInfo, old.renderPass.Value())
}

func sameBufferRecords(a, b []ShaderLayout) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Binding != b[i].Binding || a[i].Stride() != b[i].Stride() {
			return false
		}
	}
	return true
}

func (s *ShaderCache) ReloadShader(shaderData ShaderDataCompiled) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	shader, ok := s.shaders[shaderData.Name]
	if !ok {
		return
	}
	if shaderData.LayoutVersion != 0 && (shader.RenderId.IsValid() || shader.RenderId.computePipeline.IsValid()) {
		if s.reloads == nil {
			s.reloads = make(map[*Shader]ShaderDataCompiled)
		}
		s.reloads[shader] = shaderData
		return
	}
	var queueDestroy func(target *Shader)
	queueDestroy = func(target *Shader) {
		for _, v := range target.subShaders {
			queueDestroy(v)
		}
		if target.RenderId.IsValid() {
			target.cleanup.Stop()
			s.pendingDestroy = append(s.pendingDestroy, target.RenderId)
		}
	}
	queueDestroy(shader)
	shader.Reload(shaderData)
	s.queuePendingShader(shader)
}

func (s *ShaderCache) queuePendingShader(shader *Shader) {
	if shader == nil {
		return
	}
	for i := range s.pendingShaders {
		if s.pendingShaders[i] == shader {
			return
		}
	}
	s.pendingShaders = append(s.pendingShaders, shader)
}

func (s *ShaderCache) CreatePending() {
	defer tracing.NewRegion("ShaderCache.CreatePending").End()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	for shader, data := range s.reloads {
		// Build on the rendering thread. Keep the last working pipeline
		// until the driver accepts the replacement.
		prev := *shader
		shader.reload(data)
		if err := s.device.CreateShader(shader, s.assetDatabase); err != nil {
			if shader.RenderId.compModule.IsValid() {
				s.device.destroyShaderHandleImpl(shader.RenderId)
			}
			*shader = prev
			slog.Error("Shader reload failed", "shader", data.Name, "error", err)
			continue
		}
		shader.publishProperties()
		for key, sub := range shader.subShaders {
			s.destroyShaderTree(sub)
			delete(shader.subShaders, key)
		}
		prev.cleanup.Stop()
		s.device.destroyShaderHandleImpl(prev.RenderId)
	}
	clear(s.reloads)
	for i := range s.pendingDestroy {
		s.device.DestroyShaderHandle(s.pendingDestroy[i])
	}
	s.pendingDestroy = klib.WipeSlice(s.pendingDestroy)
	for _, shader := range s.pendingShaders {
		shader.DelayedCreate(s.device, s.assetDatabase)
	}
	s.pendingShaders = klib.WipeSlice(s.pendingShaders)
}

func (s *ShaderCache) Destroy() {
	defer tracing.NewRegion("ShaderCache.Destroy").End()
	clear(s.reloads)
	s.pendingDestroy = klib.WipeSlice(s.pendingDestroy)
	s.pendingShaders = klib.WipeSlice(s.pendingShaders)
	for _, shader := range s.shaders {
		s.destroyShaderTree(shader)
	}
	s.shaders = make(map[string]*Shader)
}

func (s *ShaderCache) destroyShaderTree(shader *Shader) {
	for _, sub := range shader.subShaders {
		s.destroyShaderTree(sub)
	}
	if shader.RenderId.IsValid() {
		shader.cleanup.Stop()
		s.device.DestroyShaderHandle(shader.RenderId)
		shader.RenderId = ShaderId{}
	} else if shader.RenderId.computePipeline.IsValid() {
		s.device.destroyShaderHandleImpl(shader.RenderId)
		shader.RenderId = ShaderId{}
	}
}
