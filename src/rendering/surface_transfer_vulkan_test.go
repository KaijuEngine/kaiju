//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"math"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestIntervalIndirectView(t *testing.T) {
	for c := SurfaceChartOff; c <= SurfaceChartBands; c++ {
		want := c == SurfaceChartDeviceIntervals || c == SurfaceChartFlux || c == SurfaceChartBands
		if c.supportsIntervalDiagnostic() != want || want && (!c.usesTransfer() || c.tileInput()) {
			t.Fatal("diagnostic shader contract", c)
		}
	}
	for _, mode := range []SurfaceGIMode{SurfaceGILive, SurfaceGIIndirect} {
		g, state := new(GPUDevice), new(globalUniformBufferSet)
		u := new(GlobalShaderData)
		state.mapped[0] = unsafe.Pointer(u)
		state.request.shafts = true
		u.SceneIndirect[2], u.SceneSun[3], u.Atmosphere.Fog[0] = 2, 4, 1
		u.Atmosphere.Controls[0], u.Atmosphere.Controls[2] = 1, 2
		g.publishSurfaceLighting(state, mode)
		a := chartGPU{pieces: true, indirectOnly: mode == SurfaceGIIndirect}
		if mode == SurfaceGIIndirect {
			if a.lookupMode() != 3 || u.SceneIndirect[2] != -1 || u.SceneSun[3] != 0 || u.Atmosphere.Fog[0] != 0 || u.Atmosphere.Controls[0] != 0 || u.Atmosphere.Controls[2] != 0 || state.request.shafts {
				t.Fatal("direct or sky contribution in indirect mode")
			}
		} else if a.lookupMode() != 2 || u.SceneIndirect[2] != 0 || u.SceneSun[3] != 4 || u.Atmosphere.Fog[0] != 1 || u.Atmosphere.Controls[0] != 1 || u.Atmosphere.Controls[2] != 2 || !state.request.shafts {
			t.Fatal("live mode changed")
		}
	}
}

func TestDeviceTransferLimits(t *testing.T) {
	l := GPUPhysicalDeviceLimits{MaxStorageBufferRange: 128, MaxComputeWorkGroupInvocations: 64, MaxPushConstantsSize: 64}
	l.MaxComputeWorkGroupSize[0], l.MaxComputeWorkGroupCount[0] = 64, 1
	ok := func(bytes, tasks int) bool { return deviceTransferSupported(true, l, bytes, tasks) }
	if !ok(128, 64) || ok(129, 64) || ok(128, 65) || ok(128, 0) || ok(0, 1) || deviceTransferSupported(false, l, 128, 64) {
		t.Fatal("device transfer ignored capacity or compute capability")
	}
	l.MaxPushConstantsSize--
	if ok(128, 64) {
		t.Fatal("device transfer accepted a truncated push block")
	}
}

func TestDeviceTransferRetry(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 field")
	}
	d := &surfaceTransfer{device: &deviceTransfer{}, width: 256, height: 128}
	s := surfaceGPU{transfer: d, stats: SurfaceGIStats{Donors: 1}}
	var src SurfaceSources
	check := func(revision uint64, uploaded int) {
		t.Helper()
		var stats SurfaceGIStats
		err := s.updateDeviceTransfer(src, &stats)
		if err != nil || s.revision != revision || stats.Updates != revision || stats.UploadedBytes != uploaded {
			t.Fatalf("revision=%d stats=%+v err=%v", s.revision, stats, err)
		}
	}
	check(1, 128)
	first := d.submitted
	check(1, 128) // discarded frame
	*first = true
	check(1, 0)
	src.count = 1
	src.values[0] = incident.Source{Kind: incident.PointSource, Radiance: matrix.Vec3One(), Constant: 1}
	check(2, 128)
	source := d.submitted
	src.values[0].Position[0]++
	check(3, 128)
	*source = true
	check(3, 128) // acknowledgment of earlier light cannot suppress a retry
	*d.submitted = true
	check(3, 0)
	src.count = 0
	check(4, 128)
	src.count = 2
	if err := s.updateDeviceTransfer(src, &SurfaceGIStats{}); err == nil || s.revision != 4 {
		t.Fatal("unsupported lighting must not change the publication key")
	}
}

func TestTransferSubmission(t *testing.T) {
	a, b := new(bool), new(bool)
	cmd := CommandRecorder{buffer: vk.CommandBuffer(unsafe.Pointer(new(int)))}
	cmd.trackChartUpload(a)
	cmd.trackChartUpload(b)
	cmd.confirmChartUploads([]vk.CommandBuffer{nil})
	if *a || *b {
		t.Fatal("acknowledged omitted opaque pass")
	}
	changed := new(bool)
	next := CommandRecorder{buffer: vk.CommandBuffer(unsafe.Pointer(new(int)))}
	next.trackChartUpload(changed)
	issued := []vk.CommandBuffer{cmd.buffer}
	cmd.confirmChartUploads(issued)
	next.confirmChartUploads(issued)
	if !*a || !*b || *changed {
		t.Fatal("submission must acknowledge all and only the recorded revisions")
	}
}

func TestTransferPack(t *testing.T) {
	tr := surfaceTransfer{width: 2, height: 1, taps: []uint32{1}}
	var dst [16]byte
	if err := tr.pack(dst[:], []matrix.Vec3{{.5, 1, 2}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dst[:], []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0x38, 0, 0x3c, 0, 0x40, 0, 0}) {
		t.Fatalf("atlas %x", dst)
	}
	for _, bad := range []matrix.Float{-1, 65536, matrix.Float(math.NaN()), matrix.Float(math.Inf(1))} {
		if err := tr.pack(dst[:], []matrix.Vec3{{bad}}); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	if tr.pack(dst[:], nil) == nil || tr.pack(dst[:8], []matrix.Vec3{{}}) == nil {
		t.Error("accepted invalid publication extent")
	}
	tr.taps[0] = 2
	if tr.pack(dst[:], []matrix.Vec3{{}}) == nil {
		t.Error("accepted out-of-page tap")
	}
}

func TestTransferCulledEdit(t *testing.T) {
	g := new(GPUDevice)
	g.EnableSurfaceChartInputs()
	m := &Mesh{sky: &skySurface{chartSource: make([]Vertex, 3), chartVertices: make([]gpuVertex, 3)}}
	s := surfaceGPU{transfer: &surfaceTransfer{}, scene: &surfaceSnapshotGI{}, chart: &chartGPU{draws: map[*DrawInstanceViewState]*chartDraw{new(DrawInstanceViewState): {mesh: m.sky}}}}
	s.settings.Mode = SurfaceGILookup
	var stats SurfaceGIStats
	if err := s.updateTransfer(g, SurfaceSources{}, nil, &stats, nil); err != nil {
		t.Fatal(err)
	}
	g.vertexUploadComplete(m, make([]Vertex, 3))
	if err := s.updateTransfer(g, SurfaceSources{}, nil, &stats, nil); err == nil {
		t.Error("accepted stale geometry after culled edit")
	}
}

func TestDemandPublicationCut(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	var faces []incident.Triangle
	var parts []charts.Placement
	a := charts.PieceAtlas{Width: 2, Height: 1}
	for i, x := range []matrix.Float{-4, 4} {
		p := [3]matrix.Vec3{{x, 0, -2}, {x + .125, 0, -2}, {x, .125, -2}}
		faces = append(faces, incident.Triangle{P: p})
		parts = append(parts, charts.Placement{Positions: p[:], Indices: []uint32{0, 1, 2}})
		a.Axes = append(a.Axes, charts.CacheAxes{Origin: p[0], U: matrix.Vec3{4, 0, 0}, V: matrix.Vec3{0, 4, 0}, Cols: 1, Rows: 1})
		a.Rects = append(a.Rects, charts.PieceRect{X: i, W: 1, H: 1})
		a.Queries = append(a.Queries, firsthit.Query{Face: uint32(i), U: .25, V: .25})
		a.Taps = append(a.Taps, uint32(i))
		a.Regions.Faces = append(a.Regions.Faces, uint32(i))
		a.Regions.Roots = append(a.Regions.Roots, uint32(i))
		a.Regions.Anchors = append(a.Regions.Anchors, p[0])
	}
	coverage, err := a.BuildDemand(parts)
	if err != nil || coverage == nil {
		t.Fatal(err)
	}
	m := firsthit.ConstantFace(matrix.Vec3{.5, .5, .5}, matrix.Vec3{})
	// Both rows depend on the left donor, even with the left face culled.
	rows, err := firsthit.NewIntervalDemand(faces, []firsthit.MaterialFace{m, m}, a.Queries, a.Queries[:1], []uint32{0, 1, 2}, [][]uint32{{30 << 27, 30 << 27}})
	if err != nil {
		t.Fatal(err)
	}
	g := new(GPUDevice)
	tr := &surfaceTransfer{width: 2, height: 1, taps: a.Taps, demand: &surfaceDemand{coverage: coverage, rows: rows}}
	s := &surfaceGPU{chart: &chartGPU{}, transfer: tr, scene: &surfaceSnapshotGI{}, settings: SurfaceGISettings{Mode: SurfaceGILive, ChartCheck: SurfaceChartTileDemand}}
	buf := make([]byte, 16)
	s.slots[0].block = &geometryBlock{mapped: buf, capacity: 16}
	u := &GlobalShaderData{View: matrix.Mat4Identity(), ScreenSize: matrix.Vec2{1280, 720}}
	u.Projection.Perspective(matrix.Deg2Rad(60), 1, .05, 40)
	src := SurfaceSources{count: 1}
	src.values[0] = incident.Source{Kind: incident.PointSource, Position: matrix.Vec3{-4, 0, 0}, Radiance: matrix.Vec3One(), Constant: 1}
	check := func(x matrix.Float, revision uint64, upload int, left, right bool) {
		t.Helper()
		u.View[12] = x
		stats := s.stats
		if err := s.updateTransfer(g, src, nil, &stats, u); err != nil {
			t.Fatal(err)
		}
		zero := [8]byte{}
		if s.revision != revision || stats.UploadedBytes != upload ||
			!bytes.Equal(buf[:8], zero[:]) != left || !bytes.Equal(buf[8:], zero[:]) != right {
			t.Fatalf("revision=%d upload=%d bytes=%x", s.revision, stats.UploadedBytes, buf)
		}
	}
	check(4, 1, 16, true, false)
	stale := tr.submitted
	check(-4, 2, 16, true, true)
	*stale = true
	check(-4, 2, 16, true, true) // retry the dropped exposure
	*tr.submitted = true
	check(4, 2, 0, true, true)
	src.values[0].Radiance[0] = 2
	check(-4, 3, 16, false, true)
	src.count = 0
	check(-4, 4, 16, false, false)
	*tr.submitted = true
	check(4, 4, 0, false, false)
}
