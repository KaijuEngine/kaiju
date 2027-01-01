/******************************************************************************/
/* skinned_shader_data_header.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
)

type SkinnedShaderDataHeader struct {
	packed          skinUpload
	bones           []BoneTransform
	boneMap         map[int32]*BoneTransform
	jointTransforms []matrix.Mat4
	blends          SkinBlends
}

type BoneTransform struct {
	Name      string
	Id        int32
	Transform matrix.Transform
	Skin      matrix.Mat4
}

// WithSkinning attaches a standalone palette to a pass. Use WithSurfaceSkin
// when a surface owns the pose update.
func WithSkinning(pass DrawInstance, skin *SkinnedShaderDataHeader) DrawInstance {
	if pass == nil || skin == nil {
		return pass
	}
	return &skinnedPassInstance{DrawInstance: pass, skin: skin}
}

// WithSurfaceSkin gives a linked pass the same pose update as the surface.
// A shadow or picking pass can request the joints before the surface draws.
func WithSurfaceSkin(pass, surface DrawInstance) DrawInstance {
	if pass == nil || surface == nil {
		return pass
	}
	skin := surface.SkinningHeader()
	if skin == nil {
		return pass
	}
	return &skinnedPassInstance{DrawInstance: pass, skin: skin, surface: surface}
}

type skinnedPassInstance struct {
	DrawInstance
	skin    *SkinnedShaderDataHeader
	surface DrawInstance
}

func (d *skinnedPassInstance) UpdateBoundData() bool {
	if d.surface != nil {
		return d.surface.UpdateBoundData()
	}
	return d.skin.SkinUpdateNamedData()
}

func (d *skinnedPassInstance) SkinningHeader() *SkinnedShaderDataHeader { return d.skin }
func (d *skinnedPassInstance) InstanceBoundDataSize() int               { return d.skin.SkinNamedDataInstanceSize() }
func (d *skinnedPassInstance) BoundDataPointer() unsafe.Pointer         { return d.skin.SkinNamedDataPointer() }

func (h *SkinnedShaderDataHeader) HasBones() bool { return len(h.bones) > 0 }

// SetSkinPalette supplies final world-space joint matrices for a draw with
// externally sampled poses. A live skeleton owns its palette and cannot be
// overwritten. Only the active prefix is visible to the shader.
func (h *SkinnedShaderDataHeader) SetSkinPalette(world []matrix.Mat4) bool {
	if h == nil || h.HasBones() {
		return false
	}
	h.jointTransforms = append(h.jointTransforms[:0], world...)
	return true
}

func (h *SkinnedShaderDataHeader) CreateBones(ids []int32) {
	for i := range h.bones {
		if t := &h.bones[i].Transform; t.Parent() != nil {
			t.SetParent(nil)
		}
	}
	h.blends = nil
	h.jointTransforms = make([]matrix.Mat4, len(ids))
	for i := range h.jointTransforms {
		h.jointTransforms[i].Reset()
	}
	h.bones = make([]BoneTransform, len(ids))
	h.boneMap = make(map[int32]*BoneTransform, len(ids))
	for i := range ids {
		h.bones[i].Id = ids[i]
		h.boneMap[ids[i]] = &h.bones[i]
	}
}

func (h *SkinnedShaderDataHeader) BoneByIndex(index int) *BoneTransform {
	return &h.bones[index]
}

func (h *SkinnedShaderDataHeader) FindBone(id int32) *BoneTransform {
	if id < 0 {
		return nil
	}
	if b, ok := h.boneMap[id]; ok {
		return b
	}
	return nil
}

func (h *SkinnedShaderDataHeader) SkinNamedDataInstanceSize() int {
	return len(h.jointTransforms) * mat4Size
}

func (h *SkinnedShaderDataHeader) SkinNamedDataPointer() unsafe.Pointer {
	return h.packed.pointer(h.jointTransforms)
}

func (h *SkinnedShaderDataHeader) SkinUpdateNamedData() bool {
	for i := range h.bones {
		b := &h.bones[i]
		h.jointTransforms[i] = matrix.Mat4Multiply(b.Skin, b.Transform.WorldMatrix())
	}
	if len(h.blends) > 0 {
		h.jointTransforms = h.blends.AppendTo(h.jointTransforms[:len(h.bones)])
	}
	return true
}
