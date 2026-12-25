// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// BuildPieceDonors distributes a bounded set of sample positions over
// exterior support. This selects material evaluation sites only. Original
// geometry still defines all first hits, blockers and receiver addresses.
func BuildPieceDonors(parts []Placement, l Layout, limit int) ([]incident.SurfaceQuery, error) {
	out, _, err := allocatePieceDonors(parts, l, limit, true)
	return out, err
}

type pieceDonorStats struct {
	required, polygons, faces int
	area, skipped             float64
}

// Split the largest remaining convex regions until the lighting budget
// fills. Area is measured on the actual face, never on the projection.
// Tiny unrepresented regions remain in the ray tests and error denominator.
func allocatePieceDonors(parts []Placement, l Layout, limit int, cover bool) ([]incident.SurfaceQuery, pieceDonorStats, error) {
	return visitPieceDonors(parts, l, limit, cover, nil)
}

// The visitor borrows each oriented patch only until its callback returns.
func visitPieceDonors(parts []Placement, l Layout, limit int, cover bool, visit func(exteriorPolygon)) ([]incident.SurfaceQuery, pieceDonorStats, error) {
	return walkPieceDonors(parts, l, limit, cover, visit, nil)
}

// A node spans [first,first+n) in player order. Parent callbacks precede
// their children. Polygons are borrowed for the duration of the callback.
func walkPieceDonors(parts []Placement, l Layout, limit int, cover bool, visit func(exteriorPolygon), node func(first, n int, face uint32, p exteriorPolygon)) ([]incident.SurfaceQuery, pieceDonorStats, error) {
	var stats pieceDonorStats
	if matrix.FloatBits != 32 || limit < 1 || limit > 65535 {
		return nil, stats, errors.New("charts: invalid piece donor budget")
	}
	e, err := ExteriorSupport(parts, l)
	if err != nil {
		return nil, stats, err
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		return nil, stats, err
	}
	area := func(p []contactPoint) float64 {
		var a float64
		for j := 2; j < len(p); j++ {
			a += p[j-1].Subtract(p[0]).Cross(p[j].Subtract(p[0])).Length() * .5
		}
		return a
	}
	weights := make([]float64, len(e.Faces))
	var total float64
	for i := range weights {
		weights[i] = area(e.Corners[e.Offsets[i]:e.Offsets[i+1]])
		total += weights[i]
	}
	if !(total > 0) {
		return nil, stats, errors.New("charts: no exterior donor area")
	}
	stats.polygons, stats.area = len(weights), total
	required := make([]int, len(weights))
	if cover {
		for i := 0; i < len(weights); {
			best := i
			id := e.Faces[i]
			for i < len(weights) && e.Faces[i] == id {
				if weights[i] > weights[best] {
					best = i
				}
				if weights[i] >= .0001 {
					required[i] = 1
				}
				i++
			}
			if weights[best] > 0 {
				required[best] = 1
			}
		}
		base := 0
		for _, k := range required {
			base += k
		}
		stats.required = base
		if base > limit {
			return nil, stats, errors.New("charts: minimum exterior coverage exceeds donor budget")
		}
	}
	// One sample per area quantum rounded to nearest. Find the maximum
	// density that fits without depending on face order.
	lo, hi := 0., 2*float64(limit+len(weights))/total
	for range 48 {
		d := (lo + hi) * .5
		count := 0
		for i, a := range weights {
			count += max(required[i], int(d*a+.5))
		}
		if count <= limit {
			lo = d
		} else {
			hi = d
		}
	}
	out := make([]incident.SurfaceQuery, 0, limit)
	// Halving at most 65535 points needs at most 16 simultaneous splits.
	// Reuse both sides during the area search and across sibling subtrees.
	// Each convex cut contributes at most one vertex to either child.
	var scratch [16][2]exteriorPolygon
	var skipped float64
	seen := make([]bool, len(geo))
	for i, id := range e.Faces {
		n := max(required[i], int(lo*weights[i]+.5))
		if n == 0 {
			skipped += weights[i]
			continue
		}
		f := exteriorFace(geo[id])
		u, v := f[1].Subtract(f[0]), f[2].Subtract(f[0])
		normal := u.Cross(v)
		var add func(exteriorPolygon, int, int) error
		add = func(poly exteriorPolygon, n, depth int) error {
			if node != nil {
				node(len(out), n, id, poly)
			}
			if n > 1 {
				if depth >= len(scratch) || len(poly) > 256+depth {
					return errors.New("charts: exterior bisection capacity")
				}
				var axis contactPoint
				for i, a := range poly {
					for _, b := range poly[:i] {
						if d := b.Subtract(a); d.LengthSquared() > axis.LengthSquared() {
							axis = d
						}
					}
				}
				axis = axis.Normal()
				low, high := math.Inf(1), math.Inf(-1)
				for _, p := range poly {
					x := p.Dot(axis)
					low = min(low, x)
					high = max(high, x)
				}
				target := area(poly) * float64(n/2) / float64(n)
				left, right := scratch[depth][0], scratch[depth][1]
				for range 16 {
					mid := (low + high) * .5
					left, right = exteriorSplitInto(poly, exteriorPlane{axis.Scale(mid + contactTolerance), axis}, left[:0], right[:0])
					if area(left) < target {
						low = mid
					} else {
						high = mid
					}
				}
				if len(left) < 3 || len(right) < 3 {
					return errors.New("charts: degenerate exterior bisection")
				}
				scratch[depth] = [2]exteriorPolygon{left, right}
				if err := add(left, n/2, depth+1); err != nil {
					return err
				}
				return add(right, n-n/2, depth+1)
			}
			var center contactPoint
			var sum float64
			for j := 2; j < len(poly); j++ {
				a := poly[j-1].Subtract(poly[0]).Cross(poly[j].Subtract(poly[0])).Length()
				center = center.Add(poly[0].Add(poly[j-1]).Add(poly[j]).Scale(a / 3))
				sum += a
			}
			d := center.Scale(1 / sum).Subtract(f[0])
			x, y := matrix.Float(d.Cross(v).Dot(normal)/normal.LengthSquared()), matrix.Float(u.Cross(d).Dot(normal)/normal.LengthSquared())
			if !(x >= 0 && y >= 0 && x+y <= 1) {
				return errors.New("charts: exterior donor outside primitive")
			}
			out = append(out, incident.SurfaceQuery{Face: id, U: x, V: y})
			if visit != nil {
				visit(poly)
			}
			seen[id] = true
			return nil
		}
		if err := add(e.Corners[e.Offsets[i]:e.Offsets[i+1]], n, 0); err != nil {
			return nil, stats, err
		}
	}
	count := 0
	for _, v := range seen {
		if v {
			count++
		}
	}
	stats.faces, stats.skipped = count, skipped
	return out, stats, nil
}
