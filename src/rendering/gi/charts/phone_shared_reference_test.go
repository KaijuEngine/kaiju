//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// A receiver is allowed a donor if at least one of its four clipped
// footprint strata sees the donor on the right side of its own triangle.
type phoneReceiver struct {
	origins [4]matrix.Vec3
	n       matrix.Vec3
	face    uint32
}

func (r *phoneReceiver) sees(e *panelExchange, o matrix.Vec3, j int) bool {
	d := e.positions[j].Subtract(o)
	if r.face == e.basis[j].Face || r.n.Dot(d) <= 0 || e.normals[j].Dot(d) >= 0 {
		return false
	}
	h, ok := e.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001})
	return ok && h.Prim == e.basis[j].Face
}

// Cluster a neighbourhood in angular visibility space. Compare the first
// triangle in each world direction and the distance to it. Include normals
// and position to disambiguate views into open space. A pilot affects only
// the grouping. The final common support always uses actual donor rays.
func phoneCluster(e *panelExchange, rows []phoneReceiver) []int {
	const directions = 128
	type pilot struct {
		p, n  matrix.Vec3
		face  [directions]uint32
		depth [directions]matrix.Float
	}
	var rays [directions]matrix.Vec3
	for j := range rays {
		z := (2*float64(j)+1)/directions - 1
		s, c := math.Sincos(float64(j) * 2.399963229728653)
		r := math.Sqrt(1 - z*z)
		rays[j] = matrix.NewVec3(r*c, r*s, z)
	}
	p := make([]pilot, len(rows))
	for i, r := range rows {
		v := &p[i]
		v.n = r.n
		for _, o := range r.origins {
			v.p.AddAssign(o.Scale(.25))
		}
		for j, d := range rays {
			if d.Dot(r.n) <= 0 {
				continue
			}
			h, ok := e.tree.Intersect(tinybvh.Ray{Origin: r.origins[j%4], Direction: d, Limit: math.MaxFloat32})
			if ok {
				v.face[j], v.depth[j] = h.Prim+1, h.T
			}
		}
	}
	n := len(rows)
	dist := make([]matrix.Float, n*n)
	for i := range p {
		a := &p[i]
		for j := range p[:i] {
			b := &p[j]
			d := 8*a.n.Subtract(b.n).LengthSquared() + min(8, 2*a.p.Subtract(b.p).LengthSquared())
			for k := range rays {
				if a.face[k] != b.face[k] {
					d++
				} else if a.face[k] != 0 {
					d += min(1, matrix.Abs(a.depth[k]-b.depth[k])/(.1+min(a.depth[k], b.depth[k])))
				}
			}
			dist[i*n+j], dist[j*n+i] = d, d
		}
	}
	// Greedy facility location followed by medoid refinement. Each new
	// centre minimizes total distance to the nearest available centre.
	labels := make([]int, n)
	var centres [4]int
	for k := range centres {
		best := matrix.Float(math.MaxFloat32)
		for i := range rows {
			var sum matrix.Float
			for j := range rows {
				d := dist[i*n+j]
				for _, c := range centres[:k] {
					d = min(d, dist[c*n+j])
				}
				sum += d
			}
			if sum < best {
				best, centres[k] = sum, i
			}
		}
	}
	for iter := range 6 {
		for i := range rows {
			labels[i] = 0
			for k, c := range centres {
				if dist[i*n+c] < dist[i*n+centres[labels[i]]] {
					labels[i] = k
				}
			}
		}
		if iter == 5 {
			break
		}
		old := centres
		for k := range centres {
			best := matrix.Float(math.MaxFloat32)
			for i, g := range labels {
				if g != k {
					continue
				}
				var sum matrix.Float
				for j, b := range labels {
					if b == k {
						sum += dist[i*n+j]
					}
				}
				if sum < best {
					best, centres[k] = sum, i
				}
			}
		}
		if old == centres {
			break
		}
	}
	return labels
}

type phoneScreen struct {
	e              *panelExchange
	mass, scratch  []float64
	masks          []uint8
	full, retained float64
}

// Oracle grants each receiving tap its exact projected coefficient for
// each common donor, even when it varies across members. Choose the best
// two rows out of four by supported projected mass, plus one private donor.
// A third diagnostic grants all four rows. No omitted mass is reallocated.
func (s *phoneScreen) project(rows []phoneReceiver, labels []int, i int, light []matrix.Vec3) [3]matrix.Vec3 {
	e, r := s.e, &rows[i]
	clear(s.mass)
	for _, o := range r.origins {
		clear(s.scratch)
		total := 0.
		for j := range e.basis {
			if r.sees(e, o, j) {
				s.scratch[j] = panelFactor(e.poly[j], cacheWorld(o), cacheWorld(r.n))
				total += s.scratch[j]
			}
		}
		scale := .25 / max(1, total)
		for j, w := range s.scratch {
			s.mass[j] += scale * w
		}
	}
	var present uint8
	for _, g := range labels {
		present |= 1 << g
	}
	var mass [16]float64
	var rgb [16]contactPoint
	var peak [16]float64
	var residual [16]contactPoint
	for j, w := range s.mass {
		if w == 0 {
			continue
		}
		if s.masks[j] == 0 {
			mask := present
			for k, g := range labels {
				if mask&(1<<g) == 0 || k == i {
					continue
				}
				seen := false
				for _, o := range rows[k].origins {
					if rows[k].sees(e, o, j) {
						seen = true
						break
					}
				}
				if !seen {
					mask &^= 1 << g
				}
				if mask == 0 {
					break
				}
			}
			s.masks[j] = 16 | mask
		}
		m := s.masks[j] & 15
		c := cacheWorld(light[j]).Scale(w)
		mass[m] += w
		rgb[m] = rgb[m].Add(c)
		if w > peak[m] {
			peak[m], residual[m] = w, c
		}
	}
	var full contactPoint
	for j, r := range rgb {
		full = full.Add(r)
		s.full += mass[j]
	}
	var best, all contactPoint
	bestMass := -1.
	for _, pair := range [...]int{3, 5, 6, 9, 10, 12, 15} {
		var c, last contactPoint
		var kept, spare float64
		for j, w := range mass {
			if j&pair != 0 {
				kept += w
				c = c.Add(rgb[j])
			} else if peak[j] > spare {
				spare, last = peak[j], residual[j]
			}
		}
		if pair == 15 {
			all = c.Add(last)
		} else if kept+spare > bestMass {
			bestMass, best = kept+spare, c.Add(last)
		}
	}
	s.retained += bestMass
	var out [3]matrix.Vec3
	for k, c := range [3]contactPoint{full, best, all} {
		out[k] = matrix.NewVec3(c[0], c[1], c[2])
	}
	return out
}

// TestPhoneSharedRows is a rejection screen for sharing whole unlit rows.
// The 8-byte address reserves two 13-bit IDs, two 7-bit weights and a
// private 16-bit donor plus 8-bit weight. Grant unquantized coefficients,
// unlimited donor count per atom and free projection onto common support.
// Only the nominal 128/384-term implementation is priced. Screen results
// do not demonstrate a realizable factorization or a complete phone budget.
func TestPhoneSharedRows(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	for _, name := range []string{"nocturne", "gallery", "textured"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			a, err := BuildExposedPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			geo, err := contactGeometry(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			e := newPanelExchange(t, parts, l, faces, donors)
			order := maskBlockOrder(e, &a)
			s := phoneScreen{e: e, mass: make([]float64, len(e.basis)), scratch: make([]float64, len(e.basis)), masks: make([]uint8, len(e.basis))}
			stride := 384
			if len(faces) > 10000 {
				stride = 128
			}
			block := 4
			for 4*((len(order)+block-1)/block)*4*stride+8*len(order) > 5000000 {
				block += 4
			}
			atomCount := 4 * ((len(order) + block - 1) / block)
			if atomCount > 8192 {
				t.Fatal("atom ID overflow")
			}
			t.Logf("rows=%d atom capacity=%d stride=%d bytes=%d neighbourhood=%d", len(order), atomCount, stride, atomCount*4*stride+8*len(order), block)
			var black []visibleDonor
			var stats [3]reflectorStats
			score := func(tick int, probes []chartref.Query, weights []int, rho func(int, matrix.Float, matrix.Float) matrix.Vec3, rays int, seed uint64) {
				lamp, _ := visibleLamp(name, tick)
				light := e.signals(t, lamp, black)
				ref, err := chartref.Evaluate(faces, []incident.Source{lamp}, rho, probes, rays, seed)
				if err != nil {
					t.Fatal(err)
				}
				// Restrict execution only. Every evaluated neighbourhood uses
				// the same full membership it would have in the whole atlas.
				want := map[int][3]matrix.Vec3{}
				for _, q := range probes {
					pieceTransferTaps(&a, q, func(at int, w matrix.Float) {
						if w > 0 {
							want[at] = [3]matrix.Vec3{}
						}
					})
				}
				blocks, checked := 0, 0
				for base := 0; base < len(order); base += block {
					ids := order[base:min(base+block, len(order))]
					needed := false
					for _, id := range ids {
						if _, ok := want[int(a.Taps[id])]; ok {
							needed = true
							break
						}
					}
					if !needed {
						continue
					}
					blocks++
					rows := make([]phoneReceiver, len(ids))
					for k, id := range ids {
						qs, err := a.packetSamples(geo, id)
						if err != nil {
							t.Fatal(err)
						}
						for j, q := range qs {
							p, n, lift := e.data(q)
							rows[k].origins[j], rows[k].n, rows[k].face = p.Add(lift), n, q.Face
						}
					}
					labels := phoneCluster(e, rows)
					clear(s.masks)
					for i, id := range ids {
						at := int(a.Taps[id])
						if _, ok := want[at]; ok {
							want[at] = s.project(rows, labels, i, light)
							checked++
						}
					}
				}
				t.Logf("tick=%d probes=%d evaluated taps=%d/%d neighbourhoods=%d", tick, len(probes), checked, len(want), blocks)
				for i, q := range probes {
					var rgb [3]matrix.Vec3
					pieceTransferTaps(&a, q, func(at int, w matrix.Float) {
						for k, c := range want[at] {
							rgb[k].AddAssign(c.Scale(w))
						}
					})
					for k, c := range rgb {
						stats[k].add(ref[i], c, visibleAlbedo(q, faces[q.Face], &donors[q.Face]), weights[i], 0, 0)
					}
				}
			}
			report := func(label string) {
				if s.full <= 0 || s.retained > s.full+1e-8 {
					t.Fatal("invalid support mass")
				}
				t.Logf("%s two-row projected mass retained=%.3f%%", label, 100*s.retained/s.full)
				for k, v := range stats {
					if v.err.truth <= 0 || v.ref <= 0 {
						t.Fatal("missing reference")
					}
					t.Logf("%s %s Y NMAE=%.3f%% brightness=%.3f%% red=%.3f%% lost=%d/%d", label, [3]string{"full", "bestTwo+private", "allFour+private"}[k], 100*v.err.absolute/v.err.truth, 100*v.err.estimate/v.err.truth, 100*v.got/v.ref, v.lost, v.positive)
				}
				stats = [3]reflectorStats{}
				s.full, s.retained = 0, 0
			}
			r := newVisibleRaster(t, parts, l)
			support := newVisibleSupport(t, parts, l)
			support.detail = newVisibleDetail(t, parts, l)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, support)
			probes := make([]chartref.Query, len(weights))
			for i := range probes {
				probes[i] = pairs[2*i]
			}
			score(12, probes, weights, func(i int, u, v matrix.Float) matrix.Vec3 { return donors[i].reflectance(u, v) }, 16384, 0xc5be3741)
			report("tick12")
			if name == "gallery" {
				patch := newReflectorWorld(t, dir)
				black = patch.black
				for _, x := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
					lamp, _ := visibleLamp(name, x[0])
					q, w := patch.patch(t, x[0], x[1], lamp, false)
					score(x[0], q, w, patch.delta, 4096, 0xbd651a4+uint64(x[0]))
				}
				report("hidden")
			}
		})
	}
}
