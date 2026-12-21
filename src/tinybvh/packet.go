package tinybvh

import (
	"math/bits"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh/internal/simd"
)

// IntersectBundle traces rays in groups of eight, including a partial final
// group. Misses have Prim == NoPrimitive and T == ray.Limit. Returns the
// number of hits, or -1 without writing anything if the output is too short.
func (b *BVH) IntersectBundle(rays []Ray, hits []Hit) int {
	if len(hits) < len(rays) {
		return -1
	}
	return b.bundle(rays, hits, nil)
}

// IsOccludedBundle is the any-hit counterpart of IntersectBundle.
func (b *BVH) IsOccludedBundle(rays []Ray, blocked []bool) int {
	if len(blocked) < len(rays) {
		return -1
	}
	return b.bundle(rays, nil, blocked)
}

func (b *BVH) bundle(rays []Ray, hits []Hit, blocked []bool) int {
	count := 0
	for start := 0; start < len(rays); start += 8 {
		packet := rays[start:min(start+8, len(rays))]
		var out [8]Hit
		var mask uint32
		if b != nil && len(b.nodes) > 0 {
			mask = b.packet(packet, &out, blocked != nil)
		}
		count += bits.OnesCount32(mask)
		for i, r := range packet {
			ok := mask&(1<<i) != 0
			if blocked != nil {
				blocked[start+i] = ok
				continue
			}
			if !ok {
				out[i] = Hit{T: r.Limit, Prim: NoPrimitive, Instance: NoInstance}
			}
			hits[start+i] = out[i]
		}
	}
	return count
}

// Packet traversal uses the common binary hierarchy. Each SIMD lane belongs
// to a ray, independent of the layout chosen for single-ray traversal.
func (b *BVH) packet(rays []Ray, out *[8]Hit, anyHit bool) uint32 {
	var p simd.Rays
	var active, result uint32
	for i, r := range rays {
		if !r.valid() {
			continue
		}
		putLane(&p.Origin, i, r.Origin)
		putLane(&p.Direction, i, r.Direction)
		p.Limit[i] = r.Limit
		active |= 1 << i
	}
	type task struct{ id, mask uint32 }
	var buf [128]task
	buf[0].mask = active
	stack := buf[:1]
	for len(stack) > 0 && active != 0 {
		at := len(stack) - 1
		v := stack[at]
		stack = stack[:at]
		n := &b.nodes[v.id]
		lanes := active & v.mask
		if v.id != 0 || !b.dispatchRoot() {
			var near [8]matrix.Float
			bounds := [2][3]matrix.Float{n.Min, n.Max}
			lanes &= simd.PacketBox(&p, &bounds, &near)
		}
		if lanes == 0 {
			continue
		}
		if n.Count == 0 {
			stack = append(stack, task{n.LeftFirst + 1, lanes}, task{n.LeftFirst, lanes})
			continue
		}
		if b.kind != kindTriangles {
			for m := lanes; m != 0; m &= m - 1 {
				i := bits.TrailingZeros32(m)
				q := query{ray: rays[i], any: anyHit}
				q.ray.Instance = NoInstance
				q.ray.Limit = p.Limit[i]
				if b.leaf(v.id, &q) || q.found {
					result |= 1 << i
					if anyHit {
						active &^= 1 << i
					} else {
						out[i] = q.hit
						p.Limit[i] = q.hit.T
					}
				}
			}
			continue
		}
		for _, id := range b.prim[n.LeftFirst : n.LeftFirst+n.Count] {
			a, c, d := b.triangle(id)
			tri := [3][3]matrix.Float{a, c.Subtract(a), d.Subtract(a)}
			var h simd.Hits
			mask := lanes & simd.PacketTriangle(&p, &tri, &h)
			result |= mask
			if anyHit {
				active &^= mask
				lanes &^= mask
				if lanes == 0 {
					break
				}
				continue
			}
			for ; mask != 0; mask &= mask - 1 {
				i := bits.TrailingZeros32(mask)
				p.Limit[i] = h.T[i]
				out[i] = Hit{h.T[i], h.U[i], h.V[i], id, NoInstance}
			}
		}
	}
	return result
}
