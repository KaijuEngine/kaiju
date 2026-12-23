package meshgi

import (
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Combine one camera subpath and one light subpath per first-order draw.
// The camera subpaths also carry orders two through five unchanged.
// Lamp rays are shared across receivers, but each receiver has its own
// stratified set or cycles through one of 32 independently shifted sets.
type bridge struct {
	soloPaths
	revision uint64
	donors   []bridgeDonor
	counts   []bridgeCounts
}

type bridgeCounts struct{ checks, connected int }
type bridgeDonor struct {
	position, normal, direct vec
	density                  float64
}

func newBridge(w *Scene, dense bool) pathKernel {
	samples := 1
	if dense {
		samples = 16
	}
	return &bridge{soloPaths: soloPaths{w: w, samples: samples}}
}

func (b *bridge) Build(hits []Hit, s Screen) Stats {
	b.revision = b.w.revision
	st := b.soloPaths.Build(hits, s)
	b.donors = make([]bridgeDonor, min(len(hits), 32)*b.samples)
	b.counts = make([]bridgeCounts, len(hits))
	st.Bytes += int(unsafe.Sizeof(*b)-unsafe.Sizeof(b.soloPaths)) + size(b.donors) + size(b.counts)
	return st
}

// Area PDFs for the same oriented donor, omitting a common 1/pi. The
// projected hemisphere contributes cos(receiver) cos(donor) / distance².
// Isotropic emission contributes cos(donor) / (4 distance²). These use
// actual ray endpoints. Keep the direct term's offset and radiometric
// distance clamp out of both PDFs.
func bridgePDF(origin, n, p, pn vec) float64 {
	d := p.Subtract(origin)
	r2 := float64(d.LengthSquared())
	c := float64(-pn.Dot(d))
	if !(c > 0 && r2 > 0) {
		return 0
	}
	if n == (vec{}) {
		return c / (4 * r2 * math.Sqrt(r2))
	}
	return float64(max(0, n.Dot(d))) * c / (r2 * r2)
}

func bridgeRay(i, samples int) vec {
	// Randomly shifted Fibonacci lattice on the sphere.
	group, j := uint32(i/samples), i%samples
	u := (scalar(j) + unit(hash(group^0x325ca715))) / scalar(samples)
	a := unit(hash(group^0xe2bd47af)+uint32(j)*0x9e3779b9) * (2 * math.Pi)
	z := 1 - 2*u
	r := matrix.Sqrt(max(0, 1-z*z))
	return vec{r * matrix.Cos(a), z, r * matrix.Sin(a)}
}

func (b *bridge) connect(origin, target vec, c *bridgeCounts) bool {
	c.checks++
	return !b.screen.blocks(origin, target) && !b.w.Occluded(origin, target.Subtract(origin), .99999)
}

func (b *bridge) Relight(l Light, out []pathValue) Stats {
	if b.w.revision != b.revision {
		clear(out)
		return Stats{Unmapped: len(out)}
	}
	if l.U.Cross(l.V).LengthSquared() > 0 {
		return b.soloPaths.Relight(l, out)
	}
	solver := Solver{scene: b.w, Screen: b.screen}
	parallel(len(b.donors), func(i int) {
		b.donors[i] = bridgeDonor{}
		h, ok := b.w.Trace(l.Position, bridgeRay(i, b.samples), matrix.FloatMax)
		if !ok || b.screen.blocks(l.Position, h.Position) {
			return
		}
		density := bridgePDF(l.Position, vec{}, h.Position, h.Normal)
		if density == 0 {
			return
		}
		b.donors[i] = bridgeDonor{h.Position, h.Normal, solver.direct(h.Position, h.Normal, h.Albedo, l, 1), density}
	})
	parallel(len(out), func(i int) {
		h := b.hits[i]
		origin := h.Position.Add(h.Normal.Scale(offset))
		rho := h.Albedo.Scale(1 / scalar(b.samples))
		var sum pathValue
		var count bridgeCounts
		for j := range b.samples {
			// Both techniques use the same contribution p_camera * L /
			// (p_camera + p_light). A missing competing technique supplies
			// zero PDF. Escape samples contribute zero with no redistribution.
			donor := &b.donors[(i*b.samples+j)%len(b.donors)]
			if donor.direct != (vec{}) {
				pc := bridgePDF(origin, h.Normal, donor.position, donor.normal)
				if pc > 0 && b.connect(origin, donor.position, &count) {
					sum.first.AddAssign(donor.direct.Multiply(rho).Scale(scalar(pc / (pc + donor.density))))
					count.connected++
				}
			}
			throughput := rho
			for k := range depth {
				v := &b.vertices[(i*b.samples+j)*depth+k]
				if v.n == (vec{}) {
					break
				}
				direct := throughput.Multiply(solver.direct(v.p, v.n, v.rho, l, 1))
				if k == 0 {
					if direct != (vec{}) {
						pc := bridgePDF(origin, h.Normal, v.p, v.n)
						pl := bridgePDF(l.Position, vec{}, v.p, v.n)
						// The direct shadow is evaluated from an offset donor.
						// Test the actual emission segment for MIS support too.
						if pc > 0 && pl > 0 && b.connect(l.Position, v.p, &count) {
							direct = direct.Scale(scalar(pc / (pc + pl)))
						}
						sum.first.AddAssign(direct)
					}
				} else {
					sum.tail.AddAssign(direct)
					if k < depth-1 {
						sum.four.AddAssign(direct)
					}
				}
				throughput.MultiplyAssign(v.rho)
			}
		}
		sum.four.AddAssign(sum.first)
		out[i] = sum
		b.counts[i] = count
	})
	st := Stats{LightDiscovery: len(b.donors), Direct: b.direct, Edges: b.direct, Unmapped: len(out) * b.samples}
	for i := range b.donors {
		if b.donors[i].density > 0 {
			st.Direct++
		}
	}
	for _, c := range b.counts {
		st.RayChecks += c.checks
		st.Edges += c.connected
		st.Unmapped -= c.connected
	}
	return st
}
