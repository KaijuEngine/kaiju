package project

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os/exec"
	"testing"

	"kaijuengine.com/editor/authoring/materialcook"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
)

func TestAdaptiveRVTReceiverUpgrade(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	lightingMaterialSDK(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := guidProject(t)
	s, err := ms.FromPreset("rvt-receiver")
	must(err)
	d, err := materialcook.Build(t.Context(), s.Doc, materialcook.Options(s, "contact"))
	must(err)
	if d.Program.RVTVersion != rendering.MaterialRVTVersion {
		t.Fatal("missing receiver version")
	}
	d.Program.RVTVersion = 0
	d.Program.Surface.Fragment = []byte("old dense-only program")
	raw, err := json.Marshal(struct {
		rendering.MaterialData
		Studio    ms.State
		Extension string
	}{d, s, "artist-owned"})
	must(err)
	path := guidAsset(t, p, "Material", "contact", string(raw), "")
	editor := editor_embedded_content.EditorContent{Pfs: p.FileSystem()}
	editor.SetProjectContentIndex(p.CacheDatabase().List())
	updated, err := editor.Read("contact")
	must(err)
	if bytes.Equal(updated, raw) || !bytes.Contains(updated, []byte("artist-owned")) {
		t.Fatal("expected a derived program with preserved metadata")
	}
	var data rendering.MaterialData
	must(json.Unmarshal(updated, &data))
	must(data.ValidateProgram())
	doc, err := ms.ReadSource(updated)
	must(err)
	if data.Program.RVTVersion != rendering.MaterialRVTVersion || data.Program.VirtualFeedback == nil || ms.Revision(doc) != ms.Revision(s) {
		t.Fatal("graph changed or adaptive receiver missing")
	}
	same, changed, err := materialcook.UpgradeVirtual(t.Context(), updated, nil)
	must(err)
	if changed || !bytes.Equal(same, updated) {
		t.Fatal("repeat upgrade changed current product")
	}
	preserved, changed, err := materialcook.Upgrade(t.Context(), raw)
	must(err)
	if !changed || !bytes.Equal(updated, preserved) {
		t.Fatal("nondeterministic receiver migration")
	}
	cc, err := p.CacheDatabase().Read("contact")
	must(err)
	archive := archiveMaterials{web: true, programs: map[string][]byte{}, embedded: map[string][]byte{}}
	product, err := p.materialForArchive(&archive, cc, raw)
	must(err)
	must(json.Unmarshal(product, &data))
	if data.Program.RVTVersion != rendering.MaterialRVTVersion || !bytes.Contains(product, []byte("_adaptive")) || !bytes.Contains(product, []byte(".z == 254.0")) {
		t.Fatal("WebGPU product lost the sparse RVT directory lookup")
	}
	if guidRead(t, p, path) != string(raw) {
		t.Fatal("receiver migration rewrote the source")
	}
}

func TestStudioStreamingTextureProducts(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	lightingMaterialSDK(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := guidProject(t)
	var img bytes.Buffer
	must(png.Encode(&img, image.NewNRGBA(image.Rect(0, 0, 211, 149))))
	guidAsset(t, p, "Texture", "stone", img.String(), "")
	s, err := ms.FromPreset("unlit")
	must(err)
	s.Doc.Parameters[0].Asset = "stone"
	mat, err := materialcook.Build(t.Context(), s.Doc, materialcook.Options(s, "surface"))
	must(err)
	raw, err := json.Marshal(struct {
		rendering.MaterialData
		Studio    ms.State
		Extension string
	}{mat, s, "preserved"})
	must(err)
	path := guidAsset(t, p, "Material", "surface", string(raw), "")
	cache, fs := p.CacheDatabase(), p.FileSystem()
	tex, err := cache.Read("stone")
	must(err)
	tex.Config.VirtualTexture = "srgb"
	cache.IndexCachedContent(tex)
	editor := editor_embedded_content.EditorContent{Pfs: fs}
	editor.SetProjectContentIndex(cache.List())
	streamed, err := editor.Read("surface")
	must(err)
	check := func(raw []byte, virtual, archive bool) {
		t.Helper()
		var got rendering.MaterialData
		must(json.Unmarshal(raw, &got))
		must(got.ValidateProgram())
		if len(got.Textures) != map[bool]int{false: 1, true: 3}[virtual] || got.Textures[0] != mat.Textures[0] ||
			(got.Program.VirtualFeedback != nil) != virtual || (got.Program.Picking == nil) != archive {
			t.Fatalf("unexpected sampler or variant layout %v", got.Textures)
		}
		if virtual {
			b := got.Program.VirtualTextures[0]
			if b.TextureID != materials.VirtualTextureID("stone") || b.Width != 211 || b.Height != 149 || b.Linear {
				t.Fatal("unexpected texture metadata", b)
			}
		}
		if !archive {
			editable, err := ms.ReadSource(raw)
			must(err)
			if ms.Revision(editable) != ms.Revision(s) || !bytes.Contains(raw, []byte("preserved")) {
				t.Fatal("lost editable material or extension")
			}
		}
	}
	check(streamed, true, false)
	products, err := cache.VirtualTextures(fs)
	must(err)
	same, changed, err := materialcook.UpgradeVirtual(t.Context(), streamed, products)
	must(err)
	if changed || !bytes.Equal(same, streamed) {
		t.Fatal("unnecessary rebuild")
	}
	ordinary, changed, err := materialcook.UpgradeVirtual(t.Context(), streamed, nil)
	must(err)
	if !changed {
		t.Fatal("streaming slots survived disabling streaming")
	}
	check(ordinary, false, false)
	entry, err := cache.Read("surface")
	must(err)
	for _, web := range []bool{false, true} {
		a := archiveMaterials{programs: map[string][]byte{}, web: web}
		release, err := p.materialForArchive(&a, entry, streamed)
		must(err)
		check(release, !web, true)
	}
	// WebGPU needs a merged grid for UDIM even though it never submits
	// fragment feedback. Its ordinary texture overrides retain unscaled UVs.
	webGrid := archiveMaterials{programs: map[string][]byte{}, web: true, streaming: map[string]materials.VirtualTexture{
		"stone": {Width: 422, Height: 447, UDIMCols: 2, UDIMRows: 3},
	}}
	release, err := p.materialForArchive(&webGrid, entry, streamed)
	must(err)
	var grid rendering.MaterialData
	must(json.Unmarshal(release, &grid))
	must(grid.ValidateProgram())
	if grid.Program.VirtualFeedback != nil || len(grid.Program.VirtualTextures) != 1 || !grid.Program.VirtualTextures[0].Resident ||
		!bytes.Contains(release, []byte("textureDimensions(tex1, 0)")) || !bytes.Contains(release, []byte("vec2f(2.0, 3.0)")) {
		t.Fatal("WebGPU archive lost the resident UDIM transform")
	}
	if guidRead(t, p, path) != string(raw) {
		t.Fatal("derived cook changed the source")
	}
}
