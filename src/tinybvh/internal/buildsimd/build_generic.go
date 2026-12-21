//go:build purego || (!amd64 && !arm64)

package buildsimd

import "kaijuengine.com/matrix"

func accumulate(boxes []Fragment, ids [][3]uint32, bins *[3][64]Fragment) {
	accumulateGo(boxes, ids, bins)
}
func union64(dst, left, right *[8]float64) { union64Go(dst, left, right) }

func reduce(boxes []Fragment, out *Fragment) { reduceGo(boxes, out) }
func classify(boxes []Fragment, base, scale *matrix.Vec3, last matrix.Float, dst [][3]uint32) {
	classifyGo(boxes, base, scale, last, dst)
}
func partition(boxes []Fragment, ids [][3]uint32, axis int, split uint32, scratch []Fragment) int {
	return partitionGo(boxes, ids, axis, split, scratch)
}
func union(dst, left, right *[8]float32) { unionGo(dst, left, right) }
