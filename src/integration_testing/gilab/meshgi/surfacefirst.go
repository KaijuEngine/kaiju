package meshgi

import (
	"math"

	"kaijuengine.com/matrix"
)

// Synthesize the two estimators. Forward paths steer *where* to integrate
// the source. Their counts never scale radiance. Receiver visibility still
// supplies all transfer weights. Moving the light reuses the partition.
func (g *fixedTransport) forwardSeeds(l Light, st *Stats) []Hit {
	const n = 32768
	h := make([]Hit, n)
	parallel(n, func(i int) {
		y := 1 - 2*(scalar(i)+.5)/n
		r := matrix.Sqrt(1 - y*y)
		a := 2 * math.Pi * unit(uint32(i)*0x9e3779b9)
		d := vec{r * matrix.Cos(a), y, r * matrix.Sin(a)}
		q, ok := g.scene.Trace(l.Position, d, matrix.FloatMax)
		if !ok || g.screen.blocks(l.Position, q.Position) {
			q.Instance = -1
		}
		h[i] = q
	})
	st.LightDiscovery += n
	return h
}

// Probe exposed sides before spending slots on internal or occluded
// triangles. A witness ray starts within the local surface neighbourhood
// and points back at the sample. The first hit owns the slot, even if an
// intervening mesh occludes the chosen triangle.
func (g *fixedTransport) surfaceSites(st *Stats) {
	type triangle struct {
		origin, e, f, normal vec
		samples              int
	}
	faces := make([]triangle, 0, g.scene.Triangles)
	pitch := g.cfg.Spacing
	for inst, item := range g.scene.Instances {
		n := len(item.Mesh.Indices) / 3
		if n == 0 {
			n = len(item.Mesh.Positions) / 3
		}
		for t := range n {
			a, b, c := g.scene.Triangle(inst, t)
			e, f := b.Subtract(a), c.Subtract(a)
			cross := e.Cross(f)
			if cross.LengthSquared() < 1e-14 {
				continue
			}
			faces = append(faces, triangle{a, e, f, cross.Normal(), min(8192, 1+int(2*cross.Length()/(pitch*pitch)))})
		}
	}
	// A permutation breaks correlation with mesh or instance order.
	for k := len(faces) - 1; k > 0; k-- {
		j := int(hash(uint32(k)) % uint32(k+1))
		faces[k], faces[j] = faces[j], faces[k]
	}
	for pass := range 2 {
		for i, t := range faces {
			for j := 0; j < t.samples; j++ {
				seed := hash(uint32(i) + 0x8573)
				u, v := unit(seed+uint32(j)*0xc13fa9a9), unit(hash(seed)+uint32(j)*0x91e10da5)
				if u+v > 1 {
					u, v = 1-u, 1-v
				}
				p := t.origin.Add(t.e.Scale(u)).Add(t.f.Scale(v))
				for _, sign := range []scalar{1, -1} {
					n := t.normal.Scale(sign)
					distance := pitch * 2
					if pass == 1 {
						distance = offset
					}
					// Do not admit an accidentally selected interior back face when
					// the sample is buried under a nearer surface.
					if pass == 0 && g.scene.Occluded(p.Add(n.Scale(offset)), n, distance) {
						st.Discovery++
						continue
					}
					if pass == 0 {
						st.Discovery++
					}
					h, ok := g.scene.Trace(p.Add(n.Scale(distance)), n.Scale(-1), distance+offset)
					st.Discovery++
					if ok {
						g.add(h)
					}
				}
			}
		}
		if len(g.sites) == cap(g.sites) {
			break
		}
	}
}
