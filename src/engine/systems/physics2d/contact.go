package physics2d

import "kaijuengine.com/matrix"

const skin scalar = 1e-5

type hit struct {
	normal, point vec
	depth         scalar
}

func project(points []vec, n vec) (lo, hi scalar) {
	lo = dot(points[0], n)
	hi = lo
	for _, v := range points[1:] {
		p := dot(v, n)
		lo = min(lo, p)
		hi = max(hi, p)
	}
	return
}

// convexContact uses the separating axes of both shapes. Geometry is already
// in world orientation; only the relative translation changes per substep.
func convexContact(a, b *shape, offset vec) (hit, bool) {
	var best hit
	for _, axes := range [][]vec{a.normals, b.normals} {
		for _, n := range axes {
			a0, a1 := project(a.points, n)
			b0, b1 := project(b.points, n)
			delta := dot(offset, n)
			forward, backward := b1+delta-a0, a1-b0-delta
			if forward < -skin || backward < -skin {
				return hit{}, false
			}
			depth := forward
			if backward < forward {
				depth = backward
				n = n.Scale(-1)
			}
			if best.normal == (vec{}) || depth < best.depth {
				best.normal, best.depth = n, depth
			}
		}
	}
	if best.normal == (vec{}) {
		return hit{}, false
	}
	// Midpoint of the common tangential interval on the obstacle face.
	n := best.normal
	tangent := perp(n)
	a0, a1 := project(a.points, tangent)
	b0, b1 := project(b.points, tangent)
	dx := dot(offset, tangent)
	_, face := project(b.points, n)
	best.point = n.Scale(face + dot(n, offset)).Add(tangent.Scale((max(a0, b0+dx) + min(a1, b1+dx)) * .5))
	return best, true
}

// boundaryContact clips each candidate edge against the moving polygon.
// Composite contours wind around empty holes, so a right-facing edge
// normal always points out of the solid and into traversable space.
func boundaryContact(a, b *Body) (hit, bool) {
	var best hit
	moving := &a.shapes[0]
	current := a.Position.Subtract(b.Position)
	previous := a.previous.Subtract(b.previous)
	center := moving.bounds.lo.Add(moving.bounds.hi).Scale(.5)
	crossed := false
	for i := range b.shapes {
		ring := &b.shapes[i]
		if !moving.bounds.at(current).overlaps(ring.bounds) {
			continue
		}
		for j, n := range ring.normals {
			start := ring.points[j]
			end := ring.points[(j+1)%len(ring.points)]
			if !ring.closed && dot(previous.Add(center).Subtract(start), n) < 0 {
				n = n.Scale(-1)
			}
			if b.OneWay && n[1] < .5 {
				continue
			}
			plane := dot(start, n)
			foot, top := project(moving.points, n)
			depth := plane - dot(current, n) - foot
			if depth < -skin || top+dot(current, n) < plane-skin {
				continue
			}
			approach := dot(previous, n)+foot >= plane-skin
			if b.OneWay && (!approach || dot(a.Velocity.Subtract(b.Velocity), n) > skin) {
				continue
			}
			// Clip the segment to the convex footprint to distinguish a real
			// contact from a crossing of the infinite line beyond an endpoint.
			u, v := scalar(0), scalar(1)
			delta := end.Subtract(start)
			for k, axis := range moving.normals {
				side := dot(start.Subtract(current).Subtract(moving.points[k]), axis)
				slope := dot(delta, axis)
				if slope == 0 {
					if side > skin {
						u = 2
						break
					}
				} else if slope > 0 {
					v = min(v, (skin-side)/slope)
				} else {
					u = max(u, (skin-side)/slope)
				}
				if u > v {
					break
				}
			}
			if u > v {
				continue
			}
			// At an inside corner a resting contact with one edge must not
			// hide a crossing of the other. Resolve crossed edges first,
			// then pick the closest remaining contact on the next pass.
			crossing := approach && depth > skin
			if best.normal == (vec{}) || crossing && !crossed || crossing == crossed && depth < best.depth {
				best = hit{normal: n, depth: depth, point: start.Add(delta.Scale((u + v) / 2)).Add(b.Position)}
				crossed = crossing
			}
		}
	}
	if best.normal != (vec{}) {
		return best, true
	}
	if b.OneWay || !b.contains(current.Add(center)) {
		return hit{}, false
	}
	// A newly spawned body or a tile edit can start entirely in solid space.
	// Recover along the closest edge, respecting the winding of holes.
	var nearest scalar
	for i := range b.shapes {
		ring := &b.shapes[i]
		if !ring.closed {
			continue
		}
		for j, n := range ring.normals {
			start := ring.points[j]
			delta := ring.points[(j+1)%len(ring.points)].Subtract(start)
			u := max(0, min(1, dot(center.Add(current).Subtract(start), delta)/dot(delta, delta)))
			point := start.Add(delta.Scale(u))
			dist := point.Distance(current.Add(center))
			foot, _ := project(moving.points, n)
			depth := dot(point.Subtract(current), n) - foot
			if depth >= 0 && (best.normal == (vec{}) || dist < nearest) {
				nearest = dist
				best = hit{normal: n, depth: depth, point: point.Add(b.Position)}
			}
		}
	}
	return best, best.normal != (vec{})
}

func collide(a, b *Body) (hit, bool) {
	if len(a.shapes) == 0 || len(b.shapes) == 0 {
		return hit{}, false
	}
	if b.boundary || b.OneWay {
		return boundaryContact(a, b)
	}
	var best hit
	for i := range a.shapes {
		for j := range b.shapes {
			left, right := &a.shapes[i], &b.shapes[j]
			if !left.bounds.at(a.Position).overlaps(right.bounds.at(b.Position)) {
				continue
			}
			h, ok := convexContact(left, right, b.Position.Subtract(a.Position))
			if ok && (best.normal == (vec{}) || h.depth > best.depth) {
				best = h
				best.point.AddAssign(a.Position)
			}
		}
	}
	return best, best.normal != (vec{})
}

func (b *Body) inverseMass() scalar {
	if b.Kind == "dynamic" {
		return 1 / b.Mass
	}
	return 0
}

func resolve(a, b *Body, h hit) bool {
	ma, mb := a.inverseMass(), b.inverseMass()
	if ma+mb == 0 {
		return false
	}
	n := h.normal
	if h.depth > 0 {
		push := n.Scale(h.depth / (ma + mb))
		a.Position.AddAssign(push.Scale(ma))
		b.Position.SubtractAssign(push.Scale(mb))
	}
	velocity := a.Velocity.Subtract(b.Velocity)
	vn := dot(velocity, n)
	if vn >= 0 {
		return h.depth > skin
	}
	impulse := -vn * (1 + max(a.Restitution, b.Restitution)) / (ma + mb)
	tangent := perp(n)
	limit := matrix.Sqrt(a.Friction*b.Friction) * impulse
	slide := max(-limit, min(limit, -dot(velocity, tangent)/(ma+mb)))
	force := n.Scale(impulse).Add(tangent.Scale(slide))
	a.Velocity.AddAssign(force.Scale(ma))
	b.Velocity.SubtractAssign(force.Scale(mb))
	return true
}
