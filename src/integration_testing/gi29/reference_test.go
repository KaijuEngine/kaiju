// Copyright (c) 2015-present Brent Farris. MIT License.
package gi29

import (
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/tinybvh"
)

// A fresh BVH and fresh paths at each pose. No donor addresses, visibility
// reuse or lattice data enter this estimator.
type reference struct {
	*Scene
	tree   *tinybvh.BVH
	normal []vec
	sun    vec
}

func referenceAt(t *testing.T, p Pose) *reference {
	s := NewScene()
	s.Set(p)
	r := &reference{Scene: s}
	vertices := make([]vec, 0, 3*len(s.Triangles))
	for _, f := range s.Triangles {
		vertices = append(vertices, f.P[:]...)
		n := f.P[1].Subtract(f.P[0]).Cross(f.P[2].Subtract(f.P[0]))
		if n != (vec{}) {
			n = n.Normal()
		}
		r.normal = append(r.normal, n)
	}
	if s.Lights.Sun != (vec{}) {
		r.sun = s.Lights.SunDirection.Normal()
	}
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Binary})
	if err != nil {
		t.Fatal(err)
	}
	r.tree = tree
	return r
}

func (r *reference) walk(p vec, id uint32, rng *rand.Rand) (sum gi.Sample) {
	throughput := vec{1, 1, 1}
	for order := 0; order <= 3; order++ {
		n := r.normal[id]
		p = p.Add(n.Scale(1e-5))
		term := &sum.Indirect
		if order == 0 {
			term = &sum.Direct
		}
		term.AddAssign(r.Lights.Emission[id].Multiply(throughput))
		throughput.MultiplyAssign(r.Triangles[id].Albedo)
		for _, lamp := range r.Lights.Points {
			delta := lamp.Position.Subtract(p)
			cosine := delta.Normal().Dot(n)
			if cosine > 0 && !r.tree.IsOccluded(tinybvh.Ray{Origin: p, Direction: delta, Limit: 1}) {
				term.AddAssign(throughput.Multiply(lamp.Power).Scale(cosine / max(.04, delta.LengthSquared())))
			}
		}
		if dot := n.Dot(r.sun); dot > 0 && !r.tree.IsOccluded(tinybvh.Ray{Origin: p, Direction: r.sun, Limit: matrix.FloatMax}) {
			term.AddAssign(throughput.Multiply(r.Lights.Sun).Scale(dot))
		}
		// Adding a uniform sphere direction to the normal samples the cosine disk.
		z := scalar(rng.Float32())*2 - 1
		xy := matrix.Sqrt(1 - z*z)
		angle := scalar(rng.Float32()) * 6.2831853
		d := n.Add(vec{xy * matrix.Cos(angle), xy * matrix.Sin(angle), z})
		hit, ok := r.tree.Intersect(tinybvh.Ray{Origin: p, Direction: d, Limit: matrix.FloatMax})
		if !ok {
			term.AddAssign(throughput.Multiply(r.Lights.Sky))
			break
		}
		if r.normal[hit.Prim].Dot(d) >= 0 {
			break
		}
		p = p.Add(d.Scale(hit.T))
		id = hit.Prim
	}
	return
}

type probe struct {
	hit     tinybvh.Hit
	p       vec
	streams [2]gi.Sample
}

func (r *reference) probes(p Pose) []probe {
	eye, target := p.Camera()
	f := target.Subtract(eye).Normal()
	right := f.Cross(vec{0, 1, 0}).Normal()
	up := right.Cross(f)
	step := 2 * matrix.Tan(matrix.Deg2Rad(scalar(FovY)/2)) / Height
	var hits []probe
	for y := 10; y < Height; y += 20 {
		for x := 10; x < Width; x += 20 {
			d := f.Add(right.Scale((scalar(x) + .5 - Width/2) * step)).Add(up.Scale((Height/2 - .5 - scalar(y)) * step))
			hit, ok := r.tree.IntersectFront(tinybvh.Ray{Origin: eye, Direction: d, Limit: matrix.FloatMax}, false)
			if ok {
				hits = append(hits, probe{hit: hit, p: eye.Add(d.Scale(hit.T))})
			}
		}
	}
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			const paths = 1024
			for i := w; i < len(hits); i += 4 {
				q := &hits[i]
				for j := range q.streams {
					rng := rand.New(rand.NewPCG(uint64(i+1), uint64(j+1)))
					var sum gi.Sample
					for range paths {
						v := r.walk(q.p, q.hit.Prim, rng)
						sum.Direct.AddAssign(v.Direct)
						sum.Indirect.AddAssign(v.Indirect)
					}
					q.streams[j] = gi.Sample{Direct: sum.Direct.Scale(1.0 / paths), Indirect: sum.Indirect.Scale(1.0 / paths)}
				}
			}
		})
	}
	wg.Wait()
	return hits
}

func lookup(h tinybvh.Hit, sites []gi.Sample) (v gi.Sample) {
	a, b := h.U*N, h.V*N
	i := min(int(a), N-1)
	j := min(int(b), N-1-i)
	u, w := a-scalar(i), b-scalar(j)
	add := func(i, j int, weight scalar) {
		s := sites[int(h.Prim)*gi.Stride(N)+gi.Index(N, i, j)]
		v.Direct.AddAssign(s.Direct.Scale(weight))
		v.Indirect.AddAssign(s.Indirect.Scale(weight))
	}
	if u+w > 1 && i+j+2 <= N {
		add(i+1, j+1, u+w-1)
		add(i+1, j, 1-w)
		add(i, j+1, 1-u)
	} else {
		add(i, j, max(0, 1-u-w))
		add(i+1, j, u)
		add(i, j+1, w)
	}
	return
}

type score struct{ ref, total, diff, rgb scalar }

func (s *score) add(r, v vec) {
	y := vec{.2126, .7152, .0722}
	s.ref += r.Dot(y)
	s.total += v.Dot(y)
	delta := v.Subtract(r)
	s.diff += matrix.Abs(delta.Dot(y))
	for _, x := range delta {
		s.rgb += matrix.Abs(x)
	}
}
func (s score) errorRatio() scalar { return s.diff / s.ref }

func TestDynamicReference(t *testing.T) {
	if os.Getenv("KAIJU_GI29_REFERENCE") != "1" {
		t.Skip("enable offline reference")
	}
	world, err := NewWorld()
	if err != nil {
		t.Fatal(err)
	}
	for _, shot := range Shots() {
		switch shot.Name {
		case "combined", "motion", "uncovered", "paint", "cut":
		default:
			continue
		}
		p := shot.Pose
		ref := referenceAt(t, p).probes(p)
		first, _, err := world.Step(p)
		if err != nil {
			t.Fatal(err)
		}
		first = slices.Clone(first)
		last, _, err := world.Step(p)
		if err != nil {
			t.Fatal(err)
		}
		var noise, direct, indirect, combined, immediate score
		for _, q := range ref {
			a, b := q.streams[0], q.streams[1]
			d := a.Direct.Add(b.Direct).Scale(.5)
			g := a.Indirect.Add(b.Indirect).Scale(.5)
			x := lookup(q.hit, last)
			noise.add(a.Indirect, b.Indirect)
			direct.add(d, x.Direct)
			indirect.add(g, x.Indirect)
			combined.add(d.Add(g), x.Direct.Add(x.Indirect))
			immediate.add(g, lookup(q.hit, first).Indirect)
		}
		if !(indirect.ref > 0 && indirect.total > 0 && combined.diff < matrix.FloatMax) {
			t.Fatal("missing or invalid signal")
		}
		t.Logf("%s hits=%d direct=%.5f indirect_first=%.5f settled=%.5f brightness=%.5f rgb=%.6f combined=%.5f halves=%.5f", shot.Name, len(ref), direct.errorRatio(), immediate.errorRatio(), indirect.errorRatio(), indirect.total/indirect.ref, indirect.rgb/scalar(3*len(ref)), combined.errorRatio(), noise.errorRatio())
	}
}
