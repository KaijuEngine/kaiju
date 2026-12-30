// Package gibake traces a view-independent snapshot of a Stage. Output
// adapters choose receivers and integrate the resulting directional samples.
package gibake

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/virtual_geometry"
)

type Scene struct {
	Instances       []Instance
	Lights          []Light
	Volumes         []Volume
	Sky             matrix.Vec3
	Warnings        []string
	Classifications []Classification
}
type Classification struct{ ID, Name, Mode, Reason string }
type Instance struct {
	ID, Mesh string
	Vertices []virtual_geometry.Vertex
	Indices  []uint32
	Model    matrix.Mat4
	Material Material
}
type Surface struct {
	Albedo, Emission, Normal matrix.Vec3
	Metallic, Opacity        matrix.Float
}
type Inputs struct {
	UV               matrix.Vec2
	Position, Normal matrix.Vec3
	Color            matrix.Color
}
type Material struct {
	Surface
	Cutoff      matrix.Float
	Fingerprint string
	Sample      func(Inputs) Surface `json:"-"`
}
type Light struct {
	ID, Type, Mode                                                     string
	Position, Direction, Color                                         matrix.Vec3
	Intensity, Range, Constant, Linear, Quadratic, Cutoff, OuterCutoff matrix.Float
	CastsShadows                                                       bool
}
type Volume struct {
	ID, Mode string
	Min, Max matrix.Vec3
	Spacing  matrix.Float
}
