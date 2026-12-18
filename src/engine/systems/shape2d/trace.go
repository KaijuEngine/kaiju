package shape2d

import (
	"errors"
	"image"
	"slices"

	"kaijuengine.com/matrix"
)

// Trace describes a single editable outer contour. Report omitted islands
// and holes so an artist can decide whether to draw additional shapes.
type Trace struct {
	Shape   Shape `json:"shape"`
	Islands int   `json:"islands"`
	Holes   int   `json:"holes"`
}

// Simplify reduces a chain or ring with Ramer-Douglas-Peucker distances.
// A ring is split at the point farthest from the start to retain its shape.
// Validate edited paths before applying them, as a large tolerance can make
// distant portions of a concave shape cross.
func Simplify(points []matrix.Vec2, closed bool, tolerance matrix.Float) []matrix.Vec2 {
	n := len(points)
	if n < 3 || !finite(tolerance) || tolerance < 0 {
		return slices.Clone(points)
	}
	end := n - 1
	if closed {
		end = n
	}
	keep := make([]bool, n)
	keep[0], keep[end%n] = true, true
	stack := [][2]int{{0, end}}
	for len(stack) > 0 {
		interval := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		lo, hi := interval[0], interval[1]
		best, split := tolerance, -1
		if closed && lo == 0 && hi == n {
			best = 0
		}
		for j := lo + 1; j < hi; j++ {
			p := points[j]
			if distance := p.Distance(nearest(p, points[lo], points[hi%n])); distance > best {
				best, split = distance, j
			}
		}
		if split >= 0 {
			keep[split] = true
			stack = append(stack, [2]int{lo, split}, [2]int{split, hi})
		}
	}
	out := make([]matrix.Vec2, 0, min(n, MaxPoints))
	for i, p := range points {
		if keep[i] {
			out = append(out, p)
		}
	}
	if closed && len(out) < 3 {
		return slices.Clone(points)
	}
	return out
}

// TraceAlpha walks exposed pixel edges. Pixel coordinates start at the
// bottom left of the image and grow upward. Diagonal-only touches remain
// separate. At equal area the first island in image scan order wins.
func TraceAlpha(img image.Image, threshold uint8, tolerance matrix.Float) (Trace, error) {
	var result Trace
	if img == nil || threshold == 0 || tolerance < 0 || !finite(tolerance) {
		return result, errors.New("expected alpha threshold 1–255 and nonnegative pixel tolerance")
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 1 || h < 1 || w > (1<<24)/h {
		return result, errors.New("trace requires between one and 16777216 pixels")
	}
	// Each lattice vertex stores outgoing directions as E, S, W, N bits.
	stride := w + 1
	edges := make([]byte, stride*(h+1))
	row := make([]bool, w)
	for y := 0; y <= h; y++ {
		left := false
		for x := 0; x <= w; x++ {
			lit := false
			if x < w && y < h {
				_, _, _, a := img.At(x+b.Min.X, y+b.Min.Y).RGBA()
				lit = uint8(a>>8) >= threshold
			}
			k := y*stride + x
			if x < w {
				if row[x] != lit {
					if lit {
						edges[k] |= 1
					} else {
						edges[k+1] |= 4
					}
				}
				row[x] = lit
			}
			if left != lit {
				if left {
					edges[k] |= 2
				} else {
					edges[k+stride] |= 8
				}
			}
			left = lit
		}
	}
	step := [4]int{1, stride, -1, -stride}
	var points, largest []matrix.Vec2
	var best matrix.Float
	for start := range edges {
		for edges[start] != 0 {
			dir := 0
			for edges[start]&(1<<dir) == 0 {
				dir++
			}
			k := start
			points = points[:0]
			for {
				edges[k] &^= 1 << dir
				k += step[dir]
				// Prefer a clockwise corner when two filled pixels meet.
				next := -1
				for _, turn := range []int{1, 0, 3} {
					candidate := (dir + turn) % 4
					if edges[k]&(1<<candidate) != 0 {
						next = candidate
						break
					}
				}
				if next != dir || k == start {
					points = append(points, matrix.NewVec2(k%stride, h-k/stride))
				}
				if k == start {
					break
				}
				if next < 0 {
					return result, errors.New("incomplete alpha contour")
				}
				dir = next
			}
			a := -area(points)
			if a < 0 {
				result.Holes++
				continue
			}
			result.Islands++
			if a > best {
				best = a
				largest = append(largest[:0], points...)
			}
		}
	}
	if len(largest) == 0 {
		return result, errors.New("no sprite pixels reached the alpha threshold")
	}
	slices.Reverse(largest)
	result.Shape = Shape{Kind: "polygon", Points: Simplify(largest, true, tolerance)}
	return result, result.Shape.Validate()
}
