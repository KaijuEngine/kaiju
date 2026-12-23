package meshgi

import (
	"math"
)

// A triangular lattice is a reusable lookup into the lighting operator.
// It only stores IDs. Arbitrary views recover three neighbors from primitive
// identity and two barycentric coordinates, with separate sides per face.
// Small faces collapse to a single address. Never bleed across a chart seam
// or redistribute a missing vertex's share across the remaining vertices.
type splitAtlas struct {
	base      []int
	addresses []uint32
}

func splitStarts(w *Scene) []int {
	offsets := make([]int, len(w.Instances)+1)
	for i, p := range w.Instances {
		n := len(p.Mesh.Indices)
		if n == 0 {
			n = len(p.Mesh.Positions)
		}
		offsets[i+1] = offsets[i] + n/3
	}
	return offsets
}

func splitFace(h Hit, start []int) int {
	key := (start[h.Instance] + h.Triangle) * 2
	if h.Side < 0 {
		key++
	}
	return key
}

func makeSplitAtlas(w *Scene, g splitGraph) splitAtlas {
	a := splitAtlas{base: splitStarts(w), addresses: make([]uint32, 2*w.Triangles)}
	for i, inst := range w.Instances {
		for j := range a.base[i+1] - a.base[i] {
			p, b, c := w.Triangle(i, j)
			e, f := b.Subtract(p), c.Subtract(p)
			normal := e.Cross(f)
			if normal.LengthSquared() == 0 {
				continue
			}
			n := min(24, int(math.Ceil(float64(max(e.Length(), f.Length(), b.Subtract(c).Length()))/.24)))
			if n < 2 {
				n = 0
			}
			for _, side := range []int{1, -1} {
				h := Hit{Instance: i, Triangle: j, Side: side, Normal: normal.Normal().Scale(scalar(side)), Albedo: inst.Mesh.Albedo}
				key := splitFace(h, a.base)
				offset := len(a.addresses)
				a.addresses[key] = uint32(n)<<24 | uint32(offset)
				for x := 0; x <= n; x++ {
					for y := 0; y <= n-x; y++ {
						// Inset by one part in a thousand to keep a query on its own face.
						h.U = (scalar(x) + .001) / (scalar(n) + .003)
						h.V = (scalar(y) + .001) / (scalar(n) + .003)
						h.Position = p.Add(e.Scale(h.U)).Add(f.Scale(h.V))
						id := g.gpuID(h)
						a.addresses = append(a.addresses, uint32(id))
					}
				}
			}
		}
	}
	if len(a.addresses) >= 1<<24 {
		panic("split atlas exceeds address space")
	}
	return a
}

// Compact stratification asks whether a persistent, orientation-aware
// representation can retain its advantages within a phone-sized budget.
func compactStrata(w *Scene, c Config) *stratified {
	g := newStratified(w, c)
	g.limit = min(g.limit, 4096)
	g.taps = 128
	return g
}

func splitUV(h Hit) uint32 {
	u := min(65535, max(0, int(math.Round(float64(h.U)*65535))))
	v := min(65535-u, max(0, int(math.Round(float64(h.V)*65535))))
	return uint32(u) | uint32(v)<<16
}
