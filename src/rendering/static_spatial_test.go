package rendering

import (
	"bytes"
	"os"
	"os/exec"
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/rendering/scene_visibility"
)

func TestSpatialSectionSelection(t *testing.T) {
	base := pageFixture(t, 32)
	band, err := base.NewPagedBand(128, 512)
	if err != nil {
		t.Fatal(err)
	}
	mesh := &Mesh{bounds: band.bounds, pendingIndexes: make([]uint32, 9)}
	local := geometry.NewAABB(matrix.Vec3{1, 2, 0}, matrix.Vec3{1, .5, 0})
	a, b := mesh.PlaceSpatial(band, 0, 6, local), mesh.PlaceSpatial(band, 6, 3, local)
	if a.spatial == nil || b.spatial == nil || a.firstIndex != 0 || b.firstIndex != 6 ||
		a.mesh != b.mesh || a.drawIndexCount(mesh) != 6 || b.drawIndexCount(mesh) != 3 ||
		a.index != base.index || a.pages != band.pages || b.bounds != base.bounds ||
		a.minPixels != 128 || b.maxPixels != 512 {
		t.Fatal("partition changed placement ownership, bounds or the detail band")
	}
	mesh.MeshId.indexCount, mesh.pendingIndexes = 9, nil
	a.SetShadowSection(0, PrepareStaticSection(mesh, false))
	if s := a.shadowSection(0); s.spatial != nil || s.mesh != mesh || s.pages != band.pages ||
		s.firstIndex != 0 || s.drawIndexCount(mesh) != 9 {
		t.Fatal("camera subdivision affected the shadow override")
	}
	if mesh.PlaceSpatial(base, 0, 6, local).spatial != nil {
		t.Fatal("unpaged fields cannot use the compact camera shader")
	}
	band.affine = false
	if mesh.PlaceSpatial(band, 0, 6, local).spatial != nil {
		t.Fatal("projective model accepted as affine")
	}
	band.affine = true
	if mesh.PlaceSpatial(band, 0, 6, geometry.AABBFromWidth(matrix.Vec3Zero(), 10)).spatial != nil {
		t.Fatal("accepted child outside prototype")
	}

	f := staticInstanceFrame{batch: scene_visibility.CellBatch{GroupsY: 1, Words: slices.Clone(base.packed[0].Words)}}
	w := f.batch.Words
	at := w[1] - w[9]
	f.batch.WriteStaticTail([]uint32{77})
	key := staticInstanceKey{indexCount: 6, section: a}
	if !f.update(key, nil) || f.update(key, nil) ||
		!slices.Equal(w[at:at+8], []uint32{3, floatWord(1), floatWord(2), 0, floatWord(1), floatWord(.5), 0, 1}) {
		t.Fatal("invalid section header or cache reuse")
	}
	w[f.batch.RejectionOffset(0)] = 5
	key.section = b
	if !f.update(key, nil) || w[at+7] != 0 || w[f.batch.RejectionOffset(0)] != 0 {
		t.Fatal("a sibling reused a previous section's visibility")
	}
	key.section = nil
	if !f.update(key, nil) || w[at] != 0 || w[f.batch.StaticTailOffset()] != 77 {
		t.Fatal("fallback retained section bounds or damaged material")
	}
	var stats StaticInstanceStats
	stats.addPlacements(32, 10, 5, true)
	stats.addPlacements(16, 4, 3, false)
	if stats.Placements != 48 || stats.Visible != 19 || stats.Occluded != 3 {
		t.Fatalf("section rejects reported as occlusions: %+v", stats)
	}
	if n := testing.AllocsPerRun(100, func() {
		key.section = a
		f.update(key, nil)
		key.section = nil
		f.update(key, nil)
	}); n != 0 {
		t.Fatalf("section transitions allocated %g objects", n)
	}
}

func TestSpatialSectionIndexRange(t *testing.T) {
	base := pageFixture(t, 4)
	mesh := &Mesh{pendingIndexes: make([]uint32, 12)}
	for _, resident := range []bool{false, true} {
		if resident {
			mesh.MeshId.indexCount, mesh.pendingIndexes = 12, nil
		}
		for _, r := range [][2]uint32{{0, 0}, {1, 3}, {0, 5}, {9, 6}, {^uint32(0), 3}} {
			assertPanics(t, func() { mesh.PlaceSpatial(base, r[0], r[1], base.bounds) })
		}
		last := mesh.PlaceSpatial(base, 9, 3, base.bounds)
		if last.firstIndex != 9 || last.drawIndexCount(mesh) != 3 {
			t.Fatal("lost final triangle of mesh")
		}
	}
}

func TestSpatialSectionFallback(t *testing.T) {
	base := pageFixture(t, 4)
	mesh := &Mesh{bounds: base.bounds}
	mesh.MeshId.indexCount = 12
	child := mesh.PlaceSpatial(base, 6, 3, base.bounds)
	batches, err := child.index.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry {
		return scene_visibility.DrawGeometry{IndexCount: mesh.MeshId.indexCount}
	}, 16)
	if err != nil {
		t.Fatal(err)
	}
	for b := range batches {
		f := staticInstanceFrame{batch: b}
		for _, direct := range []bool{false, true} {
			key := staticInstanceKey{indexCount: child.drawIndexCount(mesh), direct: direct}
			if !f.update(key, nil) {
				t.Fatal("missing fallback header")
			}
			if direct {
				f.compactCPU(child, child.index.NewView().Cull(key.frustum), scene_visibility.Result{}, 0, 16)
			}
			at := b.CommandOffset(0)
			if b.Words[at] != 3 || b.Words[at+2] != 0 || (direct && b.Words[at+1] != 4) {
				t.Fatalf("bad fallback command %v", b.Words[at:at+5])
			}
		}
	}
}

func TestSpatialSectionGPU(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to test paged section visibility")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("Vulkan SDK glslc unavailable")
	}
	// The offscreen harness has one binding. Alias the two immutable
	// placement inputs to disjoint storage within the same test buffer.
	src, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/src/scene_cells.comp")
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range []string{"binding=1", "binding=3"} {
		src = bytes.ReplaceAll(src, []byte(binding), []byte("binding=0"))
	}
	cmd := exec.Command(compiler, "-O", "-DKAIJU_STATIC_PAGED", "-DKAIJU_STATIC_IDS", "-fshader-stage=compute", "-", "-o", "-")
	cmd.Stdin = bytes.NewReader(src)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	shader, err := cmd.Output()
	if err != nil {
		t.Fatalf("glslc: %v: %s", err, stderr.String())
	}

	models := make([]matrix.Mat4, 6)
	for i := range models {
		models[i] = matrix.Mat4Identity()
	}
	models[1][0] = -1                      // mirrored section outside x >= 0, parent survives
	models[2][0], models[2][4] = -1, 4     // sheared section overlaps
	models[3][12] = -10                    // parent misses
	models[4][0], models[4][12] = -2, 3.25 // within the two-pixel jitter guard
	models[5][13] = -1000                  // parent below minimum LOD
	mesh := &Mesh{bounds: geometry.AABBFromWidth(matrix.Vec3Zero(), 4), pendingIndexes: make([]uint32, 6)}
	local := geometry.NewAABB(matrix.Vec3{2, 0, 0}, matrix.Vec3{.25, .5, .5})
	base, err := NewSpatiallyOrderedLOD(mesh, models, geometry.AABBFromWidth(matrix.Vec3Zero(), 4), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	band, err := base.NewPagedBand(10, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := staticInstanceFrame{batch: base.packed[0]}
	f.batch.Words = append(slices.Clone(f.batch.Words), make([]uint32, len(models))...)
	w := f.batch.Words
	w[5] = w[1] // leaf records at the original packed cell offset
	key := staticInstanceKey{indexCount: 3, section: mesh.PlaceSpatial(band, 0, 3, local)}
	key.frustum.Planes[0].Normal[0] = 1
	key.detail = scene_visibility.DetailBand{Eye: matrix.Vec3{0, 20, 0}, PixelScale: 100, MinPixels: 10}
	for _, tier := range []uint32{0, 1 << 31} {
		w[w[2]] = tier // active leaf 0, local or host
		f.key = staticInstanceKey{}
		f.update(key, nil)
		if err := offscreen.Run(shader, w, 1, 1); err != nil {
			t.Fatal(err)
		}
		ids := w[w[8] : w[8]+3]
		first := w[7] | tier
		if w[f.batch.CommandOffset(0)+1] != 3 || w[f.batch.RejectionOffset(0)] != 1 ||
			!slices.Equal(ids, []uint32{first, first + 32, first + 64}) {
			t.Fatalf("tier %x: wrong compact IDs %v or counts %v", tier, ids, w[w[3]:w[3]+6])
		}
	}
}
