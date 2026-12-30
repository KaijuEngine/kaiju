package rendering

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

func shadowReceivers(c *cascadeCameraKey, cascade int, m matrix.Mat4, size matrix.Vec2) shadowUpdate {
	s, ok := receiverSlice(c, cascade, m, size)
	if !ok {
		return shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
	}
	return s.coverage()
}

func TestShadowReceivers(t *testing.T) {
	c := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())
	c.SetProperties(22.895193, .1, 1000, 1280, 720)
	c.SetShadowDistance(128)
	light := NewLight(&GPUDevice{}, nil, nil, LightTypeDirectional)
	light.SetDirection(matrix.Vec3{-.9866, -.1478, -.0690})
	light.SetCastsShadows(true)
	lights := LightsForRender{Lights: []Light{light}}
	var capture viewLights
	eye := matrix.Vec3{572.5, 1.385, -766.5}
	for step := range 32 {
		x, z := matrix.Sin(matrix.Float(step)), matrix.Cos(matrix.Float(step))
		c.SetPositionAndLookAt(eye, eye.Add(matrix.Vec3{x, -.25, z}))
		maps := capture.captureGrid(c, lights, true).Lights[0].lightSpaceMatrix
		inv := c.View()
		inv.Inverse()
		near := c.NearPlane()
		for i, p := range c.LightFrustumCSMProjections() {
			if !capture.receiverLensMatches(i) {
				t.Fatalf("captured lens mismatch at step %d, cascade %d", step, i)
			}
			far := c.CSMCascadeDistances()[i]
			r := shadowReceivers(&capture.camera, i, maps[i], matrix.Vec2{32, 32})
			if r.w <= 0 || r.h <= 0 || r.pages() == shadowPages ||
				(r.x|r.y|r.w|r.h)%shadowPageSize != 0 {
				t.Fatalf("expected a tight, page-aligned rectangle, got %+v", r)
			}
			for _, d := range []matrix.Float{matrix.Float(near), matrix.Float(far)} {
				// All corners at an extreme subpixel offset on the smallest
				// supported target, transformed without the combined matrix.
				for _, sx := range []matrix.Float{-1.03, 1.03} {
					for _, sy := range []matrix.Float{-1.03, 1.03} {
						world := inv.TransformPoint(matrix.Vec3{sx * d / p[0], sy * d / p[5], -d})
						v := maps[i].TransformPoint(world)
						tx := int(matrix.Floor((v[0]+1)*lightDepthMapWidth/2 - .5))
						ty := int(matrix.Floor((v[1]+1)*lightDepthMapHeight/2 - .5))
						// The close opaque filter reads four texels per axis.
						if tx-1 < r.x || ty-1 < r.y || tx+2 >= r.x+r.w || ty+2 >= r.y+r.h {
							t.Fatalf("cascade %d misses PCF taps at %d,%d in %+v", i, tx, ty, r)
						}
					}
				}
			}
			tight := shadowReceivers(&capture.camera, i, maps[i], matrix.Vec2{1280, 720})
			if tight.x < r.x || tight.y < r.y || tight.x+tight.w > r.x+r.w || tight.y+tight.h > r.y+r.h {
				t.Fatalf("larger target increased jitter guard %+v -> %+v", r, tight)
			}
			near = far
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		capture.receiverLensMatches(1)
		shadowReceivers(&capture.camera, 1, capture.values[0].lightSpaceMatrix[1], matrix.Vec2{1280, 720})
	}); n != 0 {
		t.Fatalf("receiver selection allocated %g", n)
	}
	// Even on a light matrix cache hit, use this frame's viewport and
	// unjittered projection. Only the split's depth mapping may differ.
	capture.receiverProjection[8] += .01
	if capture.receiverLensMatches(1) {
		t.Fatal("accepted an off-axis receiver lens")
	}
	capture.captureGrid(c, lights, true)
	if !capture.receiverLensMatches(1) {
		t.Fatal("did not refresh the lens on a light cache hit")
	}
	capture.receiverViewport[2] = 16
	if capture.receiverLensMatches(1) {
		t.Fatal("accepted an undersized receiver viewport")
	}
}

func TestShadowTargetReceiverCoverage(t *testing.T) {
	c := cascadeCameraKey{view: matrix.Mat4Identity(), count: 1, near: 6, far: 100}
	c.splits[0] = 30
	p := &c.projections[0]
	p[0], p[5], p[8], p[9], p[11] = 11, -11, 5, .7, -1
	m := matrix.Mat4Identity()
	m[0], m[1], m[2], m[4], m[5], m[6], m[10], m[14] = .04, -.015, .005, .01, .03, .005, -.02, .2
	size := matrix.Vec2{128, 128}
	s, ok := targetReceiverSlice(&c, 0, m, size)
	if !ok || p[8] != 5 || p[9] != .7 {
		t.Fatal("failed to preserve the off-axis lens")
	}
	area := s.coverage()
	if area.w == 0 || area.h == 0 || area.pages() == shadowPages {
		t.Fatalf("expected partial coverage, got %+v", area)
	}
	for _, d := range []matrix.Float{6, 30} {
		for _, x := range []matrix.Float{-1 - 1.0/128, 1 + 1.0/128} {
			for _, y := range []matrix.Float{-1 - 1.0/128, 1 + 1.0/128} {
				v := m.TransformPoint(matrix.Vec3{d * (x + p[8]) / p[0], d * (y + p[9]) / p[5], -d})
				tx := int(matrix.Floor((v[0]+1)*lightDepthMapWidth/2 - .5))
				ty := int(matrix.Floor((v[1]+1)*lightDepthMapHeight/2 - .5))
				if tx-1 < area.x || ty-1 < area.y || tx+2 >= area.x+area.w || ty+2 >= area.y+area.h || v[2] > s.requiredDepth(m) {
					t.Fatalf("receiver %v outside filtered shadow coverage %+v", v, area)
				}
			}
		}
	}
	p[8] = matrix.FloatMax
	p[0] = .01
	if _, ok := targetReceiverSlice(&c, 0, m, size); ok {
		t.Fatal("accepted overflowing projection offset")
	}
}

func TestShadowBaseCopyRegion(t *testing.T) {
	saved := shadowUpdate{x: 256, y: 512, w: 2048, h: 1024}
	b := shadowBase{key: shadowBaseKey{area: saved}}
	for _, r := range []shadowUpdate{saved, {x: 512, y: 640, w: 128, h: 256}, {x: 2176, y: 1408, w: 128, h: 128}} {
		copy := b.copyRegion(r.rect())
		want := ((r.y-saved.y)*saved.w + r.x - saved.x) * 2
		if int(copy.BufferOffset) != want || int(copy.BufferRowLength) != saved.w ||
			int(copy.ImageOffset.X) != r.x || int(copy.ImageOffset.Y) != r.y ||
			int(copy.ImageExtent.Width) != r.w || int(copy.ImageExtent.Height) != r.h {
			t.Fatalf("incorrect D16 copy for %+v in %+v: %+v", r, saved, copy)
		}
	}
}

func TestShadowReceiverFallback(t *testing.T) {
	k := cascadeCameraKey{view: matrix.Mat4Identity(), count: 1, near: .1, far: 200, splits: [4]float32{10}}
	k.projections[0].Perspective(matrix.Deg2Rad(60), 1, .1, 10)
	var m matrix.Mat4
	m.Orthographic(-20, 20, -20, 20, .1, 100)
	full := shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
	if shadowReceivers(&k, 0, m, matrix.Vec2{1280, 720}) == full || shadowReceivers(&k, 0, m, matrix.Vec2{1280, 31}) != full {
		t.Fatal("valid test projection rejected")
	}
	for bad := range 8 {
		c, light := k, m
		switch bad {
		case 0:
			c.ortho = true
		case 1:
			c.view = matrix.Mat4{}
		case 2:
			c.splits[0] = 201
		case 3:
			c.projections[0][8] = .2
		case 4:
			c.projections[0][5] = 0
		case 5:
			light[7] = .1
		case 6:
			light[15] = 0
		case 7:
			c.view[0] = 0
		}
		if shadowReceivers(&c, 0, light, matrix.Vec2{1280, 720}) != full {
			t.Fatalf("unsupported projection %d did not fall back", bad)
		}
	}
}
