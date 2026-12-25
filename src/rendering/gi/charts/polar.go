// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

const polarTag = 0x504f4c31

// At a protruding corner the one-sided horizon depends on bearing even
// as the radius tends to zero. Store the approach from each direction
// on the original clipped receiver. Never interpolate across an owner.
func (a *PieceAtlas) PreparePolarFans(parts []Placement, l Layout, limit int) error {
	if a == nil || !a.projected || !a.ring || a.fans != nil {
		return badPrepared
	}
	a.polar = true
	if err := a.PreparePrivateFans(parts, l, limit); err != nil {
		return err
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		return err
	}
	return a.addPolar(geo, limit)
}

type polarEdge struct{ foot, axis matrix.Vec3 }

func polarEdges(geo []contactFace) (edges []polarEdge) {
	for i, f := range geo {
		for j, to := range f.neighbor {
			if int(to) <= i+1 {
				continue
			}
			p, q := f.p[j], f.p[(j+1)%3]
			v := q.Subtract(p)
			if v.LengthSquared() < .25*.25 {
				continue
			}
			for _, b := range geo[to-1].p {
				if b == p || b == q || solidOrientation(f.p, b) == 0 {
					continue
				}
				n := v.Normal()
				edges = append(edges, polarEdge{p, n}, polarEdge{q, n.Scale(-1)})
				break
			}
		}
	}
	return
}

func (a *PieceAtlas) addPolar(geo []contactFace, limit int) error {
	edges := polarEdges(geo)
	used := make([]bool, a.Width*a.Height)
	for _, tap := range a.Taps {
		used[tap] = true
	}
	for _, r := range a.Rects {
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				used[y*a.Width+x] = true
			}
		}
	}
	next, work := 0, 0
	for key, r := range a.Rects {
		if r.W < 2 || r.H < 2 {
			continue
		}
		face := a.Regions.Faces[key]
		f := geo[face]
		axis := a.Axes[face]
		normal := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
		var poly cachePoly
		var frame cacheFrame
		var start int
		var seen map[incident.SurfaceQuery]uint32
		work += len(edges)
		if work > 1<<24 {
			return errors.New("charts: polar edge search limit")
		}
		for _, edge := range edges {
			if normal.Dot(edge.axis) <= 0 || normal.Cross(edge.axis).LengthSquared() > 1e-12 {
				continue
			}
			delta := edge.foot.Subtract(axis.Origin)
			if matrix.Abs(delta.Dot(normal)) > 1e-6 {
				continue
			}
			o := cacheUV{float64(delta.Dot(axis.U)), float64(delta.Dot(axis.V))}
			if o[0] < float64(r.U)-.5 || o[0] > float64(r.U+r.W-1)+.5 || o[1] < float64(r.V)-.5 || o[1] > float64(r.V+r.H-1)+.5 {
				continue
			}
			if poly.n == 0 {
				var err error
				frame, err = makeCacheFrame(axis, f)
				if err != nil {
					return err
				}
				poly = frame.triangle
				if a.owner(face, a.Regions.Anchors[key], &poly) != uint32(key) || poly.n < 3 {
					return errors.New("charts: polar receiver lost")
				}
			}
			closest, _, ok := closestSupport(&poly, o)
			if d := closest.Subtract(o); !ok || matrix.Vec2Dot(d, d) > .001*.001 {
				continue
			}
			// Require a pole inside a continuous planar surface. At
			// a boundary the receiver does not surround the edge.
			interior := true
			for i, p := range f.p {
				line := f.p[(i+1)%3].Subtract(p).Normal()
				if matrix.Abs(normal.Dot(line.Cross(edge.foot.Subtract(p)))) > 1e-6 {
					continue
				}
				to := f.neighbor[i]
				if to == 0 || !equalPlanarGrid(axis, a.Axes[to-1]) {
					interior = false
					break
				}
			}
			if !interior {
				continue
			}
			if start == 0 {
				if a.fans[key] == 0 {
					a.fans = append(a.fans, polarTag, 0)
					a.fans[key] = uint32(len(a.fans))
					a.fans = append(a.fans, make([]uint32, 1+(r.W-1)*(r.H-1))...)
				}
				dir := int(a.fans[key])
				start = len(a.fans)
				a.fans[dir-1] = uint32(start - dir)
				a.fans = append(a.fans, 0)
				seen = make(map[incident.SurfaceQuery]uint32)
			}
			if a.fans[start] >= 32 || len(a.fans)+66 > 250000 {
				return errors.New("charts: polar record capacity")
			}
			a.fans[start]++
			a.fans = append(a.fans, math.Float32bits(float32(o[0])), math.Float32bits(float32(o[1])))
			for j := range 32 {
				// A bearing is used by exactly its two adjacent sectors.
				// Reject directions with no area on this convex support.
				local := poly
				for i := range local.n {
					local.points[i] = local.points[i].Subtract(o)
				}
				s0, c0 := math.Sincos(float64(j-1) * (2 * math.Pi / 32))
				s1, c1 := math.Sincos(float64(j+1) * (2 * math.Pi / 32))
				local = local.clip(cacheLine{float32(-s0), float32(c0), 0}, false)
				local = local.clip(cacheLine{float32(-s1), float32(c1), 0}, true)
				if !conformArea(&local) {
					a.fans = append(a.fans, cacheUnknown, cacheUnknown)
					continue
				}
				s, c := math.Sincos(float64(j) * (2 * math.Pi / 32))
				for _, rad := range [...]float64{.008, .50} {
					q, ok := a.projectQuery(key, f, &frame, &poly, o.Add(cacheUV{rad * c, rad * s}))
					address := uint32(cacheUnknown)
					if ok {
						var known bool
						address, known = seen[q]
						if !known {
							for next < len(used) && used[next] {
								next++
							}
							if next == len(used) || len(a.Taps) >= limit {
								return errors.New("charts: polar site capacity")
							}
							a.Taps = append(a.Taps, uint32(next))
							a.Queries = append(a.Queries, q)
							// Band addresses precede all extra fan sites, including
							// angular ones. Count each new query exactly once.
							a.nFan++
							address = uint32(next%a.Width) | uint32(next/a.Width)<<16
							seen[q] = address
							next++
						}
					}
					a.fans = append(a.fans, address)
				}
			}
		}
	}
	return nil
}
