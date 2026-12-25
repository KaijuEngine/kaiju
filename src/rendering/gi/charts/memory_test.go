// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestMemoryCapacities(t *testing.T) {
	l := Layout{Charts: make([]Chart, 1, 8), FaceChart: make([]uint32, 1, 16)}
	if got := l.Bytes(); got != 8*int(unsafe.Sizeof(Chart{}))+64 {
		t.Fatal("layout capacity", got)
	}
	r := RemapResult{Indices: make([]uint32, 3, 5), Sources: make([]uint32, 3, 4)}
	s := Stream{Meshes: map[uint32]RemapResult{2: r}, Words: make([]uint32, 24, 32), Bases: make([]uint32, 2, 4), ScratchBytes: 128}
	if r.Bytes() != 36 || s.Bytes() != 4*(5+4+32+4) {
		t.Fatal("counted scratch or missed remap capacity", s.Bytes())
	}
	if (Layout{}).Bytes() != 0 || (Stream{}).Bytes() != 0 || (RemapResult{}).Bytes() != 0 {
		t.Fatal("empty output charged storage")
	}
}

func TestMemoryStages(t *testing.T) {
	tiny := streamQuad(0)
	tiny.Positions = tiny.Positions[:3]    // capacity five, three welded IDs
	tiny.Indices = make([]uint32, 3, 2000) // borrowed capacity must be excluded
	copy(tiny.Indices, []uint32{0, 1, 2})
	parts := []Placement{streamQuad(0), tiny, streamQuad(2)}
	ids := []uint32{2, 5, 2}
	l, err := BuildCompact(parts, 32, 16, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Prepare(parts, ids, l, 32, 16)
	if err != nil {
		t.Fatal(err)
	}
	m := s.Memory(parts, ids, l, 32, 16)
	input := 3*int(unsafe.Sizeof(Placement{})) + 3*4 + 15*int(unsafe.Sizeof(matrix.Vec3{}))
	// Two folded placements share one 7-vertex remap. The third is a
	// triangle. Address words still have to cover all 17 placed vertices.
	if m.Inputs != input || m.Layout != l.Bytes() || m.Stream != 4*(6+7+3+3+3+17*4) || m.AddressWords != 17*16 {
		t.Fatal("incorrect shared footprint", m)
	}
	if m.Corners != 15*int(unsafe.Sizeof(Address{})) || m.Rectangles != 4*len(l.Charts)+2*32 ||
		m.Remapping != m.Corners+3*4+2*int(unsafe.Sizeof([]uint32{}))+6*4 {
		t.Fatal("incorrect address or sort lifetime", m)
	}
	i := int(unsafe.Sizeof(int(0)))
	if m.Packing != len(l.Charts)*(4*i+8)+4*32 || m.Projection != 2*(i+2*int(unsafe.Sizeof(matrix.Vec2{}))) ||
		m.ChartGrowth != 2*i+cap(l.Charts)*int(unsafe.Sizeof(Chart{})) || m.Components <= 2*i+5*4 ||
		m.DistinctEdges != m.Components || m.StreamMap == 0 {
		t.Fatal("incorrect layout stage", m)
	}
	if m.PreparedEstimate() != input+l.Bytes()+s.Bytes()+m.StreamMap ||
		m.PeakEstimate() < m.PreparedEstimate()+m.Corners {
		t.Fatal("missed retained arrays", m)
	}
}

func TestMemoryPeakOverlap(t *testing.T) {
	m := Memory{Inputs: 100, Layout: 200, Stream: 500, StreamMap: 80, AddressWords: 400, Corners: 100}
	if m.PreparedEstimate() != 880 || m.PeakEstimate() != 980 {
		t.Fatal(m)
	}
	m.Remapping = 600
	if m.PeakEstimate() != 1080 {
		t.Fatal("counted address words while remapping", m)
	}
	m.Components, m.DistinctEdges = 700, 1200
	if m.PeakEstimate() != 1500 {
		t.Fatal("component maps overlapped later stream", m)
	}
	m.Projection, m.Packing, m.Rectangles = 1300, 1400, 1500
	if m.PeakEstimate() != 1800 {
		t.Fatal("sequential stages summed", m)
	}
}

func TestMemoryMapSensitivity(t *testing.T) {
	// Aligned 16-byte edge slots plus one control byte. The layout
	// builder reserves half as many entries as source corners.
	for _, test := range []struct{ n, bytes int }{
		{0, 0}, {8, 48 + 8*17}, {9, 48 + 40 + 16*17}, {14, 48 + 40 + 16*17},
		{15, 48 + 40 + 32*17}, {897, 48 + 80 + 2048*17},
	} {
		if got := mapEstimate[[2]uint32, edge](test.n, false); got != test.bytes {
			t.Fatal(test, got)
		}
	}
	if got := mapEstimate[[2]uint32, edge](897, true); got != 48+3*40+3072*17 {
		t.Fatal("missing split overlap", got)
	}
}
