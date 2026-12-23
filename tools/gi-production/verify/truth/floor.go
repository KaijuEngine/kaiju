// Copyright (c) 2015-present Brent Farris. MIT License.

package main

import (
	"fmt"
	"log"
	"math"
)

// The +Y floor's authored quad axes are +Z and +X. Its OBJ fan and the
// triangular subdivisions use the low-low to high-high cell diagonal.
func floorCell(b box, p vec) (taps [4]vec, weights [2][4]float64) {
	const n = 13
	z, x := (p[2]-b.lo[2])*n/b.Size[2], (p[0]-b.lo[0])*n/b.Size[0]
	i, j := int(z), int(x)
	// Reject other regions explicitly. Every tap of this frozen cell lies
	// strictly inside the second fan triangle. No inset or seam rule applies.
	if i < 1 || i+1 >= j || j+1 >= n || p[1] != b.hi[1] {
		log.Fatal("expected interior floor chart cell")
	}
	for c := range taps {
		taps[c] = vec{b.lo[0] + float64(j+c/2)*b.Size[0]/n, b.hi[1], b.lo[2] + float64(i+c%2)*b.Size[2]/n}
	}
	f, g := z-float64(i), x-float64(j)
	weights[0] = [4]float64{1 - max(f, g), max(0, f-g), max(0, g-f), min(f, g)}
	weights[1] = [4]float64{(1 - f) * (1 - g), f * (1 - g), (1 - f) * g, f * g}
	return taps, weights
}

// The integration stream is paired across taps and the direct reference.
// Weigh each replicate separately so error bars include the covariance.
func (s *scene) floorCeiling(p probe, low, high samples) {
	if p.object != "Atrium" || p.face != 2 {
		log.Fatal("unexpected floor probe")
	}
	taps, weights := floorCell(s.Parts[p.id], p.point)
	// A buried site has no exposed surface to integrate. Preserve the original
	// cell assertion, but also report a diagnostic with those taps excluded
	// for the second set. This changes no production or scored probe values.
	var buried [4]bool
	for c, q := range taps {
		for j, b := range s.Parts {
			if j == p.id {
				continue
			}
			if q[0] >= b.lo[0] && q[0] <= b.hi[0] && q[2] >= b.lo[2] && q[2] <= b.hi[2] && q[1]+1e-9 >= b.lo[1] && q[1]+1e-9 <= b.hi[1] {
				if p.name != "Tile-step" {
					log.Fatal("buried floor tap ", c)
				}
				fmt.Printf("  floor tap %d   XYZ=(%s) inside %s original weights=%.7f/%.7f\n", c, rgb(q), b.Name, weights[0][c], weights[1][c])
				buried[c] = true
				weights[0][c], weights[1][c] = 0, 0
				break
			}
		}
	}
	if buried != [4]bool{} {
		fmt.Println("  Diagnostic only. Renormalizing exposed taps.")
		for j, w := range weights {
			sum := w[0] + w[1] + w[2] + w[3]
			if sum <= 0 {
				log.Fatal("no exposed floor taps")
			}
			for k := range w {
				weights[j][k] /= sum
			}
		}
	}
	var result [2][2]samples
	for c, q := range taps {
		if buried[c] {
			continue
		}
		tap := p
		tap.point = q
		for resolution, n := range [2]int{128, 512} {
			values := s.reference(tap, n)
			for method, w := range weights {
				for r, v := range values {
					result[method][resolution][r].rgb.AddAssign(v.rgb.Scale(w[c]))
				}
			}
			if resolution == 1 {
				mean, se := values.stats()
				fmt.Printf("  floor tap %d   XYZ=(%s) Y=%.8f SE=%.3g weights=%.7f/%.7f\n", c, rgb(q), Y(mean.rgb), se, weights[0][c], weights[1][c])
			}
		}
	}
	for method, label := range []string{"triangle", "bilinear"} {
		var errorY [2]float64
		for resolution, direct := range [2]samples{low, high} {
			reconstructed := result[method][resolution]
			mean, se := reconstructed.stats()
			ref, _ := direct.stats()
			var delta samples
			for r := range delta {
				delta[r].rgb = reconstructed[r].rgb.Subtract(direct[r].rgb)
			}
			err, paired := delta.stats()
			errorY[resolution] = Y(err.rgb)
			fmt.Printf("  ideal %-8s %-6s %s Y=%.8f SE=%.3g bias=%+.3f%% errorY=%+.8f pairedSE=%.3g", label, [2]string{"coarse", "fine"}[resolution], rgb(mean.rgb), Y(mean.rgb), se, 100*Y(err.rgb)/Y(ref.rgb), Y(err.rgb), paired)
			if resolution == 1 {
				drift := errorY[1] - errorY[0]
				status := "resolved"
				if math.Abs(drift) > .005*Y(ref.rgb) || 2*paired > .005*Y(ref.rgb) {
					status = "uncertain"
				}
				fmt.Printf(" errorDrift=%+.3g %s", drift, status)
			}
			fmt.Println()
		}
	}
}
