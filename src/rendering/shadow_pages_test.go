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

func TestFencedShadowStripRepair(t *testing.T) {
	for _, ring := range []bool{false, true} {
		base := staticShadowKey{paged: true, ring: ring, matrix: matrix.Mat4Identity()}
		next := base
		next.matrix[12] += .0625
		check := func() {
			e := staticShadowEntry{key: base, frame: 627, stable: maxFramesInFlight}
			// Replay the far cascade's observed three-slot feedback sequence.
			run := func(frame uint64, pending, upload, hit bool, want shadowUpdate) {
				k := next
				k.refining = pending
				got, area := e.selectUpdate(k, frame, frame-3, shadowChanges{}, true, upload)
				if got != hit || area != want || e.key != k || e.frame != frame {
					t.Fatalf("frame %d ring=%v hit=%v update=%+v, want %v %+v", frame, ring, got, area, hit, want)
				}
			}
			shift := shadowUpdate{dx: shadowPageSize, w: shadowPageSize, h: lightDepthMapHeight}
			local := shadowUpdate{w: shadowPageSize, h: lightDepthMapHeight}
			run(628, false, false, false, shift)
			run(629, false, false, true, shadowUpdate{})
			run(630, false, false, true, shadowUpdate{})
			run(631, true, true, false, local)
			run(632, true, false, true, shadowUpdate{})
			run(633, true, false, true, shadowUpdate{})
			// Another unresolved layer of detail must issue a new selection
			// even if the last frame did not upload anything.
			run(634, true, false, false, local)
			run(635, true, false, true, shadowUpdate{})
			run(636, true, false, true, shadowUpdate{})
			run(637, false, false, true, shadowUpdate{})
			run(638, false, false, true, shadowUpdate{})
		}
		if n := testing.AllocsPerRun(100, check); n != 0 {
			t.Fatalf("warmed strip repair allocated %g times", n)
		}
	}
}

func TestShadowStripRepairRejectsUncertainCoverage(t *testing.T) {
	base := staticShadowKey{paged: true, matrix: matrix.Mat4Identity()}
	for _, mode := range []string{"older", "newer", "unknown", "diagonal", "cpu", "evicted", "damage",
		"moved", "skipped", "disabled", "uploadedWhileWaiting", "unorderedWhileWaiting"} {
		e := staticShadowEntry{key: base, frame: 20, stable: maxFramesInFlight}
		k := base
		k.matrix[13] -= .0625
		if mode == "diagonal" {
			k.matrix[12] += .0625
		}
		if hit, u := e.selectUpdate(k, 21, 18, shadowChanges{}, true, false); hit || u.dy != -shadowPageSize {
			t.Fatal("missing initial scroll")
		}
		for frame := uint64(22); frame < 24; frame++ {
			if hit, _ := e.selectUpdate(k, frame, frame-3, shadowChanges{}, true, false); !hit {
				t.Fatal("unexpected cache miss")
			}
		}
		k.refining = true
		frame, completed := uint64(24), uint64(21)
		var changes shadowChanges
		switch mode {
		case "older":
			completed--
		case "newer":
			completed++
		case "unknown":
			completed = 0
		case "cpu":
			changes.cpuPending = true
		case "evicted":
			k.evictions++
		case "damage":
			k.boundsRevision++
		case "moved":
			k.matrix[13] -= .0625
		case "skipped":
			frame++
		case "uploadedWhileWaiting", "unorderedWhileWaiting":
			want := shadowUpdate{y: lightDepthMapHeight - shadowPageSize, w: lightDepthMapWidth, h: shadowPageSize}
			if hit, u := e.selectUpdate(k, frame, completed, changes, true, true); hit || u != want {
				t.Fatalf("expected local repair of bottom edge, got %+v", u)
			}
			frame++
			completed++
			if mode == "unorderedWhileWaiting" {
				completed++
			}
		}
		if hit, u := e.selectUpdate(k, frame, completed, changes, mode != "disabled", mode != "unorderedWhileWaiting"); hit || u != (shadowUpdate{}) || e.patch.frame != 0 {
			t.Errorf("%s: expected full redraw, got hit=%v update=%+v", mode, hit, u)
		}
	}
}

func TestShadowGridPagePhases(t *testing.T) {
	// Move equally sized slices through one page in single-texel steps.
	// Each cascade must cross exactly once, on a different step, without
	// changing the texel lattice or losing the two-texel filtering margin.
	var grid shadowGrid
	var last [MaxCascades]matrix.Mat4
	var crossings [MaxCascades]int
	const sphere = (lightDepthMapWidth - shadowPageSize - 4) / 2
	for step := 0; step <= shadowPageSize; step++ {
		moved := false
		for i := range MaxCascades {
			center := matrix.Vec4{matrix.Float(step), 0, 0, 1}
			m := grid.cascade(i, matrix.Mat4Identity(), center, sphere)
			tx := m[12] * (lightDepthMapWidth / 2)
			if tx != matrix.Round(tx) || matrix.Abs(tx+center[0]) > shadowPageSize/2 {
				t.Fatalf("cascade %d step %d invalid snap %v", i, step, tx)
			}
			if step > 0 && m != last[i] {
				if moved || shadowStrip(staticShadowKey{matrix: last[i]}, staticShadowKey{matrix: m}).dx != -shadowPageSize {
					t.Fatalf("coincident or unaligned crossing at step %d", step)
				}
				moved = true
				crossings[i]++
			}
			last[i] = m
		}
	}
	for i, count := range crossings {
		if count != 1 {
			t.Fatalf("cascade %d crossed %d times", i, count)
		}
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
			for _, z := range []matrix.Float{matrix.Float(near), matrix.Float(splits[i])} {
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
