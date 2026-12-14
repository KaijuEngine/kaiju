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
			for _, mode := range [...]struct{ tight, sides bool }{{}, {true, false}, {true, true}} {
				h := s.hull(m, mode.tight, mode.sides)
				if !ok || !h.covers(&s, m) {
					t.Fatal("rejected receiver slice")
				}
				world := h.world(m, 0)
				padded := h.world(m, 2)
				var crop casterFrusta
				crop.shadowFrusta(m, s.coverage())
				h.clip(&crop)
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
								if h.shadowHull[j][2] > 0 || p.AsVec3().Dot(point)+p[3] < 0 {
									t.Fatalf("step %d cascade %d: corner %v clipped by %v, original %v", step, i, point, p, h.shadowHull[j])
								}
							}
							for _, plane := range crop.frustum.Planes[:4] {
								if plane.Normal.Dot(point)+plane.Dot < 0 {
									t.Fatalf("step %d cascade %d: corner %v clipped by side %v", step, i, point, plane)
								}
							}
						}
					}
				}
			}
		}
	}
}

func TestShadowHullFastTurn(t *testing.T) {
	view := &RenderView{}
	key := staticShadowKey{view: view, matrix: matrix.Mat4Identity()}
	e := staticShadowEntry{key: key}
	step := matrix.Float(2*shadowPageSize) / lightDepthMapWidth
	key.matrix[12] = step
	if e.fastTurn(key) {
		t.Fatal("a single-page scroll lost its cache margin")
	}
	key.matrix[13] = -2 * step
	if !e.fastTurn(key) {
		t.Fatal("a large turn missed tighter receiver culling")
	}
	key.projection.eye[0]++
	if e.fastTurn(key) {
		t.Fatal("a translation lost its cache margin")
	}
	key.projection.eye[0]--
	key.view = &RenderView{}
	if e.fastTurn(key) {
		t.Fatal("a different view was treated as a turn")
	}
}

func TestShadowHullRoundedPages(t *testing.T) {
	m := matrix.Mat4Identity()
	s := shadowReceiverSlice{near: 1, far: 2, px: 4.8, py: 8.7, guardX: 1, guardY: 1, toLight: m}
	s.toLight[10] = -.15
	h := s.hull(m, true, true)
	if legacy := s.hull(m, true, false); legacy.tight || legacy.shadowHull == (shadowHull{}) {
		t.Fatal("default fast turn must rank page edges in the three extra slots")
	}
	if !h.covers(&s, m) {
		t.Fatal("the exact hull must include the current slice")
	}
	var crop casterFrusta
	crop.shadowFrusta(m, s.coverage())
	page := crop.frustum
	h.clip(&crop)
	for i, plane := range crop.frustum.Planes[:4] {
		if !(plane.Dot < page.Planes[i].Dot) {
			t.Fatalf("outer page %d not trimmed", i)
		}
		// Move a receiver beyond the retained axis plane while it is
		// still in the same page. Coverage alone would reuse stale depth.
		moved := s
		moved.toLight[12] -= .005 * plane.Normal[0]
		moved.toLight[13] -= .005 * plane.Normal[1]
		if moved.coverage() != s.coverage() || h.covers(&moved, m) {
			t.Fatal("invalid retention inside a boundary page")
		}
	}
	crop.padShadowProxy(m, .25)
	for i, plane := range crop.frustum.Planes[:4] {
		if plane.Dot != h.sides[i]+.25 {
			t.Fatal("proxy padding lost when merging side planes")
		}
	}
}

func TestShadowHullScroll(t *testing.T) {
	m := matrix.Mat4Identity()
	s := shadowReceiverSlice{near: 1, far: 10, px: 3, py: 4, guardX: 1, guardY: 1, toLight: m}
	h := s.hull(m, false, false)
	if h == (shadowReceiverHull{}) || !h.covers(&s, m) {
		t.Fatal("expected oblique cuts on the projected frustum")
	}
	m[12], m[13] = .25, -.25
	s.toLight = m
	if !h.covers(&s, m) {
		t.Fatal("a grid translation should preserve world coverage")
	}
	s.toLight[12] -= 100 * h.shadowHull[0][0]
	s.toLight[13] -= 100 * h.shadowHull[0][1]
	if h.covers(&s, m) {
		t.Fatal("accepted receivers outside the retained hull")
	}
	if n := testing.AllocsPerRun(100, func() {
		s.hull(m, false, false).world(m, 1)
		s.hull(m, true, false).world(m, 1)
		s.hull(m, true, true).world(m, 1)
		h.covers(&s, m)
	}); n != 0 {
		t.Fatalf("hull construction allocated %v", n)
	}
}
