// Copyright (c) 2015-present Brent Farris. MIT License.

package gi28

import (
	"math/rand/v2"
	"os"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/tinybvh"
)

// A separate Monte Carlo estimator evaluates every light and geometry hit at
// its actual position. No lattice, transfer links or history enter the reference.
type referenceRoom struct {
	tree    *tinybvh.BVH
	faces   []gi.Triangle
	normals []vec
}

func (r referenceRoom) direct(p vec, face uint32, l gi.Light) vec {
	d := l.Position.Subtract(p)
	cosine := r.normals[face].Dot(d.Normal())
	if cosine <= 0 || r.tree.IsOccluded(tinybvh.Ray{Origin: p, Direction: d, Limit: 1}) {
		return vec{}
	}
	return l.Power.Multiply(r.faces[face].Albedo).Scale(cosine / max(.04, d.LengthSquared()))
}

func (r referenceRoom) walk(p vec, face uint32, l gi.Light, rng *rand.Rand) (sum vec) {
	throughput := vec{1, 1, 1}
	for range 3 {
		// N plus a uniform spherical direction is cosine-weighted when
		// normalized, independently of the tangent frame in the solver.
		z := 2*scalar(rng.Float32()) - 1
		a := 6.28318530718 * scalar(rng.Float32())
		xy := matrix.Sqrt(1 - z*z)
		d := r.normals[face].Add(vec{xy * matrix.Cos(a), xy * matrix.Sin(a), z})
		h, ok := r.tree.Intersect(tinybvh.Ray{Origin: p, Direction: d, Limit: matrix.FloatMax})
		if !ok || r.normals[h.Prim].Dot(d) >= 0 {
			break
		}
		throughput.MultiplyAssign(r.faces[face].Albedo)
		face = h.Prim
		p = p.Add(d.Scale(h.T)).Add(r.normals[face].Scale(1e-5))
		sum.AddAssign(throughput.Multiply(r.direct(p, face, l)))
	}
	return
}

type referenceProbe struct {
	hit      tinybvh.Hit
	p        vec
	direct   vec
	indirect [2]vec
}

const halfPaths = 2048

func (r referenceRoom) probes(yaw scalar, l gi.Light) []referenceProbe {
	eye, target := Camera(yaw, 0)
	f := target.Subtract(eye).Normal()
	right := f.Cross(vec{0, 1, 0}).Normal()
	up := right.Cross(f)
	step := 2 * matrix.Tan(FovY*radians/2) / Height
	var probes []referenceProbe
	// One pixel center in each 20x20 cell of the demo framebuffer.
	for row := range Height / 20 {
		for col := range Width / 20 {
			x := scalar(col*20+10) + .5 - Width/2
			y := Height/2 - (scalar(row*20+10) + .5)
			d := f.Add(right.Scale(step * x)).Add(up.Scale(step * y))
			h, ok := r.tree.IntersectFront(tinybvh.Ray{Origin: eye, Direction: d, Limit: matrix.FloatMax}, false)
			if !ok {
				continue
			}
			p := eye.Add(d.Scale(h.T)).Add(r.normals[h.Prim].Scale(1e-5))
			probes = append(probes, referenceProbe{hit: h, p: p, direct: r.direct(p, h.Prim, l)})
		}
	}
	var wg sync.WaitGroup
	for k := range 4 {
		wg.Go(func() {
			for i := k; i < len(probes); i += 4 {
				probe := &probes[i]
				for j := range probe.indirect {
					rng := rand.New(rand.NewPCG(uint64(i+1), uint64(j+1)))
					var sum vec
					for range halfPaths {
						sum.AddAssign(r.walk(probe.p, probe.hit.Prim, l, rng))
					}
					probe.indirect[j] = sum.Scale(1.0 / halfPaths)
				}
			}
		})
	}
	wg.Wait()
	return probes
}

// Evaluate the same piecewise linear basis as the raster at the exact
// primary hit, before display encoding. Handle either orientation of the cell.
func interpolate(h tinybvh.Hit, samples []gi.Sample) (result gi.Sample) {
	const n = Subdivisions
	u, v := h.U*n, h.V*n
	i := min(n-1, int(u))
	j := min(n-1-i, int(v))
	x, y := u-scalar(i), v-scalar(j)
	add := func(i, j int, w scalar) {
		s := samples[int(h.Prim)*gi.Stride(n)+gi.Index(n, i, j)]
		result.Direct.AddAssign(s.Direct.Scale(w))
		result.Indirect.AddAssign(s.Indirect.Scale(w))
	}
	if x+y > 1 && i+j+2 <= n {
		add(i+1, j+1, x+y-1)
		add(i+1, j, 1-y)
		add(i, j+1, 1-x)
	} else {
		add(i, j, max(0, 1-x-y))
		add(i+1, j, x)
		add(i, j+1, y)
	}
	return
}

type quality struct {
	ref, estimated, absolute, rgb scalar
	hits                          int
}

func (q *quality) compare(reference, estimate vec) {
	y := vec{.2126, .7152, .0722}
	q.ref += reference.Dot(y)
	q.estimated += estimate.Dot(y)
	difference := reference.Subtract(estimate)
	q.absolute += matrix.Abs(difference.Dot(y))
	for _, x := range difference {
		q.rgb += matrix.Abs(x)
	}
	q.hits++
}

func (q quality) log(t *testing.T, view, variant string) {
	t.Helper()
	if !(q.ref > 0 && q.estimated >= 0 && q.rgb < matrix.FloatMax && q.absolute < matrix.FloatMax) {
		t.Fatalf("%s/%s invalid reference comparison %+v", view, variant, q)
	}
	t.Logf("%s %s hits=%d L1=%.5f brightness=%.5f RGB_MAE=%.6f", view, variant, q.hits, q.absolute/q.ref, q.estimated/q.ref, q.rgb/scalar(3*q.hits))
}

func TestGI28Reference(t *testing.T) {
	if os.Getenv("KAIJU_GI28_REFERENCE") != "1" {
		t.Skip("set KAIJU_GI28_REFERENCE=1 for offline walks")
	}
	room := referenceRoom{faces: Room()}
	var vertices []vec
	for _, face := range room.faces {
		p := face.P
		vertices = append(vertices, p[:]...)
		room.normals = append(room.normals, p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal())
	}
	var err error
	room.tree, err = tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Binary})
	if err != nil {
		t.Fatal(err)
	}
	solver, err := gi.New(room.faces, Subdivisions, Directions)
	if err != nil {
		t.Fatal(err)
	}
	// Use the same three-order reference for all modes. Compare the two
	// independent half streams directly to expose Monte Carlo noise.
	for _, view := range []struct {
		name       string
		yaw, phase scalar
	}{
		{"primary", 0, 0}, {"cut", 34, 0}, {"moved", 0, 2.2},
	} {
		light := Lamp(view.phase)
		probes := room.probes(view.yaw, light)
		var noise, direct quality
		for _, probe := range probes {
			noise.compare(probe.indirect[0], probe.indirect[1])
		}
		noise.log(t, view.name, "half_streams")
		// Each variant starts with a settled prior view. The cut changes
		// only the camera, the moved view changes lamp and camera together.
		for _, orders := range []int{1, 3} {
			prior := Lamp(0)
			if view.name == "primary" {
				prior = Lamp(2.2)
			}
			solver.Update(prior, orders)
			solver.Update(prior, orders)
			for _, stage := range []string{"first", "settled"} {
				samples := solver.Update(light, orders)
				for _, filtered := range []bool{false, true} {
					if filtered {
						samples = solver.Filtered()
					}
					var indirect, combined quality
					for _, probe := range probes {
						s := interpolate(probe.hit, samples)
						ref := probe.indirect[0].Add(probe.indirect[1]).Scale(.5)
						indirect.compare(ref, s.Indirect)
						combined.compare(probe.direct.Add(ref), s.Direct.Add(s.Indirect))
						if !filtered && orders == 3 && stage == "settled" {
							direct.compare(probe.direct, s.Direct)
						}
					}
					variant := "one_"
					if orders == 3 {
						variant = "three_"
					}
					if filtered {
						variant += "filtered_"
					}
					indirect.log(t, view.name, variant+stage)
					if stage == "settled" {
						combined.log(t, view.name, variant+"combined")
					}
				}
			}
		}
		direct.log(t, view.name, "direct")
	}
}
