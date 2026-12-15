/******************************************************************************/
/* skin_animation_test.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package framework

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestSkinAnimationIndependentTracks(t *testing.T) {
	key := func(in, out matrix.Float) km.AnimBone {
		return km.AnimBone{NodeIndex: 42, PathType: km.AnimPathTranslation, Interpolation: km.AnimInterpolateCubicSpline,
			Tangents: &km.AnimTangents{In: matrix.Vec4{in}, Out: matrix.Vec4{out}}}
	}
	scale := func(x matrix.Float) km.AnimBone {
		return km.AnimBone{NodeIndex: 42, PathType: km.AnimPathScale, Interpolation: km.AnimInterpolateStep, Data: matrix.Vec4{x, 1, 1}}
	}
	clip := km.KaijuMeshAnimation{Frames: []km.AnimKeyFrame{
		{Time: .25, Bones: []km.AnimBone{key(0, 4)}},
		{Time: 1, Bones: []km.AnimBone{scale(2)}},
		{Time: .75, Bones: []km.AnimBone{scale(5)}},
		{Bones: []km.AnimBone{key(-2, 0)}},
	}}
	var skin rendering.SkinnedShaderDataHeader
	skin.CreateBones([]int32{42})
	bone := &skin.FindBone(42).Transform
	bone.SetupRawTransform()
	anim := NewSkinAnimation(clip)
	check := func(dt float64, x, scale matrix.Float) {
		t.Helper()
		anim.Update(dt)
		anim.Apply(&skin)
		if got := bone.LocalPosition().X(); !matrix.Approx(got, x) {
			t.Fatalf("position at %g = %g, want %g", anim.time, got, x)
		}
		if got := bone.Scale().X(); got != scale {
			t.Fatalf("scale at %g = %g, want %g", anim.time, got, scale)
		}
	}
	check(9, 0, 2) // Always show the first pose on startup.
	check(1, 1.5, 2)
	check(.25, 1.2890625, 5)
	check(.75, 0, 2) // Exactly the clip boundary.
	check(7, 1.5, 2)
	check(-1, 0, 2)
	anim = NewSkinAnimation(km.KaijuMeshAnimation{Frames: []km.AnimKeyFrame{{Bones: []km.AnimBone{scale(3)}}}})
	check(1, 0, 3)
	check(2, 0, 3)
	if anim.CurrentFrame().Key == nil {
		t.Fatal("single-key animation has no current frame")
	}
}
