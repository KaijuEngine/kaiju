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
	"slices"
	"sync"
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type ShaderCache struct {
	device        *GPUDevice
	assetDatabase assets.Database
	shaders       map[string]*Shader
	// A shader owns its graphics pipeline. Each logical program can have
	// multiple live targets (e.g. scene, editor and several shadow cascades).
	variants       map[string][]*Shader
	pendingShaders []*Shader
	pendingDestroy []ShaderId
	reloads        map[string]ShaderDataCompiled
	mutex          sync.Mutex
}

func NewShaderCache(device *GPUDevice, assetDatabase assets.Database) ShaderCache {
	return ShaderCache{
		device:         device,
		assetDatabase:  assetDatabase,
		shaders:        make(map[string]*Shader),
		variants:       make(map[string][]*Shader),
		pendingShaders: make([]*Shader, 0),
		pendingDestroy: make([]ShaderId, 0),
		mutex:          sync.Mutex{},
	}
}

func (s *ShaderCache) pipelineShader(data ShaderDataCompiled, pass *RenderPass, pipeline ShaderPipelineDataCompiled) (*Shader, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.validateProgramIdentity(&data); err != nil {
		return nil, err
	}
	return s.bindPipeline(data, pass, pipeline, nil), nil
}

// Register all program targets as one operation. They may share shader
// modules, but each distinct render target must have its own pipeline.
func (s *ShaderCache) registerProgram(root *Material) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	targets := [4 + MaxCascades]*Material{root, root.pickingVariant, root.selectionVariant, root.motionVariant}
	copy(targets[4:], root.shadowVariants[:])
	for _, target := range targets {
		if target != nil {
			if err := s.validateProgramIdentity(&target.Shader.data); err != nil {
				return err
			}
		}
	}
	for _, target := range targets {
		if target != nil {
			target.Shader = s.bindPipeline(target.Shader.data, target.renderPass, target.pipelineInfo, target.Shader)
		}
	}
	return nil
}

func (s *ShaderCache) validateProgramIdentity(data *ShaderDataCompiled) error {
	for shader := range s.targets(data.Name) {
		if (shader.data.modules != nil || data.modules != nil) && !reflect.DeepEqual(&shader.data, data) {
			return fmt.Errorf("%s: a different material program is already loaded under this name", data.Name)
		}
	}
	return nil
}

func (s *ShaderCache) bindPipeline(data ShaderDataCompiled, pass *RenderPass, pipeline ShaderPipelineDataCompiled, candidate *Shader) *Shader {
	for _, shader := range s.variants[data.Name] {
		if shader.renderPass.Value() == pass && reflect.DeepEqual(*shader.pipelineInfo, pipeline) &&
			(data.modules != nil || reflect.DeepEqual(shader.data, data)) {
			return shader
		}
	}
	// Do not point into a material. Changing that material's pipeline on
	// reload must not mutate the cache entry used by another definition.
	if candidate == nil {
		candidate = NewShader(data)
	}
	pipeline.ColorBlendAttachments = slices.Clone(pipeline.ColorBlendAttachments)
	candidate.pipelineInfo = &pipeline
	candidate.renderPass = weak.Make(pass)
	s.variants[data.Name] = append(s.variants[data.Name], candidate)
	s.queuePendingShader(candidate)
	return candidate
}

func (s *ShaderCache) Shader(shaderData ShaderDataCompiled) (shader *Shader, isNew bool) {
	defer tracing.NewRegion("ShaderCache.Shader").End()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if shader, ok := s.shaders[shaderData.Name]; ok {
		return shader, false
	}
	for _, bound := range s.variants[shaderData.Name] {
		if reflect.DeepEqual(bound.data, shaderData) {
			return bound, false
		}
	}
	shader = NewShader(shaderData)
	s.queuePendingShader(shader)
	s.shaders[shader.data.Name] = shader
	return shader, true
}

func (s *ShaderCache) AddShader(shader *Shader) {
	defer tracing.NewRegion("ShaderCache.Shader").End()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if _, ok := s.shaders[shader.data.Name]; ok || slices.Contains(s.variants[shader.data.Name], shader) {
		return
	}
	s.queuePendingShader(shader)
	s.shaders[shader.data.Name] = shader
}

// ValidateReload runs before publishing new assets. Existing draws own
// the host record and cannot be resized by swapping a pipeline.
func (s *ShaderCache) ValidateReload(next ShaderDataCompiled) error {
	if s == nil {
		return next.validateInterface()
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.validateReload(next)
}

// targets enumerates standalone and pipeline-bound variants under s.mutex.
func (s *ShaderCache) targets(name string) func(func(*Shader) bool) {
	return func(yield func(*Shader) bool) {
		if shader := s.shaders[name]; shader != nil && !yield(shader) {
			return
		}
		for _, shader := range s.variants[name] {
			if !yield(shader) {
				return
			}
		}
	}
}

func (s *ShaderCache) validateReload(next ShaderDataCompiled) error {
	if err := next.validateInterface(); err != nil {
		return err
	}
	if s.device != nil && s.device.PhysicalDevice.IsValid() {
		if err := next.ToDescriptorSetLayoutStructure().validateSamplerLimits(&s.device.PhysicalDevice.Properties.Limits); err != nil {
			return fmt.Errorf("%s: %w", next.Name, err)
		}
	}
	for old := range s.targets(next.Name) {
		if (old.data.modules == nil) != (next.modules == nil) || !old.data.compatibleDrawRecord(&next) {
			return fmt.Errorf("%s: live shader has an incompatible draw record", next.Name)
		}
		pass := old.renderPass.Value()
		// Native shader assets can be rebuilt independently of the material.
		// Only programmable motion variants use the global uniform binding.
		if pass != nil && pass.construction.Name == "rigid_motion" && old.data.DescriptorCount(0, vc.DescriptorTypeUniformBuffer) != 0 {
			textures := old.data.DescriptorCount(1, vc.DescriptorTypeCombinedImageSampler)
			if old.data.modules != nil {
				textures = len(old.data.SamplerLabels)
			}
			if err := next.validateMotionShader(textures); err != nil {
				return err
			}
		}
		if err := next.validateTarget(old.pipelineInfo, pass); err != nil {
			return err
		}
	}
	return nil
}

func (old *ShaderDataCompiled) compatibleDrawRecord(next *ShaderDataCompiled) bool {
	// Live materials retain shaderInfo for GI capture and uniform-map
	// selection. DrawBuffers omits renderer-owned resources, so changes
	// to these bindings or the push path need replacement.
	if old.surfaceGI != next.surfaceGI || old.surfaceGIVertex != next.surfaceGIVertex ||
		old.surfaceGIAtlas != next.surfaceGIAtlas || old.uniformMaps != next.uniformMaps ||
		old.materialTexels != next.materialTexels {
		return false
	}
	if old.IsCompute() != next.IsCompute() || old.DrawInstanceDataName() != next.DrawInstanceDataName() ||
		old.PropertyVersion != next.PropertyVersion || old.Stride() != next.Stride() ||
		!reflect.DeepEqual(old.InstanceLayout, next.InstanceLayout) || !sameBufferRecords(old.DrawBuffers(), next.DrawBuffers()) {
		return false
	}
	// Live parameter handles follow IDs across compatible slot moves. A
	// rename or retype cannot preserve the meaning of the saved override.
	for _, p := range old.Properties {
		if p.Parameter && !slices.ContainsFunc(next.Properties, func(q ShaderProperty) bool {
			return q.Parameter && p.ID == q.ID && p.Type == q.Type && p.Boolean == q.Boolean && p.Color == q.Color
		}) {
			return false
		}
	}
	return true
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
	if err := s.ReloadShaders(shaderData); err != nil {
		slog.Error("Shader reload failed", "shader", shaderData.Name, "error", err)
	}
}

// ReloadShaders validates the entire batch before touching any live target.
// All reflected pipelines queued for the next frame are committed together.
func (s *ShaderCache) ReloadShaders(batch ...ShaderDataCompiled) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	live := false
	for _, data := range batch {
		if err := s.validateReload(data); err != nil {
			return err
		}
		for shader := range s.targets(data.Name) {
			if shader.frameProgram != nil || (data.LayoutVersion != 0 && shader.RenderId.IsValid()) || shader.RenderId.computePipeline.IsValid() {
				live = true
			}
		}
	}
	for _, data := range batch {
		if live {
			if s.reloads == nil {
				s.reloads = make(map[string]ShaderDataCompiled)
			}
			s.reloads[data.Name] = data
			continue
		}
		for shader := range s.targets(data.Name) {
			s.reloadPending(shader, data)
		}
	}
	return nil
}

func (s *ShaderCache) reloadPending(shader *Shader, shaderData ShaderDataCompiled) {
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
	clear(shader.subShaders)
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

func (s *ShaderCache) commitReloads(batch map[string]ShaderDataCompiled) error {
	// runtime.AddCleanup is attached to the original *Shader. Stage on that
	// same address, restoring its complete previous state on any failure.
	previous := make(map[*Shader]Shader)
	for name, data := range batch {
		for shader := range s.targets(name) {
			previous[shader] = *shader
			shader.reload(data)
			if err := s.device.CreateShader(shader, s.assetDatabase); err != nil {
				for current, old := range previous {
					if current.RenderId.IsValid() || current.RenderId.compModule.IsValid() {
						current.cleanup.Stop()
						s.device.destroyShaderHandleImpl(current.RenderId)
					}
					*current = old
				}
				return fmt.Errorf("shader %q: %w", name, err)
			}
		}
	}
	for shader, prev := range previous {
		shader.publishProperties()
		for key, sub := range shader.subShaders {
			s.destroyShaderTree(sub)
			delete(shader.subShaders, key)
		}
		if prev.RenderId.IsValid() || prev.RenderId.computePipeline.IsValid() {
			prev.cleanup.Stop()
			s.device.destroyShaderHandleImpl(prev.RenderId)
		}
	}
	s.pendingShaders = slices.DeleteFunc(s.pendingShaders, func(shader *Shader) bool {
		_, built := previous[shader]
		return built
	})
	return nil
}

func (s *ShaderCache) CreatePending() {
	defer tracing.NewRegion("ShaderCache.CreatePending").End()
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if len(s.reloads) > 0 {
		if err := s.commitReloads(s.reloads); err != nil {
			slog.Error("Shader reload failed", "error", err)
		}
		clear(s.reloads)
	}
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
	s.mutex.Lock()
	defer s.mutex.Unlock()
	clear(s.reloads)
	for _, id := range s.pendingDestroy {
		s.device.DestroyShaderHandle(id)
	}
	s.pendingDestroy = klib.WipeSlice(s.pendingDestroy)
	s.pendingShaders = klib.WipeSlice(s.pendingShaders)
	for _, shader := range s.shaders {
		s.destroyShaderTree(shader)
	}
	for _, variants := range s.variants {
		for _, shader := range variants {
			s.destroyShaderTree(shader)
		}
	}
	clear(s.shaders)
	clear(s.variants)
}

func (s *ShaderCache) destroyShaderTree(shader *Shader) {
	s.releaseShaderTree(shader, s.device.destroyShaderHandleImpl)
}

func (s *ShaderCache) releaseShaderTree(shader *Shader, release func(ShaderId)) {
	for _, sub := range shader.subShaders {
		s.releaseShaderTree(sub, release)
	}
	if shader.RenderId.IsValid() {
		shader.cleanup.Stop()
		release(shader.RenderId)
		shader.RenderId = ShaderId{}
	} else if shader.RenderId.computePipeline.IsValid() {
		release(shader.RenderId)
		shader.RenderId = ShaderId{}
	}
}
