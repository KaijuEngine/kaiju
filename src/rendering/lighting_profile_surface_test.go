// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"kaijuengine.com/rendering/lighting"
	"testing"
)

func TestProfileSurfaceGI(t *testing.T) {
	p, err := lighting.Preset("balanced")
	if err != nil {
		t.Fatal(err)
	}
	v := newRenderView(RenderViewOptions{Lighting: p}, 0)
	if v.Options().surfaceGI != (SurfaceGISettings{}) {
		t.Fatal("legacy profile enabled GI")
	}
	p.SurfaceGI = lighting.SurfaceGI{Version: lighting.SurfaceGIVersion, Orders: 16, Temporal: true, GuideOpenings: true}
	if err := v.SetLighting(p); err != nil {
		t.Fatal(err)
	}
	opt := v.Options()
	s := opt.surfaceGI
	if s.Mode != SurfaceGILive || s.Orders != 16 || !s.TemporalPropagation || !s.GuideOpenings || !s.Adaptive || !s.CompactDonors {
		t.Fatalf("profile mismatch %+v", s)
	}
	candidate := latticeFixture(6)
	candidate.settings = s
	if err := candidate.build(); err != nil {
		t.Fatal(err)
	}
	bad := p
	bad.SurfaceGI.Orders = 17
	if v.SetLighting(bad) == nil || v.Options().surfaceGI != s || v.Options().temporalRevision != opt.temporalRevision {
		t.Fatal("invalid setting was not atomic")
	}
	p.SurfaceGI.IndirectOnly = true
	if err := v.SetLighting(p); err != nil || v.Options().surfaceGI.Mode != SurfaceGIIndirect {
		t.Fatal("debug profile", err)
	}
	p.SurfaceGI = lighting.SurfaceGI{}
	if err := v.SetLighting(p); err != nil || v.Options().surfaceGI != (SurfaceGISettings{}) {
		t.Fatal("profile disable", err)
	}
	v.SetSurfaceGI(SurfaceGISettings{Mode: SurfaceGILookup})
	p.Detail = .2
	if err := v.SetLighting(p); err != nil || v.Options().surfaceGI.Mode != SurfaceGILookup {
		t.Fatal("unrelated profile edit", err)
	}
}

func TestSurfaceGIStatsFrameOwnership(t *testing.T) {
	p := lighting.Default().Default
	p.SurfaceGI = p.SurfaceGI.WithOrders(16)
	v := newRenderView(RenderViewOptions{Lighting: p}, 0)
	first := newRenderViewFrame(v)
	stats := SurfaceGIStats{Orders: 16, Sites: 4, Updates: 1}
	v.publishSurfaceGIStats(&first.Options, stats)
	if request, got := v.SurfaceGIStatus(); request != p.SurfaceGI || got.Applied != request || got.Sites != 4 {
		t.Fatal("missing current result", request, got)
	}
	p.SurfaceGI.Temporal = true
	if err := v.SetLighting(p); err != nil || v.SurfaceGIStats() != (SurfaceGIStats{}) {
		t.Fatal("same-order change kept the old field", err)
	}
	second := newRenderViewFrame(v)
	v.publishSurfaceGIStats(&second.Options, SurfaceGIStats{Fallback: "allocation failed"})
	v.publishSurfaceGIStats(&first.Options, stats)
	if got := v.SurfaceGIStats(); got.Applied != p.SurfaceGI || got.Fallback != "allocation failed" {
		t.Fatal("old submission hid current failure", got)
	}
	p.SurfaceGI.Temporal = false
	if err := v.SetLighting(p); err != nil {
		t.Fatal(err)
	}
	v.publishSurfaceGIStats(&first.Options, stats)
	if got := v.SurfaceGIStats(); got != (SurfaceGIStats{}) {
		t.Fatal("first frame resurfaced on return to same settings", got)
	}
	current := newRenderViewFrame(v)
	v.publishSurfaceGIStats(&current.Options, stats)
	v.setOptions(first.Options)
	v.publishSurfaceGIStats(&current.Options, stats)
	if got := v.SurfaceGIStats(); got != (SurfaceGIStats{}) {
		t.Fatal("reused view accepted an earlier frame", got)
	}
	// Explicit diagnostic modes are allowed but cannot satisfy a live profile.
	diagnostic := first.Options.surfaceGI
	diagnostic.Mode = SurfaceGILookup
	v.SetSurfaceGI(diagnostic)
	frame := newRenderViewFrame(v)
	v.publishSurfaceGIStats(&frame.Options, stats)
	if got := v.SurfaceGIStats(); got.Applied.Enabled() || got.Sites != 4 {
		t.Fatal("unexpected diagnostic result", got)
	}
	v.SetSurfaceGI(SurfaceGISettings{})
	v.publishSurfaceGIStats(&frame.Options, stats)
	if got := v.SurfaceGIStats(); got != (SurfaceGIStats{}) {
		t.Fatal("disabled view accepted an earlier frame", got)
	}
}
