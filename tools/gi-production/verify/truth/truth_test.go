// Copyright (c) 2015-present Brent Farris. MIT License.

package main

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

func TestSlabAndSegment(t *testing.T) {
	b := box{lo: vec{-1, -1, -1}, hi: vec{1, 1, 1}}
	for k := range 3 {
		for _, sign := range []int{-1, 1} {
			var p, d vec
			p[k], d[k] = float64(sign*3), float64(-sign)
			at, face, ok := intersect(&b, p, d, 3)
			if !ok || at != 2 || face != sign*(k+1) {
				t.Fatal(at, face, ok)
			}
			if _, _, ok := intersect(&b, p, d, 2); ok {
				t.Fatal("blocked at open endpoint")
			}
			p[(k+1)%3] = 2
			if _, _, ok := intersect(&b, p, d, 10); ok {
				t.Fatal("parallel slab miss")
			}
		}
	}
}

func TestAnalyticDiffuse(t *testing.T) {
	// A near-infinite plane at z=1 faces a lamp on the receiving point.
	// With input pi, sample radiance is rho*cos(theta)^(1+falloff).
	// Its projected hemisphere mean is rho*2/(3+falloff).
	panel := box{lo: vec{-1e8, -1e8, 1}, hi: vec{1e8, 1e8, 2}, rho: vec{.9, .5, .25}}
	for mode := range 3 {
		var f vec
		f[mode] = 1
		l := lamp{vec{}, math.Pi, f[0], f[1], f[2]}
		for _, half := range []bool{false, true} {
			b := panel
			target := 2 / float64(3+mode)
			if half {
				b.lo[0] = 0
				target /= 2
			}
			s := scene{Parts: []box{b}}
			got := s.integrate(vec{}, 3, -1, l, 256, 0).rgb
			if got.Subtract(panel.rho.Scale(target)).Length() > .0001 {
				t.Fatal(mode, half, got, target)
			}
		}
	}
	// The blocker lies behind the receiver, on the lamp segment alone.
	s := scene{Parts: []box{panel}}
	l := lamp{vec{0, 0, -1}, math.Pi, 1, 0, 0}
	if Y(s.integrate(vec{}, 3, -1, l, 32, 1).rgb) <= 0 {
		t.Fatal("missing direct contribution")
	}
	s.Parts = append(s.Parts, box{lo: vec{-1e8, -1e8, -.6}, hi: vec{1e8, 1e8, -.4}})
	if s.integrate(vec{}, 3, -1, l, 32, 1).rgb != (vec{}) {
		t.Fatal("lamp segment leak")
	}
}

func TestCandidateFanRead(t *testing.T) {
	s := scene{Parts: []box{{Size: vec{8, 2, 4}}}}
	s.prepare(false)
	faces := s.triangles()
	var levels []uint8
	var values []matrix.Vec3
	for i, face := range faces {
		n := 2 + 2*(i/2)
		levels = append(levels, uint8(n))
		offset := len(values)
		values = append(values, make([]matrix.Vec3, gi.Stride(n))...)
		for a := 0; a <= n; a++ {
			for b := 0; b <= n-a; b++ {
				values[offset+gi.Index(n, a, b)] = face.P[0].Scale(matrix.Float(n - a - b)).Add(face.P[1].Scale(matrix.Float(a))).Add(face.P[2].Scale(matrix.Float(b))).Scale(1 / matrix.Float(n))
			}
		}
	}
	for _, face := range []int{-3, -2, -1, 1, 2, 3} {
		k, u, v, side := axes(face)
		b := s.Parts[0]
		for _, pos := range [][2]float64{{.1, .2}, {.73, .31}, {.45, .45}, {.85, .79}} {
			var p vec
			p[k], p[u], p[v] = side*b.hi[k], (pos[0]-.5)*b.Size[u], (pos[1]-.5)*b.Size[v]
			got := s.read(probe{face: face, point: p}, values, levels)
			if got.Subtract(p).Length() > 1e-6 {
				t.Fatal(face, p, got)
			}
			filtered, bad := s.bilinear(probe{face: face, point: p}, values, levels)
			if bad != 0 || filtered.Subtract(p).Length() > 1e-6 {
				t.Fatal(face, p, filtered, bad)
			}
		}
	}
}

func TestBilinearRejectsSplitDiagonal(t *testing.T) {
	s := scene{Parts: []box{{Size: vec{2, 2, 2}}}}
	s.prepare(false)
	// q=(.5,.5), centered on the diagonal. Multiplication is bilinear.
	p := probe{face: -1, point: vec{-1, 0, 0}}
	levels := []uint8{1, 1}
	values := make([]matrix.Vec3, 6)
	a, b := gi.Index(1, 0, 1), 3+gi.Index(1, 1, 0)
	values[a][0], values[b][0] = 1, 1
	got, bad := s.bilinear(p, values, levels)
	if bad != 0 || got[0] != .25 || s.read(p, values, levels)[0] != .5 {
		t.Fatal(got, bad)
	}
	values[b][1] = .001
	if _, bad := s.bilinear(p, values, levels); bad != 1 {
		t.Fatal("accepted mismatched diagonal")
	}
}

func TestFloorCell(t *testing.T) {
	b := box{lo: vec{-4, -.2, -5}, hi: vec{4, 0, 5}, Size: vec{8, .2, 10}}
	p := vec{.3, 0, -1.6}
	taps, w := floorCell(b, p)
	for i, weights := range w {
		var sum float64
		var q vec
		for j, weight := range weights {
			sum += weight
			q.AddAssign(taps[j].Scale(weight))
		}
		if math.Abs(sum-1) > 1e-12 || q.Subtract(p).Length() > 1e-12 {
			t.Fatal(i, sum, q)
		}
	}
	if w[0][1] != 0 || math.Abs(w[0][3]-.42) > 1e-12 || math.Abs(w[1][3]-.42*.9875) > 1e-12 {
		t.Fatal(w)
	}
}

func TestAtlasBorders(t *testing.T) {
	const n = 13
	var levels []uint8
	var values []matrix.Vec3
	// Fill every tile at maximum extent. Alternate opposing colors horizontally
	// and vertically, including the last column and first tile of the next row.
	color := func(q int) matrix.Vec3 {
		if (q/16+q%16)%2 == 0 {
			return matrix.Vec3{1, 0, 0}
		}
		return matrix.Vec3{0, 1, 1}
	}
	for q := range 256 {
		levels = append(levels, n, n)
		for range 2 * gi.Stride(n) {
			values = append(values, color(q))
		}
	}
	a, err := pack(values, levels)
	if err != nil {
		t.Fatal(err)
	}
	for q := range 256 {
		v := color(q)
		want := vec{float64(v[0]), float64(v[1]), float64(v[2])}
		for _, x := range []float64{-.99 / n, 0, .375, 1, 1 + .99/n} {
			for _, y := range []float64{-.99 / n, 0, .625, 1, 1 + .99/n} {
				if got := a.linear(q, n, x, y); got != want {
					t.Fatal("neighbor leakage", q, x, y, got)
				}
			}
		}
	}
	values[0][1] = 1
	if _, err := pack(values, levels); err == nil {
		t.Fatal("accepted unequal diagonal")
	}
}
