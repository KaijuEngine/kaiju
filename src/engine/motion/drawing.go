package motion

import (
	"image"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

const (
	iMesh = iota
	iRect
	iEllipse
	iImage
	iText
	iGroup
)

// Blend describes how a source pixel combines with the accumulated canvas.
type Blend int

const (
	Normal Blend = iota
	Additive
	Multiply
)

// Both backends consume identical, clipped triangles in painter's order.
type vertex struct {
	pos, uv, grad matrix.Vec2
	coverage      matrix.Float
}
type ink struct {
	kind, gradient       int
	a, b                 matrix.Color
	half                 matrix.Vec2
	radius, stroke, blur matrix.Float
	blend                Blend
	tex                  *rendering.Texture
	pixels               image.Image
}
type triangle struct {
	v   [3]vertex
	ink ink
}
type mediaQuad struct {
	pos, uv [4]matrix.Vec2
	half    matrix.Vec2
	tex     *rendering.Texture
	pixels  image.Image
	opacity matrix.Float
}
