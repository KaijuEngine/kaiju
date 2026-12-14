package vfx

import "kaijuengine.com/matrix"

func pulse(name string, seconds matrix.Float, a Appearance) Layer {
	return Layer{Name: name, Capacity: 1, Lifetime: matrix.Vec2{seconds, seconds},
		Emission: Emission{Bursts: []Burst{{Count: 1}}}, Appearance: a}
}

// Beam starts at the emitter and aims at an offset, or at Player.SetTarget.
func Beam(name string) Layer {
	return pulse(name, 2, Appearance{
		Shape: "beam", Target: matrix.Vec3{2, 1, 0}, Blend: "additive", Emission: 4,
		Size: []matrix.Float{.045, .12, .085, .1, .03}, Color: []string{"#78faff", "#568aff"},
		Opacity: []matrix.Float{.2, 1, 1, 1, 0},
	})
}

// Ribbon draws a tapered trail behind each moving head.
func Ribbon(name string) Layer {
	return Layer{
		Name: name, Capacity: 8, Rate: 4, Lifetime: matrix.Vec2{1.5, 2}, Radius: .55,
		Velocity: matrix.Vec3{0, 1, 0}, Emission: Emission{Shape: "ring"},
		Motion: []Motion{{Type: "vortex", Axis: matrix.Vec3Up(), Strength: 4}},
		Appearance: Appearance{Shape: "ribbon", Blend: "additive", Segments: 24, Emission: 2,
			Size: []matrix.Float{.06, .11, .04}, Color: []string{"#64deff", "#7752ff"}, Opacity: []matrix.Float{.1, 1, .85, 0}},
	}
}

// Mesh scatters tumbling gems. Set Appearance.Mesh to use a project mesh.
func Mesh(name string) Layer {
	return Layer{
		Name: name, Capacity: 24, Lifetime: matrix.Vec2{.8, 1.4}, Radius: .22,
		Velocity: matrix.Vec3{0, 3, 0}, Spread: matrix.Vec3{1.5, .7, 1.5}, Acceleration: matrix.Vec3{0, -5, 0},
		Emission: Emission{Bursts: []Burst{{Count: 24}}},
		Appearance: Appearance{Shape: "mesh", Size: []matrix.Float{.08, .22, .16, .03},
			Color: []string{"#8affff", "#4567ff"}, Opacity: []matrix.Float{1, 1, 1, 0}, Emission: 2},
	}
}

// Decal projects down onto opaque receivers inside a shallow volume.
func Decal(name string) Layer {
	return pulse(name, 2, Appearance{Shape: "decal", Blend: "additive", Aspect: .35, Emission: 2,
		Size: []matrix.Float{.35, 2, 2.1, 2.2}, Color: []string{"#7cfcff", "#8256ff"}, Opacity: []matrix.Float{.4, 1, 1, 0}})
}

// Distortion sends refractive heat ripples up from the source.
func Distortion(name string) Layer {
	return Layer{
		Name: name, Capacity: 5, Rate: 4, Lifetime: matrix.Vec2{.85, 1.15}, Velocity: matrix.Vec3{0, 1, 0},
		Appearance: Appearance{Shape: "distortion", Emission: 12, Size: []matrix.Float{.7, 1.2, 1.45},
			Color: []string{"#ffffff"}, Opacity: []matrix.Float{0, 1, .7, 0}, SoftDistance: .1},
	}
}

// Light is a single unshadowed point light. Size is the influence radius.
func Light(name string) Layer {
	l := pulse(name, 1, Appearance{Shape: "light", Size: []matrix.Float{2, 4, 3}, Color: []string{"#ffdf95", "#ff6822"},
		Opacity: []matrix.Float{.2, 1, .45, 0}, Emission: 6})
	l.Offset = matrix.Vec3{0, .65, 0}
	return l
}
