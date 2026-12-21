// Package buildsimd contains the bulk operations on TinyBVH builder fragments.
// Coordinates are finite. The builder may use all bit patterns in ID and Spare.
package buildsimd

import "kaijuengine.com/matrix"

// Fragment has the same packing as a float32 binary tree node in !F64 builds.
type Fragment struct {
	Min   matrix.Vec3
	ID    uint32
	Max   matrix.Vec3
	Spare uint32
}

// Bounds returns the union with metadata cleared, or zero for the empty set.
func Bounds(boxes []Fragment) (out Fragment) {
	if len(boxes) != 0 {
		reduce(boxes, &out)
		out.ID, out.Spare = 0, 0
	}
	return
}

// Classify writes the three bin IDs of each box center. A zero scale collapses
// a degenerate axis to bin zero. Builder bin counts must be exactly representable.
func Classify(boxes []Fragment, base, scale matrix.Vec3, bins int, dst [][3]uint32) {
	if len(boxes) == 0 {
		return
	}
	if bins <= 0 || bins > 1<<24 {
		panic("buildsimd: invalid bin count")
	}
	classify(boxes, &base, &scale, matrix.Float(bins-1), dst[:len(boxes)])
}

// Histogram classifies the fragments and accumulates bounds for each bin
// along each axis. ID is the number of fragments in a bin. Only the first
// count bins of each axis are initialized. Empty bins have inverted bounds.
func Histogram(boxes []Fragment, base, scale matrix.Vec3, count int, ids [][3]uint32, bins *[3][64]Fragment) {
	if count < 1 || count > 64 {
		panic("buildsimd: invalid histogram size")
	}
	high := matrix.Vec3{matrix.FloatMax, matrix.FloatMax, matrix.FloatMax}
	empty := Fragment{Min: high, Max: high.Scale(-1)}
	for axis := range bins {
		for i := 0; i < count; i++ {
			bins[axis][i] = empty
		}
	}
	if len(boxes) == 0 {
		return
	}
	Classify(boxes, base, scale, count, ids)
	accumulate(boxes, ids, bins)
}

func accumulateGo(boxes []Fragment, ids [][3]uint32, bins *[3][64]Fragment) {
	for i, f := range boxes {
		for axis, idx := range ids[i] {
			b := &bins[axis][idx]
			for k := range 3 {
				b.Min[k] = min(b.Min[k], f.Min[k])
				b.Max[k] = max(b.Max[k], f.Max[k])
			}
			b.ID++
		}
	}
}

// Partition places fragments whose bin on axis is <= split at the front in
// input order. Higher bins follow in reverse order. The bin IDs are consumed,
// not rearranged. Scratch must be disjoint from boxes.
func Partition(boxes []Fragment, ids [][3]uint32, axis int, split uint32, scratch []Fragment) int {
	n := len(boxes)
	if n == 0 {
		return 0
	}
	scratch = scratch[:n]
	left := partition(boxes, ids[:n], axis, split, scratch)
	copy(boxes[left:], scratch[left:])
	return left
}

// Union merges two float32 nodes without changing either metadata word in
// dst. The inputs and output may alias. Nodes are packed min.xyz, id, max.xyz,
// count. The caller handles float64 nodes separately.
func Union(dst, left, right *[8]float32) {
	union(dst, left, right)
}

// Union64 is Union for F64 nodes, where the metadata lanes contain uint32
// fields plus four bytes of alignment padding.
func Union64(dst, left, right *[8]float64) {
	union64(dst, left, right)
}

func union64Go(dst, left, right *[8]float64) {
	for k := range 3 {
		dst[k] = min(left[k], right[k])
		dst[k+4] = max(left[k+4], right[k+4])
	}
}

func reduceGo(boxes []Fragment, out *Fragment) {
	*out = boxes[0]
	for i := 1; i < len(boxes); i++ {
		for k := range 3 {
			out.Min[k] = min(out.Min[k], boxes[i].Min[k])
			out.Max[k] = max(out.Max[k], boxes[i].Max[k])
		}
	}
}

func classifyGo(boxes []Fragment, base, scale *matrix.Vec3, last matrix.Float, dst [][3]uint32) {
	for i, b := range boxes {
		for k := range 3 {
			// Explicit rounding matches the non-fused SIMD paths, including
			// centers on bin boundaries. Halve before adding to avoid overflow.
			c := matrix.Float(b.Min[k]*0.5) + matrix.Float(b.Max[k]*0.5)
			v := (c - base[k]) * scale[k]
			if !(v > 0) {
				v = 0
			}
			dst[i][k] = uint32(min(v, last))
		}
	}
}

func partitionGo(boxes []Fragment, ids [][3]uint32, axis int, split uint32, scratch []Fragment) int {
	left, right := 0, len(boxes)
	for i, b := range boxes {
		if ids[i][axis] <= split {
			boxes[left] = b
			left++
		} else {
			right--
			scratch[right] = b
		}
	}
	return left
}

func unionGo(dst, left, right *[8]float32) {
	for k := range 3 {
		dst[k] = min(left[k], right[k])
		dst[k+4] = max(left[k+4], right[k+4])
	}
}
