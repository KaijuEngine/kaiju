/******************************************************************************/
/* skin_animation_entity_data_test.go                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_skin_animation

import (
	"testing"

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
