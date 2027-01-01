// Copyright (c) 2015-present Brent Farris. MIT License.

package engine_entity_data_skin_animation

import (
	"testing"
	"weak"

	"kaijuengine.com/framework"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestMorphPlaybackWithAndWithoutSkeleton(t *testing.T) {
	key := func(x matrix.Float) []km.AnimBone {
		return []km.AnimBone{
			{NodeIndex: 1, PathType: km.AnimPathWeights, Interpolation: km.AnimInterpolateLinear, Weights: &km.MorphKey{Values: []matrix.Float{x}}},
			{NodeIndex: 2, PathType: km.AnimPathTranslation, Interpolation: km.AnimInterpolateLinear, Data: matrix.Vec4{2 * x}},
		}
	}
	clip := km.KaijuMeshAnimation{Frames: []km.AnimKeyFrame{{Time: 1, Bones: key(0)}, {Bones: key(1)}}}
	cache := rendering.NewMeshCache(nil, nil)
	v, i := rendering.MeshQuadData()
	m := cache.CharacterMesh("face", v, i, nil, nil, []rendering.MorphTarget{{Name: "Smile", Positions: make([]matrix.Vec3, len(v))}})
	for _, skinned := range []bool{false, true} {
		mesh := cache.Instantiate(m, nil, nil, nil)
		sd := new(rendering.ShaderDataBase)
		a := MeshSkinningAnimation{anims: []km.KaijuMeshAnimation{clip}, shaderDataBase: weak.Make(sd), morph: framework.NewMorphPose(&cache, mesh, []framework.MorphWeight{{Name: "Smile", Weight: .25}})}
		var skin rendering.SkinnedShaderDataHeader
		if skinned {
			skin.CreateBones([]int32{2})
			skin.FindBone(2).Transform.SetupRawTransform()
			a.skin = weak.Make(&skin)
		}
		a.SetAnimation("Clip 1")
		for _, want := range []matrix.Float{0, .5, 0} {
			a.update(.5)
			if got := cache.MorphWeights(mesh)[0]; got != want {
				t.Fatalf("weight %g want %g", got, want)
			}
			if skinned && skin.FindBone(2).Transform.LocalPosition()[0] != 2*want {
				t.Fatal("joint and weight clocks differ")
			}
		}
		a.SetAnimation("")
		a.update(.5)
		if cache.MorphWeights(mesh)[0] != .25 {
			t.Fatal("failed to restore resting shape")
		}
		if sd.IsDestroyed() {
			t.Fatal("unexpected shader disposal")
		}
	}
}
