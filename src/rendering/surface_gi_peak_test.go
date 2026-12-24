//go:build gipeak

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/json"
	"testing"
	"unsafe"
	"weak"

	"kaijuengine.com/matrix"
)

func TestSurfaceGIPeakRetirement(t *testing.T) {
	var p peakLedger
	a, b := weak.Make(new(globalUniformBufferSet)), weak.Make(new(globalUniformBufferSet))
	p.setCPU(a, 10)
	p.setCPU(b, 20)
	p.setCPU(a, 12)
	p.add(peakBlock{owner: a, device: 1, memory: 12, bytes: 100})
	p.add(peakBlock{owner: b, device: 2, memory: 12, bytes: 60})
	if p.CPU != 32 || p.GPU != 160 || p.Invalid {
		t.Fatalf("initial views: %+v", p.peakTotals)
	}
	p.release(a, true, 0)
	p.release(a, true, 0)
	if p.CPU != 20 || p.GPU != 160 || p.Retiring != 100 || p.free(1, 11) {
		t.Fatalf("early retirement: %+v", p.peakTotals)
	}
	p.setCPU(a, 18)
	p.add(peakBlock{owner: a, device: 1, memory: 13, bytes: 120})
	if !p.free(1, 12) || p.free(1, 12) || p.Retiring != 0 || p.GPU != 180 || p.PeakGPU != 280 {
		t.Fatalf("fence drain: %+v", p.peakTotals)
	}
	// Reuse the freed device handle while the other device still has it.
	p.add(peakBlock{owner: a, device: 1, memory: 12, bytes: 16})
	p.release(a, false, 0)
	p.release(b, true, 0)
	if !p.free(1, 12) || !p.free(1, 13) || p.Retiring != 60 || p.GPU != 60 || !p.free(2, 12) {
		t.Fatalf("mixed immediate and queued releases: %+v", p.peakTotals)
	}
	if p.CPU != 0 || p.Retiring != 0 || p.GPU != 0 || p.Allocations != 4 || p.Frees != 4 || p.Invalid {
		t.Fatalf("incomplete drain: %+v", p.peakTotals)
	}
}

func TestSurfaceGIPeakGeometryHandoff(t *testing.T) {
	var p peakLedger
	a := weak.Make(new(globalUniformBufferSet))
	p.add(peakBlock{owner: a, device: 1, memory: 2, bytes: 100})
	for i := range 4 {
		p.add(peakBlock{owner: a, device: 1, memory: uintptr(3 + i), bytes: 20})
		p.release(a, true, 2)
	}
	if p.Invalid || p.Reuses != 4 || p.GPU != 180 || p.Retiring != 80 || p.Allocations != 5 {
		t.Fatalf("handed off geometry counted as retired: %+v", p.peakTotals)
	}
	p.release(a, true, 0)
	if p.Retiring != 180 {
		t.Fatal("geometry escaped final retirement")
	}
	p.release(a, true, 2)
	if !p.Invalid {
		t.Fatal("accepted handoff after retirement")
	}
}

func TestSurfaceGIPeakBounds(t *testing.T) {
	var p peakLedger
	for range len(p.views) {
		p.setCPU(weak.Make(new(globalUniformBufferSet)), 1)
	}
	for i := range len(p.blocks) {
		p.add(peakBlock{device: 1, memory: uintptr(i + 1), bytes: 1})
	}
	if p.Invalid {
		t.Fatal("ledger rejected last valid entry")
	}
	p.setCPU(weak.Make(new(globalUniformBufferSet)), 1)
	if !p.Invalid || p.CPU != uint64(len(p.views)) {
		t.Fatal("view overflow accepted")
	}
	p.Invalid = false
	p.add(peakBlock{device: 2, memory: 1, bytes: 1})
	if !p.Invalid || p.GPU != uint64(len(p.blocks)) {
		t.Fatal("allocation overflow accepted")
	}
	var q peakLedger
	q.add(peakBlock{device: 1, memory: 1, bytes: 8})
	q.add(peakBlock{device: 1, memory: 1, bytes: 10})
	if !q.Invalid || q.GPU != 8 {
		t.Fatal("duplicate ownership accepted")
	}
	if _, ok := peakCapture(&surfaceSnapshotGI{objects: make([]surfacePlacement, 4097)}, nil, true); ok {
		t.Fatal("unbounded scene accepted")
	}
}

func TestSurfaceGIPeakEstimate(t *testing.T) {
	var p peakLedger
	p.CPU, p.intervalGPU, p.GPU = 120, 40, 24
	sample := peakSample{StartCPU: 90, Incoming: 12, GrossAlloc: 50}
	if !p.finish(&sample) || sample.Estimate != 192 || p.PeakEstimate != 192 {
		t.Fatalf("gross allocation should include the newly retained field: %+v", sample)
	}
	sample = peakSample{}
	if p.finish(&sample) || sample.Estimate != 160 || p.PeakEstimate != 192 {
		t.Fatalf("retained floor or previous high water lost: %+v", sample)
	}
}

func TestSurfaceGIPeakCapture(t *testing.T) {
	tile := &rayImage{pixels: make([]uint32, 4, 8)}
	mesh := &skySurface{rayUV: make([]matrix.Vec2, 3, 4), corners: make([]surfaceCorner, 3, 5)}
	o := surfacePlacement{mesh: mesh, material: surfaceMaterial{base: tile, emission: tile, orm: tile}}
	scene := &surfaceSnapshotGI{objects: []surfacePlacement{o, o}}
	before, ok := peakCapture(scene, nil, true)
	want := uint64(unsafe.Sizeof(*scene) + 2*unsafe.Sizeof(o) + 4*unsafe.Sizeof(matrix.Vec2{}) + 5*unsafe.Sizeof(surfaceCorner{}) + unsafe.Sizeof(*tile) + 8*4)
	if !ok || before != want {
		t.Fatalf("shared input charge %d, want %d", before, want)
	}
	after, ok := peakCapture(scene, nil, false)
	if !ok || before-after != uint64(3*unsafe.Sizeof(surfaceCorner{})) {
		t.Fatal("already counted corner lengths twice")
	}
	next := &surfaceSnapshotGI{objects: []surfacePlacement{o}}
	incoming, ok := peakCapture(next, scene, true)
	if !ok || incoming != uint64(unsafe.Sizeof(*next)+unsafe.Sizeof(o)) {
		t.Fatal("a new pose charged old mesh or texture storage twice")
	}
}

func TestSurfaceGIPeakRecord(t *testing.T) {
	var p peakLedger
	p.CPU, p.PeakEstimate = 30, 150
	first := p.record("prepare", &peakSample{GrossAlloc: 70, Rebuild: true})
	second := p.record("release", nil)
	for i, raw := range [][]byte{first, second} {
		var got struct {
			Seq, CPU, PeakEstimate uint64
			Event                  string
			Sample                 *peakSample
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if got.Seq != uint64(i+1) || got.CPU != 30 || got.PeakEstimate != 150 ||
			i == 0 && (got.Event != "prepare" || got.Sample == nil || !got.Sample.Rebuild || got.Sample.GrossAlloc != 70) ||
			i == 1 && (got.Event != "release" || got.Sample != nil) {
			t.Fatalf("bad event: %s", raw)
		}
	}
}
