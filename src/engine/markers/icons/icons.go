// Package icons defines the world marker silhouettes shared by the atlas
// generator and CPU hit testing.
package icons

import "math"

var glyphs = [...]func(x, y float64) float64{bulb, camera, effects, pin, speaker, note}

const Count = len(glyphs)

// Distance returns the signed distance in a 24×24 cell with its origin
// at the top left. Positive values are inside the silhouette.
func Distance(index int, x, y float64) float64 {
	if index < 0 || index >= Count {
		return math.Inf(-1)
	}
	return glyphs[index](x, y)
}

// Leave three units clear around each silhouette for the atlas spread.
func stroke(x, y, ax, ay, bx, by, radius float64) float64 {
	dx, dy := bx-ax, by-ay
	t := min(1, max(0, ((x-ax)*dx+(y-ay)*dy)/(dx*dx+dy*dy)))
	return radius - math.Hypot(x-ax-t*dx, y-ay-t*dy)
}

func bulb(x, y float64) float64 {
	x = math.Abs(x - 12)
	glass := 4.6 - math.Hypot(x, y-11.2)
	neck := stroke(x, y, -1.3, 15.4, 1.3, 15.4, 1.2)
	base := stroke(x, y, -1.5, 19, 1.5, 19, 1.1)
	tip := 1.2 - math.Hypot(x, y-19.6)
	top := stroke(x, y, 0, 4, 0, 4.5, .9)
	side := stroke(x, y, 6.9, 11.2, 8, 11.2, .9)
	upper := stroke(x, y, 4.9, 6.3, 5.9, 5.3, .9)
	lower := stroke(x, y, 5.9, 15, 6.9, 15.7, .9)
	return max(glass, neck, base, tip, top, side, upper, lower)
}

func camera(x, y float64) float64 {
	// Rounded body with a cutout for the recording light.
	dx, dy := math.Abs(x-9.3)-4.2, math.Abs(y-12)-4
	body := 2 - math.Hypot(max(dx, 0), max(dy, 0)) - min(0, max(dx, dy))
	body = min(body, math.Hypot(x-7, y-9.6)-1.25)
	// Reflect the flared lens hood about the horizontal axis.
	y = math.Abs(y - 12)
	hood := min(x-17.7, 20-x, (x-15.6-y)/math.Sqrt2)
	if hood < 0 {
		hood = max(stroke(x, y, 17.7, 0, 17.7, 2.1, 0),
			stroke(x, y, 17.7, 2.1, 20, 4.4, 0),
			stroke(x, y, 20, 0, 20, 4.4, 0))
	}
	return max(body, hood+.85)
}

func sparkle(x, y, radius float64) float64 {
	x, y = math.Abs(x), math.Abs(y)
	// Four concave arcs with slightly rounded tips to survive minification.
	if max(x, y) > radius {
		return .55 - math.Hypot(max(x, y)-radius, min(x, y))
	}
	return math.Hypot(radius-x, radius-y) - radius + .55
}

func effects(x, y float64) float64 {
	return max(sparkle(x-10.4, y-13.6, 6.7),
		sparkle(x-17.6, y-6.4, 2.75),
		sparkle(x-6.1, y-5.9, 1.8))
}

func pin(x, y float64) float64 {
	x, y = math.Abs(x-12), y-10
	// Circular head with tangents meeting at a rounded tip.
	const radius, tip = 6, 10
	// The tangent has length 8 and a unit direction of (0.6,-0.8).
	along := .6*x - .8*(y-tip)
	head := .6*(tip-y) - .8*x
	if along > 8 {
		head = radius - math.Hypot(x, y)
	} else if along < 0 {
		head = -math.Hypot(x, y-tip)
	}
	return min(head+.8, math.Hypot(x, y)-2.7)
}

func speaker(x, y float64) float64 {
	y = math.Abs(y - 12)
	body := min(x-4.2, 8.5-x, 2.7-y)
	cone := min(x-7, 11.6-x, 7.1-y, (x-4.7-y)/math.Sqrt2)
	wave := func(r float64) float64 {
		return min(1-math.Abs(math.Hypot(x-10, y)-r), (x-10-y)/math.Sqrt2+.5)
	}
	return max(body+.7, cone+.7, wave(5.5), wave(9.8))
}

func note(x, y float64) float64 {
	beam := min(x-9.8, 19.4-x, 1.8-math.Abs(y-5.7-(19.4-x)*.2))
	stem := func(x, y float64) float64 {
		return max(stroke(x, y, 0, -10, 0, 0, 1.15), 3.1-math.Hypot(x+2, y*1.16))
	}
	return max(beam, stem(x-10.9, y-17.8), stem(x-18.4, y-15.9))
}
