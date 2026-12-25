// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/spirv"
)

func TestPointShadowDepthSelector(t *testing.T) {
	var offset uint32
	selector := spirv.Type{Kind: "uint", Width: 32}
	member := spirv.Member{Type: &selector, Offset: &offset, Extent: 4}
	block := &spirv.Block{End: 4, Type: &spirv.Type{Kind: "struct", Members: []spirv.Member{member}}}
	data := ShaderDataCompiled{LayoutGroups: []ShaderLayoutGroup{{Type: "Vertex", PushConstant: block}}}
	if !pointShadowShader(&data) {
		t.Fatal("stripped uint selector rejected")
	}
	selector.Kind = "int"
	if pointShadowShader(&data) {
		t.Fatal("legacy signed cascade index accepted")
	}
	selector.Kind = "uint"
	selector.Width = 16
	if pointShadowShader(&data) {
		t.Fatal("short selector accepted")
	}
	selector.Width = 32
	offset = 4
	if pointShadowShader(&data) {
		t.Fatal("displaced selector accepted")
	}
	offset = 0
	block.Unresolved = true
	if pointShadowShader(&data) {
		t.Fatal("unresolved selector accepted")
	}
	block.Unresolved = false
	data.LayoutGroups[0].Type = "Fragment"
	if pointShadowShader(&data) {
		t.Fatal("wrong stage accepted")
	}
}

func TestPointShadowCubeProjection(t *testing.T) {
	eye := matrix.Vec3{3.25, -2.5, 7}
	slot := pointShadowSlot{near: .125, far: 32}
	if !slot.project(eye) {
		t.Fatal("valid projection rejected")
	}
	// Invert the Vulkan samplerCube face coordinates, including shared
	// edges and corners where either adjacent face may be selected.
	direction := func(face int, s, t matrix.Float) matrix.Vec3 {
		return [6]matrix.Vec3{
			{1, -t, -s}, {-1, -t, s}, {s, 1, t},
			{s, -1, -t}, {s, -t, 1}, {-s, -t, -1},
		}[face]
	}
	for face, m := range slot.matrix {
		center := direction(face, 0, 0)
		right := direction(face, 1, 0).Subtract(center)
		down := direction(face, 0, 1).Subtract(center)
		if right.Cross(down).Dot(center) != -1 {
			t.Fatalf("unexpected cube winding on face %d", face)
		}
		for _, s := range []matrix.Float{-1, -.625, 0, .25, 1} {
			for _, v := range []matrix.Float{-1, -.375, 0, .75, 1} {
				for _, distance := range []matrix.Float{.0625, .125, .25, 1, 16, 32, 64} {
					point := eye.Add(direction(face, s, v).Scale(distance))
					clip := matrix.Mat4MultiplyVec4(m, point.AsVec4WithW(1))
					near, far := matrix.Float(slot.near), matrix.Float(slot.far)
					want := far * (distance - near) / (distance * (far - near))
					if clip[3] != distance || matrix.Abs(clip[0]/clip[3]-s) > 1e-5 ||
						matrix.Abs(clip[1]/clip[3]-v) > 1e-5 || matrix.Abs(clip[2]/clip[3]-want) > 1e-5 {
						t.Fatalf("face %d at (%g,%g) distance %g: clip %v, want depth %g", face, s, v, distance, clip, want)
					}
				}
			}
		}
		behind := eye.Subtract(center)
		if clip := matrix.Mat4MultiplyVec4(m, behind.AsVec4WithW(1)); clip[3] >= 0 {
			t.Fatalf("face %d accepts a point behind the light", face)
		}
	}
}

func TestPointShadowSelection(t *testing.T) {
	device := &GPUDevice{}
	point := NewLight(device, nil, nil, LightTypePoint)
	point.SetCastsShadows(true)
	point.SetPosition(matrix.Vec3{3, -1, 2})
	point.SetClusterRange(0)
	sun, spot, off, dark, second := point, point, point, point, point
	sun.lightType, spot.lightType = LightTypeDirectional, LightTypeSpot
	off.SetCastsShadows(false)
	dark.SetIntensity(0)
	second.SetPosition(matrix.Vec3{1, 2, 3})
	view := LightsForRender{Lights: []Light{sun, spot, {}, off, dark, point, second}}
	var plan pointShadowPlan
	plan.selectLights(view, 2)
	first := &plan.slots[0]
	info := point.transformToGPULightInfo()
	if plan.count != 2 || plan.overflow != 0 || plan.invalid != 0 ||
		first.light != 5 || plan.slots[1].light != 6 || first.matrix == plan.slots[1].matrix ||
		first.near != info.NearPlane || first.far != info.FarPlane || info.ShadowIndex != -1 {
		t.Fatal("point selection lost the view indices or changed the projection planes")
	}
	original := *first
	plan.selectLights(view, 1)
	if plan.count != 1 || plan.overflow != 1 || *first != original || plan.slots[1] != (pointShadowSlot{}) {
		t.Fatal("capacity reduction left stale data or reordered the selection")
	}
	view.Lights[5].SetCastsShadows(false)
	plan.selectLights(view, 2)
	if plan.count != 1 || first.light != 6 || plan.overflow != 0 {
		t.Fatal("disabled point retained its slot")
	}
	view.Lights[6].SetPosition(point.position)
	plan.selectLights(view, 2)
	if first.matrix != original.matrix {
		t.Fatal("moving the point did not update its projection")
	}
	for _, budget := range []int{0, -1} {
		plan.selectLights(view, budget)
		if plan != (pointShadowPlan{}) {
			t.Fatal("disabled plan retained a shadow")
		}
	}
	view.Lights = make([]Light, MaxLocalLights+1)
	for i := range view.Lights {
		view.Lights[i] = point
	}
	plan.selectLights(view, len(view.Lights))
	if plan.count != MaxLocalLights || plan.slots[MaxLocalLights-1].light != MaxLocalLights-1 {
		t.Fatal("exceeded the view's light or descriptor limit")
	}
}

func TestPointShadowInvalidInputs(t *testing.T) {
	inf, nan := float32(math.Inf(1)), float32(math.NaN())
	for _, pair := range [][2]float32{
		{0, 1}, {-1, 2}, {1, 1}, {2, 1}, {nan, 2}, {1, nan}, {1, inf},
		{1, math.MaxFloat32}, {math.MaxFloat32 * .75, math.MaxFloat32},
	} {
		slot := pointShadowSlot{near: pair[0], far: pair[1]}
		if slot.project(matrix.Vec3{}) {
			t.Fatalf("accepted invalid planes %v", pair)
		}
	}
	point := NewLight(&GPUDevice{}, nil, nil, LightTypePoint)
	point.SetCastsShadows(true)
	view := LightsForRender{Lights: []Light{point, point, point, point, point, point}}
	view.Lights[0].position = matrix.Vec3NaN()
	view.Lights[1].position[1] = matrix.Inf(1)
	view.Lights[2].position[2] = 1e12
	view.Lights[3].camera = nil
	view.Lights[4].intensity = nan
	var plan pointShadowPlan
	plan.selectLights(view, 1)
	if plan.count != 1 || plan.slots[0].light != 5 || plan.invalid != 5 || plan.overflow != 0 {
		t.Fatal("invalid point consumed a slot or was not reported")
	}
}
