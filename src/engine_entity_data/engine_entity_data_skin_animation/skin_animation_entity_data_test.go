/******************************************************************************/
/* skin_animation_entity_data_test.go                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_skin_animation

import (
	"testing"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestInitBeforeFirstBindingKeyLookup(t *testing.T) {
	mesh := kaiju_mesh.KaijuMesh{
		Name:    "mesh",
		Verts:   []rendering.Vertex{{}, {Position: matrix.Vec3Right()}, {Position: matrix.Vec3Up()}},
		Indexes: []uint32{0, 1, 2},
	}
	data, err := mesh.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	host := engine.NewHost("test", nil, assets.NewMockDB(map[string][]byte{"mesh": data}))
	e := engine.NewEntity(host.WorkGroup())
	e.StoreShaderData(&shader_data_registry.ShaderDataStandardSkinned{})
	SkinAnimationEntityData{MeshId: "mesh"}.Init(e, host)

	if len(e.NamedData("")) != 0 {
		t.Fatal("skin animation registered under the empty key")
	}
	bound := e.NamedData(BindingKey())
	if len(bound) != 1 {
		t.Fatalf("expected one skin animation, got %d", len(bound))
	}
	if _, ok := bound[0].(*MeshSkinningAnimation); !ok {
		t.Fatalf("unexpected skin animation binding %T", bound[0])
	}
}

func TestSkinSetupPreservesJointLocalTransforms(t *testing.T) {
	host := engine.NewHost("test", nil, nil)
	e := engine.NewEntity(host.WorkGroup())
	e.Transform.SetLocalPosition(matrix.Vec3{7, 2, -4})
	e.Transform.SetRotation(matrix.Vec3{0, 30, 0})
	e.Transform.SetScale(matrix.Vec3{1.5, 1.5, 1.5})
	sd := &shader_data_registry.ShaderDataStandardSkinned{}
	e.StoreShaderData(sd)

	// Child-before-parent order, non-contiguous node IDs and a root whose
	// parent is a scene node outside the skin. The tip is two joints down.
	one := matrix.Vec3One()
	anim := MeshSkinningAnimation{
		entity: weak.Make(e),
		joints: []kaiju_mesh.KaijuMeshJoint{
			{Id: 5, Parent: 8, Position: matrix.Vec3{0, 1, 0}, Scale: one},
			{Id: 2, Parent: 17, Position: matrix.Vec3{1, 0, 0}, Rotation: matrix.Vec3{0, 0, 90}, Scale: one.Scale(2)},
			{Id: 8, Parent: 2, Position: matrix.Vec3{1, 0, 0}, Scale: one},
		},
	}
	anim.setup(host)
	skin := sd.SkinningHeader()
	for _, j := range anim.joints {
		b := skin.FindBone(j.Id)
		if b == nil || b.Transform.LocalPosition() != j.Position || b.Transform.Rotation() != j.Rotation || b.Transform.Scale() != j.Scale {
			t.Errorf("joint %d lost its local bind transform", j.Id)
		}
	}
	checkTip := func(local matrix.Vec3) {
		t.Helper()
		got := skin.FindBone(5).Transform.WorldPosition()
		want := e.Transform.WorldMatrix().TransformPoint(local)
		if !matrix.Vec3ApproxTo(got, want, 1e-5) {
			t.Errorf("tip world position = %v, want %v", got, want)
		}
	}
	checkTip(matrix.Vec3{-1, 2, 0})
	// An animation that only moves the root must keep the child offsets.
	skin.FindBone(2).Transform.SetLocalPosition(matrix.Vec3{3, 0, 0})
	checkTip(matrix.Vec3{1, 2, 0})
}
