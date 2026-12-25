// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"unsafe"

	"kaijuengine.com/rendering/gi/incident"
)

// PreflightCache validates the same scene as PrepareVisible. A surface cache
// uses a separate contact directory, so only the face count at Camera[0] is
// retained from the guard section. Display is the first available word after
// that count and alignment padding. No scene slices survive in the result.
//
// The caller owns the layout from Display onward. Set Size, Owners, Queries,
// Results, Header[5], Header[7] and Camera[3] for that layout before FillCache.
// Keep faces, materials and their tiles immutable through the fill. The caller
// may release guards immediately after preflight.
func PreflightCache(faces []incident.Triangle, materials []MaterialFace, guards []uint32, width, height, align int) (*Visible, error) {
	if !validVisibleExtent(width, height, align) || !validVisibleGuards(faces, guards) {
		return nil, errors.New("firsthit: invalid cache extent or contact guards")
	}
	v := &Visible{Width: width, Height: height, cacheAlign: uint32(align)}
	_, e, err := v.planCache(faces, materials)
	if err != nil {
		return nil, err
	}
	if err := packGeometryFaces(faces, nil, nil); err != nil {
		return nil, err
	}
	if e.count != 0 {
		if err := e.fill(nil, faces, materials, int(v.area)); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// Recompute the bounded pointer tables at fill time so they need not live
// through contact construction, GPU allocation or any subsequent frame.
func (v *Visible) planCache(faces []incident.Triangle, materials []MaterialFace) (*materialLayout, emissionLayout, error) {
	n := len(faces)
	if n < 1 || n > 65536 || n != len(materials) {
		return nil, emissionLayout{}, errors.New("firsthit: invalid cache face count")
	}
	m, err := planMaterials(materials)
	if err != nil {
		return nil, emissionLayout{}, err
	}
	e, err := planEmission(faces, materials)
	if err != nil {
		return nil, emissionLayout{}, err
	}
	nodes := 2*n - 1
	faceBase := headerWords + 8*nodes
	materialBase := faceBase + 12*n
	// Keep the same single dummy query and optional CDF as PrepareVisible.
	emitBase := materialBase + m.size + 4
	v.Header[0], v.Header[1] = headerWords, uint32(nodes)
	v.Header[2], v.Header[3] = uint32(faceBase), uint32(materialBase)
	if e.count != 0 {
		v.Header[11], v.area = uint32(emitBase), 8
	}
	v.CameraOffset = emitBase + e.words()
	v.Header[12], v.Header[15] = uint32(v.CameraOffset), MaxQueries
	v.Camera[0] = uint32(v.CameraOffset + cameraWords)
	v.Camera[1], v.Camera[2] = uint32(v.Width), uint32(v.Height)
	mask := int(v.cacheAlign)/4 - 1
	v.Display = (int(v.Camera[0]) + 1 + mask) &^ mask
	return m, e, nil
}

// FillCache writes exactly Display words directly into a caller-owned,
// writable, fenced mapping. The mapping must not overlap any input. A failed
// fill must not be published. No pointer to the mapping is retained.
func (v *Visible) FillCache(dst []uint32, faces []incident.Triangle, materials []MaterialFace) error {
	if v == nil || !validVisibleExtent(v.Width, v.Height, int(v.cacheAlign)) || len(dst) != v.Display {
		return errors.New("firsthit: invalid cache prefix destination")
	}
	check := Visible{Width: v.Width, Height: v.Height, cacheAlign: v.cacheAlign}
	m, e, err := check.planCache(faces, materials)
	if err != nil {
		return err
	}
	check.Header[5], check.Header[7], check.Camera[3] = v.Header[5], v.Header[7], v.Camera[3]
	if v.Display != check.Display || v.CameraOffset != check.CameraOffset || v.area != check.area ||
		v.Header != check.Header || v.Camera != check.Camera {
		return errors.New("firsthit: changed cache prefix layout")
	}
	g := Geometry{Nodes: dst[headerWords:v.Header[2]], Faces: dst[v.Header[2]:v.Header[3]]}
	mat := dst[v.Header[3]:][:m.size]
	// During BVH construction the material section is still empty. Its
	// 64 bytes per face can hold a 28-byte pointer-free reference with
	// uint32 alignment. The material writer overwrites every scratch word.
	if unsafe.Alignof(geometryRef{}) > unsafe.Alignof(uint32(0)) ||
		unsafe.Sizeof(geometryRef{}) > materialFaceWords*unsafe.Sizeof(uint32(0)) {
		return errors.New("firsthit: unsupported cache scratch layout")
	}
	refs := unsafe.Slice((*geometryRef)(unsafe.Pointer(&mat[0])), len(faces))
	if err := packGeometryFaces(faces, g.Faces, refs); err != nil {
		return err
	}
	g.emit(0, refs, 0)
	m.fill(mat, materials)
	putQuery(dst[int(v.Header[3])+m.size:], faces, Query{})
	if e.count != 0 {
		if err := e.fill(dst[v.Header[11]:v.CameraOffset], faces, materials, int(v.area)); err != nil {
			return err
		}
	}
	copy(dst, v.Header[:])
	copy(dst[v.CameraOffset:], v.Camera[:])
	dst[v.Camera[0]] = uint32(len(faces))
	clear(dst[v.Camera[0]+1:])
	return nil
}
