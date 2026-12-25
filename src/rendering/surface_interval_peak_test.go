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

func TestIntervalPeakInputs(t *testing.T) {
	m := &skySurface{chartVertices: make([]gpuVertex, 3, 4), rayUV: make([]matrix.Vec2, 3, 6), corners: make([]surfaceCorner, 3, 5)}
	scene := &surfaceSnapshotGI{objects: []surfacePlacement{{mesh: m}, {mesh: m}}}
	base := uint64(unsafe.Sizeof(*scene) + 2*unsafe.Sizeof(surfacePlacement{}))
	extra := uint64(4*unsafe.Sizeof(gpuVertex{}) + 6*unsafe.Sizeof(matrix.Vec2{}) + 5*unsafe.Sizeof(surfaceCorner{}))
	if n, ok := peakInputs(scene, nil, true, true); !ok || n != base+extra {
		t.Fatalf("missing chart input on first build or duplicate charge for shared mesh: %d", n)
	}
	if n, ok := peakInputs(scene, scene, true, true); !ok || n != base {
		t.Fatalf("recharged mesh on pose change: %d", n)
	}
	if n, ok := peakInputs(scene, nil, false, true); !ok || n != base {
		t.Fatalf("duplicated prepareChartData bytes: %d", n)
	}
}

func TestIntervalPeakReplacement(t *testing.T) {
	var p peakLedger
	key := weak.Make(new(globalUniformBufferSet))
	var ops []uint64
	p.trace = &intervalPeak{selector: 24, sink: func(data []byte) {
		var row struct {
			Event                 string
			Seq, Generation, Core uint64
			Build                 *peakBuild
		}
		if err := json.Unmarshal(data, &row); err != nil || row.Seq != p.Seq {
			t.Fatal("invalid interval log", err, string(data))
		}
		if row.Event == "operator" {
			if row.Generation != p.Prepare || row.Build == nil || row.Build.Field != 100 {
				t.Fatal("bad generation", string(data))
			}
			ops = append(ops, row.Core)
		}
	}}
	p.shared(peakBlock{device: 1, memory: 1, bytes: 30, kind: "cube"})
	for gen := uint64(1); gen <= 2; gen++ {
		p.active = 1
		p.Prepare = gen
		p.beginInterval(key, SurfaceChartTilePages, true)
		p.owned(peakBlock{device: 1, memory: uintptr(gen + 1), bytes: 10, kind: "address"})
		p.operator(peakBuild{Field: 100, Taps: 2, Guard: 3})
		p.owned(peakBlock{device: 1, memory: uintptr(gen + 3), bytes: 20, kind: "atlas"})
		p.owned(peakBlock{device: 1, memory: uintptr(gen + 5), bytes: 5, kind: "upload"})
		// The incoming textures and address block exist before the old
		// operator is released. They must stay active, not retiring.
		if gen == 2 {
			p.release(key, true, 0)
			if p.GPU != 95 || p.Retiring != 30 {
				t.Fatal("incoming block retired", p.peakTotals)
			}
		}
		p.active = 0
		p.setCPU(key, 115)
		if !p.free(1, uintptr(gen+5)) {
			t.Fatal("upload did not retire")
		}
	}
	if len(ops) != 2 || ops[0] != 145 || ops[1] != 280 || p.PeakGPU != 95 {
		t.Fatal("overlap", ops, p.peakTotals)
	}
	p.Prepare = 3
	p.active = 1
	p.beginInterval(key, SurfaceChartTilePages, false)
	p.owned(peakBlock{device: 1, memory: 6, bytes: 5, kind: "staging"})
	p.active = 0
	if !p.free(1, 2) || !p.free(1, 4) || p.Retiring != 0 || p.GPU != 65 {
		t.Fatal("old generation leaked", p.peakTotals)
	}
	p.release(key, false, 0)
	if p.Retiring != 35 {
		t.Fatal("new generation missed its later staging slot")
	}
	for _, m := range []uintptr{1, 3, 5, 6} {
		if !p.free(1, m) {
			t.Fatal("missing handle", m)
		}
	}
	if p.Invalid || p.CPU+p.GPU+p.Retiring != 0 || p.Frees != p.Allocations {
		t.Fatal("incomplete drain", p.peakTotals)
	}
}

func TestIntervalPeakProfile(t *testing.T) {
	var p peakLedger
	key := weak.Make(new(globalUniformBufferSet))
	p.shared(peakBlock{device: 1, memory: 1, bytes: 64, kind: "mirror"})
	p.beginInterval(key, SurfaceChartOff, false)
	if p.trace != nil || p.Allocations != 0 || p.Seq != 0 {
		t.Fatal("legacy ledger changed")
	}
	p.active, p.Prepare = 1, 1
	p.beginInterval(key, SurfaceChartFlux, true)
	if p.trace == nil || p.trace.selector != 25 || p.Allocations != 1 || p.GPU != 64 {
		t.Fatal("missed startup mirror")
	}
	p.beginInterval(key, SurfaceChartDeviceIntervals, false)
	if !p.Invalid {
		t.Fatal("accepted mixed trials")
	}
}
