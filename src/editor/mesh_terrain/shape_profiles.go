package mesh_terrain

import (
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

// Profiles use a normalized radius and height so older documents can
// continue to stretch the result along each axis. Explicit radii switch
// to circular cross sections. Existing untuned operations retain their
// vertex order, including the odd-band capsule profile.
func shapeOfRevolution(op Operation, size matrix.Vec3, n int) (Mesh, matrix.Vec3, error) {
	r, minor := op.ShapeRadius, op.ShapeMinorRadius
	if r > 0 {
		size[0], size[2] = 2*r, 2*r
		if op.Tool == "sphere" {
			size[1] = 2 * r
		}
	}
	if op.Tool == "sphere" && op.Mode == "box" {
		k := max(1, op.Segments)
		if op.Segments == 0 {
			k = 8
		}
		m, err := subdividedBox([3]int{k, k, k}, op)
		return m, size, err
	}
	slices, height := op.ShapeSlices, max(1, op.SegmentsY)
	if op.ShapeVersion == 0 && slices == 0 && height == 1 && op.Mode != "punctured" && r == 0 && minor == 0 && op.ShapeLength == 0 && op.ShapeHeadLength == 0 {
		return latheMesh(op.Tool, n, op.ShapeGroups), size, nil
	}
	var profile []matrix.Vec2
	point := func(radius, y matrix.Float) { profile = append(profile, matrix.Vec2{radius, y}) }
	line := func(radius, y matrix.Float, steps int) {
		a := profile[len(profile)-1]
		for i := 1; i < steps; i++ {
			t := matrix.Float(i) / matrix.Float(steps)
			point(matrix.Lerp(a[0], radius, t), matrix.Lerp(a[1], y, t))
		}
		point(radius, y)
	}
	// A 0.01 cm tip ring keeps the end cap separate from the tapered side.
	closeTip := func() {
		if op.ShapeVersion == 0 {
			line(0, .5, height)
			return
		}
		line(.0001/size.X(), .5, height)
		point(0, .5)
	}
	switch op.Tool {
	case "disc":
		var inner matrix.Float
		if op.Mode == "punctured" {
			if minor == 0 {
				minor = size.X() / 4
			}
			inner = minor / size.X()
			if op.ShapeVersion == 1 {
				inner = min(inner, .4995)
				// Radial samples include both boundaries of the annulus.
				slices = max(1, slices-1)
			} else if inner >= .5 {
				return Mesh{}, size, fmt.Errorf("hole radius must be smaller than disc radius")
			}
		}
		point(.5, 0)
		line(inner, 0, max(1, slices))
	case "cone", "cylinder":
		point(0, -.5)
		point(.5, -.5)
		if op.Tool == "cone" {
			closeTip()
		} else {
			line(.5, .5, height)
			point(0, .5)
		}
	case "sphere":
		if slices == 0 {
			slices = max(4, n/2)
		}
		if slices < 2 {
			return Mesh{}, size, fmt.Errorf("sphere needs at least two latitude intervals")
		}
		point(0, -.5)
		for j := 1; j < slices; j++ {
			a := math.Pi * matrix.Float(j) / matrix.Float(slices)
			point(.5*matrix.Sin(a), -.5*matrix.Cos(a))
		}
		point(0, .5)
	case "capsule":
		if slices == 0 {
			slices = max(2, n/4)
		}
		if op.ShapeVersion == 1 {
			// The pole and equator are included in the cap sample count.
			// Cylinder subdivisions count extra rings between equators.
			slices = max(1, slices-1)
			height = op.SegmentsY + 1
		}
		cap := matrix.Float(.25)
		if r != 0 || op.ShapeLength != 0 {
			length := op.ShapeLength
			if length == 0 {
				length = size.Y() * .5
			}
			size[1] = length + size.X()
			cap = size.X() / (2 * size.Y())
		}
		point(0, -.5)
		for j := 1; j < slices; j++ {
			a := math.Pi / 2 * matrix.Float(j) / matrix.Float(slices)
			point(.5*matrix.Sin(a), -.5+cap*(1-matrix.Cos(a)))
		}
		point(.5, -.5+cap)
		line(.5, .5-cap, height)
		for j := 1; j < slices; j++ {
			a := math.Pi / 2 * matrix.Float(j) / matrix.Float(slices)
			point(.5*matrix.Cos(a), .5-cap*(1-matrix.Sin(a)))
		}
		point(0, .5)
	case "torus":
		if slices == 0 {
			slices = max(4, n/2)
		}
		if slices < 3 {
			return Mesh{}, size, fmt.Errorf("torus tube needs at least three slices")
		}
		major, tube := matrix.Float(.375), matrix.Float(.125)
		if r > 0 || minor > 0 {
			if r == 0 {
				r = .375 * size.X()
			}
			if minor == 0 {
				minor = r / 3
			}
			if minor >= r {
				return Mesh{}, size, fmt.Errorf("tube radius must be smaller than major radius")
			}
			size = matrix.Vec3{2 * (r + minor), 2 * minor, 2 * (r + minor)}
			major, tube = r/size.X(), minor/size.X()
		}
		for j := range slices {
			a := 2 * math.Pi * matrix.Float(j) / matrix.Float(slices)
			point(major+tube*matrix.Cos(a), .5*matrix.Sin(a))
		}
	case "arrow":
		shaft, head := op.ShapeLength, op.ShapeHeadLength
		if shaft == 0 {
			shaft = size.Y() * .625
		}
		if head == 0 {
			head = size.Y() * .375
		}
		size[1] = shaft + head
		joint := shaft/size.Y() - .5
		if r == 0 && minor == 0 {
			r, minor = .15*size.X(), .5*size.X()
		} else {
			if r == 0 {
				r = .3 * minor
			}
			if minor == 0 {
				minor = r / .3
			}
			size[0], size[2] = 2*max(r, minor), 2*max(r, minor)
		}
		point(0, -.5)
		point(r/size.X(), -.5)
		line(r/size.X(), joint, height)
		if r != minor {
			steps := 1
			if op.ShapeVersion == 1 {
				steps = height
			}
			line(minor/size.X(), joint, steps)
		}
		closeTip()
	}
	return revolveProfile(op.Tool, n, profile, op.ShapeGroups, op.ShapeVersion), size, nil
}
