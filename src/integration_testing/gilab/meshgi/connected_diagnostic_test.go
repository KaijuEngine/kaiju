package meshgi

import (
	"kaijuengine.com/matrix"
	"math"
	"os"
	"testing"
)

func TestConnectedSubstitution(t *testing.T) {
	if os.Getenv("KAIJU_GI_27") != "1" {
		t.Skip("standalone diagnostic")
	}
	w, c, l, cfg, err := Demo(benchmarkGallery())
	if err != nil {
		t.Fatal(err)
	}
	g := newConnected(w, cfg, true)
	g.lamp = l
	if os.Getenv("KAIJU_GI_STRATA") == "1" {
		s := newStratified(w, cfg)
		g = s.connected
		s.strata(c, &Stats{})
	} else {
		g.partition(&Stats{})
	}
	counts := make([]int, len(w.Instances))
	indexes := make(map[int32]int)
	for j := range g.roots {
		if g.roots[j] != 0 {
			indexes[g.roots[j]]++
		}
	}
	for _, h := range g.points {
		counts[h.Instance]++
	}
	t.Log("chartcounts", len(indexes), counts)
	c.Eye[0] = 4.9 * matrix.Sin(scalar(math.Pi))
	c.Eye[2] = 4.9 * matrix.Cos(scalar(math.Pi))
	s := NewSolver(w, Config{Width: 32, Height: 18, Pages: 1})
	s.discover(c)
	type count struct {
		ref, recv, both, dist, normal scalar
		n                             int
	}
	rows := make([]count, len(w.Instances))
	var donors = make([]count, len(w.Instances))
	for _, h := range s.view {
		if h.Instance < 0 {
			continue
		}
		k := g.locate(h)
		if k == 0 {
			continue
		}
		i := int(k-1) / 4
		r := &rows[h.Instance]
		r.n++
		for j := range 4 {
			q := g.points[4*i+j]
			r.dist += q.Position.Subtract(h.Position).Length() / 4
			r.normal += h.Normal.Dot(q.Normal) / 4
			for m := range 64 {
				for b, x := range []Hit{h, q} {
					d := direction(x.Normal, hash(uint32(4*i+j)^0xce132), uint32(m))
					y, ok := w.Trace(x.Position.Add(x.Normal.Scale(offset)), d, matrix.FloatMax)
					if !ok {
						continue
					}
					v := luminance(h.Albedo.Multiply(s.Direct(y, l))) / 256
					if b == 0 {
						r.ref += v
						continue
					}
					r.recv += v
					p := g.locate(y)
					if p == 0 {
						continue
					}
					z := g.points[p-1]
					u := luminance(h.Albedo.Multiply(s.Direct(z, l))) / 256
					r.both += u
					rd := &donors[y.Instance]
					rd.n++
					rd.ref += v
					rd.both += u
					rd.dist += z.Position.Subtract(y.Position).Length()
					rd.normal += y.Normal.Dot(z.Normal)
				}
			}
		}
	}
	for j, d := range [][]count{rows, donors} {
		for i, r := range d {
			if r.n == 0 {
				continue
			}
			t.Log(j, i, w.Instances[i].Mesh.Name, r.n, r.ref, r.recv, r.both, r.dist/scalar(r.n), r.normal/scalar(r.n))
		}
	}
}
