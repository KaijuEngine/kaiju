// Copyright (c) 2015-present Brent Farris. MIT License.

package kaiju_mesh

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestCharacterSkinSetRoundTrip(t *testing.T) {
	joint := func(id, parent int32, name string) KaijuMeshJoint {
		return KaijuMeshJoint{Name: name, Id: id, Parent: parent, Position: matrix.Vec3{0, 1, 0}, Scale: matrix.Vec3One(), Skin: matrix.Mat4Identity()}
	}
	rig := []KaijuMeshJoint{joint(2, 1, "Hand"), joint(0, -1, "Hip"), joint(3, 2, "Tip"), joint(4, 0, "Head"), joint(5, 0, "Leg"), joint(1, 0, "Pivot")}
	rig[5].Helper = true
	v := rendering.Vertex{JointIds: matrix.Vec4i{0, 1, 2, 3}, JointWeights: matrix.Vec4{.125, .125, .125, .125}}
	extra := InfluenceSet{IDs: matrix.Vec4i{4}, Weights: matrix.Vec4{.5}}
	body := KaijuMesh{Key: "body", Name: "Body", SkinName: "Body rig", Joints: rig, Verts: []rendering.Vertex{v, v, v}, Indexes: []uint32{0, 1, 2}, AdditionalWeights: [][]InfluenceSet{{extra, extra, extra}}}
	coat := body
	coat.Key = "coat"
	coat.SkinName = "Coat rig"
	coat.Joints = slices.Clone(rig)
	coat.Joints[0], coat.Joints[1] = coat.Joints[1], coat.Joints[0]
	coat.Joints[0].Skin[12] = 2
	prop := KaijuMesh{Key: "prop", Verts: make([]rendering.Vertex, 3), Indexes: body.Indexes}
	set := KaijuMeshSet{Meshes: []KaijuMesh{body, prop, coat}}
	for range 2 {
		data, err := set.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		set, err = DeserializeSet(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []KaijuMesh{body, coat} {
			got, ok := set.MeshByKey(want.Key)
			if !ok || got.SkinName != want.SkinName || !slices.Equal(got.Joints, want.Joints) || !slices.Equal(got.AdditionalWeights[0], want.AdditionalWeights[0]) {
				t.Fatalf("lost %s rig: %+v", want.Key, got.Joints)
			}
		}
		if len(set.Meshes[1].Joints) != 0 {
			t.Fatal("rig leaked to rigid mesh")
		}
	}
}

func TestMorphClipVectorRoundTrip(t *testing.T) {
	for _, mode := range []int{AnimInterpolateStep, AnimInterpolateLinear, AnimInterpolateCubicSpline} {
		src := KaijuMesh{Name: "Face", Verts: make([]rendering.Vertex, 3), Indexes: []uint32{0, 1, 2}}
		for range 6 {
			src.MorphTargets = append(src.MorphTargets, MorphTarget{Positions: make([]matrix.Vec3, 3)})
		}
		clip := KaijuMeshAnimation{Name: "Expression"}
		for i := range 2 {
			k := &MorphKey{Values: []matrix.Float{1, 0, 0, 0, 0, matrix.Float(i)}, In: make([]matrix.Float, 6), Out: make([]matrix.Float, 6)}
			k.Out[5] = 1
			clip.Frames = append(clip.Frames, AnimKeyFrame{Time: float32(2 - 2*i), Bones: []AnimBone{{PathType: AnimPathWeights, Interpolation: mode, Weights: k}}})
		}
		src.Animations = []KaijuMeshAnimation{clip}
		raw, err := src.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := Deserialize(raw)
		if err != nil {
			t.Fatal(err)
		}
		track := loaded.Animations[0].Tracks()[0]
		sample := track.SampleWeights(nil, 1)
		want := map[int]matrix.Float{AnimInterpolateStep: 0, AnimInterpolateLinear: .5, AnimInterpolateCubicSpline: .75}[mode]
		if len(sample) != 6 || sample[0] != 1 || sample[5] != want || track.SampleWeights(nil, 8)[5] != 1 {
			t.Fatalf("mode %d got %v", mode, sample)
		}
		clip.Frames[0].Bones[0].Weights.Values = nil
		if _, err := src.Serialize(); err == nil {
			t.Fatal("accepted missing weight vector")
		}
	}
}
