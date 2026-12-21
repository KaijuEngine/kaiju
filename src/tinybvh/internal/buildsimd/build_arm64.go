//go:build arm64 && !purego

package buildsimd

import "kaijuengine.com/matrix"

func accumulate(boxes []Fragment, ids [][3]uint32, bins *[3][64]Fragment) {
	histogramNEON(&boxes[0], len(boxes), &ids[0], bins)
}

//go:noescape
func union64(dst, left, right *[8]float64)

//go:noescape
func histogramNEON(boxes *Fragment, n int, ids *[3]uint32, bins *[3][64]Fragment)

func reduce(boxes []Fragment, out *Fragment) {
	reduceNEON(&boxes[0], len(boxes), out)
}
func classify(boxes []Fragment, base, scale *matrix.Vec3, last matrix.Float, dst [][3]uint32) {
	classifyNEON(&boxes[0], len(boxes), base, scale, &dst[0], last)
}
func partition(boxes []Fragment, ids [][3]uint32, axis int, split uint32, scratch []Fragment) int {
	return partitionNEON(&boxes[0], len(boxes), &ids[0][axis], &scratch[0], split)
}

//go:noescape
func reduceNEON(boxes *Fragment, n int, out *Fragment)

//go:noescape
func classifyNEON(boxes *Fragment, n int, base, scale *matrix.Vec3, dst *[3]uint32, last matrix.Float)

//go:noescape
func partitionNEON(boxes *Fragment, n int, id *uint32, scratch *Fragment, split uint32) int

//go:noescape
func union(dst, left, right *[8]float32)
