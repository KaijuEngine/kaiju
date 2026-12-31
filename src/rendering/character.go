// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
	"slices"
	"weak"
)

// SkinJoint preserves node IDs independently of the palette order. Helper
// nodes participate in the hierarchy but are not glTF skin slots.
type SkinJoint struct {
	Name                      string
	Helper                    bool
	Id, Parent                int32
	Skin                      matrix.Mat4
	Position, Rotation, Scale matrix.Vec3
}

type InfluenceSet struct {
	IDs     matrix.Vec4i
	Weights matrix.Vec4
}

type characterGeometry struct {
	joints []SkinJoint
	blends SkinBlends
	source *morphSource
}

// BindSkin sets the local bind pose even for child-before-parent palettes.
func BindSkin(skin *SkinnedShaderDataHeader, joints []SkinJoint, root *matrix.Transform, group *concurrent.WorkGroup) {
	ids := make([]int32, len(joints))
	for i := range joints {
		ids[i] = joints[i].Id
	}
	skin.CreateBones(ids)
	// A child may precede its parent in the joint array.
	for i := range joints {
		bone := skin.BoneByIndex(i)
		bone.Name = joints[i].Name
		bone.Skin = joints[i].Skin
		bone.Transform.Initialize(group)
	}
	for i := range joints {
		j := &joints[i]
		parent := root
		if p := skin.FindBone(j.Parent); p != nil {
			parent = &p.Transform
		}
		// SetParent preserves the old world pose, so write local TRS last.
		t := &skin.BoneByIndex(i).Transform
		t.SetParent(parent)
		t.SetLocalPosition(j.Position)
		t.SetRotation(j.Rotation)
		t.SetScale(j.Scale)
	}
}

// FindBoneByName returns the first matching slot. Use FindBone with the
// source node ID when a rig contains duplicate names.
func (h *SkinnedShaderDataHeader) FindBoneByName(name string) *BoneTransform {
	for i := range h.bones {
		if h.bones[i].Name == name {
			return &h.bones[i]
		}
	}
	return nil
}

type jointBlend struct {
	slot   int32
	weight matrix.Float
	last   bool
}

// SkinBlends describes additional palette entries shared by Stage and Studio.
type SkinBlends []jointBlend

// BuildSkinBlends maps vertices from a validated mesh to shader slots.
// The vertex ABI has four slots. For a vertex with additional influences,
// precombine its full weighted matrix into an appended palette slot. This
// is linear blend skinning, including for normals, shadows and ray queries.
func BuildSkinBlends(verts []Vertex, extra [][]InfluenceSet, joints int) ([]Vertex, SkinBlends) {
	if len(extra) == 0 || joints == 0 {
		return verts, nil
	}
	out := slices.Clone(verts)
	var blends []jointBlend
	next := int32(joints)
	for i, v := range verts {
		anyExtra := false
		for _, set := range extra {
			if set[i].Weights != (matrix.Vec4{}) {
				anyExtra = true
				break
			}
		}
		if !anyExtra {
			continue
		}
		add := func(ids matrix.Vec4i, weights matrix.Vec4) {
			for j, w := range weights {
				if w != 0 {
					blends = append(blends, jointBlend{slot: ids[j], weight: w})
				}
			}
		}
		add(v.JointIds, v.JointWeights)
		for _, set := range extra {
			add(set[i].IDs, set[i].Weights)
		}
		blends[len(blends)-1].last = true
		out[i].JointIds = matrix.Vec4i{next}
		out[i].JointWeights = matrix.Vec4{1}
		next++
	}
	return out, blends
}

// AppendTo expands a sampled bone palette for the remapped vertices.
func (blends SkinBlends) AppendTo(palette []matrix.Mat4) []matrix.Mat4 {
	var m matrix.Mat4
	for _, b := range blends {
		for i, x := range palette[b.slot] {
			m[i] += b.weight * x
		}
		if b.last {
			palette = append(palette, m)
			m = matrix.Mat4{}
		}
	}
	return palette
}

// CharacterMesh caches immutable source data. Instantiate for each drawing
// so only morphable surfaces allocate a private vertex buffer.
func (c *MeshCache) CharacterMesh(key string, vertices []Vertex, indices []uint32, joints []SkinJoint, extra [][]InfluenceSet, targets []MorphTarget) *Mesh {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if cached := c.meshes[key]; cached != nil && cached.character != nil {
		return cached
	}
	verts, blends := BuildSkinBlends(vertices, extra, len(joints))
	mesh := NewMesh(key, verts, indices)
	mesh.character = &characterGeometry{joints: joints, blends: blends}
	if len(targets) > 0 {
		mesh.character.source = newMorphSource(verts, indices, targets)
	}
	c.meshes[key] = mesh
	c.pendingMeshes = append(c.pendingMeshes, mesh)
	return mesh
}

func (mesh *Mesh) BindCharacter(skin *SkinnedShaderDataHeader, root *matrix.Transform, group *concurrent.WorkGroup) {
	if skin == nil || mesh.character == nil || len(mesh.character.joints) == 0 {
		return
	}
	BindSkin(skin, mesh.character.joints, root, group)
	skin.blends = mesh.character.blends
	// Instance data allocations query palette size before the first update.
	skin.jointTransforms = skin.blends.AppendTo(skin.jointTransforms)
}

func (c *MeshCache) Instantiate(mesh *Mesh, skin *SkinnedShaderDataHeader, root *matrix.Transform, group *concurrent.WorkGroup) *Mesh {
	if mesh == nil || mesh.character == nil {
		return mesh
	}
	mesh.BindCharacter(skin, root, group)
	src := mesh.character.source
	if src == nil {
		return mesh
	}
	instance := NewDynamicMesh(mesh.key, src.base, src.indices)
	instance.character = mesh.character
	instance.morph = &morphInstance{}
	// Keep live instances available for deterministic device shutdown without
	// extending their lifetime after an entity is removed.
	c.mutex.Lock()
	if len(c.instances) == cap(c.instances) {
		c.instances = slices.DeleteFunc(c.instances, func(p weak.Pointer[Mesh]) bool { return p.Value() == nil })
	}
	c.instances = append(c.instances, weak.Make(instance))
	c.mutex.Unlock()
	c.SetMorphWeights(instance, nil)
	return instance
}
