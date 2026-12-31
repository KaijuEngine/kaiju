// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
)

func TestExtendedPaletteWithNamedHelper(t *testing.T) {
	var group concurrent.WorkGroup
	group.Init()
	var root matrix.Transform
	root.Initialize(&group)
	root.SetLocalPosition(matrix.Vec3{10})
	joints := make([]SkinJoint, 6)
	for i := range joints {
		joints[i] = SkinJoint{Id: int32(20 + i), Parent: -1, Scale: matrix.Vec3One(), Skin: matrix.Mat4Identity()}
	}
	joints[4].Name, joints[4].Parent, joints[4].Position = "Hand", 25, matrix.Vec3{4}
	joints[5].Name, joints[5].Helper, joints[5].Position = "Pivot", true, matrix.Vec3{2}
	v := Vertex{JointIds: matrix.Vec4i{0, 1, 2, 3}, JointWeights: matrix.Vec4{.125, .125, .125, .125}}
	extra := [][]InfluenceSet{{{IDs: matrix.Vec4i{4}, Weights: matrix.Vec4{.5}}}}
	cache := NewMeshCache(nil, nil)
	mesh := cache.CharacterMesh("rig", []Vertex{v}, []uint32{0}, joints, extra, nil)
	var skin SkinnedShaderDataHeader
	cache.Instantiate(mesh, &skin, &root, &group)
	hand := skin.FindBoneByName("Hand")
	if hand == nil || hand != skin.FindBone(24) || hand.Transform.Parent() != &skin.FindBoneByName("Pivot").Transform {
		t.Fatal("lost named hierarchy")
	}
	if mesh.pendingVerts[0].JointIds[0] != 6 || mesh.pendingVerts[0].JointWeights != (matrix.Vec4{1}) {
		t.Fatal("missing extended palette slot")
	}
	for _, want := range []matrix.Float{13, 15, 15} {
		skin.SkinUpdateNamedData()
		if len(skin.jointTransforms) != 7 || skin.jointTransforms[6][12] != want {
			t.Fatalf("extended palette %v, want x=%g", skin.jointTransforms, want)
		}
		hand.Transform.SetLocalPosition(matrix.Vec3{8})
	}
}
