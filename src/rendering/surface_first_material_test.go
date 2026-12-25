//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"sync/atomic"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
)

func firstMaterialFixture(t *testing.T) *referenceFixture {
	t.Helper()
	f := newReferenceFixture(t)
	for i, m := range f.meshes {
		f.scene.objects[i].model = matrix.Mat4Identity()
		for k := range m.rayUV {
			m.rayUV[k] = matrix.Vec2{matrix.Float(k)*.375 - .5, matrix.Float(k) * .25}
		}
		m.captureCorners(m.chartSource)
	}
	mat := &f.scene.objects[1].material
	mat.tint = matrix.Vec3{.83, .21, .6}
	mat.orm = newRayImage(1, 2, []byte{10, 20, 192, 255, 32, 34, 111, 255})
	mat.strength = 2.5
	mat.emission = newRayImage(1, 2, []byte{255, 128, 0, 255, 64, 128, 200, 255})
	for _, p := range f.scene.objects {
		for _, img := range []*rayImage{p.material.base, p.material.orm, p.material.emission} {
			if img != nil && img.rawWrite == nil {
				img.rawWrite = new(atomic.Bool)
			}
		}
	}
	return f
}

func TestSurfaceFirstMaterialParity(t *testing.T) {
	f := firstMaterialFixture(t)
	// Shared mesh and shared images. A different tint on the last instance
	// must not change either of its siblings.
	for _, x := range []matrix.Float{4, 8} {
		p := f.scene.objects[1]
		p.model.Translate(matrix.Vec3{x, 1, 0})
		if x == 8 {
			p.material.tint[1] = .97
		}
		f.scene.objects = append(f.scene.objects, p)
		f.meshes = append(f.meshes, p.mesh)
	}
	expected, donors, err := f.scene.triangles()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range f.meshes {
		m.corners = nil
	}
	// Cover the second source of original vertex paint.
	m := f.meshes[1]
	m.chartVertices = make([]gpuVertex, len(m.chartSource))
	copyGPUVertices(m.chartVertices, m.chartSource)
	m.chartSource = nil
	faces, materials, err := f.scene.firstHitInputs(f.meshes)
	if err != nil || len(materials) != len(donors) || !slices.Equal(faces, expected) {
		t.Fatalf("first-hit geometry or material coverage changed: %v", err)
	}
	if materials[1].Material != materials[3].Material || materials[1].Material == materials[5].Material ||
		materials[1].Material.Base != materials[5].Material.Base || materials[1].Material.Emission != materials[5].Material.Emission {
		t.Fatal("lost material identity or tile sharing")
	}
	for i, d := range donors {
		for _, b := range []matrix.Vec2{{}, {1, 0}, {0, 1}, {.21, .345}, {.55, .3}} {
			u, v := b[0], b[1]
			rho, em := materials[i].Sample(u, v)
			if rho != d.reflectance(u, v) || em != d.emitted(u, v) {
				t.Fatalf("face %d bary %v first-hit %v/%v differs from PBR %v/%v", i, b, rho, em, d.reflectance(u, v), d.emitted(u, v))
			}
		}
	}
	if _, err = firsthit.Prepare(faces, materials, []firsthit.Query{{Face: 6, U: .3, V: .2}}); err != nil {
		t.Fatal(err)
	}
}

func TestSurfaceFirstMaterialOriginal(t *testing.T) {
	f := firstMaterialFixture(t)
	p := &f.scene.objects[1]
	original := p.mesh
	p.mesh = &skySurface{} // virtual proxy has neither the topology nor the attributes
	p.source = &virtualMesh{original: &Mesh{sky: original}, sourceTriangles: 2}
	if _, _, err := f.scene.firstHitInputs([]*skySurface{f.meshes[0], p.mesh}); err == nil {
		t.Fatal("accepted virtual proxy")
	}
	original.indices = slices.Repeat(original.indices, 2049)
	original.corners = nil
	if _, _, err := f.scene.firstHitInputs(f.meshes); err == nil {
		t.Fatal("accepted truncated source count")
	}
	p.source.sourceTriangles = 4098
	faces, materials, err := f.scene.firstHitInputs(f.meshes)
	if err != nil || len(faces) != 4099 || len(materials) != 4099 || materials[4098].Paint != materials[2].Paint {
		t.Fatalf("lost paint past earlier triangle limit: %v", err)
	}
	if _, err := firsthit.PackMaterials(materials); err != nil {
		t.Fatal(err)
	}
}

func TestSurfaceFirstMaterialRevision(t *testing.T) {
	f := firstMaterialFixture(t)
	c := &surfaceCapture{surfaceSnapshotGI: *f.scene}
	old := c.snapshot()
	_, a, err := old.firstHitInputs(f.meshes)
	if err != nil {
		t.Fatal(err)
	}
	oldPixels := slices.Clone(a[1].Material.Emission.Pixels)
	img := c.objects[1].material.emission
	c.objects[1].material.emission = img.updated([]stagedImageWrite{{
		GPUImageWriteRequest: GPUImageWriteRequest{Region: matrix.Vec4i{0, 0, 1, 1}, Pixels: []byte{40, 30, 20, 255}},
	}})
	current := c.snapshot()
	_, b, err := current.firstHitInputs(f.meshes)
	if err != nil || current == old || !slices.Equal(oldPixels, a[1].Material.Emission.Pixels) ||
		slices.Equal(oldPixels, b[1].Material.Emission.Pixels) {
		t.Fatalf("owner-aware image update corrupted the old snapshot or reused old data: %v", err)
	}
	img.rawWrite.Store(true)
	for _, s := range []*surfaceSnapshotGI{old, current} {
		if _, _, err = s.firstHitInputs(f.meshes); err == nil || !s.staleDonor() {
			t.Fatal("accepted an untracked write on a shared image allocation")
		}
	}
}

func TestSurfaceFirstMaterialRejectsMissingInputs(t *testing.T) {
	for name, edit := range map[string]func(*referenceFixture){
		"nil":               func(f *referenceFixture) { f.scene = nil },
		"failure":           func(f *referenceFixture) { f.scene.failure = "incomplete" },
		"skipped":           func(f *referenceFixture) { f.scene.skipped = 1 },
		"wrong mesh":        func(f *referenceFixture) { f.meshes[1] = f.meshes[0] },
		"missing placement": func(f *referenceFixture) { f.meshes = f.meshes[:1] },
		"missing UV":        func(f *referenceFixture) { f.meshes[1].rayUV = nil },
		"missing paint":     func(f *referenceFixture) { f.meshes[1].chartSource = nil },
		"bad index":         func(f *referenceFixture) { f.meshes[1].indices[1] = ^uint32(0) },
		"missing base":      func(f *referenceFixture) { f.scene.objects[1].material.base = nil },
		"missing ORM":       func(f *referenceFixture) { f.scene.objects[1].material.orm = nil },
		"missing emission":  func(f *referenceFixture) { f.scene.objects[1].material.emission = nil },
		"missing tracking":  func(f *referenceFixture) { f.scene.objects[1].material.orm.rawWrite = nil },
		"stale base":        func(f *referenceFixture) { f.scene.objects[1].material.base.rawWrite.Store(true) },
		"stale ORM":         func(f *referenceFixture) { f.scene.objects[1].material.orm.rawWrite.Store(true) },
		"resampled":         func(f *referenceFixture) { f.scene.objects[1].material.emission.sourceHeight = 256 },
		"short image":       func(f *referenceFixture) { f.scene.objects[1].material.base.pixels = nil },
	} {
		t.Run(name, func(t *testing.T) {
			f := firstMaterialFixture(t)
			edit(f)
			if faces, mat, err := f.scene.firstHitInputs(f.meshes); err == nil || faces != nil || mat != nil {
				t.Fatal("accepted incomplete donor capture")
			}
		})
	}
}
