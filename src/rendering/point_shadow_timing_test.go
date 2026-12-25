// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"
	"time"
)

func TestPointShadowFaceTiming(t *testing.T) {
	// Exercise both cube slots followed by a real directional pass using
	// the same render pass. Timestamp pairs intentionally overlap.
	var pass RenderPass
	pass.construction.Name = "light_offscreen"
	timer := &gpuTimer{validBits: 64, period: 1}
	slot := &timer.slots[0]
	const faces = MaxPointShadowMaps * cubeMapSides
	slot.count = faces + 1
	for i := range slot.count {
		timer.values[2*i] = uint64(i * 2)
		timer.values[2*i+1] = uint64(i*2 + 3)
	}
	run := func() {
		for i := range faces {
			selector := (i/cubeMapSides+1)<<3 | i%cubeMapSides
			slot.names[i] = pass.timingName(selector)
		}
		slot.names[faces] = pass.timingName(0)
		timer.publish(slot)
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("point shadow timings allocated %g times", n)
	}
	got := timer.latest
	if got.Count != faces+1 || got.Dropped != 0 || got.Duration != (2*faces+3)*time.Nanosecond {
		t.Fatalf("incorrect frame span or pass count: %+v", got)
	}
	for i, p := range got.Passes[:faces] {
		if p.Name != "point_shadow" || p.Duration != 3*time.Nanosecond {
			t.Fatalf("missing face %d: %+v", i, p)
		}
	}
	if got.Passes[faces].Name != "light_offscreen" {
		t.Fatal("point label leaked into the directional pass")
	}
}

func TestPointShadowFaceStatistics(t *testing.T) {
	var pass RenderPass
	var shader Shader
	var pool gpuStatisticsPool
	var slot gpuStatisticsSlot
	pass.construction.Name = "light_offscreen"
	// Each cube face records a solid and a masked draw range. Directional
	// cascades in the same query slot must retain only their own counts.
	add := func(face int, fragments uint64) {
		pass.queries.setPass(pass.timingName(face))
		if face != 0 && pass.queries.cascade != 0 {
			t.Fatalf("point face %d inherited a directional cascade", face)
		}
		for j, name := range [...]string{"depth.frag.spv", "depth_masked.frag.spv"} {
			shader.data.Fragment = name
			i := slot.sample.Queries
			slot.classes[i] = pass.statisticsClass(&shader, true, false)
			slot.cascades[i] = pass.queries.cascade
			pool.values[i][3] = fragments << j
			slot.sample.Queries++
		}
	}
	add(0, 10)
	for face := range cubeMapSides {
		add(8|face, 1)
	}
	pass.construction.Name = "light_offscreen_csm2"
	add(0, 20)
	pool.sum(&slot)
	s := slot.sample
	if s.PointShadowSolid.Fragment != 6 || s.PointShadowMasked.Fragment != 12 ||
		s.ShadowSolid.Fragment != 30 || s.ShadowMasked.Fragment != 60 ||
		s.Cascades[0].Solid.Fragment != 10 || s.Cascades[0].Masked.Fragment != 20 ||
		s.Cascades[2].Solid.Fragment != 20 || s.Cascades[2].Masked.Fragment != 40 {
		t.Fatalf("mixed point and directional counts: %+v", s)
	}
}
