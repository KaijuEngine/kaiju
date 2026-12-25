//go:build gireference && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/tinybvh"
)

// An intersection with an edge or directly at the end of a segment
// cannot establish partial blockage. These tests refer to the existing
// FP32 segment model, not a proof of continuous visibility everywhere.
func overlapBlocked(h tinybvh.Hit) bool {
	return h.T > 1e-6 && h.T < 1-1e-5 && h.U > 1e-6 && h.V > 1e-6 && h.U+h.V < 1-1e-6
}

type overlapPanel struct {
	id          int
	face        uint32
	normal      matrix.Vec3
	points      [5]matrix.Vec3
	lit, shadow uint8
	signal      [4]matrix.Vec3
}

// Retain a parent whenever any of its five direct samples has positive
// signal. Recheck that every shadow witness is an interior blocker, not
// a backface, black albedo or a segment coincident with its source.
func overlapLamp(t *testing.T, c *compactFixture, tick int) []overlapPanel {
	e := c.exchange
	l, _ := visibleLamp("nocturne", tick)
	fields := [5]*panelExchange{e, e.children[0], e.children[1], e.children[2], e.children[3]}
	var signals [5][]matrix.Vec3
	for i, f := range fields {
		signals[i] = f.signals(t, l, nil)
	}
	var active []overlapPanel
	var mixed, lost int
	for j, q := range e.basis {
		p := overlapPanel{id: j, face: q.Face, normal: e.normals[j]}
		for i, f := range fields {
			pt, n, lift := e.data(f.basis[j])
			if f.basis[j].Face != q.Face || pt != f.positions[j] || n != p.normal {
				t.Fatal("unexpected refinement")
			}
			p.points[i] = pt
			if i > 0 {
				p.signal[i-1] = signals[i][j]
			}
			if signals[i][j] != (matrix.Vec3{}) {
				p.lit |= 1 << i
			} else if l.Position.Subtract(pt).Dot(n) > 0 {
				o := pt.Add(lift)
				h, ok := e.tree.Intersect(tinybvh.Ray{Origin: o, Direction: l.Position.Subtract(o), Limit: 1})
				if ok && h.Prim != q.Face && overlapBlocked(h) {
					p.shadow |= 1 << i
				}
			}
		}
		if p.lit == 0 {
			continue
		}
		active = append(active, p)
		if p.shadow != 0 {
			mixed++
		}
		if p.lit&1 == 0 {
			lost++
		}
	}
	t.Logf("tick=%d global=%d anyLit=%d lampMixed=%d parentBlackChildLit=%d", tick, len(e.basis), len(active), mixed, lost)
	return active
}

type overlapCounts struct {
	// Categories: neither side proven mixed, receiver, lamp, both.
	pairs, strata               [4]int
	mass, y                     [4]float64
	separate, jointMixed, tests int
}

type overlapTap struct {
	set    [4]firsthit.Query
	weight float64
	rho    contactPoint
}

func (s *overlapCounts) measure(e *panelExchange, tap overlapTap, active []overlapPanel) {
	type origin struct {
		point, n matrix.Vec3
		count    int
	}
	// Grant sharing among coincident strata of one tap. Never infer a
	// cut from contrasting the rays of two different receiver strata.
	var origins []origin
	for i, q := range tap.set {
		if slices.Contains(tap.set[:i], q) {
			continue
		}
		p, n, lift := e.data(q)
		z := origin{p.Add(lift), n, 0}
		for _, r := range tap.set {
			if r == q {
				z.count++
			}
		}
		origins = append(origins, z)
	}
	for j := range active {
		p := &active[j]
		if tap.set[0].Face == p.face {
			continue
		}
		kind := -1
		var anyReceiver, jointMixed bool
		for _, z := range origins {
			var seen, blocked uint8
			for k, pt := range p.points {
				d := pt.Subtract(z.point)
				if z.n.Dot(d) <= 0 || p.normal.Dot(d) >= 0 {
					continue
				}
				s.tests++
				h, ok := e.tree.Intersect(tinybvh.Ray{Origin: z.point, Direction: d, Limit: 1.0001})
				if !ok {
					continue
				}
				if h.Prim == p.face {
					if h.T > 1-1e-5 && h.T < 1+1e-5 {
						seen |= 1 << k
					}
				} else if overlapBlocked(h) {
					blocked |= 1 << k
				}
			}
			anyReceiver = anyReceiver || seen != 0
			joint := seen & p.lit
			if joint == 0 {
				continue
			}
			class := 0
			if blocked != 0 {
				class |= 1
			}
			if p.shadow != 0 {
				class |= 2
			}
			kind = max(kind, class)
			s.strata[class]++
			// At least one jointly active endpoint and another tested
			// endpoint with just one leg clear (more restrictive).
			jointMixed = jointMixed || blocked&p.lit != 0 || seen&p.shadow != 0
			for k, child := range e.children {
				if joint&(2<<k) == 0 {
					continue
				}
				w := float64(z.count) * .25 * panelFactor(child.poly[p.id], cacheWorld(z.point), cacheWorld(z.n))
				s.mass[class] += w * tap.weight
				s.y[class] += w * tap.rho.Dot(cacheWorld(p.signal[k]))
			}
		}
		if kind >= 0 {
			s.pairs[kind]++
			if jointMixed {
				s.jointMixed++
			}
		} else if anyReceiver {
			s.separate++
		}
	}
}

func overlapScreen(t *testing.T, c *compactFixture, v compactView, panel []overlapPanel, geo []contactFace, slots []int, witness bool) {
	a := &c.atlas
	rows := map[int]int{}
	var taps []overlapTap
	missing := 0
	for j, q := range v.probes {
		albedo := visibleAlbedo(q, c.srcFaces[q.Face], &c.srcDonors[q.Face])
		q.Face = c.toPlayer[q.Face]
		var support float64
		pieceTransferTaps(a, q, func(at int, w matrix.Float) {
			if w <= 0 || slots[at] == 0 {
				return
			}
			support += float64(w)
			if _, ok := rows[at]; !ok {
				set, err := a.packetSamples(geo, slots[at]-1)
				if err != nil {
					t.Fatal(err)
				}
				rows[at] = len(taps)
				taps = append(taps, overlapTap{set: set})
			}
			r := &taps[rows[at]]
			weight := float64(w) * float64(v.weights[j])
			r.weight += weight
			r.rho = r.rho.Add(contactPoint{.2126 * float64(albedo[0]), .7152 * float64(albedo[1]), .0722 * float64(albedo[2])}.Scale(weight))
		})
		if math.Abs(support-1) > 1e-5 {
			missing++
		}
	}
	workers := min(4, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	out := make([]overlapCounts, len(taps))
	for k := range workers {
		wg.Go(func() {
			for i := k; i < len(taps); i += workers {
				out[i].measure(c.exchange, taps[i], panel)
			}
		})
	}
	wg.Wait()
	var all overlapCounts
	for _, s := range out {
		all.tests += s.tests
		all.separate += s.separate
		all.jointMixed += s.jointMixed
		for i := range 4 {
			all.pairs[i] += s.pairs[i]
			all.strata[i] += s.strata[i]
			all.mass[i] += s.mass[i]
			all.y[i] += s.y[i]
		}
	}
	share := func(s [4]float64) float64 {
		total := s[0] + s[1] + s[2] + s[3]
		if total == 0 {
			return math.NaN()
		}
		return 100 * (s[2] + s[3]) / total
	}
	t.Logf("tick=%d witness=%v probes=%d missing=%d taps=%d receiverTests=%d jointPairs=%v mixed=%d oneLegChange=%d splitOnly=%d uniqueStrataPairs=%v", v.tick, witness, len(v.probes), missing, len(taps), all.tests, all.pairs, all.pairs[1]+all.pairs[2]+all.pairs[3], all.jointMixed, all.separate, all.strata)
	t.Logf("tick=%d witness=%v childProjectedMass=%.6g lampMixedMass=%.4f%% rawY=%.6g lampMixedY=%.4f%%", v.tick, witness, all.mass, share(all.mass), all.y, share(all.y))
}

func TestOverlapCost(t *testing.T) {
	dir, path, prepared := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS"), os.Getenv("KAIJU_GI_PREPARED")
	if os.Getenv("KAIJU_GI_OVERLAP") != "1" || dir == "" || path == "" || prepared == "" || matrix.FloatBits != 32 {
		t.Skip("requires selector 17 FP32 geometry and public exports")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	c.packed(t, prepared, "0583edd2d34ee9f58ace629f3eba7dd4a6186c49167864f7757a71aa614c573f")
	c.exchange.refine(t, firstMaterials(c.donors))
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	slots := make([]int, c.atlas.Width*c.atlas.Height)
	for i, at := range c.atlas.Taps {
		slots[at] = i + 1
	}
	t.Log("Counts for at least one joint signal in parent+4 children [neither,receiver,lamp,both] with explicit facing blockers only. A single tap counts once. Strata collapse identical queries per tap. SplitOnly means both legs sampled clear but never at the same point. Child mass = raw projected child weight, Y includes donor signal and receiver material, both bilinear and occupancy weighted. Untested slivers may still be mixed.")
	for _, v := range c.views {
		if !slices.Contains([]int{61, 91, 123, 181}, v.tick) {
			continue
		}
		panel := overlapLamp(t, c, v.tick)
		overlapScreen(t, c, v, panel, geo, slots, false)
		if v.tick == 181 {
			r := newVisibleRaster(t, c.parts, c.layout)
			r.project(t, visibleTourView("nocturne", 181))
			const at = 679*visibleWidth + 778
			if int(r.owner[at]) != 1+c.toPlayer[12041] {
				t.Fatal("wrong face")
			}
			p := r.view.origin.Add(r.view.ray(778, 679).Scale(r.depth[at]))
			w := compactView{tick: 181, probes: []chartref.Query{{Face: 12041, Position: matrix.NewVec3(p[0], p[1], p[2])}}, weights: []int{1}}
			overlapScreen(t, c, w, panel, geo, slots, true)
		}
	}
}
