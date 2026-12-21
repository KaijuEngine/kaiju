// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"strings"
	"testing"
)

type dxrProbe struct {
	frameBackend
	supported, rejected bool
	probes, enables     int
}

func (b *dxrProbe) DXRSupported() bool {
	b.probes++
	return b.supported
}

func (b *dxrProbe) EnableDXR() error {
	b.enables++
	if b.rejected {
		return errors.New("no native interfaces")
	}
	return nil
}

func TestDXRNegotiation(t *testing.T) {
	for _, tc := range []struct {
		name, mode, pipeline, reason                     string
		preview, supported, rejected, enabled, dedicated bool
	}{
		{name: "raster", mode: "0", preview: true, supported: true, reason: "disabled"},
		{name: "unsupported", mode: "advanced", reason: "DXR tier"},
		{name: "rejected", mode: "advanced", supported: true, rejected: true, reason: "driver rejected"},
		{name: "contact", mode: "contact", supported: true, enabled: true},
		{name: "query", mode: "advanced", pipeline: "0", supported: true, enabled: true},
		{name: "pipeline", mode: "advanced", supported: true, enabled: true, dedicated: true},
		{name: "editor", preview: true, supported: true, enabled: true, dedicated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("KAIJU_RAY_TRACING", tc.mode)
			t.Setenv("KAIJU_RAY_PIPELINE", tc.pipeline)
			b := &dxrProbe{supported: tc.supported, rejected: tc.rejected}
			g := new(GPUDevice)
			g.LogicalDevice.backend = b
			app := &GPUApplication{RequestRayQueries: tc.preview, requestIndirect: tc.preview}
			var inst GPUInstance
			inst.requestRays(app, b.DXRSupported)
			g.LogicalDevice.configureDXR(&inst)
			d := new(Drawings)
			d.InitRayTracingApplication(g, app)
			c := g.RayTracingCapabilities()
			if c.DeviceEnabled != tc.enabled || c.PipelineEnabled != tc.dedicated || (g.rays != nil) != tc.enabled || !strings.Contains(c.FallbackReason, tc.reason) {
				t.Fatalf("unexpected capabilities %+v", c)
			}
			if (b.probes > 0) != c.DeviceRequested || (b.enables > 0) != (tc.enabled || tc.rejected) {
				t.Fatalf("unexpected DXR negotiation %d probes, %d device requests", b.probes, b.enables)
			}
			if tc.enabled && (c.MaxInstances == 0 || c.MaxPrimitives == 0 || (c.MaxDispatchInvocations > 0) != tc.dedicated) {
				t.Fatalf("missing DXR limits %+v", c)
			}
		})
	}
}
