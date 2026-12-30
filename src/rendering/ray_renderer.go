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
	SoftwareGI bool
	// BLASCompactions counts compact copies recorded in this frame.
	// CompactionBytes is temporary storage awaiting the copy slot fence.
	BLASCompactions int
	CompactionBytes uint64
	// RetirementBytes counts fence-cleared storage awaiting driver release.
	RetirementBytes uint64
	// WarmHits counts static BLAS restored after their final slot retired.
	// WarmBytes is the idle portion of AccelerationBytes.
	WarmHits                                                    int
	WarmBytes                                                   uint64
	Reflections, GlobalIllumination, DedicatedPipeline          bool
	Materials                                                   int
	MaterialBytes, IndirectHistoryBytes, IndirectOutputBytes    uint64
	BLASCount, BLASBuilds, TLASBuilds, Instances                int
	AccelerationBytes, OutputBytes                              uint64
	Dispatched                                                  bool
	ContactShadows, AmbientOcclusion                            bool
	DirectionalShadows, LocalShadows, Denoised                  bool
	LocalLights, AnimatedInstances, BLASRefits, MaskedInstances int
	HistoryBytes, MaskBytes                                     uint64
	// MotionReprojection reports that the denoiser had both per-receiver
	// motion and valid history. Individual taps may still be rejected.
	MotionReprojection bool
	// TraceWidth and TraceHeight exclude unused rows and columns when
	// temporal upscaling is active. OutputBytes reports the full allocation.
	TraceWidth, TraceHeight     uint32
	SurfaceWidth, SurfaceHeight uint32
	GIQuality                   string
}

func (s *RayTracingStats) surfaceStats(settings RayTracingSettings) {
	if s.GlobalIllumination {
		s.SurfaceWidth, s.SurfaceHeight = settings.surfaceExtent(s.TraceWidth, s.TraceHeight)
		s.GIQuality = settings.GIQuality
		if s.GIQuality == "" {
			s.GIQuality = "medium"
		}
	}
}

type rayRenderer struct {
	software                    *softwareRayScene
	defaults                    RayTracingSettings
	production, forced, foliage bool
	advanced, indirectFailed    bool
	indirectRequested           bool
	driverOverride              string
	failure, indirectFailure    string
	materials                   rayMaterials
	indirect                    rayIndirect
	target                      *RenderTarget
	view                        *RenderView
	revision                    uint64
	inFlight                    uint16
	indirectSlots               uint16
	settings                    RayTracingSettings
	rayScene
	accel   rayAccel
	masks   rayMasks
	effects rayEffects
	failed  bool
	mu      sync.Mutex
	stats   RayTracingStats
	outcome rayOutcome
}

// InitRayTracing links capture and recording under the existing Drawings
// lock. An unrequested or unsupported device keeps both pointers nil.
func (d *Drawings) InitRayTracing(g *GPUDevice) {
	d.InitRayTracingProfiles(g, false)
}

// InitRayTracingProfiles also permits changes to settings between stages.
func (d *Drawings) InitRayTracingProfiles(g *GPUDevice, profiles bool) {
	d.InitRayTracingApplication(g, &GPUApplication{RequestRayQueries: profiles, requestIndirect: profiles})
}

// InitRayTracingApplication keeps hit data capture off for shadow-only games.
func (d *Drawings) InitRayTracingApplication(g *GPUDevice, app *GPUApplication) {
	s := rayTracingSettings()
	override := os.Getenv("KAIJU_RAY_TRACING")
	forced := override != ""
	profiles := app.RequestRayQueries && !forced
	if !s.active() && !profiles {
		return
	}
	advanced := s.indirect() || (profiles && app.requestIndirect)
	software := !g.LogicalDevice.RayQueriesEnabled() || g.LogicalDevice.backend == nil && os.Getenv("KAIJU_GI_SOFTWARE") == "1"
	if software && (g.LogicalDevice.backend != nil || !s.GlobalIllumination && !(profiles && app.requestIndirect)) {
		return
	}
	r := &rayRenderer{settings: s, defaults: s, forced: forced, advanced: advanced,
		production: advanced || profiles || s.DirectionalShadows || s.LocalShadows, foliage: profiles || s.Foliage}
	r.driverOverride = override
	if software {
		limits := &g.PhysicalDevice.Properties.Limits
		if limits.MaxPerStageDescriptorStorageBuffers < 8 || limits.MaxDescriptorSetStorageBuffers < 8 ||
			!g.PhysicalDevice.FindGraphicsFamiliy().IsCompute {
			return
		}
		r.software = new(softwareRayScene)
		r.settings = softwareGISettings(s)
		slog.Info("Surface GI using compute traversal")
	}
	r.outcome.backend = s.Backend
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
	if r.software != nil {
		settings = softwareGISettings(settings)
		if display := v.Options.viewportDisplay(); !r.forced && display != nil && display.stageEditing {
			settings = RayTracingSettings{}
		}
	}
	if v.Options.ActiveProbeField() != nil {
		settings.GlobalIllumination = false
	}
	indirectRequested := settings.indirect()
	if !r.advanced || r.indirectFailed {
		settings.Reflections, settings.GlobalIllumination = false, false
	}
	if r.settings != settings || r.indirectRequested != indirectRequested || r.view != v.Key() || r.target != v.Target() || r.revision != v.Options.temporalRevision {
		r.indirectRequested = indirectRequested
		r.effects.resetHistory()
		r.indirect.resetHistory()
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
			r.outcome = r.dispatchOutcome()
			r.mu.Unlock()
		}
	}
	return settings.active()
}

// Switching a live preview or stage to raster lighting must not stall the
// graphics queue. Retire the old scene once each slot has passed its fence
// and submitted a frame without ray commands.
func (r *rayRenderer) submitted(g *GPUDevice) {
	r.accel.retirement.submitted()
	r.effects.submitted()
	r.indirect.submitted()
	if r.inFlight != 0 && !r.settings.active() {
		r.inFlight &^= 1 << g.Painter.currentFrame
		if r.inFlight == 0 {
			// A failed indirect-only pass should not enter a retry loop
			// every time its last slot retires. Resize still retries it.
			failed := r.indirectFailed
			r.destroy(g)
			r.indirectFailed = failed
		}
	} else if r.indirectSlots != 0 && !r.settings.indirect() {
		// A shadow-only stage can keep the shared acceleration structures
		// while releasing the indirect history and material atlas.
		r.indirectSlots &^= 1 << g.Painter.currentFrame
		if r.indirectSlots == 0 {
			r.indirect.destroy(g)
			r.materials.destroy(g)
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

func (r *rayRenderer) publish(dispatched, indirect bool) {
	s := r.accel.stats
	r.mu.Lock()
	r.stats = RayTracingStats{
		BLASCompactions: s.BLASCompactions, CompactionBytes: s.CompactionBytes,
		RetirementBytes: s.RetirementBytes,
		WarmHits:        s.WarmHits, WarmBytes: s.WarmBytes,
		BLASCount: s.BLASCount, BLASBuilds: s.BLASBuilds, TLASBuilds: s.TLASBuilds,
		Instances: s.Instances, AccelerationBytes: s.Bytes, Dispatched: dispatched || indirect,
	}
	if r.effects.output != nil {
		r.stats.OutputBytes = uint64(r.effects.output.capacity)
	}
	r.stats.ContactShadows = dispatched && r.effects.push.sunlight[3] > 0
	r.stats.AmbientOcclusion = dispatched && r.effects.push.ao[0] > 0
	r.stats.DirectionalShadows = dispatched && r.effects.directional
	r.stats.LocalShadows = dispatched && r.effects.local
	r.stats.Denoised = dispatched && r.effects.filtered
	r.stats.MotionReprojection = dispatched && r.effects.motionReprojection
	r.stats.AnimatedInstances, r.stats.BLASRefits = s.AnimatedInstances, s.BLASRefits
	r.stats.MaskedInstances, r.stats.MaskBytes = r.masks.count, uint64(len(r.masks.words))*4
	if dispatched {
		r.stats.TraceWidth, r.stats.TraceHeight = r.effects.region.ImageExtent.Width, r.effects.region.ImageExtent.Height
		r.stats.LocalLights, r.stats.HistoryBytes = r.effects.lightCount, r.effects.historyBytes
	}
	if indirect {
		r.stats.SoftwareGI = r.software != nil
		r.stats.TraceWidth, r.stats.TraceHeight = r.indirect.region.ImageExtent.Width, r.indirect.region.ImageExtent.Height
		r.stats.Reflections, r.stats.GlobalIllumination = r.settings.Reflections, r.settings.GlobalIllumination
		r.stats.surfaceStats(r.settings)
		r.stats.DedicatedPipeline = r.indirect.pipelineActive
		r.stats.Denoised = r.stats.Denoised || r.indirect.filtered
		r.stats.MotionReprojection = r.stats.MotionReprojection || r.indirect.motionReprojection
		r.stats.Materials, r.stats.MaterialBytes = r.materials.count, r.materials.bytes
		r.stats.IndirectHistoryBytes = r.indirect.historyBytes
		if r.indirect.output != nil {
			r.stats.IndirectOutputBytes = uint64(r.indirect.output.capacity)
		}
	}
	r.outcome = r.dispatchOutcome()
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
	var top vk.AccelerationStructureKHR
	var err error
	if r.software != nil {
		err = r.software.upload(g, g.Painter.currentFrame, r.instances)
	} else {
		top, err = r.accel.build(g, cmd, g.Painter.currentFrame, r.instances)
	}
	hasScene := top != 0 || r.software != nil && r.accel.stats.Instances > 0
	if err == nil && hasScene {
		err = r.masks.upload(g, g.Painter.currentFrame)
	}
	var indirectErr error
	if err == nil && hasScene && r.settings.indirect() {
		r.indirectSlots |= 1 << g.Painter.currentFrame
		indirectErr = r.materials.upload(g, g.Painter.currentFrame, r.instances)
	}
	timer.end()
	visibility, indirect := false, false
	if err == nil && top != 0 && r.settings.visibility() {
		timer = g.beginGPUTiming(cmd, "ray_effects")
		err = r.effects.record(g, cmd, key, textures, top, r.settings)
		timer.end()
		visibility = err == nil && r.effects.dispatched
	}
	if err == nil && indirectErr == nil && hasScene && r.settings.indirect() {
		timer = g.beginGPUTiming(cmd, "ray_indirect")
		indirectErr = r.indirect.record(g, cmd, key, textures, top, r.settings)
		timer.end()
		indirect = indirectErr == nil && r.indirect.dispatched
	}
	if indirectErr != nil {
		slog.Warn("Ray reflections and GI unavailable, preserving direct lighting", "error", indirectErr)
		r.indirectFailed = true
		r.indirectFailure = "indirect dispatch failed: " + indirectErr.Error()
	}
	if err != nil {
		slog.Warn("Ray queries unavailable, keeping raster lighting", "error", err)
		r.failed = true
		r.failure = "ray dispatch failed: " + err.Error()
	}
	r.publish(visibility, indirect)
}

// Global uniforms are retired only after draining the device, including
// during a resize. Do not release in-flight resources on a recording error.
func (r *rayRenderer) destroy(g *GPUDevice) {
	r.pending = false
	r.inFlight = 0
	r.indirectSlots = 0
	r.effects.destroy(g)
	r.indirect.destroy(g)
	r.materials.destroy(g)
	r.accel.destroy(g)
	if r.software != nil {
		r.software.destroy(g)
	}
	r.masks.destroy(g)
	r.failed, r.indirectFailed = false, false
	r.failure = ""
	r.publish(false, false)
}
