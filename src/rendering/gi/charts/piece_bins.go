// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"kaijuengine.com/matrix"
	"math"
)

const binPoint = 0x40000000

// Each half-cell can omit branches only when the original FP32 sign is
// invariant throughout. At the outer limits clamp the index, never the
// actual coordinate. The test must hold on that entire half-infinite bin.
type pieceBin struct{ x, y, cols, rows int }

func (b pieceBin) forced(n []uint32) int {
	u, v, w := float64(math.Float32frombits(n[0])), float64(math.Float32frombits(n[1])), float64(math.Float32frombits(n[2]))
	x, y := float64(b.x)*.5+.25, float64(b.y)*.5+.25
	d := u*x + v*y + w
	span := .25 * (math.Abs(u) + math.Abs(v))
	pad := 8 * float64(matrix.FloatEpsilon) * (math.Abs(u*x) + math.Abs(v*y) + math.Abs(w) + span + 1)
	if d+span < -pad && (b.x != 0 || u >= 0) && (b.y != 0 || v >= 0) && (b.x+1 != b.cols || u <= 0) && (b.y+1 != b.rows || v <= 0) {
		return 3
	}
	if d-span > pad && (b.x != 0 || u <= 0) && (b.y != 0 || v <= 0) && (b.x+1 != b.cols || u >= 0) && (b.y+1 != b.rows || v >= 0) {
		return 4
	}
	return 0
}

type binWriter struct {
	a           *PieceAtlas
	keys        []uint32
	data        []uint32
	used, limit int
	recent      [8192][4]uint32
}

func (w *binWriter) reduce(b pieceBin, key uint32, depth int) (uint32, error) {
	if key == cacheUnknown {
		return key, nil
	}
	if key&cacheBranch == 0 {
		if key >= uint32(len(w.keys)) {
			return 0, errors.New("invalid bin leaf")
		}
		return w.keys[key], nil
	}
	at := int(key &^ cacheBranch)
	if at < 0 || at > len(w.a.Regions.Nodes)-5 || depth >= cacheMaxDepth {
		return 0, errors.New("invalid bin node")
	}
	n := w.a.Regions.Nodes[at : at+5]
	if side := b.forced(n); side != 0 {
		return w.reduce(b, n[side], depth+1)
	}
	left, err := w.reduce(b, n[3], depth+1)
	if err != nil {
		return 0, err
	}
	right, err := w.reduce(b, n[4], depth+1)
	if err != nil || left == right {
		return left, err
	}
	// Adjacent bins often retain identical children, particularly on
	// the outer row. Share only identical reduced subtrees.
	cache := &w.recent[(key*0x9e3779b9^left*0x85ebca6b^right*0xc2b2ae35)>>19]
	if cache[0] == key && cache[1] == left && cache[2] == right {
		return cache[3], nil
	}
	if w.used+5 > w.limit {
		return 0, errors.New("bin cut capacity exceeded")
	}
	start := w.used
	w.used += 5
	if w.data != nil {
		copy(w.data[start:], n[:3])
		w.data[start+3], w.data[start+4] = left, right
	}
	*cache = [4]uint32{key, left, right, cacheBranch | uint32(start)}
	return cache[3], nil
}

// PackBins writes the face frames, directories, nonconstant rectangles
// and surviving local cuts. A nil destination counts exact words first so
// that the second pass can write directly into the mapped graphics buffer.
func (a *PieceAtlas) PackBins(dst []uint32, limit int) (int, error) {
	if a == nil || limit <= 0 || limit > 1<<24 || len(a.Axes) != len(a.Regions.Roots) || len(a.Rects) > cacheMaxRegions || len(a.Axes) > limit/12 {
		return 0, errors.New("invalid piece bin layout")
	}
	if dst != nil {
		limit = min(limit, len(dst))
	}
	dims := func(i int) (int, int) {
		if k := a.Regions.Roots[i]; k == cacheUnknown || k&cacheBranch == 0 {
			return 1, 1
		}
		return 2 * a.Axes[i].Cols, 2 * a.Axes[i].Rows
	}
	first := 12 * len(a.Axes)
	base := first
	for i := range a.Axes {
		cols, rows := dims(i)
		if cols < 1 || rows < 1 || cols > 65535 || rows > 65535 || cols > (limit-base-1)/rows {
			return 0, errors.New("bin directory capacity exceeded")
		}
		base += 1 + cols*rows
	}
	if base > limit {
		return 0, errors.New("bin frames exceed capacity")
	}
	w := binWriter{a: a, keys: make([]uint32, len(a.Rects)), limit: limit - base}
	if dst != nil {
		w.data = dst[base:]
	}
	for i, r := range a.Rects {
		if r == (PieceRect{}) {
			w.keys[i] = cacheUnknown
			continue
		}
		if r.X < 0 || r.Y < 0 || r.W < 1 || r.H < 1 || r.X > a.Width-r.W || r.Y > a.Height-r.H || a.Width > 1024 || a.Height > 512 || r.U < math.MinInt16 || r.U > math.MaxInt16 || r.V < math.MinInt16 || r.V > math.MaxInt16 {
			return 0, errors.New("invalid bin rectangle")
		}
		corner := uint32(r.X) | uint32(r.Y)<<16
		if r.W == 1 && r.H == 1 {
			w.keys[i] = binPoint | corner
			continue
		}
		if w.used+3 > w.limit {
			return 0, errors.New("bin rectangles exceed capacity")
		}
		w.keys[i] = uint32(w.used / 3)
		if dst != nil {
			w.data[w.used], w.data[w.used+1], w.data[w.used+2] = corner, uint32(r.W)|uint32(r.H)<<16, uint32(uint16(r.U))|uint32(uint16(r.V))<<16
		}
		w.used += 3
	}
	for i, axis := range a.Axes {
		cols, rows := dims(i)
		if dst != nil {
			at := 12 * i
			for j, v := range [3]matrix.Vec3{axis.Origin, axis.U, axis.V} {
				for k, x := range v {
					dst[at+4*j+k] = math.Float32bits(float32(x))
				}
			}
			dst[at+3], dst[at+7], dst[at+11] = cacheUnknown, cacheBranch|uint32(first-at), uint32(base-at)
			dst[first] = uint32(cols) | uint32(rows)<<16
		}
		first++
		for y := range rows {
			for x := range cols {
				key, err := w.reduce(pieceBin{x, y, cols, rows}, a.Regions.Roots[i], 0)
				if err != nil {
					return 0, err
				}
				if dst != nil {
					dst[first] = key
				}
				first++
			}
		}
	}
	return base + w.used, nil
}
