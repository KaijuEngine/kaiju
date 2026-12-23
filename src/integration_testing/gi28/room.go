// Package gi28 is the shared, temporary renderer test scene for desktop and
// Android. No game project, baked data or editor assets are required.
package gi28

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

const (
	Subdivisions = 16
	Directions   = 96
	FovY         = 39
	Width        = 640
	Height       = 400
)

type vec = matrix.Vec3
type scalar = matrix.Float

const radians = scalar(0.017453292519943295)

// Room contains two diffuse reflectors, rotated plinths and a cut gemstone.
// The open front permits a camera outside the enclosure. Winding is explicit
// so that each surface can both reflect light and stop incoming rays.
func Room() []gi.Triangle {
	var faces []gi.Triangle
	tri := func(a, b, c, color vec) { faces = append(faces, gi.Triangle{P: [3]vec{a, b, c}, Albedo: color}) }
	quad := func(a, b, c, d, color vec) { tri(a, b, c, color); tri(a, c, d, color) }
	wall := vec{.79, .78, .76}
	red, blue := vec{.84, .052, .026}, vec{.022, .49, .78}
	// Divide the wide surfaces for finer shadow support.
	for i := 0; i < 2; i++ {
		x := scalar(-3 + i*3)
		z := scalar(-2.5) + scalar(i)*2.5
		quad(vec{x, 0, -2.5}, vec{x, 0, 2.5}, vec{x + 3, 0, 2.5}, vec{x + 3, 0, -2.5}, wall)
		quad(vec{x, 0, -2.5}, vec{x + 3, 0, -2.5}, vec{x + 3, 4, -2.5}, vec{x, 4, -2.5}, wall)
		quad(vec{-3, 0, z}, vec{-3, 4, z}, vec{-3, 4, z + 2.5}, vec{-3, 0, z + 2.5}, red)
		quad(vec{3, 0, z}, vec{3, 0, z + 2.5}, vec{3, 4, z + 2.5}, vec{3, 4, z}, blue)
	}
	quad(vec{-3, 4, -2.5}, vec{3, 4, -2.5}, vec{3, 4, 2.5}, vec{-3, 4, 2.5}, wall)
	block := func(x, z, w, h, d, angle scalar, color vec) {
		s, c := matrix.Sin(angle), matrix.Cos(angle)
		corner := func(i int, y scalar) vec {
			u, v := w/2, d/2
			if i%4 < 2 {
				u = -u
			}
			if i%4 == 0 || i%4 == 3 {
				v = -v
			}
			return vec{x + c*u + s*v, y, z - s*u + c*v}
		}
		for i := 0; i < 4; i++ {
			quad(corner(i, 0), corner(i+1, 0), corner(i+1, h), corner(i, h), color)
		}
		quad(corner(0, h), corner(1, h), corner(2, h), corner(3, h), color)
	}
	block(1.38, -.68, 1.53, 2.46, 1.57, -.34, wall)
	block(-1.23, .34, 1.56, .93, 1.52, .29, wall)
	block(.42, 1.19, .79, .54, .79, -.24, vec{.63, .59, .51})
	// Non-axis-aligned triangles exercise arbitrary surface orientation.
	const sides = 8
	point := func(i int, r, y scalar) vec {
		a := scalar(i%sides)*6.2831853/sides + .2
		return vec{-1.23 + r*matrix.Cos(a), y, .34 + r*matrix.Sin(a)}
	}
	gem := vec{.84, .77, .60}
	for i := 0; i < sides; i++ {
		a, b := point(i, .64, 1.59), point(i+1, .64, 1.59)
		tri(a, b, point(0, 0, .93), gem)
		tri(b, a, point(0, 0, 2.33), gem)
	}
	return faces
}

func Lamp(phase scalar) gi.Light {
	return gi.Light{Position: vec{2.13 * matrix.Sin(phase-.72), 3.38 + .18*matrix.Sin(phase), .39 + 1.28*matrix.Cos(phase)}, Power: vec{4.25, 4.05, 3.84}}
}

func Camera(yaw, pitch scalar) (eye, target matrix.Vec3) {
	yaw = matrix.Clamp(yaw, -48, 48) * radians
	pitch = (matrix.Clamp(pitch, -10, 24) + 6) * radians
	target = vec{0, 1.88, -.28}
	eye = target.Add(vec{matrix.Sin(yaw) * matrix.Cos(pitch), matrix.Sin(pitch), matrix.Cos(yaw) * matrix.Cos(pitch)}.Scale(8.75))
	return
}
