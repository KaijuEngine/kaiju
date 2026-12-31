// Copyright (c) 2015-present Brent Farris. MIT License.

package loaders

import (
	"errors"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/gltf"
)

func gltfValidateUV(a gltfAccessorView) error {
	t := a.accessor.ComponentType
	if a.accessor.Type != gltf.VEC2 || !(t == gltf.FLOAT || a.accessor.Normalized && (t == gltf.UNSIGNED_BYTE || t == gltf.UNSIGNED_SHORT)) {
		return errors.New("texture coordinates must be FLOAT or normalized unsigned VEC2")
	}
	return nil
}

// Accumulate the tangent frame on the normal texture's UV set. Vertices
// split for hard normals and UV seams have independent accumulators.
func gltfGenerateTangents(doc *fullGLTF, p *gltf.Primitive, v []rendering.Vertex, indices []uint32) {
	if p.Material == nil || *p.Material < 0 || int(*p.Material) >= len(doc.glTF.Materials) {
		return
	}
	normal := doc.glTF.Materials[*p.Material].NormalTexture
	if normal == nil {
		return
	}
	set := normal.TexCoord
	if x := normal.Extensions.Transform; x != nil && x.TexCoord != nil {
		set = *x.TexCoord
	}
	key := gltf.TEXCOORD_0
	if set == 1 {
		key = gltf.TEXCOORD_1
	} else if set != 0 {
		return
	}
	if _, ok := p.Attributes[key]; !ok {
		return
	}
	uv := func(i uint32) matrix.Vec2 {
		if set == 1 {
			return v[i].UV1()
		}
		return v[i].UV0
	}
	bitan := make([]matrix.Vec3, len(v))
	for i := 0; i < len(indices); i += 3 {
		a, b, c := indices[i], indices[i+1], indices[i+2]
		x, y := v[b].Position.Subtract(v[a].Position), v[c].Position.Subtract(v[a].Position)
		u, w := uv(b).Subtract(uv(a)), uv(c).Subtract(uv(a))
		det := u[0]*w[1] - u[1]*w[0]
		if matrix.Abs(det) < 1e-12 {
			continue
		}
		t := x.Scale(w[1]).Subtract(y.Scale(u[1])).Scale(1 / det)
		bt := y.Scale(u[0]).Subtract(x.Scale(w[0])).Scale(1 / det)
		for _, j := range indices[i : i+3] {
			v[j].Tangent.AddAssign(t.AsVec4WithW(0))
			bitan[j].AddAssign(bt)
		}
	}
	for i := range v {
		n := v[i].Normal
		t := v[i].Tangent.AsVec3()
		t = t.Subtract(n.Scale(n.Dot(t)))
		if length := t.Length(); length > 0 && !matrix.IsInf(length, 0) {
			t = t.Scale(1 / length)
		} else {
			axis := matrix.Vec3Up()
			if matrix.Abs(n[1]) > .9 {
				axis = matrix.Vec3Right()
			}
			t = axis.Cross(n)
			if t.LengthSquared() > 0 {
				t.Normalize()
			} else {
				t = matrix.Vec3Right()
			}
		}
		sign := matrix.Float(1)
		if n.Cross(t).Dot(bitan[i]) < 0 {
			sign = -1
		}
		v[i].Tangent = t.AsVec4WithW(sign)
	}
}
