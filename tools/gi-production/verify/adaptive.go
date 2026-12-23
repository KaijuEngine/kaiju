// Copyright (c) 2015-present Brent Farris. MIT License.

package main

import (
	"fmt"
	"image"
)

func init() { adaptiveVerifier = adaptiveFrames }

// Extend the original EastPier comparison to all fully forward, lit frames.
// Track the change of the signed shared-minus-exact error at the same point.
func trackPier(shared, exact string) {
	var peak, framePeak, sharedPeak, exactPeak, count, overTwo, overEight int
	var worst vector
	for _, span := range [][2]int{{10, 123}, {304, 324}} {
		var prevA, prevB *image.NRGBA
		for f := span[0]; f <= span[1]; f++ {
			a, b := read(*final, shared, f), read(*final, exact, f)
			if prevA != nil {
				old, current := eye(f-1), eye(f)
				for j := range 200 {
					for i := range 250 {
						p := vector{1.35 + float64(i)*.01, 2 + float64(j)*.009, -2.325}
						u, v := project(old, p)
						x, y := project(current, p)
						inside := func(a, b float64) bool { return a >= 2 && a < width-2 && b >= 2 && b < height-2 }
						if !inside(u, v) || !inside(x, y) {
							continue
						}
						now, last := 4*(int(y)*width+int(x)), 4*(int(v)*width+int(u))
						var d, ds, de int
						for k := range 3 {
							s := int(a.Pix[now+k]) - int(prevA.Pix[last+k])
							e := int(b.Pix[now+k]) - int(prevB.Pix[last+k])
							d = max(d, s-e, e-s)
							ds = max(ds, s, -s)
							de = max(de, e, -e)
						}
						if d > peak {
							peak, framePeak, worst, sharedPeak, exactPeak = d, f, p, ds, de
						}
						count++
						if d > 2 {
							overTwo++
						}
						if d > 8 {
							overEight++
						}
					}
				}
			}
			prevA, prevB = a, b
		}
	}
	fmt.Printf("%s vs %s tracked steps=%d residual>2=%d >8=%d max=%d at %d->%d %v sharedStep=%d exactStep=%d\n",
		shared, exact, count, overTwo, overEight, peak, framePeak-1, framePeak, worst, sharedPeak, exactPeak)
}

// Report geometry changes in the adaptive arm separately from GI residuals.
// The base camera keeps moving, but from 325 through 360 the lamp is off.
func adaptiveFrames(parts []part) {
	original := read(*baseline, "idle-original", 12)
	off := read(*final, "idle-off", 12)
	shared := read(*final, "idle-shared", 12)
	identical(compare("original to adaptive off", original, off, nil))
	lookup := read(*final, "idle-lookup", 12)
	compare("exact lookup to shared", lookup, shared, nil)
	compare("exact lookup to live return", lookup, read(*final, "tour-live", 361), nil)
	for _, frame := range []int{12, 310} {
		a, b, e := off, shared, eye(1)
		if frame == 310 {
			a, b, e = read(*baseline, "tour-off", frame), read(*final, "tour-shared", frame), eye(frame)
		}
		regions := masks(parts, e)
		for _, name := range []string{"Plinth", "Monolith", "FootLeft", "FootRight"} {
			mask := regions[name]
			require(len(mask) > 0, "empty %s mask", name)
			compare(fmt.Sprintf("off to adaptive %d %s", frame, name), a, b, mask)
		}
	}
	control := masks(parts, vector{5.7, 1.55, 2.6})["Control"]
	require(len(control) > 0, "empty sealed mask")
	sealed := read(*final, "vault-shared-indirect", 12)
	var leaks int
	for _, p := range control {
		v := sealed.Pix[4*p:]
		if max(v[0], v[1], v[2]) > 1 {
			leaks++
		}
	}
	fmt.Printf("sealed interior n=%d above1=%d\n", len(control), leaks)
	temporal(*baseline, "tour-off")
	for _, run := range []string{"tour-live", "tour-indirect", "tour-shared", "tour-shared-indirect"} {
		temporal(*final, run)
	}
	trackPier("tour-shared", "tour-live")
	trackPier("tour-shared-indirect", "tour-indirect")

	var changed, above1, above8, edges, nearby, peak, x, y, worst, indirectHigh, exactDiff, framesChanged int
	for frame := 325; frame <= 360; frame++ {
		a := read(*baseline, "tour-off", frame)
		b := read(*final, "tour-shared", frame)
		exact := read(*final, "tour-live", frame)
		indirect := read(*final, "tour-shared-indirect", frame)
		before := above1
		for p := range width * height {
			base, out, v := a.Pix[4*p:], b.Pix[4*p:], indirect.Pix[4*p:]
			if step(out, exact.Pix[4*p:]) > 0 {
				exactDiff++
			}
			if max(v[0], v[1], v[2]) > 1 {
				indirectHigh++
			}
			d := step(base, out)
			if d > 0 {
				changed++
			}
			if d <= 1 {
				continue
			}
			above1++
			if d > peak {
				peak, x, y, worst = d, p%width, p/width, frame
			}
			if d <= 8 {
				continue
			}
			above8++
			contrast, best := 0, d
			row, col := p/width, p%width
			for j := max(0, row-1); j <= min(height-1, row+1); j++ {
				for i := max(0, col-1); i <= min(width-1, col+1); i++ {
					neighbor := a.Pix[4*(j*width+i):]
					contrast = max(contrast, step(base, neighbor))
					best = min(best, step(out, neighbor))
				}
			}
			if contrast > 8 {
				edges++
			}
			if best <= 2 {
				nearby++
			}
		}
		if above1 != before {
			framesChanged++
		}
	}
	fmt.Printf("blackout n=%d RGB changes=%d above1=%d framesAbove1=%d above8=%d max=%d at frame %d (%d,%d)\n", 36*width*height, changed, above1, framesChanged, above8, peak, worst, x, y)
	fmt.Printf("above8 on off edges=%d matching a neighbor within 2 codes=%d; indirect above1=%d live vs shared changed=%d\n", edges, nearby, indirectHigh, exactDiff)
}
