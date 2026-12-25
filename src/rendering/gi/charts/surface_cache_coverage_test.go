// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Can the geometry builder certify an entire fixed surface bin once?
// Use the full square even at triangle boundaries. This deliberately
// overestimates the area that has to be safe. A rejected bin still needs
// a representation. Never infer that a zero light value is acceptable.
func (p *patchOracle) fixedCoverage() []bool {
	ok := make([]bool, len(p.entries))
	for i, a := range p.axes {
		for y := range a.rows {
			for x := range a.cols {
				b := p.base[i] + y*a.cols + x
				if p.entries[b]>>16 == 0 {
					continue
				}
				var square [5]matrix.Vec3
				for k := range 4 {
					u := matrix.Float(x+k%2) * .25
					v := matrix.Float(y+k/2) * .25
					square[k] = a.o.Add(a.u.Scale(u)).Add(a.v.Scale(v))
				}
				ok[b] = p.certify(uint32(i), b, square)
			}
		}
	}
	return ok
}

// Measure address reuse, never irradiance reuse. The lamp can change
// while the exact same world address remains in view. This CPU replay
// measures neither filtering quality nor the cost of finding active bins.
func TestSurfaceCacheCoverage(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			p := newPatchOracle(t, dir, name)
			fixed := p.fixedCoverage()
			previous := make([]bool, len(fixed))
			var first [3][]bool
			var total, direct, peakFixed, peakOther, repeated, eligible int
			var worst float64
			for i, tick := range visibleTourSparse {
				p.r.project(t, visibleTourView(name, tick))
				clear(p.used)
				hits, fast, active, other := 0, 0, 0, 0
				for j, id := range p.r.owner {
					if id == 0 {
						continue
					}
					hits++
					face := id - 1
					q := p.point(j)
					b, _ := p.axes[face].bin(q)
					b += p.base[face]
					if p.entries[b]&65535 != face {
						t.Fatal("wrong surface", tick, j, b)
					}
					if fixed[b] {
						fast++
						p.audit(face, face, q, p.fixed[b])
					}
					if p.used[b] {
						continue
					}
					p.used[b] = true
					if !fixed[b] {
						other++
						continue
					}
					active++
					if i > 0 && tick == visibleTourSparse[i-1]+1 {
						eligible++
						if previous[b] {
							repeated++
						}
					}
				}
				if hits == 0 || p.d.unsafe+p.d.blocked+p.d.far != 0 {
					t.Fatal("missing coverage or invalid link", tick, hits, p.d)
				}
				if i < len(first) {
					first[i] = slices.Clone(p.used)
				}
				if k := i - (len(visibleTourSparse) - len(first)); k >= 0 && !slices.Equal(first[k], p.used) {
					t.Fatal("return changed surface addresses", tick)
				}
				previous, p.used = p.used, previous
				total += hits
				direct += fast
				peakFixed, peakOther = max(peakFixed, active), max(peakOther, other)
				worst = max(worst, float64(hits-fast)/float64(hits))
				t.Logf("tick %d fixed %d other %d pixels needing detail %d/%d", tick, active, other, hits-fast, hits)
			}
			if direct == 0 || eligible == 0 || repeated == 0 {
				t.Fatal("no fixed-address reuse")
			}
			t.Logf("fixed pixels %d/%d (%.2f%%), worst detail %.2f%%, peak fixed %d other %d, consecutive repeated fixed %d/%d (%.2f%%), audited links %d",
				direct, total, 100*float64(direct)/float64(total), 100*worst, peakFixed, peakOther, repeated, eligible, 100*float64(repeated)/float64(eligible), p.d.links)
		})
	}
}
