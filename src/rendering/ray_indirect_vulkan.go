package rendering

import (
	"errors"
	"log/slog"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/lighting"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// The three cascade origins occupy bits 0..29. The upper bits request the
// ambient share for ray AO and receiver material data for secondary rays.
const rayIndirectAmbientBit = 1 << 30
const rayIndirectReceiverBit = 1 << 31
const rayIndirectShader = "ray_indirect.comp.spv"
const raySoftwareShader = "ray_software.comp.spv"
const rayResolveShader = "ray_resolve.comp.spv"

// Keep the ray stack and material registers out of full-size image
// reconstruction. The layout is compatible with both traversal paths.
func (e *rayEffects) initSurfaceResolve(g *GPUDevice, stages vk.ShaderStageFlags) error {
	data := ShaderDataCompiled{Name: "Surface GI resolve"}
	code, err := data.readStage(g.Painter.caches.AssetDatabase(), "Compute", rayResolveShader)
	if err != nil {
		return err
	}
	mod, ok := g.createSpvModule(code)
	if !ok {
		return errors.New("creating surface GI resolve module")
	}
	var id ShaderId
	id.compModule.Handle = unsafe.Pointer(mod)
	id.descriptorSetLayout = e.id.descriptorSetLayout
	err = g.createComputePipeline(&id, ShaderPipelinePushConstantCompiled{
		Size: rayPushBytes, StageFlags: gpu_enums.ShaderStageFlags(stages),
	})
	id.descriptorSetLayout.Handle = nil // owned by e.id
	if err != nil {
		g.releaseShaderHandle(id)
		return err
	}
	e.resolve = id
	return nil
}

type rayIndirect struct {
	rayEffects
	pipeline        rayPipeline
	pipelineActive  bool
	pipelineFailure string
}

func rayIndirectBindings(stages vk.ShaderStageFlags) [10]vk.DescriptorSetLayoutBinding {
	var bindings [10]vk.DescriptorSetLayoutBinding
	base := rayEffectBindings()
	copy(bindings[:], base[:])
	for i := range bindings {
		if i >= len(base) {
			bindings[i] = vk.DescriptorSetLayoutBinding{Binding: uint32(i), DescriptorType: vc.DescriptorTypeStorageBuffer, DescriptorCount: 1}
		}
		bindings[i].StageFlags = stages
	}
	return bindings
}

func (e *rayIndirect) initIndirect(g *GPUDevice, size int, stages vk.ShaderStageFlags) error {
	bindings := rayIndirectBindings(stages)
	if g.rays.software != nil {
		bindings[1].DescriptorType = vc.DescriptorTypeStorageBuffer
		return e.init(g, size, raySoftwareShader, bindings[:])
	}
	return e.init(g, size, rayIndirectShader, bindings[:])
}

// The shared layout supports both paths. Delay the dedicated shader groups
// and binding table until a view actually requests their use, then retain
// them for earlier in-flight slots even if the next view forces queries.
func (e *rayIndirect) selectPipeline(g *GPUDevice, backend lighting.RayBackend, w, h uint32) bool {
	if backend == lighting.RayBackendQuery || !g.LogicalDevice.RayPipelineEnabled() || e.pipelineFailure != "" {
		return false
	}
	if e.pipeline.handle == nil {
		if err := e.pipeline.init(g, vk.PipelineLayout(e.id.pipelineLayout.Handle)); err != nil {
			e.pipelineFailure = "dedicated pipeline initialization failed: " + err.Error()
			slog.Warn("Ray tracing pipeline unavailable, using indirect ray queries", "error", err)
			return false
		}
	}
	return e.pipeline.supports(w, h)
}

func (e *rayIndirect) destroy(g *GPUDevice) {
	e.pipeline.destroy(g)
	e.rayEffects.destroy(g)
	e.pipelineActive = false
	e.pipelineFailure = ""
}

func (e *rayIndirect) record(g *GPUDevice, cmd vk.CommandBuffer, key *RenderView, textures []*Texture, tlas vk.AccelerationStructureKHR, s RayTracingSettings) error {
	e.pipelineActive = false
	return e.recordPass(g, cmd, key, textures, tlas, s, e)
}

// Request receiver metadata only after the indirect pass is ready. Keep
// screen-space bounce available on fallback frames and in reflection-only views.
func prepareIndirectReceiver(u *GlobalShaderData, s RayTracingSettings) {
	u.ShadowOrigins |= rayIndirectReceiverBit
	if s.GlobalIllumination && u.SceneIndirect[2] > 0 {
		// rayPush selected encoded ambient shares while bounce was active.
		// Preserve that encoding even if AO also replaced its raster term.
		u.ShadowOrigins |= rayIndirectAmbientBit
		u.SceneIndirect[2] = 0
	}
}

// Share the five-vector push layout and the compact light block with the
// visibility pass. ray_indirect.glsl interprets the first, second and fourth
// vectors as ambient light, reflection settings and GI settings respectively.
func indirectPush(u *GlobalShaderData, lights *viewLights, s RayTracingSettings, data *rayLighting, phase int) rayEffectPush {
	p := rayEffectPush{camera: u.CameraPosition.AsVec3().AsVec4WithW(s.MaxDistance)}
	switch s.Debug {
	case lighting.RayDebugReflections, lighting.RayDebugGI:
		p.filter[3] = 1 // Resolve the isolated lobe against black.
	case lighting.RayDebugCoverage:
		p.filter[3] = 2 // Keep the active footprint, including full-size combined views.
	}
	if s.Reflections {
		p.ao = matrix.Vec4{s.ReflectionDistance, s.ReflectionStrength, s.MaxRoughness, 0}
	} else if s.GlobalIllumination && s.Denoise {
		// With no specular lobe, the roughness slot carries the cache pitch.
		p.ao[2] = matrix.Float(s.surfacePitch())
	}
	p.ao[3] = matrix.Float(max(1, min(s.IndirectSamples, 4)))
	if s.GlobalIllumination {
		p.shadows = matrix.Vec4{s.GIDistance, s.GIStrength, 0, surfaceQuality(s.GIQuality)}
	}
	p.shadows[2] = matrix.Float(phase)
	var ambient matrix.Vec3
	if u.SceneSky[3] > 0 {
		ambient = u.SceneSky.AsVec3().Add(u.SceneGround.AsVec3()).Scale(.5 * u.SceneHorizon[3])
	}
	count, locals := 0, 0
	for i := range lights.count {
		l := &u.LightInfos[i]
		if l.Intensity <= 0 {
			continue
		}
		var dst rayLocalLight
		switch l.Type {
		case int32(LightTypeDirectional):
			if l.Direction.Length() == 0 {
				continue
			}
			dst.position = l.Direction.Negative().Normal().AsVec4WithW(-1)
			ambient = ambient.Add(l.Ambient.Scale(matrix.Float(l.Intensity)))
		case int32(LightTypePoint), int32(LightTypeSpot):
			if locals >= s.MaxLights {
				continue
			}
			locals++
			var radius matrix.Float
			if u.ClusterParams[0] > 0 {
				radius = max(0, matrix.Float(l.ClusterRange))
			}
			dst.position = l.Position.AsVec4WithW(radius)
			dst.falloff = matrix.NewVec4(l.Linear, l.Quadratic, l.Cutoff, l.OuterCutoff)
			if l.Type == int32(LightTypeSpot) && l.Direction.Length() > 0 {
				dst.cone = l.Direction.Normal().AsVec4WithW(0)
			}
		default:
			continue
		}
		dst.radiation = l.Diffuse.Scale(matrix.Float(l.Intensity)).AsVec4WithW(matrix.Float(l.Constant))
		if lights.values[i].CastsShadows() {
			dst.cone[3] = 1
		}
		data.lights[count] = dst
		count++
	}
	p.sunlight = ambient.AsVec4WithW(max(.01, s.ShadowDistance))
	p.filter[0] = matrix.Float(count)
	return p
}

// Keep the empty profile at the medium setting and the existing push ABI.
func surfaceQuality(name string) matrix.Float {
	switch name {
	case "low":
		return 1
	case "high":
		return 2
	case "ultra":
		return 3
	case "custom":
		return 4
	default:
		return 0
	}
}

// The first dispatch has one invocation per visible surface footprint.
// Reflections and unfiltered captures retain full raster resolution.
func (s RayTracingSettings) surfacePitch() uint32 {
	if !s.GlobalIllumination || s.Reflections || !s.Denoise {
		return 1
	}
	switch s.GIQuality {
	case "low":
		return 20
	case "high":
		return 4
	case "ultra":
		return 1
	case "custom":
		return 2
	default:
		return 16
	}
}

// Keep in lockstep with gridFilter in surface_gi.glsl. Raw and combined
// reflection views have single-pixel footprints and use the regular path.
func (s RayTracingSettings) gridFilter() bool {
	return surfaceQuality(s.GIQuality) == 0 && s.surfacePitch() > 1
}

func (s RayTracingSettings) surfaceExtent(w, h uint32) (uint32, uint32) {
	p := s.surfacePitch()
	return (w + p - 1) / p, (h + p - 1) / p
}
