package rendering

import (
	"log/slog"
	"os"
	"sync"

	"kaijuengine.com/rendering/lighting"
	vk "kaijuengine.com/rendering/vulkan"
)

// RayTracingStats describes the most recent primary-view recording. Timings
// are published separately through GPUFrameTiming after the slot fence.
type RayTracingStats struct {
	BLASCount, BLASBuilds, TLASBuilds, Instances                int
	AccelerationBytes, OutputBytes                              uint64
	Dispatched                                                  bool
	ContactShadows, AmbientOcclusion                            bool
	DirectionalShadows, LocalShadows, Denoised                  bool
	LocalLights, AnimatedInstances, BLASRefits, MaskedInstances int
	HistoryBytes, MaskBytes                                     uint64
}

type rayRenderer struct {
	defaults                    RayTracingSettings
	production, forced, foliage bool
	target                      *RenderTarget
	view                        *RenderView
	revision                    uint64
	inFlight                    uint16
	settings                    RayTracingSettings
	rayScene
	accel   rayAccel
	masks   rayMasks
	effects rayEffects
	failed  bool
	mu      sync.Mutex
	stats   RayTracingStats
}

// InitRayTracing links capture and recording under the existing Drawings
// lock. An unrequested or unsupported device keeps both pointers nil.
func (d *Drawings) InitRayTracing(g *GPUDevice) {
	d.InitRayTracingProfiles(g, false)
}

// InitRayTracingProfiles also permits changes to settings between stages.
func (d *Drawings) InitRayTracingProfiles(g *GPUDevice, profiles bool) {
	if !g.LogicalDevice.RayQueriesEnabled() {
		return
	}
	s := rayTracingSettings()
	forced := os.Getenv("KAIJU_RAY_TRACING") != ""
	profiles = profiles && !forced
	if !s.active() && !profiles {
		return
	}
	r := &rayRenderer{settings: s, defaults: s, forced: forced, production: profiles || s.DirectionalShadows || s.LocalShadows, foliage: profiles || s.Foliage}
	d.rays, g.rays = r, r
}

func rayPrimaryView(views []RenderViewFrame) *RenderViewFrame {
	var primary *RenderViewFrame
	for i := range views {
		v := &views[i]
		if !v.IsEnabled() || v.Options.UIIsolation || v.ViewMode() != RenderViewModeNormal {
			continue
		}
		if v.Target() == nil {
			primary = v
		} else if v.Name() == "stage-main" {
			return v
		}
	}
	return primary
}

func (r *rayRenderer) selectSettings(v *RenderViewFrame) bool {
	settings := r.defaults
	if p := v.Options.Lighting.RayTracing; !r.forced && p != (lighting.RayTracing{}) {
		settings = RayTracingProfile(p)
	}
	if r.settings != settings || r.view != v.Key() || r.target != v.Target() || r.revision != v.Options.temporalRevision {
		r.effects.resetHistory()
		r.revision = v.Options.temporalRevision
		if !settings.Foliage && r.settings.Foliage {
			// Retain only the buffers that may still be bound by older slots.
			r.masks = rayMasks{buffers: r.masks.buffers}
		}
		r.settings, r.view, r.target = settings, v.Key(), v.Target()
		if !settings.active() {
			r.rayScene = rayScene{}
			r.mu.Lock()
			r.stats = RayTracingStats{}
			r.mu.Unlock()
		}
	}
	return settings.active()
}

// Switching a live preview or stage to raster lighting must not stall the
// graphics queue. Retire the old scene once each slot has passed its fence
// and submitted a frame without ray commands.
func (r *rayRenderer) submitted(g *GPUDevice) {
	r.effects.submitted()
	if r.inFlight != 0 && !r.settings.active() {
		r.inFlight &^= 1 << g.Painter.currentFrame
		if r.inFlight == 0 {
			r.destroy(g)
		}
	}
}

// RayTracingStats is safe to read on the update thread.
func (g *GPUDevice) RayTracingStats() RayTracingStats {
	r := g.rays
	if r == nil {
		return RayTracingStats{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stats
}

func (r *rayRenderer) publish(dispatched bool) {
	s := r.accel.stats
	r.mu.Lock()
	r.stats = RayTracingStats{
		BLASCount: s.BLASCount, BLASBuilds: s.BLASBuilds, TLASBuilds: s.TLASBuilds,
		Instances: s.Instances, AccelerationBytes: s.Bytes, Dispatched: dispatched,
	}
	if r.effects.output != nil {
		r.stats.OutputBytes = uint64(r.effects.output.capacity)
	}
	r.stats.ContactShadows = dispatched && r.effects.push.sunlight[3] > 0
	r.stats.AmbientOcclusion = dispatched && r.effects.push.ao[0] > 0
	r.stats.DirectionalShadows = dispatched && r.effects.directional
	r.stats.LocalShadows = dispatched && r.effects.local
	r.stats.Denoised = dispatched && r.effects.filtered
	r.stats.AnimatedInstances, r.stats.BLASRefits = s.AnimatedInstances, s.BLASRefits
	r.stats.MaskedInstances, r.stats.MaskBytes = r.masks.count, uint64(len(r.masks.words))*4
	if dispatched {
		r.stats.LocalLights, r.stats.HistoryBytes = r.effects.lightCount, r.effects.historyBytes
	}
	r.mu.Unlock()
}

func (r *rayRenderer) record(g *GPUDevice, cmd vk.CommandBuffer, key *RenderView, textures []*Texture) {
	if r.failed || !r.pending {
		return
	}
	r.pending = false
	// Only slots actually used by the swapchain will get a fence wait.
	r.inFlight |= 1 << g.Painter.currentFrame
	timer := g.beginGPUTiming(cmd, "ray_build")
	top, err := r.accel.build(g, cmd, g.Painter.currentFrame, r.instances)
	if err == nil && top != nil {
		err = r.masks.upload(g, g.Painter.currentFrame)
	}
	timer.end()
	if err == nil && top != nil {
		timer = g.beginGPUTiming(cmd, "ray_effects")
		err = r.effects.record(g, cmd, key, textures, top, r.settings)
		timer.end()
	}
	if err != nil {
		slog.Warn("Ray queries unavailable, keeping raster lighting", "error", err)
		r.failed = true
	}
	r.publish(err == nil && top != nil && r.effects.dispatched)
}

// Global uniforms are retired only after draining the device, including
// during a resize. Do not release in-flight resources on a recording error.
func (r *rayRenderer) destroy(g *GPUDevice) {
	r.pending = false
	r.inFlight = 0
	r.effects.destroy(g)
	r.accel.destroy(g)
	r.masks.destroy(g)
	r.failed = false
	r.publish(false)
}
