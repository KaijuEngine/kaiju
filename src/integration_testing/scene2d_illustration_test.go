//go:build editor && debug

package integration_testing

import (
	"image"
	"image/color"

	"kaijuengine.com/matrix"
)

// Draw at three times the reference resolution. The harbor wraps horizontally.
// Separate source art keeps the same Stage transforms and asymmetric flip test.
func illustratedSources(save func(string, image.Image)) {
	type f = matrix.Float
	paint := func(name string, w, h int, shade func(x, y f) uint32) {
		img := image.NewNRGBA(image.Rect(0, 0, 3*w, 3*h))
		for j := range 3 * h {
			for i := range 3 * w {
				c := shade((f(i)+.5)/3, (f(j)+.5)/3)
				if c != 0 {
					img.SetNRGBA(i, j, color.NRGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255})
				}
			}
		}
		save(name, img)
	}
	mix := func(a, b uint32, t f) uint32 {
		channel := func(v, w uint32) uint32 { return uint32(f(v&255)*(1-t) + f(w&255)*t) }
		return channel(a>>16, b>>16)<<16 | channel(a>>8, b>>8)<<8 | channel(a, b)
	}
	paint("Harbor", 640, 360, func(x, y f) uint32 {
		angle := matrix.Deg2Rad(x * 360 / 640)
		dx := x - 477
		d := matrix.Sqrt(dx*dx + (y-131)*(y-131))
		ridge := matrix.Sin(3*angle) + .4*matrix.Sin(7*angle) + .13*matrix.Sin(18*angle)
		wave := matrix.Sin(5*angle+1.7*y) + matrix.Sin(12*angle+.33*y)
		switch {
		case y > 315-29*matrix.Sin(angle)+3*matrix.Sin(6*angle)+2*ridge:
			return mix(0x232842, 0x13203c, (y-274)/90)
		case y >= 207:
			water := mix(0x5bbfc3, 0x244073, (y-207)/155)
			if matrix.Abs(dx+14*wave) < (y-172)*.38 && matrix.Sin(.66*y+wave) > .06 {
				return 0xffd8b1
			}
			return mix(water, 0xffb5a8, .28*max(0, 1-matrix.Abs(dx)/152)+.06*(wave+2))
		case y > 200-20*matrix.Cos(angle)+12*ridge:
			return 0x38466b
		case y > 178-13*matrix.Cos(2*angle)-11*ridge:
			return 0x87648c
		case y > 157+17*ridge+8*matrix.Cos(4*angle):
			return 0xc4819b
		case d < 37:
			return 0xfff5d9
		}
		sky := mix(0x385684, 0xffad9d, y/210)
		return mix(sky, 0xffcb9b, .64*max(0, 1-d/150))
	})
	paint("Traveler", 128, 192, func(x, y f) uint32 {
		x = 128 - x // The authored sprite is flipped horizontally.
		oval := func(cx, cy, w, h f) bool { a, b := (x-cx)/w, (y-cy)/h; return a*a+b*b < 1 }
		const ink = 0x29233f
		switch {
		case oval(67, 69, 29, 11) || x < 56 && x > 4 && matrix.Abs(y-73-5*matrix.Sin(x*.13)) < 5+x*.05:
			return 0xf35352 // Windblown scarf.
		case oval(64, 76, 23, 6):
			return 0xac364e
		case oval(82, 40, 2, 3) || oval(92, 52, 4, 1):
			return ink
		case oval(85, 46, 5, 2):
			return 0xf88f82
		case oval(59, 33, 15, 29) || oval(68, 22, 25, 9) || oval(41, 49, 15, 25):
			return ink
		case oval(77, 40, 20, 24) || oval(96, 45, 5, 4):
			return 0xffd2a0
		case oval(62, 37, 32, 32) || oval(34, 45, 18, 14):
			return ink
		case oval(56, 106, 14, 31):
			return 0x227e81
		case y > 70 && y < 146+3*matrix.Sin(x*.12) && matrix.Abs(x-66) < 24+(y-70)*.23:
			if x > 81 {
				return 0x19988b
			}
			return 0x47d5ac
		case oval(54, 153, 10, 36) || oval(79, 152, 10, 36) || oval(60, 184, 16, 5) || oval(86, 184, 16, 5):
			return ink
		}
		return 0
	})
}
