//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// Count contact-only tessellation with a separate address per leaf. A
// private convex n-gon costs n corners and n-2 triangles before inserting
// T-junctions. Count dark leaves too, since depth and PBR still need them.
type readerTopology struct {
	leaves, vertices, triangles, narrow int
}

func (s *readerTopology) add(p *cachePoly) {
	s.leaves++
	s.vertices += p.n
	s.triangles += p.n - 2
	// Quantizing a 25-cm grid to 16 bits per axis would be optimistic.
	// Count edges shorter than 1/65535 of even this small interval.
	a := p.points[p.n-1]
	for _, b := range p.points[:p.n] {
		if d := a.Subtract(b); matrix.Vec2Dot(d, d) < 1./(65535.*65535.) {
			s.narrow++
			break
		}
		a = b
	}
}

// Classify a full bin of unmodified triangle-local coordinates. An interval
// never decides a side when the packed FP32 test is close to a cut. Skip
// forced branches and collapse adjacent dark leaves. This grants free
// storage of every remaining subtree and free selection of the bin.
func readerCuts(a *PieceAtlas, k uint32, x, y, r float64) (int, bool) {
	if k == cacheUnknown {
		return 0, true
	}
	if k&cacheBranch == 0 {
		return 0, a.Rects[k].W == 0
	}
	n := a.Regions.Nodes[k&^cacheBranch:]
	u, v, w := float64(math.Float32frombits(n[0])), float64(math.Float32frombits(n[1])), float64(math.Float32frombits(n[2]))
	d := u*x + v*y + w
	span := (math.Abs(u) + math.Abs(v)) * r
	pad := 8 * float64(matrix.FloatEpsilon) * (math.Abs(u*x) + math.Abs(v*y) + math.Abs(w) + span + 1)
	if d+span < -pad {
		return readerCuts(a, n[3], x, y, r)
	}
	if d-span > pad {
		return readerCuts(a, n[4], x, y, r)
	}
	i, l := readerCuts(a, n[3], x, y, r)
	j, h := readerCuts(a, n[4], x, y, r)
	if l && h {
		return 0, true
	}
	return 1 + i + j, false
}

// CPU-only cost screen for contact-only remeshing vs an ownership atlas.
// Counts pixels on sparse unchanged public views, without inferring GPU time.
func TestContactReaderCensus(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	for _, name := range []string{"nocturne", "gallery", "textured"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			a, err := BuildExposedPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, l)
			var live, dark readerTopology
			var visit func(uint32, cachePoly)
			visit = func(k uint32, p cachePoly) {
				if p.n < 3 {
					return
				}
				if k == cacheUnknown {
					dark.add(&p)
					return
				}
				if k&cacheBranch == 0 {
					if a.Rects[k].W == 0 {
						dark.add(&p)
					} else {
						live.add(&p)
					}
					return
				}
				n := a.Regions.Nodes[k&^cacheBranch:]
				line := cacheLine{math.Float32frombits(n[0]), math.Float32frombits(n[1]), math.Float32frombits(n[2])}
				visit(n[3], p.clip(line, true))
				visit(n[4], p.clip(line, false))
			}
			var split int
			for i, f := range r.faces {
				frame, err := makeCacheFrame(a.Axes[i], f)
				if err != nil {
					t.Fatal(err)
				}
				root := a.Regions.Roots[i]
				if root != cacheUnknown && root&cacheBranch != 0 {
					split++
				}
				visit(root, frame.triangle)
			}
			t.Logf("faces=%d split=%d live=%+v dark=%+v", len(r.faces), split, live, dark)
			for _, scale := range []int{1, 2, 4} {
				// A one-word address for constant cells. Retain the original
				// primitive projection and use the outer bin for edge overrun.
				offsets := make([]int, len(r.faces))
				var bins, single, tests int
				for i, axis := range a.Axes {
					k := a.Regions.Roots[i]
					if k == cacheUnknown || k&cacheBranch == 0 {
						offsets[i] = -1
						continue
					}
					offsets[i] = bins
					bins += axis.Cols * axis.Rows * scale * scale
				}
				if bins > 1<<24 {
					t.Fatal("bin budget")
				}
				counts := make([]uint8, bins)
				for i, axis := range a.Axes {
					if offsets[i] < 0 {
						continue
					}
					for y := range axis.Rows * scale {
						for x := range axis.Cols * scale {
							h := .5 / float64(scale)
							n, _ := readerCuts(&a, a.Regions.Roots[i], float64(2*x+1)*h, float64(2*y+1)*h, h+.002)
							if n == 0 {
								single++
							}
							tests += n
							counts[offsets[i]+y*axis.Cols*scale+x] = uint8(min(n, 255))
						}
					}
				}
				var hist [6]int
				var foreground int
				for _, tick := range []int{12, 72, 132, 192, 252, 312} {
					r.project(t, visibleTourView(name, tick))
					for j, id := range r.owner {
						if id == 0 {
							continue
						}
						foreground++
						i := id - 1
						if offsets[i] < 0 {
							hist[0]++
							continue
						}
						p := r.view.origin.Add(r.x[j%visibleWidth].Add(r.y[j/visibleWidth]).Scale(r.depth[j]))
						f := a.Axes[i]
						d := matrix.NewVec3(p[0], p[1], p[2]).Subtract(f.Origin)
						x := min(f.Cols*scale-1, max(0, int(d.Dot(f.U)*matrix.Float(scale))))
						y := min(f.Rows*scale-1, max(0, int(d.Dot(f.V)*matrix.Float(scale))))
						n := counts[offsets[i]+y*f.Cols*scale+x]
						switch {
						case n == 0:
							hist[1]++
						case n == 1:
							hist[2]++
						case n <= 3:
							hist[3]++
						case n <= 7:
							hist[4]++
						default:
							hist[5]++
						}
					}
				}
				if foreground == 0 {
					t.Fatal("no public coverage")
				}
				var pct [6]float64
				for j, v := range hist {
					pct[j] = math.Round(1e4*float64(v)/float64(foreground)) / 100
				}
				t.Logf("scale=%d bins=%d constant=%d replicatedCuts=%d foreground=%d pixel pct direct/constant/1/2-3/4-7/8+ cuts=%v", scale, bins, single, tests, foreground, pct)
			}
		})
	}
}
