// Copyright (c) 2015-present Brent Farris. MIT License.

package data_binding_renderer

import (
	"testing"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	player "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	"kaijuengine.com/framework"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestClearStageClipRestoresJoint(t *testing.T) {
	const ref = "test.glb"
	verts, indices := rendering.MeshQuadData()
	model := km.KaijuMesh{
		Verts: verts, Indexes: indices,
		Joints:       []km.KaijuMeshJoint{{Id: 3, Parent: -1, Scale: matrix.Vec3One(), Position: matrix.Vec3Up(), Skin: matrix.Mat4Identity()}},
		MorphTargets: []km.MorphTarget{{Name: "Smile", Positions: []matrix.Vec3{{1}, {}, {}, {}}}},
		Animations: []km.KaijuMeshAnimation{{Name: "Lift", Frames: []km.AnimKeyFrame{{Bones: []km.AnimBone{
			{NodeIndex: 3, PathType: km.AnimPathTranslation, Data: matrix.Vec4{0, 2, 0}},
		}}}}},
	}
	for i := range model.Verts {
		model.Verts[i].JointWeights = matrix.Vec4{1}
	}
	raw, err := model.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{ref: raw})
	host := engine.NewHost("test", nil, db)
	cache := host.MeshCache()
	*cache = rendering.NewMeshCache(nil, db)
	target := &editor_stage_manager.StageEntity{}
	target.Entity.Init(host.WorkGroup())
	sd := &shader_data_registry.ShaderDataStandardSkinned{}
	target.StageData.ShaderData = sd
	skin := sd.SkinningHeader()
	mesh := cache.Instantiate(model.CachedMesh(cache, ref), skin, &target.Transform, host.WorkGroup())
	target.StageData.Mesh = mesh
	r := SkinAnimationEntityDataRenderer{Skins: map[*editor_stage_manager.StageEntity]*skinAnimationGizmo{}}
	fields := &player.SkinAnimationEntityData{MeshId: ref, AnimName: "Lift", MorphWeights: []framework.MorphWeight{{Name: "Smile", Weight: .25}}}
	entry := &entity_data_binding.EntityDataEntry{BoundData: fields}
	r.Attached(host, nil, target, entry)
	r.update(.1)
	joint := skin.BoneByIndex(0)
	if got := joint.Transform.LocalPosition(); got != (matrix.Vec3{0, 2, 0}) {
		t.Fatalf("did not animate Stage joint: %v", got)
	}
	fields.AnimName = ""
	r.Update(host, target, entry)
	r.update(.1)
	if got := joint.Transform.LocalPosition(); got != matrix.Vec3Up() {
		t.Fatalf("clearing Stage animation left joint at %v", got)
	}
	if got := cache.MorphWeights(mesh)[0]; got != .25 {
		t.Fatalf("lost inspector value, got %v", got)
	}
	// Detaching also clears the clip, but returns to the mesh default.
	fields.AnimName = "Lift"
	r.Update(host, target, entry)
	r.update(.1)
	joint.Transform.SetRotation(matrix.Vec3{0, 30, 0})
	r.Detatched(host, nil, target, entry)
	if joint.Transform.LocalPosition() != matrix.Vec3Up() || cache.MorphWeights(mesh)[0] != 0 {
		t.Fatal("detaching animation left a pose or morph override on the mesh")
	}
	if joint.Transform.Rotation() != (matrix.Vec3{0, 30, 0}) {
		t.Fatal("detaching animation reset an unrelated channel")
	}
}
