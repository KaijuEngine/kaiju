package rendering

import (
	"os"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/rendering/scene_visibility"
)

func casterStrips() [4]shadowUpdate {
	const w, h, s = lightDepthMapWidth, lightDepthMapHeight, shadowPageSize
	return [4]shadowUpdate{
		{w: s, h: h}, {x: w - s, w: s, h: h},
		{w: w, h: s}, {y: h - s, w: w, h: s},
	}
}

func TestShadowCasterFrustum(t *testing.T) {
	rotation := matrix.Mat4LookAt(matrix.Vec3Zero(), matrix.Vec3{1, -2, 3}, matrix.Vec3Up())
	var proj matrix.Mat4
	proj.Orthographic(-20, 20, -20, 20, -70, 20)
	m := matrix.Mat4Multiply(rotation, proj)
	inv := m
	inv.Inverse()
	var full geometry.Frustum
	full.ExtractPlanes(m)
	full.Planes[4].Dot = 1 + m[14] // Include the upstream caster margin.
	if shadowCasterFrustum(m, shadowUpdate{}) != full {
		t.Fatal("full draw must use the entire cascade")
	}
	for axis, u := range casterStrips() {
		f := shadowCasterFrustum(m, u)
		if f.Planes[4] != full.Planes[4] || f.Planes[5] != full.Planes[5] {
			t.Fatal("partial update changed the caster depth interval")
		}
		for _, depth := range []matrix.Float{0.001, 0.5, 0.999} {
			// Construct a point immediately inside the dirty strip in
			// framebuffer coordinates, then move it just beyond the edge.
			pos := matrix.Vec3{0, 0, depth}
			coord := &pos[axis/2]
			sign := matrix.Float(-1)
			if axis%2 == 1 {
				sign = 1
			}
			visible := func(offset, halfWidth matrix.Float) bool {
				*coord = sign * (1 - 2*(shadowPageSize+offset)/lightDepthMapWidth)
				box := geometry.AABBFromWidth(inv.TransformPoint(pos), halfWidth)
				return box.IntersectsFrustum(f)
			}
			if !visible(-.5, 0) || !visible(1, 0) || !visible(8, .1) || visible(8, 0) {
				t.Fatalf("wrong strip or missing guard at side %d, depth %g", axis, depth)
			}
		}
		if n := testing.AllocsPerRun(100, func() { _ = shadowCasterFrustum(m, u) }); n != 0 {
			t.Fatalf("cropping shadow frustum allocated %g times", n)
		}
	}
}

func TestShadowCasterFeedback(t *testing.T) {
	g := &GPUDevice{}
	v, other := &RenderView{}, &RenderView{}
	slot := &g.static.shadows[0]
	var full, strip, staticRetired staticInstanceFrame
	full.batch.Words = make([]uint32, 16)
	strip.batch.Words = make([]uint32, 16)
	for _, f := range []*staticInstanceFrame{&full, &strip} {
		f.batch.Words[3], f.batch.Words[6] = 10, 100
	}
	full.batch.Words[11], strip.batch.Words[11] = 80, 4
	slot.begin(1, false)
	sample := func() {
		slot.track(v, &full, false)
		slot.track(v, &strip, true)
		slot.track(other, &full, true)
		slot.track(v, &staticRetired, true)
		g.geometry.frame = slot.frame + 1
		g.static.feedbackFrame = slot.begin(g.geometry.frame, true)
		var stats GeometryStats
		g.collectShadowFeedback(v, &stats)
		if stats.ShadowFrame != stats.ShadowFeedbackFrame+1 ||
			stats.ShadowFullCandidates != 100 || stats.ShadowFullVisible != 80 ||
			stats.ShadowStripCandidates != 100 || stats.ShadowStripVisible != 4 {
			t.Fatal("incorrect submitted caster counts", stats)
		}
	}
	if n := testing.AllocsPerRun(100, sample); n != 0 {
		t.Fatalf("caster feedback allocated %g times", n)
	}
	slot.track(v, &full, false)
	if slot.begin(slot.frame+1, false) != 0 {
		t.Fatal("read unsubmitted work")
	}
	g.static.feedbackFrame = slot.begin(slot.frame+1, true)
	var stats GeometryStats
	g.collectShadowFeedback(v, &stats)
	if stats.ShadowFullCandidates != 0 || stats.ShadowStripCandidates != 0 {
		t.Fatal("cached frame inherited stale caster counts")
	}
}

func TestShadowCasterStripsVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for live caster rejection")
	}
	spv, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/spv/scene_cells.comp.spv")
	if err != nil {
		t.Fatal(err)
	}
	const side = lightDepthMapWidth / shadowPageSize
	// One tiny caster centered in every page. Each edge update should
	// compact exactly one row or column of this grid.
	idx, err := scene_visibility.BuildFrom(side*side, func(i int) scene_visibility.Placement {
		return scene_visibility.Placement{Center: matrix.Vec3{matrix.Float(2*(i%side)+1)/side - 1, matrix.Float(2*(i/side)+1)/side - 1, .5}}
	})
	if err != nil {
		t.Fatal(err)
	}
	poses := make([]geometry.Frustum, 4)
	for i, u := range casterStrips() {
		poses[i] = shadowCasterFrustum(matrix.Mat4Identity(), u)
	}
	batches, err := idx.DrawBatches(poses, func(uint32) scene_visibility.DrawGeometry { return scene_visibility.DrawGeometry{IndexCount: 3} }, 20)
	if err != nil {
		t.Fatal(err)
	}
	view := idx.NewView()
	for b := range batches {
		if err := offscreen.Run(spv, b.Words, b.GroupsX, b.GroupsY); err != nil {
			t.Fatal(err)
		}
		for i, f := range poses {
			n, err := b.Compare(i, view.Cull(f))
			if err != nil {
				t.Fatal(err)
			}
			if n != side || b.Words[b.CommandOffset(i)+1] != side {
				t.Fatalf("side %d compacted %d casters, want %d", i, n, side)
			}
		}
	}
}
