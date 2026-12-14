//go:build debug && editor && jungleprofile

package integration_testing

import (
	"math/rand/v2"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Raw triangle counts for one selected draw. Weight each by the draw's
// submitted triangles / Sampled before aggregating across sections or poses.
// ClippedAway includes degenerates. All other buckets require positive area.
// The area buckets are cumulative and can overlap NoCenter.
type jungleCoverageStats struct {
	Sampled, ClippedAway, UnderQuarterPixel, UnderPixel, NoCenter int
}

// ids are the sorted GPU-selected placements. Stratify over the flattened
// instance x triangle stream so a small set of big trees cannot monopolize
// samples. Draw one uniform point per equal stratum, including fractional
// boundaries. A census of small draws needs no random numbers.
func jungleCoverage(pose int, vp matrix.Mat4, width, height int, vertices []rendering.Vertex, indices []uint32, models []matrix.Mat4, ids []uint32) jungleCoverageStats {
	triangles := len(indices) / 3
	total := len(ids) * triangles
	n := min(total, 256+total/256, 16384)
	stats := jungleCoverageStats{Sampled: n}
	random := rand.New(rand.NewPCG(uint64(pose), uint64(total)))
	for i := range n {
		k := i
		if n < total {
			k = int((uint64(i)*uint64(total) + uint64(random.IntN(total))) / uint64(n))
		}
		model := models[ids[k/triangles]]
		var triangle [3]matrix.Vec4
		for j := range triangle {
			p := vertices[indices[3*(k%triangles)+j]].Position
			triangle[j] = matrix.Mat4MultiplyVec4(vp, matrix.Mat4MultiplyVec4(model, p.AsVec4()))
		}
		area, center := jungleFootprint(triangle, width, height)
		if area == 0 {
			stats.ClippedAway++
			continue
		}
		if area < .25 {
			stats.UnderQuarterPixel++
		}
		if area < 1 {
			stats.UnderPixel++
		}
		if !center {
			stats.NoCenter++
		}
	}
	return stats
}

// Vulkan clip distances for -w <= x,y <= w and 0 <= z <= w.
func jungleClipDistance(p matrix.Vec4, plane int) matrix.Float {
	switch plane {
	case 0:
		return p[2]
	case 1:
		return p[3] - p[2]
	case 2, 3:
		return p[3] + p[plane-2]
	default:
		return p[3] - p[plane-4]
	}
}

// Clip in homogeneous space before dividing by w. A triangle clipped
// against six planes has at most nine vertices. Count each input triangle
// once, even when clipping produces multiple output primitives.
func jungleFootprint(triangle [3]matrix.Vec4, width, height int) (matrix.Float, bool) {
	var a, b [9]matrix.Vec4
	copy(a[:], triangle[:])
	poly, scratch := a[:3], b[:0]
	for plane := range 6 {
		outside := 0
		for _, p := range poly {
			if jungleClipDistance(p, plane) < 0 {
				outside++
			}
		}
		if outside == 0 {
			continue
		}
		if outside == len(poly) {
			return 0, false
		}
		prev := poly[len(poly)-1]
		d := jungleClipDistance(prev, plane)
		for _, p := range poly {
			e := jungleClipDistance(p, plane)
			if d < 0 && e > 0 || d > 0 && e < 0 {
				scratch = append(scratch, matrix.Vec4Lerp(prev, p, d/(d-e)))
			}
			if e >= 0 {
				scratch = append(scratch, p)
			}
			prev, d = p, e
		}
		poly, scratch = scratch, poly[:0]
		if len(poly) < 3 {
			return 0, false
		}
	}
	var screen [9]matrix.Vec2
	var twiceArea matrix.Float
	for i, p := range poly {
		if p[3] <= 0 {
			return 0, false
		}
		screen[i] = matrix.Vec2{
			(1 + p[0]/p[3]) * matrix.Float(width) * .5,
			(1 + p[1]/p[3]) * matrix.Float(height) * .5,
		}
		if i >= 2 {
			u := screen[i-1].Subtract(screen[0])
			v := screen[i].Subtract(screen[0])
			twiceArea += u[0]*v[1] - u[1]*v[0]
		}
	}
	return matrix.Abs(twiceArea) * .5, twiceArea != 0 && jungleContainsCenter(screen[:len(poly)])
}

// Each horizontal line intersects the convex polygon in at most one span.
// Include both edges. This is an analytic single-sample opportunity before
// alpha and depth tests. Hardware uses subpixel rounding and edge ownership.
func jungleContainsCenter(poly []matrix.Vec2) bool {
	low, high := poly[0][1], poly[0][1]
	for _, p := range poly[1:] {
		low, high = min(low, p[1]), max(high, p[1])
	}
	for y := matrix.Ceil(low-.5) + .5; y <= high; y++ {
		var x0, x1 matrix.Float
		found := false
		prev := poly[len(poly)-1]
		for _, p := range poly {
			if p[1] != prev[1] && y >= min(p[1], prev[1]) && y <= max(p[1], prev[1]) {
				x := matrix.Lerp(prev[0], p[0], (y-prev[1])/(p[1]-prev[1]))
				if !found {
					x0, x1, found = x, x, true
				}
				x0, x1 = min(x0, x), max(x1, x)
			}
			prev = p
		}
		if found && matrix.Ceil(x0-.5)+.5 <= x1 {
			return true
		}
	}
	return false
}
