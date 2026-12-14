//go:build ignore

// go generate ./vfx bakes the built-in masks. Work in linear coverage, with
// x and y spanning [-1,1] per frame and y pointing up. No project imports or
// runtime noise evaluation are needed in the game.
package main

import (
	"image"
	"image/png"
	"os"

	"kaijuengine.com/matrix"
)

type scalar = matrix.Float

func main() {
	bake("soft_glow", 128, 1, glow)
	bake("spark", 128, 1, spark)
	bake("orb", 256, 1, orb)
	bake("smoke_dense", 256, 1, smoke)
	bake("flame_turbulent", 128, 4, flame)
	bake("noise_curl", 256, 1, curl)
	bake("noise_voronoi", 256, 1, voronoi)
	bake("energy_arc", 256, 1, arc)
	bake("shockwave", 256, 1, wave)
	bake("rune_circle", 512, 1, runeCircle)
}

func bake(name string, size, grid int, fn func(x, y, time scalar) scalar) {
	side := size * grid
	img := image.NewGray(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			frame := x/size + (y/size)*grid
			t := scalar(frame) / scalar(grid*grid)
			var sum scalar
			for _, dy := range []scalar{.25, .75} {
				for _, dx := range []scalar{.25, .75} {
					u := (scalar(x%size)+dx)*2/scalar(size) - 1
					v := 1 - (scalar(y%size)+dy)*2/scalar(size)
					sum += min(1, max(0, fn(u, v, t)))
				}
			}
			img.Pix[y*side+x] = byte(sum*(255./4) + .5)
		}
	}
	f, err := os.Create("textures/" + name + ".png")
	if err != nil {
		panic(err)
	}
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
	if err := f.Close(); err != nil {
		panic(err)
	}
}

func square(x scalar) scalar    { return x * x }
func radius(x, y scalar) scalar { return matrix.Sqrt(x*x + y*y) }
func fade(x scalar) scalar {
	x = min(1, max(0, x))
	return x * x * (3 - 2*x)
}
func bell(x scalar) scalar        { return 1 / (1 + square(x)) }
func line(x, width scalar) scalar { return fade(1.5 - matrix.Abs(x)/width) }

func hash(x, y int) scalar {
	n := uint32(x)*0x9e3779b9 + uint32(y)*0x83d2e5a7 + 89
	n = (n ^ n>>16) * 0x7feb352d
	n = (n ^ n>>15) * 0x846ca68b
	return scalar(n^n>>16) / 4294967296
}

func noise(x, y scalar) scalar {
	i, j := matrix.Floor(x), matrix.Floor(y)
	u, v := fade(x-i), fade(y-j)
	a, b := int(i), int(j)
	return matrix.Lerp(matrix.Lerp(hash(a, b), hash(a+1, b), u), matrix.Lerp(hash(a, b+1), hash(a+1, b+1), u), v)
}

func turbulence(x, y scalar) scalar {
	var total scalar
	weight := scalar(.55)
	for range 5 {
		total += weight * (noise(x, y) - .5)
		x, y = 1.6*x-1.25*y+12, 1.25*x+1.6*y
		weight *= .52
	}
	return total
}

func glow(x, y, _ scalar) scalar {
	r := x*x + y*y
	return fade(1-r) * (.81/(1+94*r) + .19/(1+9*r))
}

func spark(x, y, _ scalar) scalar {
	r := radius(x, y)
	// Narrow the arms towards the tips, keeping the cropped highlights
	// recognizable when the sprite covers only a dozen screen pixels.
	arm := func(x, y scalar) scalar {
		width := .019 + .09*square(1-matrix.Abs(y))
		return fade(1.32*(1-matrix.Abs(y))) * square(bell(x/width))
	}
	return .22*glow(x, y, 0) + arm(x, y) + .88*arm(y, 1.15*x) + .25*bell(8*r)*fade(1-r)
}

func orb(x, y, _ scalar) scalar {
	r := radius(x, y)
	rim := bell((r-.69)*48) + .32*bell((r-.69)*8)
	inside := fade((.68-r)*10) * (.15 + .4*r*r - .3*y)
	shine := bell(radius(x+.29, y-.37)*12) + .64*bell(radius(x+.13, y-.47)*35)
	return fade((1-r)*4) * (rim + inside + shine)
}

func smoke(x, y, _ scalar) scalar {
	n := turbulence(2.4*x, 2.4*y)
	d := turbulence(4*x+1.7*n, 4*y-1.3*n)
	r := radius(x, y)
	return fade((1-r)*5) * fade((.84-r+d*.6+n*.7)*2) * (.71 + n + d*.59)
}

func flame(x, y, t scalar) scalar {
	h := .5 + .5*y
	// Advect turbulent folds towards the tip. The hot inner cone stays
	// anchored while the outer wisps split and reunite.
	bend := turbulence(1.2*x+7, 2*h-2.5*t)
	u := x + bend*(.14+.82*h)
	n := turbulence(4.9*u, 3.1*h-4.1*t)
	d := matrix.Abs(u)*(.8+h*h) + .84*h + .64*n
	tongue := fade((.92-d)*6) * (.39 + .39*bell((d-.72)*14))
	core := fade((.69 - d) * 3.8)
	return fade((1-x*x-y*y)*3.5) * fade(7*h) * (tongue + core)
}

func curl(x, y, _ scalar) scalar {
	// Warp two ways along the perpendicular gradient of a scalar field.
	u := turbulence(2*x, 2*y+.09) - turbulence(2*x, 2*y-.09)
	v := turbulence(2*x-.09, 2*y) - turbulence(2*x+.09, 2*y)
	return .5 + 1.52*turbulence(3*x+u, 3*y+v)
}

func voronoi(x, y, _ scalar) scalar {
	x, y = x*4, y*4
	a, b := int(matrix.Floor(x)), int(matrix.Floor(y))
	nearest, next := scalar(10), scalar(10)
	for i := a - 1; i <= a+1; i++ {
		for j := b - 1; j <= b+1; j++ {
			d := radius(x-scalar(i)-.2-.6*hash(i, j), y-scalar(j)-.2-.6*hash(53+j, i))
			nearest, next = min(nearest, d), min(next, max(nearest, d))
		}
	}
	return .22*nearest + .81*bell(13*(next-nearest))
}

func arc(x, y, _ scalar) scalar {
	// Join neighboring samples with segments. A horizontal distance alone
	// would leave holes wherever a near-horizontal fork crosses scanlines.
	spine := func(t scalar) scalar { return .91 * turbulence(5*t, 4) }
	d := boltDistance(x, y, spine)
	a := bell(120*d) + .35*bell(24*d)
	for _, start := range []scalar{.61, .35, .18, -.14, -.27} {
		h := start - y
		if h < 0 || h > .65 {
			continue
		}
		base, slope := spine(start), matrix.Sin(start*12)
		branch := func(t scalar) scalar { return base + (start-t)*(slope+turbulence(7*t, start)*1.2) }
		a += .69 * bell(170*boltDistance(x, y, branch)) * fade(1-h/.65)
	}
	return a * fade(6*(1-matrix.Abs(y))) * fade(4*(1-matrix.Abs(x)))
}

func boltDistance(x, y scalar, path func(scalar) scalar) scalar {
	const step = 1. / 64
	y0 := (matrix.Floor(y/step) - 5) * step
	x0 := path(y0)
	best := scalar(1)
	for range 11 {
		x1 := path(y0 + step)
		dx := x1 - x0
		k := min(1, max(0, ((x-x0)*dx+(y-y0)*step)/(dx*dx+step*step)))
		best = min(best, square(x-x0-k*dx)+square(y-y0-k*step))
		x0, y0 = x1, y0+step
	}
	return matrix.Sqrt(best)
}

func wave(x, y, _ scalar) scalar {
	d := radius(x, y) - .74 - .1*turbulence(x*10, y*10)
	return fade((1-x*x-y*y)*3) * (.91*bell(d*65) + .41*bell(d*13) + .23*bell((d+.09)*31))
}

func runeCircle(x, y, _ scalar) scalar {
	r := radius(x, y)
	a := matrix.Atan2(y, x)
	const tau = 6.283185307179586
	sector := func(n scalar) (scalar, scalar) {
		b := a - matrix.Round(a*n/tau)*tau/n
		return r * matrix.Cos(b), r * matrix.Sin(b)
	}
	u, v := sector(8)
	diamond := matrix.Abs(u-.76) + matrix.Abs(v)*1.35
	rune := line(diamond-.18, .006) + line(diamond-.10, .004)
	rune += line(v, .005) * fade((u-.66)*17) * fade((.97-u)*22)
	star := line(u*.70710678+matrix.Abs(v)*.70710678-.45, .006)
	rune += star * fade((.64-r)*15)
	_, v = sector(96)
	ticks := line(v, .005) * line(r-.708, .023)
	rings := line(r-.67, .006) + line(r-.744, .004) + line(r-.853, .006) + line(r-.401, .004)
	inner := line(r-.25-.108*matrix.Cos(8*a), .006)
	return max(rune, ticks, rings, inner) + .19*bell((r-.744)*24) + .31*bell((r-.4)*32)
}
