package rendering

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func TestShadowHull(t *testing.T) {
	eye := matrix.Vec3{572.5, 1.385, -766.5}
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, eye)
	cam.SetProperties(22.895193, .1, 1000, 1280, 720)
	cam.SetShadowDistance(128)
	light := NewLight(&GPUDevice{}, nil, nil, LightTypeDirectional)
	light.SetDirection(matrix.Vec3{-.9866, -.1478, -.0690})
	light.SetCastsShadows(true)
	lights := LightsForRender{Lights: []Light{light}}
	var capture viewLights
	for step := range 64 {
		x, z := matrix.Sin(matrix.Float(step)), matrix.Cos(matrix.Float(step))
		cam.SetPositionAndLookAt(eye, eye.Add(matrix.Vec3{x, -.25, z}))
		maps := capture.captureGrid(cam, lights, true).Lights[0].lightSpaceMatrix
		inv := cam.View()
		inv.Inverse()
		for i, proj := range cam.LightFrustumCSMProjections() {
			m := maps[i]
			s, ok := receiverSlice(&capture.camera, i, m, matrix.Vec2{32, 32})
			h := s.hull(m)
			if !ok || !h.covers(&s, m) {
				t.Fatal("rejected receiver slice")
			}
			world := h.world(m, 0)
			padded := h.world(m, 2)
			for j, p := range world {
				n := p.AsVec3().Abs()
				if matrix.Abs(padded[j][3]-p[3]-2*(n[0]+n[1]+n[2])) > .0001 {
					t.Fatal("card overhang was not included")
				}
			}
			for _, d := range []matrix.Float{s.near, s.far} {
				for _, sx := range []matrix.Float{-1, 1} {
					for _, sy := range []matrix.Float{-1, 1} {
						point := inv.TransformPoint(matrix.Vec3{sx * s.guardX * d / proj[0], sy * s.guardY * d / proj[5], -d})
						for j, p := range world {
							if h[j][2] > 0 || p.AsVec3().Dot(point)+p[3] < 0 {
								t.Fatalf("step %d cascade %d: corner %v clipped by %v, original %v", step, i, point, p, h[j])
							}
						}
					}
				}
			}
		}
	}
}

func TestShadowHullScroll(t *testing.T) {
	m := matrix.Mat4Identity()
	s := shadowReceiverSlice{near: 1, far: 10, px: 3, py: 4, guardX: 1, guardY: 1, toLight: m}
	h := s.hull(m)
	if h == (shadowHull{}) || !h.covers(&s, m) {
		t.Fatal("expected oblique cuts on the projected frustum")
	}
	m[12], m[13] = .25, -.25
	s.toLight = m
	if !h.covers(&s, m) {
		t.Fatal("a grid translation should preserve world coverage")
	}
	s.toLight[12] -= 100 * h[0][0]
	s.toLight[13] -= 100 * h[0][1]
	if h.covers(&s, m) {
		t.Fatal("accepted receivers outside the retained hull")
	}
	if n := testing.AllocsPerRun(100, func() { s.hull(m).world(m, 1); h.covers(&s, m) }); n != 0 {
		t.Fatalf("hull construction allocated %v", n)
	}
}
