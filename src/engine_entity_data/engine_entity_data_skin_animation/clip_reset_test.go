// Copyright (c) 2015-present Brent Farris. MIT License.

package engine_entity_data_skin_animation

import (
	"testing"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/framework"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestClearClipRestoresHandAndMorphOverride(t *testing.T) {
	host := engine.NewHost("test", nil, nil)
	e := engine.NewEntity(host.WorkGroup())
	e.Transform.SetLocalPosition(matrix.Vec3{2, 1, -3})
	sd := &shader_data_registry.ShaderDataStandardSkinned{}
	e.StoreShaderData(sd)
	joints := []km.KaijuMeshJoint{
		{Name: "Hand", Id: 8, Parent: 3, Position: matrix.Vec3{0, .25, 0}, Rotation: matrix.Vec3{0, 0, 15}, Scale: matrix.Vec3One()},
		{Name: "Arm", Id: 3, Parent: -1, Position: matrix.Vec3{1, 0, 0}, Scale: matrix.Vec3One()},
	}
	cache := rendering.NewMeshCache(nil, nil)
	v, i := rendering.MeshQuadData()
	src := cache.CharacterMesh("body", v, i, joints, nil, []rendering.MorphTarget{{Name: "Smile", DefaultWeight: .625, Positions: make([]matrix.Vec3, len(v))}})
	skin := sd.SkinningHeader()
	mesh := cache.Instantiate(src, skin, &e.Transform, host.WorkGroup())
	clip := km.KaijuMeshAnimation{Name: "Bend", Frames: []km.AnimKeyFrame{{Bones: []km.AnimBone{
		{NodeIndex: 3, PathType: km.AnimPathTranslation, Data: matrix.Vec4{1, .125, 0}},
		{NodeIndex: 8, PathType: km.AnimPathRotation, Data: matrix.Vec4{.7071068, 0, 0, .7071068}},
		{NodeIndex: 8, PathType: km.AnimPathScale, Data: matrix.Vec4{1, 2, 1}},
		{NodeIndex: 1, PathType: km.AnimPathWeights, Weights: &km.MorphKey{Values: []matrix.Float{1}}},
	}}}}
	a := MeshSkinningAnimation{anims: []km.KaijuMeshAnimation{clip}, joints: joints, entity: weak.Make(e),
		morph: framework.NewMorphPose(&cache, mesh, []framework.MorphWeight{{Name: "Smile", Weight: .25}})}
	a.setup(host)
	hand := skin.FindBoneByName("Hand")
	grip := func() matrix.Vec3 { return hand.Transform.WorldMatrix().TransformPoint(matrix.Vec3{0, .06, 0}) }
	rest := grip()
	for range 2 {
		a.SetAnimation("Bend")
		a.update(.1)
		if matrix.Vec3ApproxTo(grip(), rest, 1e-5) || cache.MorphWeights(mesh)[0] != 1 {
			t.Fatal("clip did not animate both the hand and smile")
		}
		a.SetAnimation("")
		a.update(.1)
		if a.isPlaying || cache.MorphWeights(mesh)[0] != .25 {
			t.Fatal("clearing clip failed to restore the inspector weight")
		}
		if skin.FindBoneByName("Hand") != hand || !matrix.Vec3ApproxTo(grip(), rest, 1e-5) {
			t.Fatalf("clearing clip left grip at %v, want %v", grip(), rest)
		}
	}
}
