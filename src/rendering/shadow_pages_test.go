package rendering

import (
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"testing"
)

func TestShadowPageRegions(t *testing.T) {
	base := staticShadowKey{paged: true, matrix: matrix.Mat4Identity()}
	for _, want := range []shadowUpdate{
		{128, 0, 0, 0, 128, 4096}, {-256, 0, 3840, 0, 256, 4096},
		{0, 128, 0, 0, 4096, 128}, {0, -384, 0, 3712, 4096, 384},
	} {
		next := base
		next.matrix[12], next.matrix[13] = matrix.Float(want.dx)/2048, matrix.Float(want.dy)/2048
		e := staticShadowEntry{key: base, frame: 10, stable: maxFramesInFlight}
		if hit, u := e.update(next, 11); hit || u != want {
			t.Fatalf("got %v %v want %v", hit, u, want)
		}
		if hit, _ := e.update(next, 12); !hit {
			t.Fatal("retained pages not reused")
		}
		if n := testing.AllocsPerRun(100, func() {
			e.update(base, e.frame+1)
			e.update(next, e.frame+1)
		}); n != 0 {
			t.Fatalf("page crossing allocated %v", n)
		}
	}
	next := base
	next.matrix[12] = .0625
	for i := 0; i < 12; i++ {
		k := next
		e := staticShadowEntry{key: base, frame: 10, stable: maxFramesInFlight}
		switch i {
		case 0:
			k.matrix[13] = .0624 // off-grid diagonal
		case 1:
			k.matrix[14] += .01
		case 2:
			k.matrix[0] *= 2
		case 3:
			k.matrix[12] = 2
		case 4:
			k.matrix[12] += .0001
		case 5:
			k.revision++
		case 6:
			k.descriptors++
		case 7:
			k.evictions++
		case 8:
			k.projection.eye[1]++
		case 9:
			k.view = &RenderView{}
		case 10:
			e.frame--
		case 11:
			e.stable--
		}
		if hit, u := e.update(k, 11); hit || u != (shadowUpdate{}) {
			t.Fatalf("unsafe reuse case %d: %v %v", i, hit, u)
		}
	}
}

func TestContinuousCameraMotionWarmsShadowCache(t *testing.T) {
	var entry staticShadowEntry
	key := staticShadowKey{paged: true, matrix: matrix.Mat4Identity()}
	const step = matrix.Float(2*shadowPageSize) / lightDepthMapWidth
	for cycle := range 2 {
		// Start moving immediately, then keep moving through an explicit
		// invalidation. Neither pass gets a stationary frame to warm up.
		key.revision++
		for i := range maxFramesInFlight + 3 {
			key.matrix[12] += step
			if cycle != 0 {
				key.matrix[13] -= step
			}
			hit, u := entry.update(key, entry.frame+1)
			want := 0
			if i >= maxFramesInFlight {
				want = lightDepthMapHeight / shadowPageSize
				if cycle != 0 {
					want += lightDepthMapWidth/shadowPageSize - 1
				}
			}
			if hit || u.pages() != want || entry.key != key {
				t.Fatalf("cycle %d step %d: hit=%v update=%+v, want %d pages", cycle, i, hit, u, want)
			}
		}
	}
}

func TestPagedShadowFeedback(t *testing.T) {
	k := staticShadowKey{paged: true, matrix: matrix.Mat4Identity()}
	e := staticShadowEntry{key: k, frame: 10, stable: maxFramesInFlight}
	k.refining = true
	for range 4 {
		k.matrix[12] += .0625
		if hit, u := e.update(k, e.frame+1); hit || u.w != 0 {
			t.Fatal("pending refinement must force a fresh shadow cut")
		}
	}
	k.refining = false
	if hit, _ := e.update(k, e.frame+1); !hit {
		t.Fatal("a resolved cut should keep warmed streams")
	}
	k.projection.eye[0] += 4
	if hit, u := e.update(k, e.frame+1); hit || u.w != 0 {
		t.Fatal("new anchor must refresh the entire map")
	}
	if hit, _ := e.update(k, e.frame+1); !hit {
		t.Fatal("changing the anchor restarted stream warmup")
	}
}

func TestShadowGridCoverageAndLOD(t *testing.T) {
	c := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())
	c.SetProperties(22.895193, .1, 1000, 1280, 720)
	c.SetShadowDistance(128)
	light := NewLight(&GPUDevice{}, nil, nil, LightTypeDirectional)
	light.SetDirection(matrix.Vec3{-.9866, -.1478, -.0690})
	light.SetCastsShadows(true)
	lights := LightsForRender{Lights: []Light{light}}
	var capture viewLights
	start := matrix.Vec3{572.5, 1.385, -766.5}
	var previous [cubeMapSides]matrix.Mat4
	crossings := 0
	for step := range 101 {
		eye := start.Add(matrix.Vec3{0, 0, -matrix.Float(step) * .02})
		c.SetPositionAndLookAt(eye, eye.Add(matrix.Vec3{-.626, -.011, -.78}))
		current := capture.captureGrid(c, lights, true).Lights[0].lightSpaceMatrix
		if capture.shadowGrid.eye != start {
			t.Fatal("changed LOD anchor for a small motion")
		}
		inv := c.View()
		inv.Inverse()
		splits, near := c.CSMCascadeDistances(), c.NearPlane()
		for i, p := range c.LightFrustumCSMProjections() {
			m := current[i]
			if step != 0 && m != previous[i] {
				a, b := staticShadowKey{matrix: previous[i]}, staticShadowKey{matrix: m}
				if shadowStrip(a, b).w != 0 {
					crossings++
				}
			}
			for _, z := range []matrix.Float{near, splits[i]} {
				for _, x := range []matrix.Float{-1, 1} {
					for _, y := range []matrix.Float{-1, 1} {
						pos := inv.TransformPoint(matrix.Vec3{x * z / p[0], y * z / p[5], -z})
						clip := m.TransformPoint(pos)
						if matrix.Abs(clip[0]) >= 1 || matrix.Abs(clip[1]) >= 1 || clip[2] < 0 || clip[2] > 1 {
							t.Fatalf("step %d cascade %d clipped corner %v", step, i, clip)
						}
					}
				}
			}
			near = splits[i]
		}
		previous = current
	}
	if crossings == 0 {
		t.Fatal("motion did not cross any shadow page")
	}
	c.SetPositionAndLookAt(matrix.Vec3Zero(), matrix.Vec3Forward())
	capture.captureGrid(c, lights, true)
	if capture.shadowGrid.eye != matrix.Vec3Zero() {
		t.Fatal("retained old LOD anchor across a camera cut")
	}
	if n := testing.AllocsPerRun(100, func() { capture.captureGrid(c, lights, true) }); n != 0 {
		t.Fatalf("warmed grid allocated %v", n)
	}
	legacy := capture.capture(c, lights).Lights[0].lightSpaceMatrix
	var independent viewLights
	if legacy != independent.capture(c, lights).Lights[0].lightSpaceMatrix {
		t.Fatal("disabling grid left stale light matrices")
	}
}
