// Copyright (c) 2015-present Brent Farris. MIT License.

package loaders

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/gltf"
)

// KHR_mesh_quantization extends only specific vertex and morph attributes.
// Keep animation, skin matrices and other accessors on their core rules.
func gltfValidateAttribute(doc *fullGLTF, a *gltf.Accessor, semantic string, morph bool) error {
	typ := gltf.VEC3
	if semantic == gltf.TANGENT && !morph {
		typ = gltf.VEC4
	} else if semantic == gltf.TEXCOORD_0 || semantic == gltf.TEXCOORD_1 {
		typ = gltf.VEC2
	}
	if a.Type != typ {
		return fmt.Errorf("%s accessor must be %s", semantic, typ)
	}
	if a.ComponentType == gltf.FLOAT && !a.Normalized {
		return nil
	}
	signed := a.ComponentType == gltf.BYTE || a.ComponentType == gltf.SHORT
	unsigned := a.ComponentType == gltf.UNSIGNED_BYTE || a.ComponentType == gltf.UNSIGNED_SHORT
	// Core UVs support unsigned normalized values, and UV deltas may
	// additionally use signed normalized values even without the extension.
	if typ == gltf.VEC2 && a.Normalized && (unsigned || morph && signed) {
		return nil
	}
	if slices.Contains(doc.glTF.ExtensionsRequired, "KHR_mesh_quantization") {
		switch semantic {
		case gltf.POSITION, gltf.TEXCOORD_0, gltf.TEXCOORD_1:
			if signed || !morph && unsigned {
				return nil
			}
		case gltf.NORMAL, gltf.TANGENT:
			if signed && a.Normalized {
				return nil
			}
		}
	}
	return fmt.Errorf("invalid %s accessor component type %d (normalized=%t, morph=%t)", semantic, a.ComponentType, a.Normalized, morph)
}

// Unnormalized integer components are literal coordinates. Dequantization
// scale and offset already live in the node, inverse binds or UV transform.
func (a gltfAccessorView) attributeFloat(element, component int) matrix.Float {
	if a.accessor.ComponentType == gltf.FLOAT {
		return a.float(element, component)
	}
	if a.accessor.Normalized {
		return a.normalizedFloat(element, component)
	}
	return matrix.Float(a.int32(element, component))
}

func (a gltfAccessorView) attributeVec2(i int) matrix.Vec2 {
	return matrix.Vec2{a.attributeFloat(i, 0), a.attributeFloat(i, 1)}
}

func (a gltfAccessorView) attributeVec3(i int) matrix.Vec3 {
	return matrix.Vec3{a.attributeFloat(i, 0), a.attributeFloat(i, 1), a.attributeFloat(i, 2)}
}
