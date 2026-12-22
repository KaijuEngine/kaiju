package meshgi

import (
	"math"
	"math/rand/v2"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// TestMeshLossAudit follows TestMeshGallery's 32x18 primary grid, seeds
// and five-bounce paths. It consults a frozen cache at the actual hit of
// each independent walk. No audit ray feeds the solver. This is a series
// of counterfactual integrals, not a replay of the solver's sampled paths.
//
// For every hop, reference = cameraMiss + absent + incompatible + reached.
// Absent and incompatible charge the first failing donor and all later
// energy to one cause. Rescue counts only the direct term *at* the first
// rejected hit. Projected replaces the last reachable donor's direct term
// with cached lighting while keeping actual intermediate albedos and rays.
// FirstLink replaces the path after one true ray with cached direct and
// four indirect layers. Both substitutions use the cache's own units,
// with the true hit albedo applied to E23–25 irradiance divided by pi.
// PackError isolates the luminance cost of the stored reflectances
// along each path and packed fallback radiance at the first rejection.
// Raw and Displayed replay the solver's own layers before and after
// parent blending and filtering. Estimate is the unmodified lookup.
// All reported luminances are normalized per primary hit.
type auditEnergy struct {
	ref, cameraMiss, absent, incompatible, reached  float64
	rescue, projected, substitutionError, packError float64
}

func (a *auditEnergy) add(b auditEnergy) {
	a.ref += b.ref
	a.cameraMiss += b.cameraMiss
	a.absent += b.absent
	a.incompatible += b.incompatible
	a.reached += b.reached
	a.rescue += b.rescue
	a.projected += b.projected
	a.substitutionError += b.substitutionError
	a.packError += b.packError
}

type auditProbe struct {
	hops                [depth]auditEnergy
	estimate, firstLink float64
	misses, count       int
}

func (p *auditProbe) add(q auditProbe) {
	for i, v := range q.hops {
		p.hops[i].add(v)
	}
	p.estimate += q.estimate
	p.firstLink += q.firstLink
	p.misses += q.misses
	p.count += q.count
}

func auditWalk(s *Solver, h Hit, l Light, rng *rand.Rand, out *auditProbe) {
	weight, packedWeight := h.Albedo, h.Albedo
	absent, rejected := false, false
	for j := range depth {
		n := h.Normal
		a := vec{1, 0, 0}
		if matrix.Abs(n[0]) > .9 {
			a = vec{0, 1, 0}
		}
		b := n.Cross(a).Normal()
		u := scalar(rng.Float32())
		theta := scalar(rng.Float32() * 2 * math.Pi)
		d := b.Scale(matrix.Sqrt(u) * matrix.Cos(theta)).Add(n.Cross(b).Scale(matrix.Sqrt(u) * matrix.Sin(theta))).Add(n.Scale(matrix.Sqrt(1 - u)))
		var ok bool
		h, ok = s.scene.Trace(h.Position.Add(n.Scale(offset)), d, matrix.FloatMax)
		if !ok {
			break
		}
		direct := s.Direct(h, l)
		value := float64(luminance(weight.Multiply(direct)))
		e := &out.hops[j]
		e.ref += value
		through := weight
		weight.MultiplyAssign(h.Albedo)
		switch {
		case out.misses > 0:
			e.cameraMiss += value
			continue
		case absent:
			e.absent += value
			continue
		case rejected:
			e.incompatible += value
			continue
		}
		id := s.graph.donor(h, false)
		if id < 0 {
			k, _, _ := cell(h, s.graph.coarse, true)
			if s.graph.find(k) < 0 {
				absent = true
				e.absent += value
			} else {
				rejected = true
				e.incompatible += value
			}
			e.rescue += value
			if s.graph.energy != nil {
				packed := unpackLight(packLight(direct))
				e.packError += math.Abs(float64(luminance(packedWeight.Multiply(packed))) - value)
			}
			continue
		}

		p := &s.graph.nodes[id]
		e.reached += value
		if s.graph.energy != nil {
			through = weight // This vertex stores incident light.
		}
		approx := float64(luminance(through.Multiply(p.outgoing)))
		e.projected += approx
		e.substitutionError += math.Abs(approx - value)
		if s.graph.energy != nil {
			packedWeight.MultiplyAssign(unpackMaterial(packMaterial(h.Albedo)))
			packed := float64(luminance(packedWeight.Multiply(p.outgoing)))
			e.packError += math.Abs(packed - approx)
		}
		if j == 0 {
			v := p.outgoing
			for k := range depth - 1 {
				v.AddAssign(p.history[k])
			}
			out.firstLink += float64(luminance(through.Multiply(v)))
		}
	}
}

// Replay the linear, static display path a layer at a time after all
// walks are done. Keep the original graph untouched. The sum must match
// the solver's actual output at each probe, including misses.
func auditLayers(t *testing.T, s *Solver, view []Hit) (raw, displayed [depth]float64) {
	t.Helper()
	r, g := *s, *s.graph
	r.graph, g.s = &g, &r
	g.nodes = append([]vertex(nil), g.nodes...)
	sum := make([]vec, len(view))
	for k := range depth {
		for _, i := range g.jobs {
			p := &g.nodes[i]
			p.count = 0 // Skip transport history updates in publish.
			p.Indirect = s.graph.nodes[i].history[k]
			p.history = [depth]vec{p.Indirect}
		}
		for _, h := range view {
			if h.Instance >= 0 {
				v, _ := r.Lookup(h)
				raw[k] += float64(luminance(v))
			}
		}
		g.publish()
		g.filter()
		for i, h := range view {
			if h.Instance >= 0 {
				v, _ := r.Lookup(h)
				displayed[k] += float64(luminance(v))
				sum[i].AddAssign(v)
			}
		}
	}
	for i, h := range view {
		if h.Instance >= 0 {
			v, _ := s.Lookup(h)
			if !(difference(sum[i], v) <= 1e-5) {
				t.Fatalf("probe %d layers %v disagree with display %v", i, sum[i], v)
			}
		}
	}
	return
}

func TestMeshLossAudit(t *testing.T) {
	if os.Getenv("KAIJU_GI_AUDIT") != "1" {
		t.Skip("set KAIJU_GI_AUDIT=1 for the gallery audit")
	}
	scene, cam, l, cfg, err := Demo(benchmarkGallery())
	if err != nil {
		t.Fatal(err)
	}
	q := NewSolver(scene, Config{Pages: 1, Width: 32, Height: 18})
	q.discover(cam)
	modes := []string{"e22", "e23", "e24"}
	if os.Getenv("KAIJU_GI_SELECTIVE") == "1" || indexedRun() {
		modes = append(modes, "e25")
	}
	if indexedRun() {
		modes = append(modes, "e26")
	}
	for _, id := range modes {
		t.Run(id, func(t *testing.T) {
			options := cfg
			options.Persistent = id == "e22"
			options.Energy = id == "e23"
			options.Differential = id == "e24"
			options.Selective = id == "e25"
			options.Indexed = id == "e26"
			s := NewSolver(scene, options)
			for range 64 {
				s.Update(cam, l)
			}
			const walks = 1024
			probes := make([]auditProbe, len(q.view))
			parallel(len(q.view), func(i int) {
				h := q.view[i]
				if h.Instance < 0 {
					return
				}
				p := &probes[i]
				p.count = 1
				v, ok := s.Lookup(h)
				if !ok {
					p.misses = 1
				} else {
					p.estimate = float64(luminance(v)) * walks
				}
				rng := rand.New(rand.NewPCG(uint64(i), 42))
				for range walks {
					auditWalk(s, h, l, rng, p)
				}
			})
			groups := make([]auditProbe, len(scene.Instances))
			var all auditProbe
			for i, h := range q.view {
				if h.Instance >= 0 {
					groups[h.Instance].add(probes[i])
					all.add(probes[i])
				}
			}
			if all.count == 0 {
				t.Fatal("no camera hits")
			}
			raw, displayed := auditLayers(t, s, q.view)
			report := func(instance int, name string, p auditProbe) {
				if p.count == 0 {
					return
				}
				var totals auditEnergy
				mass := float64(p.count * walks)
				for i, v := range p.hops {
					accounted := v.cameraMiss + v.absent + v.incompatible + v.reached
					if !(math.Abs(v.ref-accounted) <= 1e-6 && v.rescue <= v.absent+v.incompatible+1e-6) {
						t.Fatal("walk energy not accounted for", name, i, v)
					}
					totals.add(v)
					if instance < 0 {
						t.Logf("HOP,%s,%d,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f",
							id, i+1, v.ref/mass, v.cameraMiss/mass, v.absent/mass, v.incompatible/mass,
							v.reached/mass, v.rescue/mass, v.projected/mass, v.substitutionError/mass,
							raw[i]/float64(p.count), displayed[i]/float64(p.count), v.packError/mass)
					}
				}
				t.Logf("AUDIT,%s,%d,%s,%d,%d,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f,%.10f",
					id, instance, name, p.count, p.misses, totals.ref/mass, totals.cameraMiss/mass,
					totals.absent/mass, totals.incompatible/mass, totals.reached/mass, totals.rescue/mass,
					totals.projected/mass, totals.substitutionError/mass, p.firstLink/mass, p.estimate/mass)
			}
			report(-1, "all", all)
			for i, p := range groups {
				report(i, scene.Instances[i].Mesh.Name, p)
			}
		})
	}
}
