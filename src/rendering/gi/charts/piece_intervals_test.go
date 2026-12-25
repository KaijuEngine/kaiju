// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Check both sides of every representable threshold. In particular the
// last subnormal, the first normal and unit gain must never round upward.
func TestEncodeIntervalMass(t *testing.T) {
	panel := []packetPanel{{}}
	check := func(w float64, code uint32) {
		t.Helper()
		var dst [1]uint32
		if err := encodeIntervalRow([]float64{w}, panel, dst[:]); err != nil || dst[0] != code<<20 {
			t.Fatalf("mass %g: word %#x want %#x, err %v", w, dst[0], code<<20, err)
		}
	}
	check(0, 0)
	for code := uint32(1); code <= 31<<7; code++ {
		e, m := int(code>>7), float64(code&127)
		w := math.Ldexp(m, -37)
		if e != 0 {
			w = math.Ldexp(128+m, e-38)
		}
		check(w, code)
		check(math.Nextafter(w, 0), code-1)
	}
}

func TestEncodeIntervalRuns(t *testing.T) {
	weights := make([]float64, 16384)
	panels := make([]packetPanel, len(weights))
	for i := range 67 {
		weights[i] = 1. / 128
	}
	// The first 65 members share one face. A face change interrupts the
	// short tail. Missing member 67 interrupts the next two-member run.
	panels[65].face, panels[66].face, panels[68].face = 1, 1, 1
	weights[68] = 1. / 128
	weights[70] = 0x1p-38 // a positive run below the smallest encoded mass
	weights[16383] = 0x1p-37
	want := []uint32{
		30<<27 | 63<<14,
		24<<27 | 64,
		25<<27 | 1<<14 | 65,
		24<<27 | 68,
		1<<20 | 16383,
	}
	dst := make([]uint32, len(want))
	if err := encodeIntervalRow(weights, panels, dst); err != nil || !slices.Equal(dst, want) {
		t.Fatalf("runs %#x want %#x, err %v", dst, want, err)
	}
	// Scratch is reused between batches. An empty row must erase all
	// prior words before BuildIntervalRows scans for its first zero.
	clear(weights)
	b := packetBuilder{intervals: panels}
	if err := b.encode(weights, dst); err != nil || !slices.Equal(dst, make([]uint32, len(dst))) {
		t.Fatal("stale interval row", dst, err)
	}
}

func TestEncodeIntervalCapacity(t *testing.T) {
	// One visible donor between every pair of occluded donors prevents
	// merging across gaps. The 513th term must reject the whole build.
	const stride = 512
	weights := make([]float64, 2*stride+1)
	panels := make([]packetPanel, len(weights))
	dst := make([]uint32, stride)
	for i := range stride {
		weights[2*i] = 1. / 1024
	}
	if err := encodeIntervalRow(weights, panels, dst); err != nil {
		t.Fatal(err)
	}
	for i, v := range dst {
		if v != 21<<27|uint32(2*i) {
			t.Fatal("incorrect singleton", i, v)
		}
	}
	weights[2*stride] = 1. / 1024
	if err := encodeIntervalRow(weights, panels, dst); err == nil {
		t.Fatal("silently truncated excess interval")
	}
}

func TestBuildIntervalPages(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	// The first two triangles face each other. The third faces away
	// from everything. Repeat its query to force an empty middle page.
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 0}, {.125, 0, 0}, {0, .125, 0}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{0, 0, 1}, {0, .125, 1}, {.125, 0, 1}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{0, 0, 2}, {.125, 0, 2}, {0, .125, 2}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	a, err := BuildPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	basis, err := BuildPieceDonors(parts, l, 16384)
	if err != nil {
		t.Fatal(err)
	}
	queries, taps := a.Queries, a.Taps
	a.Queries = make([]incident.SurfaceQuery, 513)
	a.Taps = make([]uint32, len(a.Queries))
	for i := range a.Queries {
		face := uint32(2)
		if i == 255 || i == 512 {
			face = 0
		}
		j := slices.IndexFunc(queries, func(q incident.SurfaceQuery) bool { return q.Face == face })
		if j < 0 {
			t.Fatal("missing query", face)
		}
		a.Queries[i], a.Taps[i] = queries[j], taps[j]
	}
	want, words, err := BuildIntervalRows(parts, l, &a, basis, nil)
	if err != nil || cap(words) != MaxIntervalWords {
		t.Fatal("flat build", cap(words), err)
	}
	var progress []int
	got, pages, err := BuildIntervalPages(parts, l, &a, basis, func(n int) { progress = append(progress, n) })
	if err != nil || !slices.Equal(progress, []int{256, 512, 513}) || !slices.Equal(want, got) || len(pages) != 3 {
		t.Fatal("paged offsets", len(pages), progress, err)
	}
	for i, page := range pages {
		lo, hi := want[i*256], want[progress[i]]
		if cap(page) != len(page) || (len(page) == 0) != (i == 1) || !slices.Equal(page, words[lo:hi]) {
			t.Fatal("incorrect page", i, lo, hi, len(page), cap(page))
		}
	}
	// A late error must not expose partially built pages.
	a.Taps = a.Taps[:512]
	if offsets, pages, err := BuildIntervalPages(parts, l, &a, basis, nil); err == nil || offsets != nil || pages != nil {
		t.Fatal("published partial pages")
	}
}

func TestIntervalPageBounds(t *testing.T) {
	a := PieceAtlas{Queries: make([]incident.SurfaceQuery, 40001)}
	if _, _, err := BuildIntervalPages(nil, Layout{}, &a, nil, nil); err == nil {
		t.Fatal("excess queries")
	}
	var rows [2 * intervalStride]uint32
	rows[0] = 1
	offsets := []uint32{MaxIntervalWords - 1, 0, 0}
	if err := intervalBatchOffsets(offsets, rows[:], MaxIntervalWords); err != nil || offsets[1] != MaxIntervalWords || offsets[2] != MaxIntervalWords {
		t.Fatal("exact fit followed by an empty row", offsets, err)
	}
	rows[intervalStride] = 1
	if err := intervalBatchOffsets(offsets, rows[:], MaxIntervalWords); err == nil {
		t.Fatal("accepted a word beyond the global limit")
	}
}
