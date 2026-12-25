//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
)

// Query the same four published addresses as the fragment. Return the
// fraction of its value still supplied by the ordinary atlas.
func polarTaps(a *PieceAtlas, dir int, uv matrix.Vec2, visit func(int, matrix.Float)) matrix.Float {
	if !a.polar || dir == 0 || a.fans[dir-2] != polarTag || a.fans[dir-1] == 0 {
		return 1
	}
	first := dir + int(a.fans[dir-1])
	best := matrix.Float(1)
	var v matrix.Vec2
	base := 0
	for i := range int(a.fans[first]) {
		k := first + 1 + 66*i
		d := uv.Subtract(matrix.Vec2{matrix.Float(math.Float32frombits(a.fans[k])), matrix.Float(math.Float32frombits(a.fans[k+1]))})
		if rr := matrix.Vec2Dot(d, d); rr < best {
			best, v, base = rr, d, k+2
		}
	}
	if base == 0 {
		return 1
	}
	angle := matrix.Float(math.Atan2(float64(v[1]), float64(v[0])) * (32 / (2 * math.Pi)))
	k := int(math.Floor(float64(angle)))
	u := angle - matrix.Float(k)
	lo, hi := base+2*(k&31), base+2*((k+1)&31)
	ids := [4]uint32{a.fans[lo], a.fans[lo+1], a.fans[hi], a.fans[hi+1]}
	for _, id := range ids {
		if id == cacheUnknown {
			return 1
		}
	}
	r := matrix.Sqrt(best)
	t := max(0, min(1, (r-.008)/.492))
	x := max(0, min(1, 2*r-1))
	rem := x * x * (3 - 2*x)
	for i, w := range [4]matrix.Float{(1 - u) * (1 - t), (1 - u) * t, u * (1 - t), u * t} {
		if w > 0 {
			visit(int(ids[i]>>16)*a.Width+int(ids[i]&65535), w*(1-rem))
		}
	}
	return rem
}

// Mirror the FP32 cell selection, first valid sector and boundary
// saturation in giFanLight. The atlas directory is local to a.fans
// before PackFans rebases it against the rectangle table. Interpolate
// published texels, never the geometry queries that generated them.
func fanTransferTaps(a *PieceAtlas, r PieceRect, dir int, uv matrix.Vec2, visit func(int, matrix.Float)) bool {
	x, y := min(r.W-2, max(0, int(uv[0]))), min(r.H-2, max(0, int(uv[1])))
	return fanCellTaps(a, r, dir, uv, x, y, visit)
}

// Also allow the boundary check to approach a point from either cell.
func fanCellTaps(a *PieceAtlas, r PieceRect, dir int, uv matrix.Vec2, x, y int, visit func(int, matrix.Float)) bool {
	rel := a.fans[dir+1+y*(r.W-1)+x]
	if rel == 0 {
		return false
	}
	rec := a.fans[dir+int(rel):]
	point := func(i int) matrix.Vec2 {
		return matrix.Vec2{matrix.Float(math.Float32frombits(rec[i])), matrix.Float(math.Float32frombits(rec[i+1]))}
	}
	pos := uv.Subtract(matrix.Vec2{matrix.Float(x), matrix.Float(y)})
	// first+cell+0.5 is added before the subcell displacement, as
	// in the shader. All atlas dimensions are powers of two.
	filter := func(p matrix.Vec2, weight matrix.Float) {
		if weight == 0 {
			return
		}
		u := matrix.Float(r.X+x) + .5 + p[0] - .5
		v := matrix.Float(r.Y+y) + .5 + p[1] - .5
		fx, fy := u-matrix.Float(int(u)), v-matrix.Float(int(v))
		at := int(v)*a.Width + int(u)
		for i, w := range [4]matrix.Float{(1 - fx) * (1 - fy), fx * (1 - fy), (1 - fx) * fy, fx * fy} {
			if w > 0 {
				visit(at+i%2+(i/2)*a.Width, weight*w)
			}
		}
	}
	site := func(i int, w matrix.Float) {
		if w == 0 {
			return
		}
		id := rec[i+2]
		if id == cacheUnknown {
			filter(point(i), w)
		} else {
			visit(int(id>>16)*a.Width+int(id&65535), w)
		}
	}
	det := func(u, v matrix.Vec2) matrix.Float { return u[0]*v[1] - u[1]*v[0] }
	center := point(1)
	p := pos.Subtract(center)
	n := int(rec[0])
	left := 3 * n
	for right := 3; right <= 3*n; right += 3 {
		l, r := point(left).Subtract(center), point(right).Subtract(center)
		area, wl, wr := det(l, r), det(p, r), det(l, p)
		if area > 0 && wl >= 0 && wr >= 0 {
			total := max(area, wl+wr)
			wc := max(0, total-(wl+wr)) / total
			if a.ring {
				for i := 3; i <= 3*n; i += 3 {
					site(i, wc/matrix.Float(n))
				}
			} else {
				filter(center, wc)
			}
			site(left, wl/total)
			site(right, wr/total)
			return true
		}
		left = right
	}
	// A physically thin sector may collapse when encoded as FP32.
	filter(matrix.Vec2{min(1, max(0, pos[0])), min(1, max(0, pos[1]))}, 1)
	return true
}

func TestFanTransferTaps(t *testing.T) {
	a := PieceAtlas{Width: 8, Height: 4, Rects: []PieceRect{{X: 2, Y: 1, W: 2, H: 2}}, Axes: []CacheAxes{{U: matrix.Vec3{1, 0, 0}, V: matrix.Vec3{0, 1, 0}}}}
	a.Regions.Roots = []uint32{0}
	f := math.Float32bits
	a.fans = []uint32{1, 0, 2, 4, f(.5), f(.5),
		0, 0, 0, f(1), 0, 7 | 3<<16, f(1), f(1), cacheUnknown, 0, f(1), cacheUnknown}
	check := func(u, v matrix.Float, want map[int]matrix.Float) {
		t.Helper()
		got := map[int]matrix.Float{}
		pieceTransferTaps(&a, chartref.Query{Position: matrix.Vec3{u, v, 0}}, func(i int, w matrix.Float) {
			if w > 0 {
				got[i] += w
			}
		})
		if len(got) != len(want) {
			t.Fatalf("(%g,%g) got %v want %v", u, v, got, want)
		}
		for i, w := range want {
			if got[i] != w {
				t.Fatalf("(%g,%g) got %v want %v", u, v, got, want)
			}
		}
	}
	check(.5, .5, map[int]matrix.Float{10: .25, 11: .25, 18: .25, 19: .25})
	check(.625, .25, map[int]matrix.Float{0: .125, 31: .375, 10: .125, 11: .125, 18: .125, 19: .125})
	check(.5, -.5, map[int]matrix.Float{0: .5, 31: .5})
	check(0, .5, map[int]matrix.Float{0: .5, 18: .5})
	a.MatchRing()
	check(.5, .5, map[int]matrix.Float{0: .25, 31: .25, 18: .25, 19: .25})
	check(.625, .25, map[int]matrix.Float{0: .25, 31: .5, 18: .125, 19: .125})
	check(0, .5, map[int]matrix.Float{0: .5, 18: .5})
	for i := 6; i < len(a.fans); i += 3 {
		a.fans[i], a.fans[i+1] = 0, 0
	}
	check(.5, 1.25, map[int]matrix.Float{18: .5, 19: .5})
	a.fans[2] = 0
	check(.25, .5, map[int]matrix.Float{10: .375, 11: .125, 18: .375, 19: .125})
}
