package jungle

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestResidencyAcrossTurnsAndTranslations(t *testing.T) {
	c := Camera{Width: 1280, Height: 720, Near: .1, Far: 70, VerticalFOV: 52}
	eye := matrix.Vec3{572, 1, -766}
	w := c.Residency(eye, 5, 18)
	if !w.Contains(eye.Add(matrix.Vec3{3, 4, 0})) || w.Contains(eye.Add(matrix.Vec3{3, 4, .2})) {
		t.Fatal("residency radius changed by culling slack")
	}
	m := Mesh{Low: matrix.Vec3{-.2, -.1, -.4}, High: matrix.Vec3{.8, .5, .3}, Triangles: 8000,
		Placements: 4*residencyBlockSize + 17, Sections: []Section{{Triangles: 7000}, {Triangles: 1000}, {}}}
	local := geometry.AABBFromMinMax(m.Low, m.High)
	models := make([]matrix.Mat4, m.Placements)
	for i := range models {
		angle := matrix.Float(i) * .23
		d := matrix.Float(i%107) * .87
		if i < residencyBlockSize {
			d += 500 // Entirely outside, becomes visible after relocation.
			angle = 0
		}
		models[i] = matrix.Mat4Identity()
		models[i][0] = -1
		models[i][4] = .3
		models[i][5] = .03 + matrix.Float(i%17)*.1
		x := eye.Add(matrix.Vec3{d * matrix.Sin(angle), matrix.Float(i%9) - 4, d * matrix.Cos(angle)})
		copy(models[i][12:15], x[:])
	}
	single := m
	single.Placements = 1
	idx := NewResidencyIndex([]Mesh{m, single, {}}, [][]matrix.Mat4{models, models[:1], nil})
	var tiers []InstanceTier
	for _, at := range []matrix.Vec3{eye, eye.Add(matrix.Vec3{0, 0, 530}), eye} {
		window := c.Residency(at, 5, 18)
		var n int
		tiers, n = idx.SplitTiers(0, window, tiers)
		resident := make(map[matrix.Mat4]bool)
		for i, group := range tiers {
			if group.CastsShadow != (i%2 == 1) {
				t.Fatal("unexpected caster ordering")
			}
			for _, model := range group.Models {
				if casts, ok := resident[model]; ok && casts != group.CastsShadow {
					t.Fatal("caster classification differed across levels")
				}
				resident[model] = group.CastsShadow
			}
		}
		if n != len(resident) || n == 0 || n >= len(models) {
			t.Fatalf("staged %d of %d, found %d unique", n, len(models), len(resident))
		}
		for i := range 19 {
			a := matrix.Float(i) * .37
			pos := at.Add(matrix.Vec3{3 * matrix.Cos(a), 4, 3 * matrix.Sin(a)})
			c.Path = []Pose{{Eye: pos, Forward: matrix.Vec3{matrix.Cos(a), 0, -matrix.Sin(a)}, Up: matrix.Vec3Up()}}
			frustum := c.Frustum(0)
			want, got := 0, 0
			for _, model := range models {
				box := local.Transform(model)
				if box.IntersectsFrustum(frustum) {
					want += 2
				}
				if box.Center.Distance(pos) <= 18+box.Extent.Length() && !resident[model] {
					t.Fatal("missing off-camera caster")
				}
			}
			// Apply the renderer's per-pose half-open detail test to every
			// staged placement. Each visible section should survive exactly once.
			for _, group := range tiers {
				for _, model := range group.Models {
					box := local.Transform(model)
					d2 := box.Center.Subtract(pos).LengthSquared()
					r2 := box.Extent.LengthSquared() * window.scale * window.scale
					if r2 < group.MinPixels*group.MinPixels*d2 || (group.MaxPixels != 0 && r2 >= group.MaxPixels*group.MaxPixels*d2) {
						continue
					}
					if box.IntersectsFrustum(frustum) {
						got += 2
					}
				}
			}
			if full := idx.VisibleSections(frustum); got != want || full != want {
				t.Fatalf("view %d from %v: tiers %d full %d reference %d", i, at, got, full, want)
			}
		}
	}
	f := c.Frustum(0)
	if n := testing.AllocsPerRun(100, func() {
		tiers, _ = idx.SplitTiers(0, w, tiers)
		idx.VisibleSections(f)
	}); n != 0 {
		t.Fatalf("steady selector allocated %g objects", n)
	}
}

func TestResidencyOffscreenCasterBeyondCameraFar(t *testing.T) {
	c := Camera{Width: 200, Height: 200, VerticalFOV: 90, Near: .1, Far: 10}
	m := Mesh{Low: matrix.Vec3{-.6, -.8, 0}, High: matrix.Vec3{.6, .8, 0}, Triangles: 100, Placements: 2}
	near, far := matrix.Mat4Identity(), matrix.Mat4Identity()
	near[14], far[14] = 30, 90
	idx := NewResidencyIndex([]Mesh{m}, [][]matrix.Mat4{{near, far}})
	tiers, n := idx.SplitTiers(0, c.Residency(matrix.Vec3Zero(), 2, 28), nil)
	if n != 1 || len(tiers[1].Models) != 1 || tiers[1].Models[0] != near {
		t.Fatalf("unexpected offscreen caster: %+v", tiers)
	}
}
