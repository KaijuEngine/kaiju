// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// CPU capacity and visibility challenge. A lamp owns one complete cube tree
// with sparse triangle lists. The original world triangles are shared. There
// is no quantized depth, receiver cache or per-query fallback to the BVH.
const (
	shadowSide  = 128
	shadowCells = (4*shadowSide*shadowSide - 1) / 3
	shadowCap   = 1 << 20
)

type shadowBins struct {
	lamp    matrix.Vec3
	offsets []uint32
	ids     []uint16
}

func shadowCell(x float64) int {
	return min(shadowSide-1, max(0, int((x+1)*(shadowSide/2))))
}

func shadowBucket(side, n, x, y int) int {
	return side*shadowCells + (n*n-1)/3 + y*n + x
}

// Clip to a slightly expanded cube cone before division. A triangle crossing
// a seam must appear on both faces. An apex crossing covers the entire cone.
// The pad guards FP32 subtraction and projection error on this corpus; the
// comparison below tests actual coverage against independent nearest hits.
func shadowProjection(tri [3]contactPoint, side int, pad float64) (lo, hi [2]int, ok bool) {
	k := side / 2
	var a, b [8]contactPoint
	for i, p := range tri {
		a[i] = contactPoint{p[(k+1)%3], p[(k+2)%3], p[k]}
		if side&1 != 0 {
			a[i][2] = -a[i][2]
		}
	}
	count := 3
	for _, axis := range []int{0, 1} {
		for _, sign := range []float64{-1, 1} {
			prev := a[count-1]
			d := prev[2] + sign*prev[axis] + pad
			m := 0
			for _, p := range a[:count] {
				e := p[2] + sign*p[axis] + pad
				if (d < 0) != (e < 0) {
					b[m] = prev.Add(p.Subtract(prev).Scale(d / (d - e)))
					m++
				}
				if e >= 0 {
					b[m] = p
					m++
				}
				prev, d = p, e
			}
			if m == 0 {
				return lo, hi, false
			}
			a, b, count = b, a, m
		}
	}
	lo = [2]int{shadowSide - 1, shadowSide - 1}
	for _, p := range a[:count] {
		if p[2] <= pad {
			return [2]int{}, [2]int{shadowSide - 1, shadowSide - 1}, true
		}
		for j := range 2 {
			lo[j] = min(lo[j], shadowCell((p[j]-pad)/p[2]))
			hi[j] = max(hi[j], shadowCell((p[j]+pad)/p[2]))
		}
	}
	return lo, hi, true
}

// Two full projections, with the end offsets serving as reverse fill
// cursors. No temporary per-triangle or per-bucket list in the build.
func buildShadowBins(faces []incident.Triangle, lamp matrix.Vec3) (*shadowBins, int) {
	if len(faces) == 0 || len(faces) > 65536 {
		return nil, 0
	}
	b := &shadowBins{lamp: lamp, offsets: make([]uint32, 6*shadowCells+1)}
	size := int(unsafe.Sizeof(*b)) + 4*len(b.offsets)
	for pass := range 2 {
		for i, f := range faces {
			var tri [3]contactPoint
			scale := 1.0
			for j, p := range f.P {
				tri[j] = visibleWorld(p).Subtract(visibleWorld(lamp))
				for _, x := range tri[j] {
					scale = max(scale, math.Abs(x))
				}
			}
			for side := range 6 {
				lo, hi, ok := shadowProjection(tri, side, scale*32*float64(matrix.FloatEpsilon))
				if !ok {
					continue
				}
				n := shadowSide
				for (hi[0]-lo[0]+1)*(hi[1]-lo[1]+1) > 4 {
					n >>= 1
					for j := range 2 {
						lo[j] >>= 1
						hi[j] >>= 1
					}
				}
				for y := lo[1]; y <= hi[1]; y++ {
					for x := lo[0]; x <= hi[0]; x++ {
						cell := shadowBucket(side, n, x, y)
						if pass == 0 {
							b.offsets[cell]++
						} else {
							b.offsets[cell]--
							b.ids[b.offsets[cell]] = uint16(i)
						}
					}
				}
			}
		}
		if pass == 0 {
			var total uint32
			for i, c := range b.offsets {
				total += c
				b.offsets[i] = total
			}
			size += 2 * int(total)
			if size > shadowCap {
				return nil, size
			}
			b.ids = make([]uint16, total)
		}
	}
	return b, size
}

// Same two-sided interval [0,1) as the reference. Exact ties in distance
// need no tie-breaker for a binary source segment.
func shadowDistance(ray tinybvh.Ray, f *incident.Triangle) matrix.Float {
	a := f.P[0]
	e1, e2 := f.P[1].Subtract(a), f.P[2].Subtract(a)
	p := ray.Direction.Cross(e2)
	det := e1.Dot(p)
	if det != 0 {
		delta := ray.Origin.Subtract(a)
		q := delta.Cross(e1)
		inv := 1 / det
		u, v := delta.Dot(p)*inv, ray.Direction.Dot(q)*inv
		if u >= 0 && v >= 0 && u+v <= 1 {
			d := e2.Dot(q) * inv
			if d >= 0 && d < ray.Limit {
				return d
			}
		}
	}
	return ray.Limit
}

func (b *shadowBins) trace(faces []incident.Triangle, o matrix.Vec3, anyHit bool) (matrix.Float, int) {
	d := o.Subtract(b.lamp)
	k := 0
	for j := 1; j < 3; j++ {
		if matrix.Abs(d[j]) > matrix.Abs(d[k]) {
			k = j
		}
	}
	major := math.Abs(float64(d[k]))
	if major == 0 {
		return 1, 0
	}
	side := k * 2
	if d[k] < 0 {
		side++
	}
	x, y := shadowCell(float64(d[(k+1)%3])/major), shadowCell(float64(d[(k+2)%3])/major)
	ray := tinybvh.Ray{Origin: o, Direction: d.Negative(), Limit: 1}
	tests := 0
	for n := shadowSide; n > 0; n >>= 1 {
		cell := shadowBucket(side, n, x, y)
		for _, i := range b.ids[b.offsets[cell]:b.offsets[cell+1]] {
			tests++
			ray.Limit = shadowDistance(ray, &faces[i])
			if anyHit && ray.Limit < 1 {
				return ray.Limit, tests
			}
		}
		x >>= 1
		y >>= 1
	}
	return ray.Limit, tests
}

// Sample the actual public first hits. Use one worker for a reproducible
// reservoir across all strata, with no selection on shadow outcome.
func shadowOrigins(t *testing.T, w *areaWorld, q []chartref.Query, lamp matrix.Vec3, count int) []matrix.Vec3 {
	t.Helper()
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	rng := rand.New(rand.NewPCG(0x3d725, 0x82814))
	origins := make([]matrix.Vec3, 0, count)
	seen := 0
	collect := func(i int, u, v matrix.Float) matrix.Vec3 {
		f := w.faces[i].P
		p := f[0].Add(f[1].Subtract(f[0]).Scale(u)).Add(f[2].Subtract(f[0]).Scale(v))
		if w.normals[i].Dot(lamp.Subtract(p)) > 0 && w.rho(i, u, v) != (matrix.Vec3{}) {
			o := p.Add(w.lifts[i])
			seen++
			if seen <= count {
				origins = append(origins, o)
			} else if j := rng.IntN(seen); j < count {
				origins[j] = o
			}
		}
		return matrix.Vec3{}
	}
	for rep := 0; rep < 8 && len(origins) < count; rep++ {
		if _, err := chartref.EvaluateEmissive(w.faces, nil, nil, collect, q, 16384, 0xc5be3741+uint64(rep)); err != nil {
			t.Fatal(err)
		}
	}
	if len(origins) != count {
		t.Fatalf("only %d/%d actual donor hits", seen, count)
	}
	return origins
}

func checkShadowBins(t *testing.T, w *areaWorld, lamp matrix.Vec3, origins []matrix.Vec3) int {
	t.Helper()
	var timer chrono.HighResolutionTimer
	timer.Start()
	b, size := buildShadowBins(w.faces, lamp)
	buildMS := timer.Stop() * 1000
	if b == nil {
		t.Fatalf("shadow index rejected: %d faces require %d bytes, cap %d, count pass %.4f ms", len(w.faces), size, shadowCap, buildMS)
	}
	expected := make([]bool, len(origins))
	got := make([]bool, len(origins))
	tests := make([]int, len(origins))
	timer.Start()
	for i, o := range origins {
		expected[i] = w.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: lamp.Subtract(o), Limit: 1})
	}
	bvhMS := timer.Stop() * 1000
	timer.Start()
	for i, o := range origins {
		d, n := b.trace(w.faces, o, true)
		got[i], tests[i] = d < 1, n
	}
	queryMS := timer.Stop() * 1000
	var blocked, falseClear, falseBlock, nearest, empty, total, full int
	for i, o := range origins {
		if expected[i] {
			blocked++
			if !got[i] {
				falseClear++
			}
		} else if got[i] {
			falseBlock++
		}
		total += tests[i]
		d, n := b.trace(w.faces, o, false)
		if n == 0 {
			empty++
		}
		full += n
		h, ok := w.tree.Intersect(tinybvh.Ray{Origin: o, Direction: lamp.Subtract(o), Limit: 1})
		if ok != expected[i] || (d < 1) != got[i] || ok && d != h.T {
			if nearest == 0 {
				t.Logf("first distance mismatch origin %v tiny=%v/%v bin=%v/%v", o, ok, h.T, got[i], d)
			}
			nearest++
		}
	}
	if len(origins) >= 131072 || falseClear+falseBlock+nearest+empty > 0 {
		slices.Sort(tests)
		t.Logf("faces %d ids %d index %d B rebuild %.4f ms any-hit %.4f ms (total %.4f ms vs TinyBVH query %.4f ms), triangle tests mean %.2f p95 %d max %d full %.2f, rays %d blocked %d clear %d falseClear %d falseBlock %d nearestMismatch %d empty %d",
			len(w.faces), len(b.ids), size, buildMS, queryMS, buildMS+queryMS, bvhMS, float64(total)/float64(len(tests)), tests[len(tests)*95/100], tests[len(tests)-1], float64(full)/float64(len(tests)), len(origins), blocked, len(origins)-blocked, falseClear, falseBlock, nearest, empty)
	}
	if falseClear+falseBlock+nearest+empty > 0 {
		t.Error("angular index failed coverage or precision")
	}
	return blocked
}

func TestVisibleShadowBins(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			w := newAreaWorld(t, faces, donors)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, layout)
			support := newVisibleSupport(t, parts, layout)
			support.detail = newVisibleDetail(t, parts, layout)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, support)
			q := make([]chartref.Query, len(weights))
			for i := range q {
				q[i] = pairs[2*i]
			}
			l, power := visibleLamp(name, 12)
			if power <= 0 || l.Kind != incident.PointSource {
				t.Fatal("expected live point source")
			}
			origins := shadowOrigins(t, w, q, l.Position, 131072)
			checkShadowBins(t, w, l.Position, origins)
		})
	}
}

func TestVisibleShadowBinsDivider(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 challenge")
	}
	const count = 256
	for _, sealed := range []bool{true, false} {
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			_, faces, q := worldEmitter(phase/32, sealed)
			donors := make([]visibleDonor, len(faces))
			for _, i := range []int{2, 3} {
				donors[i].tint = matrix.Vec3One()
				for j := range 3 {
					donors[i].paint[j] = matrix.Vec3One()
				}
			}
			w := newAreaWorld(t, faces, donors)
			lamp := matrix.Vec3{-.625, .375, 0}
			origins := shadowOrigins(t, w, q, lamp, count)
			if checkShadowBins(t, w, lamp, origins) != 0 {
				t.Fatal("lost same-side lamp", sealed, phase)
			}
			lamp[0] = -lamp[0]
			blocked := checkShadowBins(t, w, lamp, origins)
			if sealed && blocked != count || !sealed && blocked != 0 {
				t.Fatal("wrong opposite lamp support", sealed, phase, blocked)
			}
		}
	}
}
