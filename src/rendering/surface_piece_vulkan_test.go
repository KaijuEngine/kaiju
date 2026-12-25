//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"math"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/incident"
)

func exposedFixture(t *testing.T) charts.PieceAtlas {
	t.Helper()
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []charts.Placement{
		{Positions: []matrix.Vec3{{-.5, -.5, 0}, {.5, -.5, 0}, {0, .5, 0}}, Indices: []uint32{0, 1, 2}},
		{Positions: []matrix.Vec3{{-1, -1, -1}, {1, -1, -1}, {1, 1, -1}, {-1, 1, -1}, {-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}},
			Indices: []uint32{0, 2, 1, 0, 3, 2, 4, 5, 6, 4, 6, 7, 0, 4, 7, 0, 7, 3, 1, 2, 6, 1, 6, 5, 0, 1, 5, 0, 5, 4, 3, 7, 6, 3, 6, 2}},
	}
	l, err := charts.BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := charts.BuildExposedPieceAtlas(parts, l)
	if err != nil || a.ExteriorBytes() == 0 || a.Rects[a.Regions.Roots[0]] != (charts.PieceRect{}) {
		t.Fatal("missing buried receiver", err)
	}
	return a
}

func TestRasterCentreDirectory(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []charts.Placement{{Positions: []matrix.Vec3{{0, 0, 0}, {0, 0, 1}, {1, 0, 0}}, Indices: []uint32{0, 1, 2}}}
	h, err := centreHeaders(parts, 1)
	if err != nil {
		t.Fatal(err)
	}
	if h[0][0] != 0x43454e31 || h[0][6] != math.Float32bits(1) || h[0][10] != 24 || h[0][11] != 0 || math.Float32frombits(h[0][12]) <= 0 || math.Float32frombits(h[0][13]) >= 1 {
		t.Fatal("missing z tangent or invalid open interval", h)
	}
	if _, err = centreHeaders(parts, 2); err == nil {
		t.Fatal("incorrect face count")
	}
	if _, err = centreHeaders(parts, 10000); err == nil {
		t.Fatal("allocation budget")
	}
	a := exposedFixture(t)
	n := len(a.Axes)
	base := make([]uint32, 12*n+len(a.Regions.Nodes)+3*len(a.Rects))
	extra := make([]uint32, centreHeaderWords*n+a.BandWords())
	if err = writePieceTables(base, &a); err != nil {
		t.Fatal(err)
	}
	if writeBandTables(base, extra, &a, h) == nil {
		t.Fatal("short centre directory")
	}
	centres := make([]centreHeader, n)
	centres[n-1] = h[0]
	if err = writeBandTables(base, extra, &a, centres); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		at := 12 * i
		tag := base[at+7]
		if tag>>30 != 1 || base[at+3] != ^uint32(0) {
			t.Fatal("invalid extended root")
		}
		off := at + int(tag&0x3fffffff) - len(base)
		if off != i*centreHeaderWords || extra[off] != a.Regions.Roots[i] || extra[off+1] != uint32(12*n-at) || extra[off+2] != 0 || extra[off+4] != centres[i][0] {
			t.Fatal("invalid packed directory", i)
		}
	}
}

func TestIntervalSelectors(t *testing.T) {
	for _, s := range []SurfaceChartCheck{SurfaceChartIntervals, SurfaceChartTile, SurfaceChartTilePages, SurfaceChartTileDemand, SurfaceChartDeviceIntervals, SurfaceChartFlux, SurfaceChartBands} {
		if !s.guardedPieces() || !s.usesPieces() || !s.usesTransfer() || s.usesVisible() {
			t.Fatalf("interval selector %v bypasses guarded transport", s)
		}
	}
}

func TestExposedPieceTables(t *testing.T) {
	a := exposedFixture(t)
	if !SurfaceChartExposed.usesPieces() || !SurfaceChartExposed.usesTransfer() || SurfaceChartExposed.usesVisible() {
		t.Fatal("unexpected selector")
	}
	start := 12*len(a.Axes) + len(a.Regions.Nodes)
	dst := make([]uint32, start+3*len(a.Rects))
	for i := range dst {
		dst[i] = ^uint32(0)
	}
	if err := writePieceTables(dst, &a); err != nil {
		t.Fatal(err)
	}
	for i, r := range a.Rects {
		w := dst[start+3*i:]
		if r.W == 0 {
			if w[0]|w[1]|w[2] != 0 {
				t.Fatal("empty rectangle acquired texels", i)
			}
		} else if w[1] != uint32(r.W)|uint32(r.H)<<16 {
			t.Fatal("size changed", i)
		}
	}
	if writePieceTables(dst[:len(dst)-1], &a) == nil {
		t.Fatal("truncated table accepted")
	}
	key := a.Regions.Roots[0]
	a.Rects[key] = charts.PieceRect{W: 1}
	if writePieceTables(dst, &a) == nil {
		t.Fatal("partial rectangle accepted")
	}
	a.Rects[key] = charts.PieceRect{}
	a.ExteriorGuard = charts.ExteriorGuard{}
	if writePieceTables(dst, &a) == nil {
		t.Fatal("unproven empty rectangle accepted")
	}
}

// Repeated frames exercise the same prepare and ready checks as a stationary
// draw. No GPU handles, submissions or device allocations are involved.
func TestExposedPiecePublication(t *testing.T) {
	atlas := exposedFixture(t)
	g := new(GPUDevice)
	g.stationary.enabled = true
	transfer := &surfaceTransfer{device: &deviceTransfer{}, width: 512, height: 512, exterior: &atlas.ExteriorGuard}
	s := &surfaceGPU{transfer: transfer, scene: &surfaceSnapshotGI{}, chart: &chartGPU{pieces: true}, settings: SurfaceGISettings{Mode: SurfaceGILive, ChartCheck: SurfaceChartExposed, Directions: 32}}
	state := &globalUniformBufferSet{surface: s}
	u := &GlobalShaderData{View: matrix.Mat4Identity()}
	u.Projection.Perspective(matrix.Deg2Rad(60), 16./9, .05, 40)
	state.mapped[g.Painter.currentFrame] = unsafe.Pointer(u)
	var lights SurfaceSources
	lights.count = 1
	lights.values[0] = incident.Source{Kind: incident.PointSource, Constant: 1, Radiance: matrix.Vec3One(), Position: matrix.Vec3{2, 0, 0}}
	view := RenderViewFrame{View: newRenderView(RenderViewOptions{}, 0), surface: s.scene, surfaceSources: &lights}
	view.Options.surfaceGI = s.settings
	check := func(z matrix.Float, ready bool, revision uint64) {
		t.Helper()
		u.View[14] = -z
		u.CameraPosition[2] = z
		u.SceneIndirect[2] = 1
		g.prepareSurfaceBlocks(state, view, LightsForRender{}, nil)
		stats := view.View.SurfaceGIStats()
		if state.surface != s || s.ready != ready || s.revision != revision || (stats.Fallback == "") != ready || (u.SceneIndirect[2] == 0) != ready {
			t.Fatalf("view z=%v ready=%t rev=%d fallback=%s", z, s.ready, s.revision, stats.Fallback)
		}
	}
	check(2, true, 1)
	*transfer.submitted = true
	check(2, true, 1)
	check(0, false, 1)
	check(1.075, false, 1) // Vulkan near plane intersects despite nominal .05
	check(2, true, 1)
	lights.values[0].Position = matrix.Vec3{}
	check(2, false, 1)
	lights.values[0].Position = matrix.Vec3{3, 0, 0}
	check(2, true, 2)
	lights.count = 0
	check(2, true, 3)
	u.Projection[8] = matrix.Float(math.NaN())
	check(2, false, 3)
	u.Projection[8] = .0001
	check(2, true, 3)
	u.View[0] = 0
	check(2, false, 3)
	u.View[0] = 1
	transfer.exterior = nil
	check(2, false, 3)
}
