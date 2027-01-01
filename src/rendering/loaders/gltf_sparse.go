// Copyright (c) 2015-present Brent Farris. MIT License.
package loaders

import (
	"fmt"

	"kaijuengine.com/rendering/loaders/gltf"
)

// Matrix columns are individually padded to a four-byte boundary.
func gltfElementSize(kind gltf.AccessorType, size, n int) int {
	switch kind {
	case gltf.MAT2:
		return ((2*size + 3) &^ 3) * 2
	case gltf.MAT3:
		return ((3*size + 3) &^ 3) * 3
	}
	return size * n
}

// Expand once per read, before worker goroutines read components. Never
// overlay sparse data in place: other accessors can share the base view.
func gltfSparseAccessor(doc *fullGLTF, index int32, a *gltf.Accessor) (gltfAccessorView, error) {
	var out gltfAccessorView
	size, err := gltfComponentSize(a.ComponentType)
	if err != nil {
		return out, err
	}
	n, err := gltfAccessorComponentCount(a.Type)
	if err != nil {
		return out, err
	}
	stride := gltfElementSize(a.Type, size, n)
	// A tiny sparse input can otherwise request an arbitrarily large allocation.
	if a.Count <= 0 || int64(a.Count)*int64(stride) > 256<<20 || a.BufferView < 0 && a.ByteOffset != 0 {
		return out, fmt.Errorf("invalid or oversized sparse accessor %d", index)
	}
	var base, ids, values gltfAccessorView
	if a.BufferView >= 0 {
		base, err = gltfBufferAccessor(doc, index, a)
		if err != nil {
			return out, err
		}
	}
	s := a.Sparse
	if s != nil {
		if s.Count <= 0 || s.Count > a.Count || s.Indices.BufferView == nil || s.Values.BufferView == nil {
			return out, fmt.Errorf("accessor %d: invalid sparse count or missing view", index)
		}
		ct := s.Indices.ComponentType
		if ct != gltf.UNSIGNED_BYTE && ct != gltf.UNSIGNED_SHORT && ct != gltf.UNSIGNED_INT {
			return out, fmt.Errorf("accessor %d: invalid sparse index type", index)
		}
		ids, err = gltfBufferAccessor(doc, index, &gltf.Accessor{BufferView: *s.Indices.BufferView, ByteOffset: s.Indices.ByteOffset, ComponentType: ct, Type: gltf.SCALAR, Count: s.Count})
		if err != nil {
			return out, err
		}
		values, err = gltfBufferAccessor(doc, index, &gltf.Accessor{BufferView: *s.Values.BufferView, ByteOffset: s.Values.ByteOffset, ComponentType: a.ComponentType, Type: a.Type, Count: s.Count})
		if err != nil {
			return out, err
		}
		if ids.view.ByteStride != 0 || values.view.ByteStride != 0 {
			return out, fmt.Errorf("accessor %d: sparse views must be tightly packed", index)
		}
	}
	out = gltfAccessorView{accessor: a, componentSize: size, componentCount: n, elementSize: stride, stride: stride, data: make([]byte, int(a.Count)*stride)}
	if a.BufferView >= 0 {
		for i := range int(a.Count) {
			start := base.start + i*base.stride
			copy(out.data[i*stride:], base.data[start:start+stride])
		}
	}
	if s != nil {
		var prev uint32
		for i := range int(s.Count) {
			id := ids.uint32(i, 0)
			if id >= uint32(a.Count) || i > 0 && id <= prev {
				return gltfAccessorView{}, fmt.Errorf("accessor %d: invalid sparse index %d at element %d", index, id, i)
			}
			start := values.start + i*stride
			copy(out.data[int(id)*stride:], values.data[start:start+stride])
			prev = id
		}
	}
	return out, nil
}
