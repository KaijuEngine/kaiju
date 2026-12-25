//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/tinybvh"
)

// Depth is the positive major coordinate, quantized outwards in 1/2048 m.
// A lower bound saturates low. An overflowing upper bound proves nothing.
// Each face visits a cell at most once so next excludes owner, including ties.
type lampCell struct{ near, next, far, owner uint16 }

const lampScale = 2048

// Intersect the actual triangle with the expanded angular cell before
// taking depth extrema. A partial triangle is only a possible blocker.
// To prove full cover, all corners must be strictly inside all three
// oriented edge planes through the lamp. No stitching across triangles.
func lampDepth(p [3]contactPoint, x, y, side int, pad float64) (float64, float64, bool) {
	r := 1 / float64(side)
	u, v := float64(2*x+1)*r-1, float64(2*y+1)*r-1
	var a, b [8]contactPoint
	copy(a[:], p[:])
	n := 3
	for axis, center := range [2]float64{u, v} {
		for _, sign := range [2]float64{-1, 1} {
			bound := r - sign*center
			prev := a[n-1]
			d := sign*prev[axis] + bound*prev[2] + pad
			m := 0
			for _, q := range a[:n] {
				e := sign*q[axis] + bound*q[2] + pad
				if (d < 0) != (e < 0) {
					b[m] = prev.Add(q.Subtract(prev).Scale(d / (d - e)))
					m++
				}
				if e >= 0 {
					b[m] = q
					m++
				}
				prev, d = q, e
			}
			if m == 0 {
				return 0, 0, false
			}
			a, b, n = b, a, m
		}
	}
	lo, hi := a[0][2], a[0][2]
	for _, q := range a[1:n] {
		lo, hi = min(lo, q[2]), max(hi, q[2])
	}
	for i, q := range p {
		edge := q.Cross(p[(i+1)%3])
		if edge.Dot(p[(i+2)%3]) < 0 {
			edge = edge.Negative()
		}
		minimum := edge[2] + edge[0]*u + edge[1]*v - r*(math.Abs(edge[0])+math.Abs(edge[1]))
		if lo <= pad || minimum <= 1e-5*edge.Length() {
			hi = math.Inf(1)
			break
		}
	}
	return max(0, lo-pad), hi + pad, true
}

func lampBuild(w *areaWorld, lamp matrix.Vec3, grid []lampCell, side int) (candidates, overlaps int) {
	for i := range grid {
		grid[i] = lampCell{65535, 65535, 65535, 0}
	}
	for i, f := range w.faces {
		var world [3]contactPoint
		scale := 1.
		for j, p := range f.P {
			world[j] = visibleWorld(p).Subtract(visibleWorld(lamp))
			for _, x := range world[j] {
				scale = max(scale, math.Abs(x))
			}
		}
		pad := scale * 32 * float64(matrix.FloatEpsilon)
		for face := range 6 {
			// Existing seam-safe 128-grid bounds are only a broad phase.
			lo, hi, ok := shadowProjection(world, face, pad)
			if !ok {
				continue
			}
			var tri [3]contactPoint
			k := face / 2
			for j, p := range world {
				tri[j] = contactPoint{p[(k+1)%3], p[(k+2)%3], p[k]}
				if face&1 != 0 {
					tri[j][2] = -tri[j][2]
				}
			}
			for y := lo[1] * side / shadowSide; y*shadowSide < (hi[1]+1)*side; y++ {
				for x := lo[0] * side / shadowSide; x*shadowSide < (hi[0]+1)*side; x++ {
					candidates++
					near, far, ok := lampDepth(tri, x, y, side, pad)
					if !ok {
						continue
					}
					overlaps++
					c := &grid[(face*side+y)*side+x]
					z := uint16(min(65534, math.Floor(near*lampScale)))
					if z < c.near {
						c.next, c.near, c.owner = c.near, z, uint16(i)
					} else {
						c.next = min(c.next, z)
					}
					c.far = min(c.far, uint16(min(65535, math.Ceil(far*lampScale))))
				}
			}
		}
	}
	return
}

type lampSegment struct {
	o  matrix.Vec3
	id int
}

// Reproduce shadowOrigins with the same seed, order, rejection and
// reservoir. Retain the donor ID to exclude precisely that primitive.
func lampSegments(t *testing.T, w *areaWorld, q []chartref.Query, lamp matrix.Vec3) ([]lampSegment, int, int) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	rng := rand.New(rand.NewPCG(0x3d725, 0x82814))
	const count = 131072
	out := make([]lampSegment, 0, count)
	front, seen := 0, 0
	collect := func(i int, u, v matrix.Float) matrix.Vec3 {
		front++
		f := w.faces[i].P
		p := f[0].Add(f[1].Subtract(f[0]).Scale(u)).Add(f[2].Subtract(f[0]).Scale(v))
		if w.normals[i].Dot(lamp.Subtract(p)) > 0 && w.rho(i, u, v) != (matrix.Vec3{}) {
			s := lampSegment{p.Add(w.lifts[i]), i}
			seen++
			if seen <= count {
				out = append(out, s)
			} else if j := rng.IntN(seen); j < count {
				out[j] = s
			}
		}
		return matrix.Vec3{}
	}
	for rep := 0; rep < 8 && len(out) < count; rep++ {
		if _, err := chartref.EvaluateEmissive(w.faces, nil, nil, collect, q, 16384, 0xc5be3741+uint64(rep)); err != nil {
			t.Fatal(err)
		}
	}
	if len(out) != count {
		t.Fatal("missing lamp segments", len(out))
	}
	return out, front, seen
}

func TestLampRaster(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	const maxSide = 202
	// One moving lamp, one buffer reused serially, no overlapping frames.
	// Count grid backing plus fixed scratch allowance. The offline query
	// reservoir and oracle BVH do not belong to the raster data structure.
	grid := make([]lampCell, 6*maxSide*maxSide)
	peak := len(grid)*int(unsafe.Sizeof(lampCell{})) + 8192
	if peak > 2_000_000 {
		t.Fatal("lamp raster exceeds budget", peak)
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			w := newAreaWorld(t, faces, donors)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, l)
			s := newVisibleSupport(t, parts, l)
			s.detail = newVisibleDetail(t, parts, l)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, s)
			q := make([]chartref.Query, len(weights))
			for i := range q {
				q[i] = pairs[2*i]
			}
			light, _ := visibleLamp(name, 12)
			lamp := light.Position
			paths, front, seen := lampSegments(t, w, q, lamp)
			for _, side := range []int{128, maxSide} {
				cells := grid[:6*side*side]
				candidates, overlaps := lampBuild(w, lamp, cells, side)
				var clear, blocked, unknownLit, unknownDark, falseClear, falseBlock int
				for _, path := range paths {
					d := path.o.Subtract(lamp)
					ray := tinybvh.Ray{Origin: path.o, Direction: d.Negative(), Limit: 1}
					dark := w.tree.IsOccluded(ray)
					k := 0
					for j := 1; j < 3; j++ {
						if matrix.Abs(d[j]) > matrix.Abs(d[k]) {
							k = j
						}
					}
					face := 2 * k
					if d[k] < 0 {
						face++
					}
					z := math.Abs(float64(d[k]))
					index := func(x matrix.Float) int { return min(side-1, max(0, int((float64(x)/z+1)*float64(side)/2))) }
					c := cells[(face*side+index(d[(k+2)%3]))*side+index(d[(k+1)%3])]
					near := c.near
					if int(c.owner) == path.id {
						near = c.next
					}
					switch {
					case c.far != 65535 && float64(c.far) < z*lampScale:
						blocked++
						if !dark {
							falseBlock++
						}
					case z > 0 && z*lampScale < float64(near) && shadowDistance(ray, &faces[path.id]) == 1:
						clear++
						if dark {
							falseClear++
						}
					case dark:
						unknownDark++
					default:
						unknownLit++
					}
				}
				fallback := 1e6 * float64(unknownLit+unknownDark) / float64(len(paths))
				t.Logf("%d probes %d front %d facing diffuse. Side %d active %d B peak estimate %d B, candidates %d overlaps %d. Clear %d blocked %d uncertain lit %d dark %d false clear %d false block %d, fallback %.0f/M shadow rays, %.0f/M front hits", len(q), front, seen, side, 8*len(cells), peak, candidates, overlaps, clear, blocked, unknownLit, unknownDark, falseClear, falseBlock, fallback, fallback*float64(seen)/float64(front))
				if falseClear+falseBlock != 0 || clear+blocked+unknownLit+unknownDark != len(paths) {
					t.Fatal("lamp classification failed")
				}
			}
		})
	}
}
