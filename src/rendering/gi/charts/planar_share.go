// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"errors"
	"math"
	"slices"

	"kaijuengine.com/rendering/gi/incident"
)

// Keep the varying basis on large receivers, even where a finite blocker
// subdivides the chart into tiny pieces. Do not expand tiny mesh triangles.
func varyingPlane(f contactFace) bool {
	return pieceAxes(f).Cols > 1
}

type planarTap struct {
	row, key int
	x, y     int
	delta    float64
}

func (a *PieceAtlas) sharePlanar(geo []contactFace) error {
	if len(a.Taps) > 40000 {
		return errors.New("charts: planar tap capacity exceeded")
	}
	type knot struct {
		grid CacheAxes
		x, y int
	}
	groups := make(map[knot][]planarTap)
	row := 0
	for key, r := range a.Rects {
		if r.W == 0 {
			continue
		}
		id := a.Regions.Faces[key]
		grid := a.Axes[id]
		for row < len(a.Taps) {
			t := int(a.Taps[row])
			x, y := t%a.Width-r.X, t/a.Width-r.Y
			if x < 0 || y < 0 || x >= r.W || y >= r.H {
				break
			}
			if r.W > 1 || r.H > 1 {
				x += r.U
				y += r.V
				p, _ := panelPoint(geo[id], a.Queries[row])
				d := p.Subtract(grid.Origin)
				u, v := float64(d.Dot(grid.U))-float64(x), float64(d.Dot(grid.V))-float64(y)
				k := knot{grid, x, y}
				groups[k] = append(groups[k], planarTap{row, key, x, y, u*u + v*v})
			}
			row++
		}
	}
	if row != len(a.Taps) {
		return errors.New("charts: unowned planar tap")
	}
	a.shared = make([]uint32, row)
	work := 0
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		if len(g) > 128 || len(g)*len(g)*len(geo) > 1<<27-work {
			return errors.New("charts: planar clearance work limit")
		}
		work += len(g) * len(g) * len(geo)
		slices.SortStableFunc(g, func(x, y planarTap) int {
			if x.delta < y.delta {
				return -1
			}
			if x.delta > y.delta {
				return 1
			}
			return 0
		})
		if a.separated {
			if err := a.commonSite(geo, g); err != nil {
				return err
			}
			continue
		}
		// Prefer a common physical site closest to the lattice point. Always
		// reference its original quadrature, never a chain of pairwise aliases.
		for _, src := range g {
			if a.shared[src.row] != 0 {
				continue
			}
			qs, err := a.packetSamples(geo, src.row)
			if err != nil {
				return err
			}
			for _, dst := range g {
				if src.row == dst.row || a.shared[dst.row] != 0 {
					continue
				}
				if a.planarClear(geo, dst, qs) {
					a.shared[dst.row] = uint32(src.row + 1)
					a.shared[src.row] = uint32(src.row + 1)
				}
			}
		}
	}
	return nil
}

// A visible site on one side of a cut may serve both sides even if
// the reverse path is blocked. Cover the most supports first, breaking
// ties by distance to the knot. Do not transitively propagate visibility.
func (a *PieceAtlas) commonSite(geo []contactFace, g []planarTap) error {
	var rows [128][]int
	for i, src := range g {
		qs, err := a.packetSamples(geo, src.row)
		if err != nil {
			return err
		}
		for _, dst := range g {
			if src.row == dst.row || a.planarClear(geo, dst, qs) {
				rows[i] = append(rows[i], dst.row)
			}
		}
	}
	for {
		best, size := -1, 1
		for i, src := range g {
			if a.shared[src.row] != 0 {
				continue
			}
			count := 0
			for _, row := range rows[i] {
				if a.shared[row] == 0 {
					count++
				}
			}
			if count > size {
				best, size = i, count
			}
		}
		if best < 0 {
			return nil
		}
		for _, row := range rows[best] {
			if a.shared[row] == 0 {
				a.shared[row] = uint32(g[best].row + 1)
			}
		}
	}
}

// The receiver footprint is convex. A separating axis for its vertices,
// all four quadrature points and their lift extrema certifies every
// interpolated path. A missed separation merely retains a private row.
func (a *PieceAtlas) planarClear(geo []contactFace, t planarTap, qs [4]incident.SurfaceQuery) bool {
	id, other := a.Regions.Faces[t.key], qs[0].Face
	f := geo[id]
	if id != other && !slices.Contains(f.neighbor[:], other+1) {
		return false
	}
	if !equalPlanarGrid(a.Axes[id], a.Axes[other]) {
		return false
	}
	frame, err := makeCacheFrame(a.Axes[id], f)
	if err != nil {
		return false
	}
	p := frame.triangle
	if a.owner(id, a.Regions.Anchors[t.key], &p) != uint32(t.key) {
		return false
	}
	p = p.clip(cacheLine{1, 0, -float32(t.x - 1)}, false)
	p = p.clip(cacheLine{1, 0, -float32(t.x + 1)}, true)
	p = p.clip(cacheLine{0, 1, -float32(t.y - 1)}, false)
	p = p.clip(cacheLine{0, 1, -float32(t.y + 1)}, true)
	if p.n < 3 {
		return false
	}
	var hull [len(p.points) + 4]contactPoint
	for i, v := range p.points[:p.n] {
		hull[i] = frame.o.Add(frame.u.Scale(v[0])).Add(frame.v.Scale(v[1]))
	}
	for i, q := range qs {
		if q.Face != other {
			return false
		}
		v, _ := panelPoint(geo[other], q)
		hull[p.n+i] = cacheWorld(v)
	}
	return planarSeparated(geo, id, other, hull[:p.n+4], a.separated)
}

func planarSeparated(geo []contactFace, id, other uint32, hull []contactPoint, full bool) bool {
	f := geo[id]
	n := cacheLift(f).Normal()
	if id != other {
		for _, p := range geo[other].p {
			if solidOrientation(f.p, p) != 0 {
				return false
			}
		}
		if n.Dot(cacheLift(geo[other]).Normal()) < .999999 {
			return false
		}
	}
	lo, hi := hull[0], hull[0]
	for _, p := range hull {
		for k, v := range p {
			lo[k] = min(lo[k], v)
			hi[k] = max(hi[k], v)
		}
	}
	// Bound both normal displacements in every direction, plus the
	// projection, barycentric and world-space float32 roundoff.
	pad := max(1e-5, adaptiveContactLift(f).Length(), adaptiveContactLift(geo[other]).Length()) + contactTolerance + 32*0x1p-23*max(1, lo.Length(), hi.Length())
	for i, g := range geo {
		if uint32(i) == id || uint32(i) == other {
			continue
		}
		away := false
		for k := range 3 {
			a, b, c := float64(g.p[0][k]), float64(g.p[1][k]), float64(g.p[2][k])
			if min(a, b, c) > hi[k]+pad || max(a, b, c) < lo[k]-pad {
				away = true
				break
			}
		}
		if away {
			continue
		}
		// A coplanar neighbor is itself receiver support. All other
		// geometry, including displaced-only blockers, needs separation.
		if slices.Contains(f.neighbor[:], uint32(i+1)) && solidOrientation(f.p, g.p[0]) == 0 && solidOrientation(f.p, g.p[1]) == 0 && solidOrientation(f.p, g.p[2]) == 0 && n.Dot(cacheLift(g).Normal()) > .999999 {
			continue
		}
		tri := exteriorFace(g)
		separated := func(axis contactPoint) bool {
			a, b, c := axis.Dot(tri[0]), axis.Dot(tri[1]), axis.Dot(tri[2])
			lower, upper := math.Inf(1), math.Inf(-1)
			for _, q := range hull {
				d := q.Dot(axis)
				lower = min(lower, d)
				upper = max(upper, d)
			}
			eps := pad * axis.Length()
			return lower > max(a, b, c)+eps || upper < min(a, b, c)-eps
		}
		normal := tri[1].Subtract(tri[0]).Cross(tri[2].Subtract(tri[0]))
		if separated(normal) {
			continue
		}
		for j, v := range tri {
			e := v.Subtract(tri[(j+1)%3])
			if separated(e.Cross(n)) || separated(e.Cross(normal)) {
				away = true
				break
			}
		}
		if !away && full {
			away = axialRim(f, geo[other], g, n) || separated(n) || hullSeparation(hull, tri, n, separated)
		}
		if !away {
			return false
		}
	}
	return true
}

// All hull edges are among these chords. Extra axes are harmless since
// every test projects the entire swept support against the entire triangle.
func hullSeparation(hull []contactPoint, tri [3]contactPoint, n contactPoint, separated func(contactPoint) bool) bool {
	for i, p := range hull {
		for _, q := range hull[:i] {
			d := p.Subtract(q)
			if separated(d.Cross(n)) {
				return true
			}
			for j, v := range tri {
				if separated(d.Cross(v.Subtract(tri[(j+1)%3]))) {
					return true
				}
			}
		}
	}
	return false
}

// A flush return of a box can meet a receiver at its outer rim. Require
// exact axial coincidence, no triangle area at or above the receiving
// plane and a common supporting boundary of both receiver triangles.
// This exception cannot dismiss a spike in the interior or a divider.
func axialRim(f, other, g contactFace, n contactPoint) bool {
	for k := range 3 {
		h := f.p[0][k]
		if n[k] == 0 || n[(k+1)%3] != 0 || n[(k+2)%3] != 0 || f.p[1][k] != h || f.p[2][k] != h || other.p[0][k] != h || other.p[1][k] != h || other.p[2][k] != h {
			continue
		}
		behind, flush := false, false
		for _, p := range g.p {
			if float64(p[k]-h)*n[k] > 0 {
				return false
			}
			behind = behind || p[k] != h
			flush = flush || p[k] == h
		}
		if !behind || !flush {
			return false
		}
		for j := range 3 {
			if j == k {
				continue
			}
			lo, hi := f.p[0][j], f.p[0][j]
			for i, p := range f.p {
				lo = min(lo, p[j], other.p[i][j])
				hi = max(hi, p[j], other.p[i][j])
			}
			left, right := true, true
			for _, p := range g.p {
				if p[k] == h {
					left = left && p[j] == lo
					right = right && p[j] == hi
				}
			}
			if left || right {
				return true
			}
		}
	}
	return false
}
