// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Every 30 degrees of camera travel, the yaw limits, blackout edges
// and all three return pairs. Freeze these before the full replay.
var visibleTourSparse = [...]int{
	10, 11, 12, 31, 61, 91, 121, 123, 124, 151, 181, 211, 213, 214,
	241, 271, 301, 303, 304, 324, 325, 331, 360, 361, 362, 370, 371, 372,
}

type visibleTourStats struct {
	visibleDemand
	tick int
	span float64
	long int
}

// Record the world-space diagonal of each tile/face AABB as a conservative
// upper bound on the distance between its furthest two ordinary pixel hits.
func (f visibleFrame) measureTour(t *testing.T, tick int) visibleTourStats {
	stats := visibleTourStats{tick: tick}
	v := f.view
	stats.visibleDemand = f.count(t, 16, func(id uint32, pixels []int) int {
		var lo, hi contactPoint
		for i, j := range pixels {
			p := v.ray(j%v.width, j/v.width).Scale(f.depth[j])
			if i == 0 {
				lo, hi = p, p
				continue
			}
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			}
		}
		d := hi.Subtract(lo).Length()
		stats.span = max(stats.span, d)
		if d > .25 {
			stats.long += len(pixels)
		}
		return 1
	})
	return stats
}

func (f visibleFrame) auditTour(t *testing.T, raw visibleTourStats, s visibleSupport) {
	v := f.view
	var radius, squared float64
	var far int
	stats := f.count(t, 16, func(id uint32, pixels []int) int {
		var points [256]matrix.Vec3
		var assignment [256]int
		for i, j := range pixels {
			p := v.origin.Add(v.ray(j%v.width, j/v.width).Scale(f.depth[j]))
			points[i] = matrix.NewVec3(p[0], p[1], p[2])
		}
		sites := s.group(t, id, points[:len(pixels)], assignment[:len(pixels)])
		for i, anchor := range assignment[:len(pixels)] {
			d := float64(points[anchor].Subtract(points[i]).LengthSquared())
			radius = max(radius, d)
			squared += d
			if d > .25*.25 {
				far++
			}
		}
		return sites
	})
	if s.assigned != raw.hits || stats.sites != s.sites || s.validationRays+s.sites != raw.hits || s.groups != raw.sites {
		t.Fatal("incomplete receiver assignment", raw.tick)
	}
	t.Logf("tick %d hits %d groups %d -> %d finite (%d singletons, peak %d/tile, %d B), occluded %d/%d, uncertain %d pixels in %d sites, row tests %d, finite tests %d, max relevant %d, distances max %.4f m rms %.4f m >25cm %d", raw.tick, s.assigned, s.groups, s.sites, s.singletons, stats.peak, 8*len(f.owner)+56*s.sites, s.validationBlocked, s.validationRays, s.uncertainHits, s.uncertainSites, s.rowTests, s.tests, s.maxRelevant, math.Sqrt(radius), math.Sqrt(squared/float64(max(1, s.assigned))), far)
	if s.validationBlocked != 0 || s.sites > visibleSiteLimit {
		t.Errorf("tick %d visible sharing rejected", raw.tick)
	}
}

func TestVisibleTour(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("saved mobile cameras use float32")
	}
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the saved fixture directory")
	}
	ticks := visibleTourSparse[:]
	if os.Getenv("KAIJU_GI_VISIBLE_FULL") == "1" {
		ticks = make([]int, 363)
		for i := range ticks {
			ticks[i] = 10 + i
		}
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			var peak, pressure, widest, longest, least, solo visibleTourStats
			var records [373]visibleTourStats
			var total, over, hits int
			raster := newVisibleRaster(t, parts, l)
			for _, tick := range ticks {
				raster.project(t, visibleTourView(name, tick))
				r := raster.measure(tick)
				records[tick] = r
				if tick >= 370 {
					start := records[tick-360]
					start.tick = tick
					if start != r {
						t.Fatal("changed demand on return", start, r)
					}
				}
				if tick == 10 || r.sites < least.sites {
					least = r
				}
				if r.sites > peak.sites {
					peak = r
				}
				if r.peak > pressure.peak {
					pressure = r
				}
				if r.span > widest.span {
					widest = r
				}
				if r.long > longest.long {
					longest = r
				}
				if r.singletons > solo.singletons {
					solo = r
				}
				total += r.sites
				hits += r.hits
				if r.sites > visibleSiteLimit {
					over++
				}
			}
			t.Logf("%d frames %d hits, raw min %d@%d mean %.1f max %d@%d (%d over limit), max tile %d@%d max singletons %d@%d max diagonal %.4f m@%d, max pixels in >25cm groups %d@%d", len(ticks), hits, least.sites, least.tick, float64(total)/float64(len(ticks)), peak.sites, peak.tick, over, pressure.peak, pressure.tick, solo.singletons, solo.tick, widest.span, widest.tick, longest.long, longest.tick)
			if over > 0 || peak.sites == 0 {
				t.Fatal("raw site capacity rejected")
			}
			s := newVisibleSupport(t, parts, l)
			// Force a discontinuous jump from start to maximum turn and back.
			// No receiver survives a frame, including the repeated camera.
			audit := []int{10, 213, 370}
			for _, tick := range []int{peak.tick, pressure.tick, widest.tick, longest.tick, solo.tick} {
				if tick != 0 && !slices.Contains(audit, tick) {
					audit = append(audit, tick)
				}
			}
			for _, tick := range audit {
				f := visibleCapture(t, parts, l, visibleTourView(name, tick))
				raster.project(t, f.view)
				if !slices.Equal(raster.owner, f.owner) || !slices.Equal(raster.depth, f.depth) || records[tick] != f.measureTour(t, tick) {
					t.Fatal("raster, depth or group mismatch", tick)
				}
				f.auditTour(t, records[tick], *s)
			}
		})
	}
}
