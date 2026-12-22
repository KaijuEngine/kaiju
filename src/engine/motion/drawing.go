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

// LastFrameStats reports clipped triangles and estimates GPU submissions
// from the last compiled frame, including CPU preview texture boundaries.
func (c *Canvas) LastFrameStats() (triangles, batches int) {
	var n int
	var first ink
	for i := range c.tris {
		p := c.tris[i].ink
		if n == 0 || n == batchTriangles || p.blend != first.blend || p.tex != first.tex || p.pixels != first.pixels {
			first, n = p, 0
			batches++
		}
		n++
	}
	return len(c.tris), batches
}

// AnimationKinds includes tracks in expanded linked compositions.
func (c *Canvas) AnimationKinds() (animated, procedural bool) {
	for s := range c.root.descendants {
		if len(s.tracks) != 0 {
			return true, c.onFrame != nil
		}
	}
	return c.onFrame != nil, c.onFrame != nil
}

type mediaQuad struct {
	pos, uv [4]matrix.Vec2
	half    matrix.Vec2
	tex     *rendering.Texture
	pixels  image.Image
	opacity matrix.Float
}
