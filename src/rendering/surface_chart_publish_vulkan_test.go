// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestChartPublication(t *testing.T) {
	limits := GPUPhysicalDeviceLimits{MaxComputeWorkGroupCount: [3]uint32{2, 1, 1}, MaxComputeWorkGroupSize: [3]uint32{64, 1, 1}, MaxComputeWorkGroupInvocations: 64, MaxStorageBufferRange: 65*12 + 32}
	p := chartPublication{indices: make([]uint32, 65), values: [][4]float32{{0, .25, 0, 1}, {1, 2, 65504, 1}}}
	p.indices[0] = 2
	p.indices[64] = 1
	if err := p.validate(65, true, limits); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, p.bytes())
	p.encode(buf)
	for i, v := range map[int]uint32{0: 2, 1: 0, 64: 1, 65: 0, 66: math.Float32bits(.25), 68: math.Float32bits(1), 71: math.Float32bits(65504), 72: math.Float32bits(1)} {
		if got := binary.LittleEndian.Uint32(buf[4*i:]); got != v {
			t.Fatalf("word %d = %x, want %x", i, got, v)
		}
	}
	if p.validate(65, false, limits) == nil || p.validate(64, true, limits) == nil {
		t.Fatal("invalid queue or dimensions")
	}
	for i := range 4 {
		l := limits
		switch i {
		case 0:
			l.MaxStorageBufferRange--
		case 1:
			l.MaxComputeWorkGroupCount[0]--
		case 2:
			l.MaxComputeWorkGroupSize[0]--
		case 3:
			l.MaxComputeWorkGroupInvocations--
		}
		if p.validate(65, true, l) == nil {
			t.Fatalf("missed limit %d", i)
		}
	}
	p.indices[33] = 3
	if p.validate(65, true, limits) == nil {
		t.Fatal("missing source")
	}
	p.indices[33] = 0
	for _, v := range [][4]float32{{-1, 0, 0, 0}, {0, 65505, 0, 1}, {0, 0, float32(math.NaN()), 1}, {0, 0, 0, 1.1}, {0, float32(math.Inf(1)), 0, 1}} {
		p.values[0] = v
		if p.validate(65, true, limits) == nil {
			t.Fatal("invalid irradiance", v)
		}
	}
	for _, mode := range []SurfaceChartCheck{SurfaceChartComputeZero, SurfaceChartComputePlacement} {
		s := testChartScene()
		s.settings.ChartCheck = mode
		if err := s.prepareChartData(&GPUDevice{}, testChartBlock); err == nil || s.ready || s.chartTexture != nil || s.chart == nil || s.stats.Sites == 0 {
			t.Fatal("invalid publication without GPU", mode, err)
		}
	}
}
