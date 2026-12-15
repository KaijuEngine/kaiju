package rendering

import (
	"strings"
	"testing"

	"kaijuengine.com/rendering/lighting"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func rayReportDevice() *GPUDevice {
	g := new(GPUDevice)
	g.PhysicalDevice.Properties.DeviceName = "Test GPU"
	for _, name := range rayQueryExtensions {
		g.PhysicalDevice.Extensions = append(g.PhysicalDevice.Extensions, GPUPhysicalDeviceExtension{Name: name})
	}
	g.PhysicalDevice.Extensions = append(g.PhysicalDevice.Extensions,
		GPUPhysicalDeviceExtension{Name: vc.KhrRayTracingPipelineExtensionName})
	return g
}

func TestRayCapabilitiesRaster(t *testing.T) {
	g := rayReportDevice()
	if n := testing.AllocsPerRun(100, func() {
		c := g.RayTracingCapabilities()
		if c.DeviceName != "Test GPU" || !c.QueryExtensions || !c.PipelineExtension ||
			c.DeviceEnabled || c.DeviceRequested || c.PipelineEnabled || c.PipelineRequested ||
			c.ActiveBackend != "raster" || c.Dispatched || !strings.Contains(c.FallbackReason, "not requested") {
			t.Fatal(c)
		}
	}); n != 0 || g.rays != nil {
		t.Fatal("raster inspection allocated or created a renderer", n)
	}
	n := &g.LogicalDevice.rayNegotiation
	n.forced = true
	if c := g.RayTracingCapabilities(); !c.Forced || c.DriverOverride != "0" {
		t.Fatal(c)
	}
	n.requested = true
	if c := g.RayTracingCapabilities(); !c.DeviceRequested || !strings.Contains(c.FallbackReason, "1.2") {
		t.Fatal(c)
	}
	n.instance = true
	if c := g.RayTracingCapabilities(); !strings.Contains(c.FallbackReason, "features") {
		t.Fatal(c)
	}
	n.queryAvailable = true
	if c := g.RayTracingCapabilities(); !strings.Contains(c.FallbackReason, "driver rejected") {
		t.Fatal(c)
	}
	g.PhysicalDevice.Extensions = nil
	if c := g.RayTracingCapabilities(); c.QueryExtensions || c.PipelineExtension || !strings.Contains(c.FallbackReason, "extensions") {
		t.Fatal(c)
	}
}

func TestRayCapabilitiesBackendSwitch(t *testing.T) {
	g := rayReportDevice()
	n := &g.LogicalDevice.rayNegotiation
	n.requested, n.instance, n.pipeline = true, true, true
	g.LogicalDevice.rayLimits = &rayQueryLimits{MaxInstanceCount: 42, MaxPrimitiveCount: 19}
	r := &rayRenderer{advanced: true, foliage: true, production: true}
	g.rays = r
	view := &RenderViewFrame{}
	p, _ := lighting.RayTracingPreset("advanced")
	p.Backend = lighting.RayBackendPipeline
	view.Options.Lighting.RayTracing = p
	if !r.selectSettings(view) || r.settings.Backend != p.Backend {
		t.Fatal(r.settings)
	}
	r.publish(true, true)
	if c := g.RayTracingCapabilities(); c.RequestedBackend != "pipeline" || c.ActiveBackend != "query" ||
		!c.DeviceEnabled || !c.IndirectEnabled || !c.FoliageEnabled || !c.ProductionEnabled ||
		c.MaxInstances != 42 || c.MaxPrimitives != 19 || !strings.Contains(c.FallbackReason, "features") {
		t.Fatal(c)
	}
	n.pipelineAvailable = true
	if c := g.RayTracingCapabilities(); !strings.Contains(c.FallbackReason, "driver rejected") {
		t.Fatal(c)
	}
	n.blocked = true
	if c := g.RayTracingCapabilities(); !strings.Contains(c.FallbackReason, "KAIJU_RAY_PIPELINE") {
		t.Fatal(c)
	}
	n.blocked = false
	g.LogicalDevice.rayPipelineLimits = &rayPipelineLimits{MaxRayDispatchInvocationCount: 1024}
	r.indirect.pipelineFailure = "test shader failure"
	r.publish(true, true)
	if c := g.RayTracingCapabilities(); !c.PipelineEnabled || c.ActiveBackend != "query" || c.FallbackReason != r.indirect.pipelineFailure {
		t.Fatal(c)
	}
	r.indirect.pipelineFailure = ""
	r.indirect.pipelineActive = true
	r.publish(true, true)
	if c := g.RayTracingCapabilities(); c.ActiveBackend != "pipeline" || c.FallbackReason != "" || c.MaxDispatchInvocations != 1024 {
		t.Fatal(c)
	}
	view.Options.Lighting.RayTracing.Backend = lighting.RayBackendQuery
	r.indirect.ready = true
	if !r.selectSettings(view) || r.indirect.ready {
		t.Fatal("backend switch retained temporal history")
	}
	r.indirect.pipelineActive = false
	r.publish(true, true)
	if c := g.RayTracingCapabilities(); c.ActiveBackend != "query" || c.RequestedBackend != "query" || c.FallbackReason != "" {
		t.Fatal(c)
	}
	r.publish(false, false)
	if c := g.RayTracingCapabilities(); c.Dispatched || !strings.Contains(c.FallbackReason, "geometry") {
		t.Fatal(c)
	}
	r.indirectFailed, r.indirectFailure = true, "test material failure"
	r.publish(true, false)
	if c := g.RayTracingCapabilities(); !c.Dispatched || c.FallbackReason != r.indirectFailure {
		t.Fatal(c)
	}
	r.failed, r.failure = true, "test build failure"
	r.publish(false, false)
	if c := g.RayTracingCapabilities(); c.Dispatched || c.FallbackReason != r.failure {
		t.Fatal(c)
	}
}

func TestRayCapabilitiesConcurrentPublish(t *testing.T) {
	g := rayReportDevice()
	g.LogicalDevice.rayLimits = &rayQueryLimits{}
	r := &rayRenderer{advanced: true}
	g.rays = r
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 1000 {
			r.settings.Reflections = true
			r.settings.Backend = lighting.RayBackendQuery
			r.publish(false, i%2 == 0)
		}
	}()
	for range 1000 {
		c := g.RayTracingCapabilities()
		if (c.ActiveBackend == "query") != c.Dispatched {
			t.Fatal("inconsistent snapshot", c)
		}
	}
	<-done
}
