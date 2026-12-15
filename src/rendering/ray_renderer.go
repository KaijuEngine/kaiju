package rendering

import (
	"log/slog"
	"sync"

	vk "kaijuengine.com/rendering/vulkan"
)

// RayTracingStats describes the most recent primary-view recording. Timings
// are published separately through GPUFrameTiming after the slot fence.
type RayTracingStats struct {
	BLASCount, BLASBuilds, TLASBuilds, Instances int
	AccelerationBytes, OutputBytes               uint64
	Dispatched                                   bool
	ContactShadows, AmbientOcclusion             bool
}

type rayRenderer struct {
	settings RayTracingSettings
	rayScene
	accel   rayAccel
	effects rayEffects
	failed  bool
	mu      sync.Mutex
	stats   RayTracingStats
}

// InitRayTracing links capture and recording under the existing Drawings
// lock. An unrequested or unsupported device keeps both pointers nil.
func (d *Drawings) InitRayTracing(g *GPUDevice) {
	if !g.LogicalDevice.RayQueriesEnabled() {
		return
	}
	s := rayTracingSettings()
	if !s.ContactShadows && !s.AmbientOcclusion {
		return
	}
	r := &rayRenderer{settings: s}
	d.rays, g.rays = r, r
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
	r.mu.Unlock()
}

func (r *rayRenderer) record(g *GPUDevice, cmd vk.CommandBuffer, key *RenderView, textures []*Texture) {
	if r.failed || !r.pending {
		return
	}
	r.pending = false
	timer := g.beginGPUTiming(cmd, "ray_build")
	top, err := r.accel.build(g, cmd, g.Painter.currentFrame, r.instances)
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
	r.publish(err == nil && top != nil && (r.effects.push.sunlight[3] > 0 || r.effects.push.ao[0] > 0))
}

// Global uniforms are retired only after draining the device, including
// during a resize. Do not release in-flight resources on a recording error.
func (r *rayRenderer) destroy(g *GPUDevice) {
	r.effects.destroy(g)
	r.accel.destroy(g)
	r.failed = false
	r.publish(false)
}
