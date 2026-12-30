//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"encoding/binary"
	"math"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/dxil"
	"kaijuengine.com/rendering/scene_visibility"
)

func TestWARPPagedVisibility(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	mesh, _, bindings := unlitTriangle(t, d)
	// First light matrix in the global block.
	copy(bindings.Globals[20*16:], bindings.Globals[:64])
	bindings.Push = make([]byte, 4)
	texture := bindings.Textures[1]
	bindings.Textures = nil
	bindings.Cubes = nil
	bindings.Buffers = map[uint32][]byte{localLightBinding: nil}
	p := Program{DepthOnly: true, VS: dxil.LookupName("depth_paged.vert.spv"), PS: dxil.LookupName("depth.frag.spv"), Inputs: []Input{{0, 6, 0, 0}, {8, 42, 1, 0}, {12, 43, 2, 0}}}
	depth, err := d.NewTarget(80, 64, true)
	if err != nil {
		t.Fatal(err)
	}
	defer depth.Close()
	idx, err := scene_visibility.BuildSpatiallyOrdered(33, func(i int) scene_visibility.Placement { return scene_visibility.Placement{Extent: matrix.Vec3One()} })
	if err != nil {
		t.Fatal(err)
	}
	batches, err := idx.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry { return scene_visibility.DrawGeometry{} }, 32)
	if err != nil {
		t.Fatal(err)
	}
	var source scene_visibility.CellBatch
	for source = range batches {
		break
	}
	source.PackSourceTail(16)
	source.SplitStaticTail()
	// Only the last leaf contains a non-degenerate transform.
	for i := range 4 {
		source.Records()[32*16+i*5] = math.Float32bits(1)
	}
	source.Words = source.Words[:source.InstanceOffset(0)]
	header := source.Words[1]
	w := make([]uint32, header+1)
	copy(w, source.Words[:header])
	w[0], w[2], w[5], w[6], w[8] = 1, header, header, 1, (header+2+15)&^15
	batch := scene_visibility.CellBatch{GroupsX: 1, GroupsY: 1, Words: w}
	at := batch.CommandOffset(0)
	w[at], w[at+2] = 3, 3
	var vis, peer *Visibility
	for i, want := range []float32{.5, 1, .5, .5, 1, .5} {
		if err := d.Begin(80, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			vis, err = d.NewPagedVisibility(source, 33)
			if err != nil {
				t.Fatal(err)
			}
			defer vis.Close()
			peer, err = d.NewPagedVisibility(source, 1)
			if err != nil {
				t.Fatal(err)
			}
			defer peer.Close()
			if vis.models != peer.models {
				t.Fatal("did not share immutable placements")
			}
			if err := d.QueuePaged(peer, batch, mesh, false, true); err == nil {
				t.Fatal("accepted 32 candidates for a one-record buffer")
			}
			w[header] = 2
			if err := d.QueuePaged(peer, batch, mesh, false, true); err == nil {
				t.Fatal("accepted out-of-range leaf")
			}
		}
		w[header] = 1
		w[6] = 1
		if i == 1 {
			w[header], w[6] = 0, 32
		}
		batch.Prepare(0, geometry.Frustum{})
		if err := d.BeginShadow(depth, nil); err != nil {
			t.Fatal(err)
		}
		var tail [8]byte
		if i == 4 {
			p.VS, p.PS = dxil.LookupName("depth_masked_paged.vert.spv"), dxil.LookupName("depth_masked.frag.spv")
			p.Inputs = append(p.Inputs, Input{3, 16, 0, 12}, Input{4, 2, 0, 20}, Input{13, 41, 2, 4})
			bindings.Textures = map[uint32][]*Texture{1: texture}
		}
		if i == 5 {
			binary.LittleEndian.PutUint32(tail[4:], math.Float32bits(1))
		}
		if i < 3 {
			if err := d.QueuePaged(vis, batch, mesh, true, true); err != nil {
				t.Fatal(err)
			}
			if err := d.QueuePaged(vis, batch, mesh, true, true); err == nil {
				t.Fatal("duplicate dispatch to shared output")
			}
			w[header], w[6] = 1, 1
			if err := d.QueuePaged(peer, batch, mesh, false, i == 0); err != nil {
				t.Fatal(err)
			}
			d.FlushPaged()
		} else {
			if err := peer.feedback(d); err != nil {
				t.Fatal(err)
			}
			if got := peer.Visible(); got != 1 {
				t.Fatalf("independent camera count %d", got)
			}
		}
		if err := d.DrawPaged(vis, &p, mesh, bindings, tail[:]); err != nil {
			t.Fatal(err)
		}
		if err := d.EndTarget(nil, depth); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		px, err := d.ReadTexture(depth.Sample(), 40, 32, 1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if got := math.Float32frombits(binary.LittleEndian.Uint32(px)); got != want {
			t.Fatalf("frame %d got depth %v want %v", i, got, want)
		}
	}
}

func TestWARPPagedPBR(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	p := Program{VS: dxil.LookupName("pbr_paged.vert.spv"), Inputs: []Input{
		{0, 6, 0, 0}, {1, 6, 0, 36}, {3, 16, 0, 12}, {4, 2, 0, 20},
		{8, 42, 1, 0}, {12, 2, 2, 0}, {13, 2, 2, 16}, {14, 42, 2, 32},
		{15, 43, 2, 36}, {16, 43, 2, 40}, {17, 43, 2, 44}, {18, 43, 2, 48},
	}}
	b := Bindings{placementSource: 1, Textures: map[uint32][]*Texture{1: make([]*Texture, 4), 2: make([]*Texture, 20), 13: {nil}}, Cubes: map[uint32]int{3: 20}, Buffers: map[uint32][]byte{8: nil, localLightBinding: nil, 14: nil}}
	for _, name := range []string{"pbr", "pbr_opaque", "pbr_masked", "ray_pbr", "ray_pbr_opaque", "ray_pbr_masked"} {
		p.PS = dxil.LookupName(name + ".frag.spv")
		k, err := d.graphics.keyFor(&p, b)
		if err != nil {
			t.Fatal(name, err)
		}
		k.world = true
		if _, err = d.graphicsPipeline(&k, &p); err != nil {
			t.Fatal(name, err)
		}
	}
}

func TestVisibilityBudget(t *testing.T) {
	d := Device{videoMemory: 2 << 30, recording: true}
	m := &d.visibilityMemory
	m.used = 384 << 20
	m.retire(&d, m.used)
	if m.fits(&d, 1) {
		t.Fatal("released visibility memory before submission")
	}
	d.serial, d.slots[0].serial = 7, 1
	if m.fits(&d, 1) {
		t.Fatal("released visibility memory before slot reclaim")
	}
	d.slots[0].serial = 0
	if !m.fits(&d, 384<<20) || m.used != 0 || m.fits(&d, (384<<20)+1) {
		t.Fatal("incorrect adapter budget after reclaim")
	}
	d.videoMemory = 16 << 30
	if !m.fits(&d, 3<<30) || m.fits(&d, (3<<30)+1) {
		t.Fatal("missing visibility cap")
	}
}

func TestWARPVisibility(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	mesh, program, bindings := unlitTriangle(t, d)
	idx, err := scene_visibility.Build([]scene_visibility.Placement{{Extent: matrix.Vec3One()}})
	if err != nil {
		t.Fatal(err)
	}
	batches, err := idx.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry {
		return scene_visibility.DrawGeometry{IndexCount: 3, FirstIndex: 3}
	}, 25)
	if err != nil {
		t.Fatal(err)
	}
	var batch scene_visibility.CellBatch
	for batch = range batches {
		break
	}
	batch.PackSourceTail(9)
	one := math.Float32bits(1)
	for i := range 4 {
		batch.Records()[i*5] = one
	}
	tail := batch.SharedTail()
	tail[0], tail[3], tail[6], tail[7] = one, one, one, one
	source := batch.Words[batch.Words[1]:batch.InstanceOffset(0)]
	batch.Words = batch.Words[:batch.Words[1]]
	v, err := d.NewVisibilitySource(batch, source)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	// Cull the only placement, restore it with a new shared material, then
	// reuse the compacted stream and indirect command without a dispatch.
	for frame, want := range [][4]byte{{255, 0, 0, 255}, {0, 0, 255, 255}, {0, 255, 0, 255}, {0, 255, 0, 255}} {
		var f geometry.Frustum
		switch frame {
		case 1:
			f.Planes[0] = geometry.Plane{Normal: matrix.Vec3{1}, Dot: -10}
		case 2:
			tail[0], tail[1] = 0, one
		}
		batch.Prepare(0, f)
		if err := d.Begin(80, 64, [4]float32{0, 0, 1, 1}); err != nil {
			t.Fatal(err)
		}
		if err := d.DrawVisible(v, batch, &program, mesh, bindings, frame != 3); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		data, w, h, err := d.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		if got := [4]byte(data[4*(w*h/2+w/2):]); got != want {
			t.Errorf("frame %d, got %v, want %v", frame, got, want)
		}
		batch.Words = batch.Words[:batch.Words[1]]
	}
	// Keep two frames in flight with no screenshot or explicit drain.
	// The previous visible stream remains current until the slot for the
	// culled frame retires. A cached stream keeps its last published count.
	for frame, want := range []int{1, 1, 0, 1, 1, 1} {
		var f geometry.Frustum
		if frame == 0 {
			f.Planes[0] = geometry.Plane{Normal: matrix.Vec3{1}, Dot: -10}
		}
		batch.Prepare(0, f)
		if err := d.Begin(80, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		before := v.pending
		if err := d.DrawVisible(v, batch, &program, mesh, bindings, frame < 2); err != nil {
			t.Fatal(err)
		}
		if got := v.Visible(); got != want {
			t.Errorf("frame %d, visible = %d, want %d", frame, got, want)
		}
		if frame >= 2 && before != v.pending {
			t.Fatal("cached visibility scheduled another readback")
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
	}
	v.Close()
	if d.visibility != nil {
		t.Fatal("last stream did not release the visibility page")
	}
}
