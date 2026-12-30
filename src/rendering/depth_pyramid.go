package rendering

import "kaijuengine.com/matrix"

// Level zero is the original depth attachment. Both the GPU and the
// reference test pack levels 1..N consecutively, with ceil-halved extents.
type depthInterval struct{ low, high float32 }

func depthPyramidElements(width, height int) int {
	if width <= 0 || height <= 0 {
		return 0
	}
	count := 0
	for {
		width, height = (width+1)/2, (height+1)/2
		count += width * height
		if width == 1 && height == 1 {
			return count
		}
	}
}

// Reference for depth_occlusion.glsl. Clip the enclosing cube conservatively:
// if any corner crosses a clip plane, never reject. Projective extrema on
// an edge occur at its endpoints when both w values are strictly positive.
func depthOccluded(limits []depthInterval, width, height int, center matrix.Vec3, radius matrix.Float, clip matrix.Mat4, reversed bool) bool {
	if !(radius >= 0) || width <= 0 || height <= 0 {
		return false
	}
	lo, hi := matrix.Vec2{1, 1}, matrix.Vec2{-1, -1}
	nearest := matrix.Float(1)
	if reversed {
		nearest = 0
	}
	for i := range 8 {
		point := center.AsVec4WithW(1)
		for axis := range 3 {
			if i&(1<<axis) == 0 {
				point[axis] -= radius
			} else {
				point[axis] += radius
			}
		}
		p := matrix.Mat4MultiplyVec4(clip, point)
		if !(p[3] > 1e-6 && p[2] > 0 && p[2] < p[3]) || matrix.IsInf(p[3], 0) {
			return false
		}
		for axis := range 2 {
			v := p[axis] / p[3]
			if !(matrix.Abs(v) <= 1) {
				return false
			}
			lo[axis], hi[axis] = min(lo[axis], v), max(hi[axis], v)
		}
		if reversed {
			nearest = max(nearest, p[2]/p[3])
		} else {
			nearest = min(nearest, p[2]/p[3])
		}
	}
	// Pad by one pixel, including partial coverage on the right/bottom.
	x0, x1 := depthPixelSpan(lo[0], hi[0], width)
	y0, y1 := depthPixelSpan(lo[1], hi[1], height)
	base := 0
	for {
		width, height = (width+1)/2, (height+1)/2
		x0, x1, y0, y1 = x0/2, x1/2, y0/2, y1/2
		if x1-x0 <= 1 && y1-y0 <= 1 {
			break
		}
		base += width * height
	}
	if base+y1*width+x1 >= len(limits) {
		return false
	}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			d := limits[base+y*width+x]
			behind := float32(nearest) > d.high+0.00005
			if reversed {
				behind = float32(nearest) < d.low-0.00005
			}
			if !(0 <= d.low && d.low <= d.high && d.high <= 1 && behind) {
				return false
			}
		}
	}
	return true
}

func depthPixelSpan(lo, hi matrix.Float, size int) (int, int) {
	return max(0, int((lo*.5+.5)*matrix.Float(size))-1), min(size-1, int((hi*.5+.5)*matrix.Float(size))+1)
}
