// Copyright (c) 2026 Brent Farris. MIT License.

package authoring

import (
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Previewing a project mesh directly must work before it has appeared in Stage.
// The asset default stays independent of edits made to other instances.
func TestStudioMeshCharacter(t *testing.T) {
	verts, indices := rendering.MeshQuadData()
	model := km.KaijuMesh{
		Verts: verts, Indexes: indices,
		MorphTargets:      []km.MorphTarget{{Name: "Width", DefaultWeight: .625, Positions: []matrix.Vec3{{2, 0, 0}, {}, {}, {}}}},
		AdditionalWeights: [][]km.InfluenceSet{make([]km.InfluenceSet, len(verts))},
	}
	for id := range int32(5) {
		model.Joints = append(model.Joints, km.KaijuMeshJoint{Id: id, Parent: id - 1, Skin: matrix.Mat4Identity(), Scale: matrix.Vec3One()})
	}
	for i := range verts {
		verts[i].JointWeights = matrix.Vec4{1}
	}
	verts[0].JointIds = matrix.Vec4i{0, 1, 2, 3}
	verts[0].JointWeights = matrix.Vec4{.125, .125, .125, .125}
	model.AdditionalWeights[0][0] = km.InfluenceSet{IDs: matrix.Vec4i{4}, Weights: matrix.Vec4{.5}}
	raw, err := model.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	const key = "body.glb"
	db := assets.NewMockDB(map[string][]byte{key: raw})
	h := engine.NewHost("Studio", nil, db)
	cache := h.MeshCache()
	*cache = rendering.NewMeshCache(nil, db)
	check := func() {
		t.Helper()
		mesh, src, err := StudioMesh(h, key)
		if err != nil {
			t.Fatal(err)
		}
		if got := cache.MorphWeights(mesh); !slices.Equal(got, []matrix.Float{.625}) {
			t.Errorf("preview weights %v, want authored default", got)
		}
		// StudioRig appends the weighted transform after the ordinary joints.
		data, _, _ := rendering.GeneratedMeshData(func(*rendering.MeshCache) *rendering.Mesh { return mesh })
		if len(data) != len(verts) {
			t.Fatalf("preview vertices %d, want %d", len(data), len(verts))
		}
		if v := data[0]; v.JointIds[0] != int32(len(src.Joints)) || v.JointWeights != (matrix.Vec4{1}) {
			t.Errorf("missing fifth influence in preview palette: %v %v", v.JointIds, v.JointWeights)
		}
	}
	check()
	stage := cache.Instantiate(model.CachedMesh(cache, key), nil, nil, nil)
	if err := cache.SetMorphWeights(stage, []matrix.Float{.25}); err != nil {
		t.Fatal(err)
	}
	check()
	if got := cache.MorphWeights(stage); !slices.Equal(got, []matrix.Float{.25}) {
		t.Fatalf("changed Stage override %v", got)
	}
}
