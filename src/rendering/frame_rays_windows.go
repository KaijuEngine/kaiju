//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"log/slog"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/lighting"
)

// Only the primary view owns a ray scene. Its two filters advance on
// submission rather than when a swapchain image or frame slot is reused.
type directRays struct {
	scene              directRayScene
	active, production bool
	receivers          map[string][]byte
	direct, indirect   directRayPass
	inputs             d3d12.RayScene
	stats              RayTracingStats
	width, height      int
}

type directRayPass struct {
	pass                            d3d12.RayPass
	lights                          rayLighting
	data, compute, library, resolve []byte
	push, grid, filter              [rayPushBytes]byte
	enabled                         bool
}

func (x *directRays) close(b *direct3D) {
	x.direct.pass.Close()
	x.indirect.pass.Close()
	x.scene.destroy(b)
}

func (x *directRays) idle(b *direct3D, r *rayRenderer) {
	x.scene.idle(b)
	x.direct.pass.Close()
	x.indirect.pass.Close()
	if !r.failed {
		r.publishDirect(RayTracingStats{})
	}
}

func (r *rayRenderer) publishDirect(stats RayTracingStats) {
	r.mu.Lock()
	r.stats = stats
	r.outcome = r.dispatchOutcome()
	r.mu.Unlock()
}

func (x *directRays) receiver(fragment string) []byte {
	variant := rayShadowVariant(fragment)
	if !x.production || variant == "" {
		return nil
	}
	if x.receivers == nil {
		x.receivers = make(map[string][]byte)
	}
	if x.receivers[fragment] == nil {
		x.receivers[fragment] = dxil.LookupName(variant)
	}
	return x.receivers[fragment]
}

func (x *directRays) fail(r *rayRenderer, indirect bool, err error) {
	if indirect {
		r.indirectFailed = true
		r.indirectFailure = "DXR indirect lighting failed: " + err.Error()
		slog.Warn("DXR indirect lighting unavailable, preserving direct lighting", "error", err)
	} else {
		r.failed = true
		r.failure = "DXR dispatch failed: " + err.Error()
		slog.Warn("DXR unavailable, keeping raster lighting", "error", err)
	}
}

// The scene and light list must be ready before staging raster uniforms.
// A missing TLAS leaves screen-space lighting and shadow maps untouched.
func (x *directRays) prepare(b *direct3D, g *GPUDevice, state *globalUniformBufferSet, u *GlobalShaderData) {
	r := g.rays
	r.pending = false
	x.stats = RayTracingStats{}
	x.production = r.production
	b.markPass("ray_build")
	var err error
	x.inputs, err = x.scene.build(b, r, &x.stats)
	if err != nil {
		x.fail(r, x.inputs.TLAS != nil, err)
	}
	if x.inputs.TLAS == nil {
		r.publishDirect(x.stats)
		return
	}
	s := r.settings
	x.direct.enabled = false
	x.indirect.enabled = false
	if !s.indirect() {
		x.indirect.pass.Close()
		r.indirect.pipelineFailure = ""
	}
	if !s.visibility() {
		x.direct.pass.Close()
	}
	if s.visibility() {
		x.direct.prepare(&r.effects, u, state, s, false)
	}
	if s.indirect() && !r.indirectFailed {
		x.indirect.prepare(&r.indirect.rayEffects, u, state, s, true)
	}
	x.active = x.direct.enabled || x.indirect.enabled
	if !x.active {
		r.publishDirect(x.stats)
	}
}

func (p *directRayPass) prepare(e *rayEffects, u *GlobalShaderData, state *globalUniformBufferSet, s RayTracingSettings, indirect bool) {
	phase := e.samplePhase(u, state.temporal, s.Denoise)
	e.push = rayPush(u, s, phase)
	if e.push.camera[3] == 0 {
		return
	}
	p.lights = rayLighting{}
	p.enabled = e.prepareReceiver(u, state, s, &p.lights, phase, indirect)
}

func (p *directRayPass) trace(b *direct3D, e *rayEffects, state *globalUniformBufferSet, g *GPUDevice, f *d3d12.RayFrame, indirect bool) error {
	s := g.rays.settings
	if p.compute == nil {
		name := "dxr_effects"
		if indirect {
			name = "dxr_indirect"
		}
		p.compute = dxil.LookupName(name)
		p.data = make([]byte, rayLightingLayout.size)
	}
	f.Compute, f.Library, f.Resolve = p.compute, nil, nil
	if indirect && s.Denoise {
		if p.resolve == nil {
			p.resolve = dxil.LookupName("dxr_resolve")
		}
		if len(p.resolve) == 0 {
			return errors.New("missing surface GI display kernel")
		}
		f.Resolve = p.resolve
	}
	if indirect && g.LogicalDevice.RayPipelineEnabled() && s.Backend != lighting.RayBackendQuery && uint64(f.Width)*uint64(f.Height) <= 1<<30 {
		if p.library == nil {
			p.library = dxil.LookupName("dxr_library")
		}
		f.Library = p.library
	}
	f.Slot = e.dst
	f.TraceWidth, f.TraceHeight = f.Width, f.Height
	if indirect {
		w, h := s.surfaceExtent(uint32(f.Width), uint32(f.Height))
		f.TraceWidth, f.TraceHeight = int(w), int(h)
	}
	data := &p.lights
	data.setRaster(uint32(f.Width), uint32(f.Height), nil, state.temporal, s.Denoise)
	if data.raster[2] != 0 && f.Textures[3] != f.Textures[1] {
		data.raster[3] = 1
	}
	e.prepareFilter((*GlobalShaderData)(state.mapped[0]), s, data)
	rayLightingLayout.pack(unsafe.Pointer(&p.data[0]), unsafe.Pointer(data))
	f.Lighting = p.data
	rayPushLayout.pack(unsafe.Pointer(&p.push), unsafe.Pointer(&e.push))
	f.Push, f.GridPush, f.FilterPush = p.push[:], nil, nil
	if s.Denoise {
		if indirect && s.gridFilter() {
			e.push.filter[2] = 3
			rayPushLayout.pack(unsafe.Pointer(&p.grid), unsafe.Pointer(&e.push))
			f.GridPush = p.grid[:]
		}
		e.push.filter[2] = 2
		rayPushLayout.pack(unsafe.Pointer(&p.filter), unsafe.Pointer(&e.push))
		f.FilterPush = p.filter[:]
	}
	result, err := b.TraceRays(&p.pass, f)
	if err != nil {
		e.resetHistory()
		return err
	}
	f.Textures[0] = result
	return nil
}

func (x *directRays) resolve(b *direct3D, g *GPUDevice, state *globalUniformBufferSet) error {
	x.active = false
	r := g.rays
	textures, err := b.RayInputs()
	if err != nil {
		return err
	}
	w, h := b.WorldSize()
	if w != x.width || h != x.height {
		r.effects.resetHistory()
		r.indirect.resetHistory()
		x.width, x.height = w, h
	}
	if state.temporal.upscaling() {
		w, h = state.temporal.rasterSize()
	}
	f := d3d12.RayFrame{Scene: x.inputs, Textures: textures, Width: w, Height: h}
	s := &x.stats
	if x.direct.enabled {
		b.markPass("ray_effects")
		e := &r.effects
		if err := x.direct.trace(b, e, state, g, &f, false); err != nil {
			x.fail(r, false, err)
		} else {
			s.Dispatched = true
			s.ContactShadows, s.AmbientOcclusion = e.push.sunlight[3] > 0, e.push.ao[0] > 0
			s.DirectionalShadows, s.LocalShadows = e.directional, e.local
			s.LocalLights = e.lightCount
			s.Denoised, s.MotionReprojection = e.filtered, e.motionReprojection
			s.OutputBytes, s.HistoryBytes = x.direct.pass.OutputBytes(), x.direct.pass.HistoryBytes()
		}
	}
	if x.indirect.enabled && !r.failed {
		b.markPass("ray_indirect")
		e := &r.indirect
		if err := x.indirect.trace(b, &e.rayEffects, state, g, &f, true); err != nil {
			x.fail(r, true, err)
		} else {
			s.Dispatched = true
			s.Reflections, s.GlobalIllumination = r.settings.Reflections, r.settings.GlobalIllumination
			s.DedicatedPipeline = x.indirect.pass.Dedicated()
			e.pipelineFailure = x.indirect.pass.PipelineFailure()
			s.Denoised = s.Denoised || e.filtered
			s.MotionReprojection = s.MotionReprojection || e.motionReprojection
			s.IndirectOutputBytes, s.IndirectHistoryBytes = x.indirect.pass.OutputBytes(), x.indirect.pass.HistoryBytes()
		}
	}
	b.FinishRays(f.Textures[0], w, h)
	if s.Dispatched {
		s.TraceWidth, s.TraceHeight = uint32(w), uint32(h)
		s.surfaceStats(r.settings)
	}
	r.publishDirect(*s)
	if state.temporal != nil && state.temporal.active {
		b.markPass("temporal")
	}
	return nil
}
