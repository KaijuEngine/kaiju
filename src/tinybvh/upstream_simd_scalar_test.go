// Scalar comparison path for the TinyBVH SIMD reference tests.
// Keep this independent of the runtime SIMD dispatch, even on amd64 and arm64.
package tinybvh

import "kaijuengine.com/matrix"

// Use simple repeated scans for the eight candidate bins on each axis. This
// deliberately avoids the production histogram, reductions and partition
// kernels. Both builds use the same scalar clipping and SAH cost functions.
func simdRefBuild(scene simdRefScene, spatial bool) *BVH {
	opts, _ := (Options{Workers: 1}).normalize()
	tree := &BVH{verts: scene.verts, indices: scene.indices, opts: opts, spatial: spatial}
	n := tree.PrimitiveCount()
	capacity := n
	if spatial {
		capacity += n / 2
	}
	b := builder{
		opts: opts, verts: scene.verts, indices: scene.indices,
		fragments: make([]fragment, capacity), scratch: make([]fragment, capacity),
		nodes: make([]buildNode, 2*capacity-1),
	}
	for i := range n {
		box := tree.primitiveBounds(uint32(i))
		b.fragments[i] = fragment{Min: box.Min, Max: box.Max, ID: uint32(i)}
	}
	var subdivide func(buildRange)
	subdivide = func(r buildRange) {
		fs := b.fragments[r.first : r.first+r.count]
		box := fragBox(fs[0])
		for _, f := range fs[1:] {
			box = mergeBoxes(box, fragBox(f))
		}
		if r.node == 0 {
			b.rootArea = halfArea(box)
		}
		node := &b.nodes[r.node]
		*node = buildNode{Bounds: box, left: uint32(r.first), count: uint32(r.count)}
		if r.count <= 1 {
			return
		}

		// Count and bound each side directly, without a prefix sum.
		best := splitPlane{axis: -1, cost: matrix.FloatMax}
		bin := func(f fragment, axis int) int {
			scale := matrix.Float(opts.Bins) / (box.Max[axis] - box.Min[axis])
			c := (f.Min[axis] + f.Max[axis]) * .5
			return int((c - box.Min[axis]) * scale)
		}
		for a := range 3 {
			if box.Min[a] == box.Max[a] {
				continue
			}
			for k := 0; k < opts.Bins-1; k++ {
				var left, right binBox
				for _, f := range fs {
					if bin(f, a) <= k {
						left.add(fragBox(f), 1)
					} else {
						right.add(fragBox(f), 1)
					}
				}
				if left.count > 0 && right.count > 0 {
					best.consider(left.Bounds, right.Bounds, left.count, right.count, a, k)
				}
			}
		}
		if r.capacity > r.count && best.overlap > b.rootArea*1e-5 {
			best = b.spatialSplit(r, box, best)
		}
		if r.count <= opts.LeafSize && (best.axis < 0 || best.cost >= halfArea(box)*matrix.Float(r.count-1)) {
			return
		}

		var l, h buildRange
		if best.spatial {
			l, h = b.partitionSpatial(r, best)
		} else {
			// Match the builder's stable left and reverse right order.
			i, j := 0, r.capacity
			for k, f := range fs {
				left := k < r.count/2
				if best.axis >= 0 {
					left = bin(f, best.axis) <= best.bin
				}
				if left {
					b.scratch[i] = f
					i++
				} else {
					j--
					b.scratch[j] = f
				}
			}
			l, h = r.children(i, r.count-i)
			copy(b.fragments[l.first:], b.scratch[:i])
			copy(b.fragments[h.first:], b.scratch[j:r.capacity])
		}
		node.left, node.right, node.count = uint32(l.node), uint32(h.node), 0
		subdivide(l)
		subdivide(h)
	}
	subdivide(buildRange{count: n, capacity: capacity})
	b.emit(tree, 0)
	return tree
}

// Walk both children with the scalar slab and triangle tests. Avoid all
// SIMD calls, including the paired child test in binary traversal.
func simdRefTrace(tree *BVH, ray Ray) Hit {
	closest := Hit{T: ray.Limit, Prim: NoPrimitive, Instance: NoInstance}
	var storage [128]uint32
	stack := storage[:1]
	for len(stack) > 0 {
		n := tree.nodes[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		if _, ok := entry(n.Bounds(), ray); !ok {
			continue
		}
		if n.Count == 0 {
			stack = append(stack, n.LeftFirst, n.LeftFirst+1)
			continue
		}
		for _, id := range tree.prim[n.LeftFirst : n.LeftFirst+n.Count] {
			a, b, c := tree.triangle(id)
			if d, u, v, hit := triangleHit(ray, a, b, c); hit {
				closest = Hit{T: d, U: u, V: v, Prim: id, Instance: NoInstance}
				ray.Limit = d
			}
		}
	}
	return closest
}

// Inverse 90-degree rotations about the center of each scene. Testing all
// four placements avoids sharing the TLAS transform code with the oracle.
func simdRefTraceInstances(tree *BVH, ray Ray) Hit {
	closest := Hit{T: ray.Limit, Prim: NoPrimitive, Instance: NoInstance}
	for i := range 4 {
		local := ray
		local.Origin[2] -= matrix.Float(i * 20)
		local.Limit = closest.T
		if i > 0 {
			u, v := i%3, (i+1)%3
			local.Origin[u], local.Origin[v] = local.Origin[v], 10-local.Origin[u]
			local.Direction[u], local.Direction[v] = local.Direction[v], -local.Direction[u]
		}
		if hit := simdRefTrace(tree, local); hit.Prim != NoPrimitive {
			closest = hit
			closest.Instance = uint32(i)
		}
	}
	return closest
}
