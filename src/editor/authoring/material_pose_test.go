// Copyright (c) 2015-present Brent Farris. MIT License.

package authoring

import (
	"math"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Child first, sparse node IDs, an external root parent, and a channel
// with no key in the middle frame. Times are relative to the preceding key.
func studioRigFixture() km.KaijuMesh {
	childBind := matrix.Mat4Identity()
	childBind.Translate(matrix.Vec3{-1, 0, 0})
	return km.KaijuMesh{
		Joints: []km.KaijuMeshJoint{
			{Id: 41, Parent: 9, Scale: matrix.Vec3One(), Position: matrix.Vec3Right(), Skin: childBind},
			{Id: 9, Parent: 5, Scale: matrix.Vec3One(), Skin: matrix.Mat4Identity()},
		},
		Verts: []rendering.Vertex{
			{Position: matrix.Vec3{2, 0, 0}, Normal: matrix.Vec3Right(), Tangent: matrix.Vec4{0, 1, 0, 1}, JointIds: matrix.Vec4i{0, 1}, JointWeights: matrix.Vec4{1, 0}, UV0: matrix.Vec2{.2, .7}},
		},
		Animations: []km.KaijuMeshAnimation{{Name: "Move", Frames: []km.AnimKeyFrame{
			{Time: 1, Bones: []km.AnimBone{
				{NodeIndex: 9, PathType: km.AnimPathTranslation},
				{NodeIndex: 41, PathType: km.AnimPathRotation, Data: matrix.QuaternionIdentity()},
				{NodeIndex: 41, PathType: km.AnimPathScale, Interpolation: km.AnimInterpolateStep, Data: [4]matrix.Float{1, 1, 1}},
			}},
			{Time: 1, Bones: []km.AnimBone{
				{NodeIndex: 41, PathType: km.AnimPathScale, Data: [4]matrix.Float{2, 1, 1}},
			}},
			{Bones: []km.AnimBone{
				{NodeIndex: 9, PathType: km.AnimPathTranslation, Data: [4]matrix.Float{0, 4, 0}},
				{NodeIndex: 41, PathType: km.AnimPathRotation, Data: [4]matrix.Float{0, 0, 0, 1}},
			}},
		}}},
	}
}

func TestStudioAdditionalInfluences(t *testing.T) {
	mesh := studioRigFixture()
	mesh.Verts[0].JointWeights = matrix.Vec4{.25}
	mesh.AdditionalWeights = [][]rendering.InfluenceSet{{{IDs: matrix.Vec4i{1}, Weights: matrix.Vec4{.75}}}}
	mesh.Joints[0].Skin = matrix.Mat4Identity()
	rig, err := NewStudioRig(&mesh)
	if err != nil {
		t.Fatal(err)
	}
	pose, err := rig.Sample("", 0, false, true)
	if err != nil {
		t.Fatal(err)
	}
	vertices, _ := rendering.BuildSkinBlends(mesh.Verts, mesh.AdditionalWeights, len(mesh.Joints))
	got, err := StudioSkin(nil, vertices, pose)
	if err != nil || got[0].Position[0] != 2.25 {
		t.Fatalf("studio skin %v %v", got, err)
	}
}

func TestStudioPoseScrubbing(t *testing.T) {
	mesh := studioRigFixture()
	rig, err := NewStudioRig(&mesh)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rig.Clips(), []StudioClip{{"Move", 2}}) {
		t.Fatal(rig.Clips())
	}
	for _, tc := range []struct {
		time       float64
		loop, root bool
		want       matrix.Vec3
	}{
		{1, false, true, matrix.Vec3{1, 4, 0}},
		{0, false, true, matrix.Vec3{2, 0, 0}},
		{2, false, true, matrix.Vec3{-1, 4, 0}},
		{5, true, false, matrix.Vec3{1, 2, 0}},
		{4, true, true, matrix.Vec3{2, 0, 0}},
		{4, false, true, matrix.Vec3{-1, 4, 0}},
		{.5, false, false, matrix.Vec3{1 + .70710678, .70710678, 0}},
	} {
		pose, err := rig.Sample("Move", tc.time, tc.loop, tc.root)
		if err != nil {
			t.Fatal(err)
		}
		verts, err := StudioSkin(nil, mesh.Verts, pose)
		if err != nil {
			t.Fatal(err)
		}
		if !matrix.Vec3ApproxTo(verts[0].Position, tc.want, 1e-4) || verts[0].UV0 != mesh.Verts[0].UV0 {
			t.Errorf("sample %+v gave %v", tc, verts[0])
		}
		if tc.time == 1 && (!matrix.Vec3ApproxTo(verts[0].Normal, matrix.Vec3Up(), 1e-4) || !matrix.Vec4ApproxTo(verts[0].Tangent, matrix.Vec4{-1, 0, 0, 1}, 1e-4)) {
			t.Errorf("normal/tangent %v", verts[0])
		}
	}
	if rest, err := rig.Sample("", 0, false, false); err != nil || rest[0] != matrix.Mat4Identity() {
		t.Fatal(rest, err)
	}
}

func TestStudioPoseStageAndReplay(t *testing.T) {
	mesh := studioRigFixture()
	rig, err := NewStudioRig(&mesh)
	if err != nil {
		t.Fatal(err)
	}
	var entity matrix.Transform
	entity.SetupRawTransform()
	entity.SetScale(matrix.Vec3{2, 3, 4})
	entity.SetRotation(matrix.Vec3{11, -20, 75})
	entity.SetLocalPosition(matrix.Vec3{-12, 3, 10})
	var stage, preview rendering.SkinnedShaderDataHeader
	stage.CreateBones([]int32{41, 9})
	for i, j := range mesh.Joints {
		b := stage.BoneByIndex(i)
		b.Transform.SetupRawTransform()
		b.Skin = j.Skin
	}
	root, child := stage.FindBone(9), stage.FindBone(41)
	root.Transform.SetParent(&entity)
	root.Transform.SetScale(matrix.Vec3One())
	root.Transform.SetRotation(matrix.Vec3{})
	root.Transform.SetLocalPosition(matrix.Vec3{0, 2, 0})
	child.Transform.SetParent(&root.Transform)
	child.Transform.SetLocalPosition(matrix.Vec3Right())
	child.Transform.SetRotation(matrix.Vec3{0, 0, 90})
	child.Transform.SetScale(matrix.Vec3{2, 1, 1})
	stagePose, err := rig.Stage(&stage, entity.WorldMatrix())
	if err != nil {
		t.Fatal(err)
	}
	clipPose, err := rig.Sample("Move", 1, false, true)
	if err != nil {
		t.Fatal(err)
	}
	model := matrix.Mat4Identity()
	model.Scale(matrix.Vec3{.5, .5, .5})
	model.Translate(matrix.Vec3{3, 0, 0})
	if err := StudioBindPose(&preview, stagePose, model); err != nil {
		t.Fatal(err)
	}
	preview.SkinUpdateNamedData()
	// The skin shader consumes packed float32 matrices in both precision modes.
	const jointBytes = int(unsafe.Sizeof([16]float32{}))
	if got := preview.SkinNamedDataInstanceSize(); got != len(stagePose)*jointBytes {
		t.Fatalf("skin palette has %d bytes for %d joints", got, len(stagePose))
	}
	var gpu matrix.Mat4
	for i, value := range (*[16]float32)(preview.SkinNamedDataPointer()) {
		gpu[i] = matrix.Float(value)
	}
	for i, joint := range stagePose {
		if !matrix.Mat4ApproxTo(joint, clipPose[i], 1e-4) {
			t.Errorf("joint %d: live %v, clip %v", i, joint, clipPose[i])
		}
	}
	if p := gpu.TransformPoint(mesh.Verts[0].Position); !matrix.Vec3ApproxTo(p, matrix.Vec3{3.5, 2, 0}, 1e-4) {
		t.Fatal(p)
	}
	if err := StudioBindPose(&stage, clipPose, model); err == nil {
		t.Fatal("overwrote live bones")
	}
	if _, err := rig.Stage(&stage, matrix.Mat4Zero()); err == nil {
		t.Fatal("singular model")
	}
	if err := StudioBindPose(&preview, clipPose[:1], model); err != nil || preview.SkinNamedDataInstanceSize() != jointBytes {
		t.Fatal("stale palette", err)
	}
}

func TestStudioPoseCubicLargeRig(t *testing.T) {
	mesh := studioRigFixture()
	for i := 2; i < 256; i++ {
		mesh.Joints = append(mesh.Joints, km.KaijuMeshJoint{Id: int32(i + 100), Parent: 9, Skin: matrix.Mat4Identity(), Scale: matrix.Vec3One()})
	}
	mesh.Verts[0].JointIds[0] = 255
	frames := mesh.Animations[0].Frames
	a, b := &frames[0].Bones[0], &frames[2].Bones[0]
	a.Interpolation, b.Interpolation = km.AnimInterpolateCubicSpline, km.AnimInterpolateCubicSpline
	a.Tangents = &km.AnimTangents{Out: matrix.Vec4{4}}
	b.Tangents = &km.AnimTangents{}
	rig, err := NewStudioRig(&mesh)
	if err != nil {
		t.Fatal(err)
	}
	a.Tangents.Out[0] = matrix.Inf(1)
	if _, err := NewStudioRig(&mesh); err == nil {
		t.Fatal("invalid derivative accepted")
	}
	// At the midpoint, the tangent contributes 4 * 2 seconds * 1/8.
	pose, err := rig.Sample("Move", 1, false, true)
	if err != nil || len(pose) != 256 {
		t.Fatal(len(pose), err)
	}
	verts, err := StudioSkin(nil, mesh.Verts, pose)
	if err != nil || !matrix.Vec3ApproxTo(verts[0].Position, matrix.Vec3{3, 2, 0}, 1e-5) {
		t.Fatal(verts, err)
	}
}

func TestStudioPoseMixedClips(t *testing.T) {
	mesh := studioRigFixture()
	spline := studioRigFixture().Animations[0]
	spline.Frames[0].Bones[0].Interpolation = km.AnimInterpolateCubicSpline
	mesh.Animations = append(mesh.Animations, spline)
	rig, err := NewStudioRig(&mesh)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rig.UnsupportedClips(), []string{"Move (2)"}) || len(rig.Clips()) != 1 {
		t.Fatal(rig.UnsupportedClips(), rig.Clips())
	}
	if _, err := rig.Sample("Move", .5, false, false); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.Sample("Move (2)", .5, false, false); err == nil {
		t.Fatal("accepted a clip without tangents")
	}
}

func TestStudioPoseInvalidData(t *testing.T) {
	for _, corrupt := range []func(*km.KaijuMesh){
		func(m *km.KaijuMesh) { m.Joints[1].Parent = 41 },
		func(m *km.KaijuMesh) { m.Joints[1].Id = 41 },
		func(m *km.KaijuMesh) { m.Animations[0].Frames[0].Time = -1 },
		func(m *km.KaijuMesh) { m.Animations[0].Frames[0].Bones[1].Data = [4]matrix.Float{} },
		func(m *km.KaijuMesh) { m.Verts[0].JointIds[1] = int32(len(m.Joints)) },
		func(m *km.KaijuMesh) { m.Verts[0].JointWeights[0] = matrix.Inf(1) },
	} {
		mesh := studioRigFixture()
		corrupt(&mesh)
		if _, err := NewStudioRig(&mesh); err == nil {
			t.Fatal("accepted invalid mesh")
		}
	}
	mesh := studioRigFixture()
	rig, err := NewStudioRig(&mesh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = rig.Sample("missing", 1, false, true); err == nil {
		t.Fatal("accepted unknown clip")
	}
	if _, err = rig.Sample("Move", math.NaN(), false, true); err == nil {
		t.Fatal("accepted NaN")
	}
}
