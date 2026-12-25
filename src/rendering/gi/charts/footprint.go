// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
)

// SafeFootprints marks directly supported centers whose entire level-zero
// bilinear influence can share the center's side of the surface. Use a
// compact layout and its unmodified MapCenters result, with coordinates
// clamped to Chart.Bounds before filtering. False means unknown, including
// holes, extensions, folds and footprints too close to another surface.
// This checks isolation, not illumination error or sample spacing.
func SafeFootprints(parts []Placement, layout Layout, centers CenterMap, width, height int) ([]bool, error) {
	if layout.Gutter != 0 || width <= 0 || height <= 0 || width > 131072/height || len(centers.Sites) != width*height {
		return nil, errors.New("charts: invalid footprint map")
	}
	faces, err := contactGeometry(parts, layout)
	if err != nil {
		return nil, err
	}
	if err := checkRects(layout, width, height); err != nil {
		return nil, err
	}
	safe := make([]bool, len(centers.Sites))
	for i, s := range centers.Sites {
		if !s.Valid || s.Ambiguous || s.Extended {
			continue
		}
		if s.Face >= uint32(len(faces)) || layout.FaceChart[s.Face] != s.Chart {
			return nil, errors.New("charts: inconsistent footprint owner")
		}
		c := layout.Charts[s.Chart]
		x, y := i%width, i/width
		q := c.Texel(s.Position)
		if x < c.X || x >= c.X+c.Width || y < c.Y || y >= c.Y+c.Height ||
			!(math.Abs(float64(q[0])-float64(x)-.5) < .01 && math.Abs(float64(q[1])-float64(y)-.5) < .01) {
			return nil, errors.New("charts: inconsistent footprint position")
		}
		safe[i] = true
	}

	// For planar charts, welded interior edges do not divide the support.
	// For bent charts conservatively keep only single-triangle footprints.
	planar := footprintPlanes(layout, faces)
	if err := rejectFootprintEdges(safe, layout, faces, planar, centers.Sites, width); err != nil {
		return nil, err
	}
	ids := make([]uint32, len(faces))
	for i := range ids {
		ids[i] = uint32(i)
	}
	tree := make([]contactNode, 2*len(ids)-1)
	buildContactTree(tree, ids, faces)
	visits, candidates := 0, 0
	for i, ok := range safe {
		if !ok {
			continue
		}
		s := centers.Sites[i]
		c, f := layout.Charts[s.Chart], faces[s.Face]
		box, corners, pad := footprintBox(c, f, s.Position)
		if pad == 0 {
			safe[i] = false
			continue
		}
		// An entire subtree behind an exact axis plane cannot touch
		// a segment lifted to the front of that plane. In particular
		// the side walls of a convex box do not mask its own perimeter.
		k := c.axis % 3
		z := f.p[0][k]
		axis := f.p[1][k] == z && f.p[2][k] == z && matrix.Abs(s.Position[k]-z) < 5e-6
		for at := 0; at < len(tree); {
			visits++
			if visits > maxContactVisits {
				return nil, errors.New("charts: footprint traversal limit exceeded")
			}
			node := tree[at]
			if !box.overlaps(node) || axis && ((c.axis < 3 && node.hi[k] <= z) || (c.axis >= 3 && node.lo[k] >= z)) {
				at += int(node.size)
				continue
			}
			at++
			if node.size != 1 || node.face == s.Face || planar[s.Chart] && layout.FaceChart[node.face] == s.Chart {
				continue
			}
			candidates++
			if candidates > maxContactCandidates {
				return nil, errors.New("charts: footprint candidate limit exceeded")
			}
			p := exteriorFace(faces[node.face])
			if cacheLiftOverlap([3]contactPoint{corners[0], corners[1], corners[2]}, p, pad) ||
				cacheLiftOverlap([3]contactPoint{corners[3], corners[2], corners[1]}, p, pad) {
				safe[i] = false
				break
			}
		}
	}
	return safe, nil
}

func footprintPlanes(l Layout, faces []contactFace) []bool {
	first := make([]int, len(l.Charts))
	planar := make([]bool, len(first))
	exact := 1 << 16
	for i, id := range l.FaceChart {
		if first[id] == 0 {
			first[id], planar[id] = i+1, true
			continue
		}
		if !planar[id] {
			continue
		}
		f := faces[first[id]-1].p
		k := l.Charts[id].axis % 3
		for _, p := range faces[i].p {
			if p == f[0] || p == f[1] || p == f[2] {
				continue
			}
			if f[0][k] == f[1][k] && f[0][k] == f[2][k] {
				planar[id] = p[k] == f[0][k]
			} else {
				// A small rounded determinant is not a coplanarity proof.
				exact--
				planar[id] = exact >= 0 && solidOrientation(f, p) == 0
			}
			if !planar[id] {
				break
			}
		}
	}
	return planar
}

// Include a margin for rounded corner positions, interpolation, sampler
// subtexel precision and reconstruction of the center's world position.
const footprintRadius = 1.0625

func rejectFootprintEdges(safe []bool, l Layout, faces []contactFace, planar []bool, sites []CenterSite, width int) error {
	work := 1 << 26
	for i, f := range faces {
		id := l.FaceChart[i]
		c := l.Charts[id]
		for k, other := range f.neighbor {
			interior := other != 0 && l.FaceChart[other-1] == id
			if interior && planar[id] {
				continue
			}
			a, b := c.Texel(f.p[k]), c.Texel(f.p[(k+1)%3])
			u, v := project(f.p[k], c.axis), project(f.p[(k+1)%3], c.axis)
			lo := func(j int) int { return int(math.Ceil(float64(min(a[j], b[j])) - .5 - footprintRadius)) }
			hi := func(j int) int { return int(math.Floor(float64(max(a[j], b[j])) - .5 + footprintRadius)) }
			x0, x1 := max(c.X, lo(0)), min(c.X+c.Width-1, hi(0))
			y0, y1 := max(c.Y, lo(1)), min(c.Y+c.Height-1, hi(1))
			work -= (x1 - x0 + 1) * (y1 - y0 + 1)
			if work < 0 {
				return errors.New("charts: footprint edge limit exceeded")
			}
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					// A segment leaving and reentering a concave chart
					// must approach a boundary from its exterior half-plane.
					// Keep the interior side, including the perimeter itself.
					// Use the actual world points. A thin gap can round
					// away in atlas coordinates near the far edge.
					q := project(sites[y*width+x].Position, c.axis)
					dx, dy := float64(q[0])-float64(u[0]), float64(q[1])-float64(u[1])
					side := (float64(v[0])-float64(u[0]))*dy - (float64(v[1])-float64(u[1]))*dx
					if c.axis >= 3 {
						side = -side
					}
					if interior || side < 0 {
						safe[y*width+x] = false
					}
				}
			}
		}
	}
	return nil
}

// Bound the full support on the receiver plane, not just segments between
// adjacent centers. Expand through the 10 micrometre lift so a thin blocker
// that misses the unlifted surface still rejects all affected taps.
func footprintBox(c Chart, f contactFace, center matrix.Vec3) (contactNode, [4]contactPoint, float64) {
	var box contactNode
	var corners [4]contactPoint
	p := exteriorFace(f)
	n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))
	k := c.axis % 3
	if !(math.Abs(n[k]) >= .5*n.Length() && n[k] != 0) || center[k]+matrix.Float(cacheLift(f)[k]) == center[k] {
		return box, corners, 0
	}
	scale := 1.
	for i := range corners {
		q := solidPoint(center)
		for j := range 2 {
			q[(k+1+j)%3] += float64(2*((i>>j)&1)-1) * footprintRadius / float64(c.Scale[j])
		}
		q[k] -= n.Dot(q.Subtract(p[0])) / n[k]
		corners[i] = q
		for _, x := range q {
			scale = max(scale, math.Abs(x))
		}
	}
	// Also include the adaptive origin offset used by firsthit.Transfer.
	extent := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
	pad := max(1e-5, 16*0x1p-23*float64(extent.Length())) + contactTolerance + 8e-7*scale
	for i, q := range corners {
		for j, x := range q {
			if i == 0 || x-pad < float64(box.lo[j]) {
				box.lo[j] = matrix.Float(x - pad)
			}
			if i == 0 || x+pad > float64(box.hi[j]) {
				box.hi[j] = matrix.Float(x + pad)
			}
		}
	}
	return box, corners, pad
}
