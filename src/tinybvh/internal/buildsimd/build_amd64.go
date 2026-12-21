//go:build amd64 && !purego

package buildsimd

import (
	"golang.org/x/sys/cpu"
	"kaijuengine.com/matrix"
)

var hasAVX2 = cpu.X86.HasAVX2

func accumulate(boxes []Fragment, ids [][3]uint32, bins *[3][64]Fragment) {
	if hasAVX2 {
		histogramAVX2(&boxes[0], len(boxes), &ids[0], bins)
	} else {
		histogramSSE2(&boxes[0], len(boxes), &ids[0], bins)
	}
}

//go:noescape
func union64(dst, left, right *[8]float64)

//go:noescape
func histogramAVX2(boxes *Fragment, n int, ids *[3]uint32, bins *[3][64]Fragment)

//go:noescape
func histogramSSE2(boxes *Fragment, n int, ids *[3]uint32, bins *[3][64]Fragment)

func reduce(boxes []Fragment, out *Fragment) {
	if hasAVX2 {
		reduceAVX2(&boxes[0], len(boxes), out)
	} else {
		reduceSSE2(&boxes[0], len(boxes), out)
	}
}
func classify(boxes []Fragment, base, scale *matrix.Vec3, last matrix.Float, dst [][3]uint32) {
	if hasAVX2 {
		classifyAVX2(&boxes[0], len(boxes), base, scale, &dst[0], last)
	} else {
		classifySSE2(&boxes[0], len(boxes), base, scale, &dst[0], last)
	}
}
func partition(boxes []Fragment, ids [][3]uint32, axis int, split uint32, scratch []Fragment) int {
	if hasAVX2 {
		return partitionAVX2(&boxes[0], len(boxes), &ids[0][axis], &scratch[0], split)
	}
	return partitionSSE2(&boxes[0], len(boxes), &ids[0][axis], &scratch[0], split)
}

//go:noescape
func reduceAVX2(boxes *Fragment, n int, out *Fragment)

//go:noescape
func reduceSSE2(boxes *Fragment, n int, out *Fragment)

//go:noescape
func classifyAVX2(boxes *Fragment, n int, base, scale *matrix.Vec3, dst *[3]uint32, last matrix.Float)

//go:noescape
func classifySSE2(boxes *Fragment, n int, base, scale *matrix.Vec3, dst *[3]uint32, last matrix.Float)

//go:noescape
func partitionAVX2(boxes *Fragment, n int, id *uint32, scratch *Fragment, split uint32) int

//go:noescape
func partitionSSE2(boxes *Fragment, n int, id *uint32, scratch *Fragment, split uint32) int

//go:noescape
func union(dst, left, right *[8]float32)
