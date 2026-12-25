// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"slices"
	"testing"
)

func TestFluxStep(t *testing.T) {
	weights := []float64{.125, .125, .125, .125, .015625, .015625, 0, .0625, .0625}
	panels := make([]packetPanel, len(weights))
	panels[8].face = 1
	b := packetBuilder{intervals: panels, flux: new(fluxScratch)}
	dst := make([]uint32, 1024)
	for i := range dst {
		dst[i] = ^uint32(0)
	}
	if err := b.encode(weights, dst); err != nil {
		t.Fatal(err)
	}
	want := []uint32{intervalWord(0, 4, .5), intervalWord(4, 2, .03125),
		intervalWord(7, 1, .0625), intervalWord(8, 1, .0625)}
	if !slices.Equal(dst[:4], want) || !slices.Equal(dst[4:], make([]uint32, 1020)) {
		t.Fatal("missing step or crossed gap", dst[:5])
	}
	// A row at its width ceiling stays complete, including the weak tail.
	if err := b.encode(weights, dst[:3]); err != nil || dst[0] != intervalWord(0, 6, .53125) || !slices.Equal(dst[1:3], want[2:]) {
		t.Fatal("dropped a member to fit a refinement", dst[:3], err)
	}
	// Do not split at an edge which would turn a positive into an
	// unrepresentable child, even though it has high relative contrast.
	if err := b.encode([]float64{.5, 0x1p-39}, dst); err != nil || dst[0] != intervalWord(0, 2, .5) || dst[1] != 0 {
		t.Fatal("lost weak member", dst[:2], err)
	}
}

func TestFluxRowLimitAndReuse(t *testing.T) {
	b := packetBuilder{intervals: make([]packetPanel, 4096), flux: new(fluxScratch)}
	w := make([]float64, 4096)
	for i := range w {
		w[i] = 1.0 / 16384
		if i%64 < 32 {
			w[i] *= 4
		}
	}
	var dst [1024]uint32
	if err := b.encode(w, dst[:]); err != nil {
		t.Fatal(err)
	}
	end, terms := 0, 0
	for _, word := range dst {
		if word == 0 {
			break
		}
		start, n := int(word&16383), int((word>>14)&63)+1
		if start != end {
			t.Fatal("nonconsecutive children", end, start)
		}
		end += n
		sum := 0.
		for _, v := range w[start:end] {
			sum += v
		}
		if word != intervalWord(start, n, sum) {
			t.Fatal("mass changed", start)
		}
		terms++
	}
	if end != len(w) || terms != len(w)/64+maxFluxCuts {
		t.Fatal(end, terms)
	}
	clear(w)
	if err := b.encode(w, dst[:]); err != nil || dst != [1024]uint32{} {
		t.Fatal("dirty empty row", err)
	}
}
