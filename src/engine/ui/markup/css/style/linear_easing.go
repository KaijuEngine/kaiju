package style

import (
	"math"
	"sort"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

type linearCurve struct{ points []easingPoint }

type easingPoint struct{ at, value float64 }

// Expand double positions, fix up decreasing positions and distribute each
// run of omitted positions once when binding the timing function.
func linearEasing(groups []Values) (Easing, bool) {
	var points []easingPoint
	for _, g := range groups {
		var value float64
		haveValue := false
		var positions [2]float64
		n := 0
		for _, v := range g {
			switch {
			case v.Kind == syntax.Number && !haveValue:
				value, haveValue = v.Num, true
			case v.Kind == syntax.Percentage && n < 2:
				positions[n] = v.Num / 100
				n++
			default:
				return Easing{}, false
			}
		}
		if !haveValue || (len(g) == 3 && g[1].Kind == syntax.Number) {
			return Easing{}, false
		}
		if n == 0 {
			points = append(points, easingPoint{math.NaN(), value})
		}
		for _, x := range positions[:n] {
			points = append(points, easingPoint{x, value})
		}
	}
	if len(points) < 2 {
		return Easing{}, false
	}
	last := len(points) - 1
	if math.IsNaN(points[0].at) {
		points[0].at = 0
	}
	if math.IsNaN(points[last].at) {
		points[last].at = 1
	}
	left := 0
	for right := 1; right <= last; right++ {
		if math.IsNaN(points[right].at) {
			continue
		}
		points[right].at = max(points[right].at, points[left].at)
		for i := left + 1; i < right; i++ {
			points[i].at = lerp(points[left].at, points[right].at, float64(i-left)/float64(right-left))
		}
		left = right
	}
	return Easing{linear: &linearCurve{points}}, true
}

func linearProgress(points []easingPoint, x float64, before bool) float64 {
	i := sort.Search(len(points), func(i int) bool { return points[i].at >= x })
	if i < len(points) && points[i].at == x {
		if !before {
			for i+1 < len(points) && points[i+1].at == x {
				i++
			}
		}
		return points[i].value
	}
	i = max(1, min(i, len(points)-1))
	a, b := points[i-1], points[i]
	if a.at == b.at {
		if x < a.at {
			return a.value
		}
		return b.value
	}
	return lerp(a.value, b.value, (x-a.at)/(b.at-a.at))
}
