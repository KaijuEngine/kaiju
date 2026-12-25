//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Count the actual prepared Gallery words, including empty rows. At
// public turns independently enumerate every positive bilinear tap read
// by the full-resolution original-triangle raster. No shading or timing.
func TestGalleryPieceDemand(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_INTERVAL_INPUT")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires the public chart export and Gallery intervals 08e9cdfa")
	}
	a, parts, _, _, offsets, words := intervalReferenceRead(t, dir, path, newReflectorWorld(t, dir))
	d, err := a.BuildDemand(parts)
	if err != nil || d == nil {
		t.Fatal("missing demand bounds", err)
	}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, parts, l)
	index := make([]int, a.Width*a.Height)
	rows := make([]rowDemand, len(a.Taps))
	for i, at := range a.Taps {
		index[at] = i + 1
	}
	var total, active, frames, reachable, poseCount int
	counts := make([]int, 0, 363)
	for tick := 10; tick <= 372; tick++ {
		_, view, projection := visibleCamera("gallery", tick)
		needed := d.Mask(view, projection)
		if len(needed) != len(a.Taps) {
			t.Fatal("unexpected whole field fallback", tick)
		}
		pose := slices.Index(visibleTourSparse[:], tick)
		if pose >= 0 {
			r.project(t, visibleTourView("gallery", tick))
			rowDemandPixels(t, a, r, index, rows, pose)
			poseCount++
		}
		taps, terms, exact := 0, 0, 0
		for i, yes := range needed {
			if yes {
				taps++
				terms += int(offsets[i+1] - offsets[i])
			}
			if pose >= 0 && rows[i].exact&(1<<pose) != 0 {
				if !yes {
					t.Fatalf("missing tick=%d face=%d row=%d", tick, a.Queries[i].Face, i)
				}
				exact++
			}
		}
		if pose >= 0 {
			t.Logf("tick=%d required=%d rows=%d terms=%d", tick, exact, taps, terms)
			reachable += exact
		}
		total += terms
		counts = append(counts, terms)
		if tick < 325 || tick > 360 {
			active += terms
			frames++
		}
	}
	slices.Sort(counts)
	if reachable == 0 || poseCount != len(visibleTourSparse) || frames != 327 || total >= len(counts)*len(words) {
		t.Fatal("missing coverage or no reduction")
	}
	t.Logf("gallery taps=%d coverageBytes=%d validityBytes=%d views=%d public=%d positiveTapPoses=%d fullTerms=%d meanTerms=%.0f p95=%d max=%d poweredMean=%.0f gatherTermsInclBlackout=%d fullInclBlackout=%d",
		len(rows), d.Bytes(), len(rows), len(counts), poseCount, reachable, len(words), float64(total)/float64(len(counts)), counts[(95*len(counts)-1)/100], counts[len(counts)-1], float64(active)/float64(frames), active+len(words), (frames+1)*len(words))
}
