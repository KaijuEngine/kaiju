/******************************************************************************/
/* vertex.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/virtual_geometry"
)

const baseVertexAttributeCount = 8

type Vertex = virtual_geometry.Vertex

func VertexFaceNormal(verts [3]Vertex) matrix.Vec3 {
	v0 := verts[0].Position
	v1 := verts[1].Position
	v2 := verts[2].Position
	e0 := v1.Subtract(v0)
	e1 := v2.Subtract(v0)
	c := matrix.Vec3Cross(e0, e1)
	if c.IsZero() {
		return matrix.Vec3Zero()
	}
	return c.Normal()
}
