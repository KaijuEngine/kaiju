package rendering

import (
	"kaijuengine.com/rendering/lighting"
	vc "kaijuengine.com/rendering/vulkan_const"
	"log/slog"
)

// RayTracingCapabilities separates extension advertisement, device
// negotiation, and actual dispatch. A raster-only instance never enables
// the feature probe. Its extension list alone cannot prove feature support.
type RayTracingCapabilities struct {
	// DedicatedVideoBytes is the adapter's dedicated allocation when
	// reported by DXGI. Zero can also mean no dedicated heap was reported.
	DedicatedVideoBytes    uint64 `json:"dedicatedVideoBytes,omitempty"`
	SoftwareGI             bool   `json:"softwareGI"`
	DeviceName             string `json:"deviceName"`
	QueryExtensions        bool   `json:"queryExtensions"`
	PipelineExtension      bool   `json:"pipelineExtension"`
	DeviceRequested        bool   `json:"deviceRequested"`
	PipelineRequested      bool   `json:"pipelineRequested"`
	DeviceEnabled          bool   `json:"deviceEnabled"`
	PipelineEnabled        bool   `json:"pipelineEnabled"`
	IndirectEnabled        bool   `json:"indirectEnabled"`
	FoliageEnabled         bool   `json:"foliageEnabled"`
	ProductionEnabled      bool   `json:"productionEnabled"`
	Forced                 bool   `json:"forced"`
	DriverOverride         string `json:"driverOverride"`
	MaxInstances           uint64 `json:"maxInstances"`
	MaxPrimitives          uint64 `json:"maxPrimitives"`
	MaxDispatchInvocations uint32 `json:"maxDispatchInvocations"`
	RequestedBackend       string `json:"requestedBackend"`
	ActiveBackend          string `json:"activeBackend"`
	Dispatched             bool   `json:"dispatched"`
	FallbackReason         string `json:"fallbackReason"`
}

// These flags occupy the existing device padding. They never require
// retaining any native handles or creating an idle renderer.
type rayNegotiation struct {
	requested, forced, instance, pipeline, blocked bool
	queryAvailable, pipelineAvailable              bool
}

// DXR 1.1 supplies both inline queries and dedicated pipelines. Expose
// its limits through the same capability report as Vulkan.
func (d *GPULogicalDevice) configureDXR(inst *GPUInstance) {
	d.rayNegotiation = rayNegotiation{
		requested: inst.rayRequested, forced: inst.rayForced, instance: true,
		pipeline: inst.requestRayPipeline, blocked: inst.pipelineBlocked,
		queryAvailable: inst.requestRayQueries, pipelineAvailable: inst.requestRayQueries,
	}
	if !inst.requestRayQueries {
		if inst.rayRequested {
			slog.Info("DXR tier 1.1 unavailable, using raster lighting")
		}
		return
	}
	if err := d.backend.EnableDXR(); err != nil {
		slog.Warn("DXR initialization failed, using raster lighting", "error", err)
		return
	}
	d.rayLimits = &rayQueryLimits{MaxInstanceCount: 1 << 24, MaxPrimitiveCount: 1 << 29, MaxGeometryCount: 1 << 24, MinAccelerationStructureScratchOffsetAlignment: 256}
	if inst.requestRayPipeline {
		d.rayPipelineLimits = &rayPipelineLimits{MaxRayDispatchInvocationCount: 1 << 30}
	}
	slog.Info("Enabled DXR 1.1", "pipeline", d.RayPipelineEnabled())
}

type rayOutcome struct {
	backend lighting.RayBackend
	reason  string
}

// Called on the render thread under the stats lock. Do not expose mutable
// pipeline objects or capture state to the automation thread.
func (r *rayRenderer) dispatchOutcome() rayOutcome {
	o := rayOutcome{backend: r.settings.Backend}
	s := &r.stats
	switch {
	case r.failed:
		o.reason = r.failure
	case r.indirectRequested && !r.advanced:
		o.reason = "indirect lighting was not reserved at startup"
	case r.indirectRequested && r.indirectFailed:
		o.reason = r.indirectFailure
	case !r.settings.active():
		o.reason = "ray tracing disabled for this view"
	case !s.Dispatched && s.Instances == 0:
		o.reason = "no eligible geometry in range"
	case !s.Dispatched:
		o.reason = "no eligible lights or receivers"
	case (s.Reflections || s.GlobalIllumination) && !s.DedicatedPipeline && o.backend != lighting.RayBackendQuery:
		if r.indirect.pipelineFailure != "" {
			o.reason = r.indirect.pipelineFailure
		} else if r.indirect.pipeline.handle != nil {
			o.reason = "view exceeds dedicated pipeline dispatch limits"
		}
	}
	return o
}

// RayTracingCapabilities is safe to read from the update thread. It uses
// cached device properties and the latest published primary-view result.
func (g *GPUDevice) RayTracingCapabilities() RayTracingCapabilities {
	p, d := &g.PhysicalDevice, &g.LogicalDevice
	n := d.rayNegotiation
	c := RayTracingCapabilities{
		DeviceName: p.Properties.DeviceName, QueryExtensions: true,
		PipelineExtension: p.IsExtensionSupported(vc.KhrRayTracingPipelineExtensionName),
		DeviceRequested:   n.requested, PipelineRequested: n.pipeline, Forced: n.forced,
		DeviceEnabled: d.RayQueriesEnabled(), PipelineEnabled: d.RayPipelineEnabled(),
		RequestedBackend: "auto", ActiveBackend: "raster",
	}
	if d.backend != nil {
		c.QueryExtensions, c.PipelineExtension = n.queryAvailable, n.pipelineAvailable
		if adapter, ok := d.backend.(interface{ VideoMemory() uint64 }); ok {
			c.DedicatedVideoBytes = adapter.VideoMemory()
		}
	} else {
		for _, ext := range rayQueryExtensions {
			if !p.IsExtensionSupported(ext) {
				c.QueryExtensions = false
				break
			}
		}
	}
	c.SoftwareGI = g.rays != nil && g.rays.software != nil
	if !c.DeviceEnabled && !c.SoftwareGI {
		switch {
		case n.forced && !n.requested:
			c.DriverOverride = "0"
			c.FallbackReason = "ray tracing disabled by KAIJU_RAY_TRACING"
		case !n.requested:
			c.FallbackReason = "ray tracing not requested at startup"
		case d.backend != nil && !n.queryAvailable:
			c.FallbackReason = "DXR tier 1.1 and shader model 6.5 required"
		case !n.instance:
			c.FallbackReason = "Vulkan 1.2 instance unavailable"
		case !c.QueryExtensions:
			c.FallbackReason = "required Vulkan ray query extensions unavailable"
		case !n.queryAvailable:
			c.FallbackReason = "ray query features, commands or limits unavailable"
		default:
			c.FallbackReason = "driver rejected ray query device creation"
		}
		return c
	}
	if d.rayLimits != nil {
		c.MaxInstances, c.MaxPrimitives = d.rayLimits.MaxInstanceCount, d.rayLimits.MaxPrimitiveCount
	}
	if c.PipelineEnabled {
		c.MaxDispatchInvocations = d.rayPipelineLimits.MaxRayDispatchInvocationCount
	}
	r := g.rays
	if r == nil {
		c.FallbackReason = "no ray renderer configured"
		return c
	}
	c.Forced, c.DriverOverride = r.forced, r.driverOverride
	c.IndirectEnabled, c.FoliageEnabled, c.ProductionEnabled = r.advanced, r.foliage, r.production
	r.mu.Lock()
	o := r.outcome
	dispatched, dedicated := r.stats.Dispatched, r.stats.DedicatedPipeline
	indirect := r.stats.Reflections || r.stats.GlobalIllumination
	r.mu.Unlock()
	c.RequestedBackend, c.FallbackReason, c.Dispatched = o.backend.String(), o.reason, dispatched
	switch {
	case !dispatched:
		if c.FallbackReason == "" {
			c.FallbackReason = "no ray dispatch recorded"
		}
	case c.SoftwareGI:
		c.ActiveBackend = "software"
	case dedicated:
		c.ActiveBackend = "pipeline"
	default:
		c.ActiveBackend = "query"
		if indirect && o.backend != lighting.RayBackendQuery && !c.PipelineEnabled && c.FallbackReason == "" {
			switch {
			case n.blocked:
				c.FallbackReason = "dedicated pipeline disabled by KAIJU_RAY_PIPELINE"
			case !n.pipeline:
				c.FallbackReason = "dedicated pipeline not requested at startup"
			case !c.PipelineExtension:
				c.FallbackReason = "dedicated pipeline extension unavailable"
			case !n.pipelineAvailable:
				c.FallbackReason = "dedicated pipeline features, commands or limits unavailable"
			default:
				c.FallbackReason = "driver rejected dedicated pipeline device creation"
			}
		}
	}
	return c
}
