package rendering

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
)

func shadowReceiverDepth(c *cascadeCameraKey, cascade int, m matrix.Mat4, size matrix.Vec2) matrix.Float {
	s, ok := receiverSlice(c, cascade, m, size)
	if !ok {
		return 0
	}
	return s.requiredDepth(m)
}

func TestShadowReceiverDepth(t *testing.T) {
	eye := matrix.Vec3{572.5, 1.385, -766.5}
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, eye)
	cam.SetProperties(22.895193, .1, 1000, 1280, 720)
	cam.SetShadowDistance(128)
	light := NewLight(&GPUDevice{}, nil, nil, LightTypeDirectional)
	light.SetDirection(matrix.Vec3{-.9866, -.1478, -.0690})
	light.SetCastsShadows(true)
	lights := LightsForRender{Lights: []Light{light}}
	var capture viewLights
	size := matrix.Vec2{32, 64}
	for step := range 32 {
		x, z := matrix.Sin(matrix.Float(step)), matrix.Cos(matrix.Float(step))
		cam.SetPositionAndLookAt(eye, eye.Add(matrix.Vec3{x, -.25, z}))
		maps := capture.captureGrid(cam, lights, true).Lights[0].lightSpaceMatrix
		inv := cam.View()
		inv.Inverse()
		near := cam.NearPlane()
		for i, p := range cam.LightFrustumCSMProjections() {
			far := cam.CSMCascadeDistances()[i]
			slice, ok := receiverSlice(&capture.camera, i, maps[i], size)
			lo, hi := slice.span(2)
			limit := shadowReceiverDepth(&capture.camera, i, maps[i], size)
			if !ok || limit < hi || limit > 1 || limit*32 != matrix.Ceil(limit*32) || limit-hi > .032 {
				t.Fatalf("invalid depth range %g..%g, limit %g", lo, hi, limit)
			}
			for _, depth := range []matrix.Float{matrix.Float(near), matrix.Float(far)} {
				for _, sx := range []matrix.Float{-1, 1} {
					for _, sy := range []matrix.Float{-1, 1} {
						world := inv.TransformPoint(matrix.Vec3{sx * (1 + 1/size[0]) * depth / p[0], sy * (1 + 1/size[1]) * depth / p[5], -depth})
						z := maps[i].TransformPoint(world)[2]
						if z < lo-.00002 || z > hi+.00002 || z > limit {
							t.Fatalf("step %d cascade %d corner %g outside %g..%g or beyond %g", step, i, z, lo, hi, limit)
						}
					}
				}
			}
			near = far
		}
	}
	if n := testing.AllocsPerRun(100, func() { shadowReceiverDepth(&capture.camera, 1, capture.values[0].lightSpaceMatrix[1], size) }); n != 0 {
		t.Fatalf("depth query allocated %g", n)
	}
}

func TestShadowDepthRounding(t *testing.T) {
	c := cascadeCameraKey{view: matrix.Mat4Identity(), count: 1, near: 1, far: 16, splits: [4]float32{8}}
	c.projections[0].Perspective(matrix.Deg2Rad(60), 1, 1, 8)
	m := matrix.Mat4Identity()
	m[10] = -1. / 16
	size := matrix.Vec2{1280, 720}
	for _, tc := range []struct{ offset, want matrix.Float }{
		{0, 17. / 32}, {-1. / 65535, 17. / 32}, {-.005, .5}, {.5, 1}, {1, 1},
	} {
		m[14] = tc.offset
		got := shadowReceiverDepth(&c, 0, m, size)
		if got != tc.want {
			t.Fatalf("offset %g gave %g, want %g", tc.offset, got, tc.want)
		}
	}
	slice, ok := receiverSlice(&c, 0, m, size)
	if _, hi := slice.span(2); !ok || hi != 1.5 {
		t.Fatalf("unclipped range ended at %g", hi)
	}
	if shadowReceiverDepth(nil, 0, m, size) != 0 || shadowReceiverDepth(&c, 0, m, matrix.Vec2{}) != 0 ||
		shadowReceiverDepth(&c, 1, m, size) != 0 {
		t.Fatal("invalid camera used for culling")
	}
	c.projections[0][8] = .25
	if shadowReceiverDepth(&c, 0, m, size) != 0 {
		t.Fatal("accepted unsupported lens")
	}
}

func TestShadowDepthRetention(t *testing.T) {
	m := matrix.Mat4Identity()
	s := shadowReceiverSlice{near: 1, far: 8, px: 1, py: 1, guardX: 1, guardY: 1, toLight: m}
	s.toLight[10] = -1.0 / 16
	cut, normal := s.volume(m, true), s.volume(m, false)
	if normal.end != cut.end+2.0/32 || !cut.covers(&s, m) {
		t.Fatalf("cut %+v, normal %+v", cut, normal)
	}
	s.toLight[14] += 1.0 / 32
	if cut.covers(&s, m) || !normal.covers(&s, m) {
		t.Fatal("camera crossed the cut's receiver limit")
	}
	s.toLight[14] += 2.0 / 32
	if normal.covers(&s, m) || !(shadowDepthVolume{}).covers(&s, m) {
		t.Fatal("growth beyond retained depth")
	}
	s.toLight[14] = -.25
	if !normal.covers(&s, m) {
		t.Fatal("contracting receiver invalidated the cache")
	}
}

func TestShadowDepthPlanes(t *testing.T) {
	m := matrix.Mat4Identity()
	m[14] = .25
	var full casterFrusta
	full.shadowFrusta(m, shadowUpdate{})
	for _, tc := range []struct {
		z, pad  matrix.Float
		visible bool
	}{
		{-.3, 0, false}, {-.3, .06, true}, {-.25, 0, true}, {0, 0, true},
		{.25, 0, true}, {.3, 0, false}, {.3, .06, true}, {.8, 10, false},
	} {
		k := full
		k.limitShadowDepth(m, .5, tc.pad)
		b := geometry.AABBFromWidth(matrix.Vec3{0, 0, tc.z}, .001)
		if b.IntersectsFrustum(k.frustum) != tc.visible {
			t.Fatalf("failed case %+v", tc)
		}
	}
	for _, limit := range []matrix.Float{0, -1, 2} {
		k := full
		k.limitShadowDepth(m, limit, 0)
		if k != full {
			t.Fatalf("invalid limit %g clipped caster", limit)
		}
	}
}

func TestShadowDepthPipeline(t *testing.T) {
	s := Shader{pipelineInfo: &ShaderPipelineDataCompiled{}}
	p := s.pipelineInfo
	p.DepthStencil = ShaderPipelineDepthStencilCompiled{DepthTestEnable: true, DepthWriteEnable: true, DepthCompareOp: gpu_enums.CompareOpLess}
	for _, name := range []string{"depth", "depth_masked"} {
		s.data.Vertex, s.data.Fragment = name+".vert.spv", name+".frag.spv"
		if !s.clipsShadowDepth() {
			t.Fatalf("rejected %s", name)
		}
	}
	p.Rasterization.DepthClampEnable = true
	if s.clipsShadowDepth() {
		t.Fatal("accepted depth clamp")
	}
	p.Rasterization.DepthClampEnable = false
	p.Rasterization.DepthBiasEnable = true
	if s.clipsShadowDepth() {
		t.Fatal("accepted depth bias")
	}
	p.Rasterization.DepthBiasEnable = false
	s.data.Fragment = "custom.frag.spv"
	if s.clipsShadowDepth() {
		t.Fatal("accepted custom depth")
	}
}
