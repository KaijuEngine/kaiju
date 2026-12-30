/******************************************************************************/
/* combined_target_cache_test.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"os"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/textures"
)

type combinedTargetTestCaches struct {
	meshCache    *MeshCache
	textureCache *TextureCache
}

func (c combinedTargetTestCaches) ShaderCache() *ShaderCache     { return nil }
func (c combinedTargetTestCaches) TextureCache() *TextureCache   { return c.textureCache }
func (c combinedTargetTestCaches) MeshCache() *MeshCache         { return c.meshCache }
func (c combinedTargetTestCaches) FontCache() *FontCache         { return nil }
func (c combinedTargetTestCaches) MaterialCache() *MaterialCache { return nil }
func (c combinedTargetTestCaches) AssetDatabase() assets.Database {
	return nil
}

func TestCombinedUITargets(t *testing.T) {
	device := &GPUDevice{reversedZ: true}
	cache := NewTextureCache(device, nil)
	cache.InsertTexture(&Texture{Key: assets.TextureSquare, Filter: textures.TextureFilterLinear})
	device.Painter.caches = combinedTargetTestCaches{textureCache: &cache}
	check := func(pass RenderPassData, premultiplied bool) {
		t.Helper()
		p := &RenderPass{construction: pass.Compile(device), textures: make([]Texture, len(pass.AttachmentDescriptions))}
		specs := device.combinedTargetSpecs([]*RenderPass{p})
		if len(specs) != 1 || specs[0].premultiplied != premultiplied {
			t.Errorf("%s combine targets = %+v, want one with premultiplied=%t", pass.Name, specs, premultiplied)
		}
	}
	for _, name := range []string{"ui_opaque", "ui_css"} {
		data, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/passes/" + name + ".renderpass")
		if err != nil {
			t.Fatal(err)
		}
		pass, err := NewRenderPassData(string(data))
		if err != nil {
			t.Fatal(err)
		}
		// Both UI passes weight RGB by alpha before combine.
		if len(pass.AttachmentDescriptions) == 0 {
			t.Fatalf("%s has no color attachment", name)
		}
		if pass.AttachmentDescriptions[0].Image.Clear != (RenderPassAttachmentImageClear{}) {
			t.Errorf("%s must clear to transparent black", name)
		}
		check(pass, true)
		if name == "ui_opaque" {
			// Pass names alone do not imply coverage.
			check(RenderPassData{
				Name:                   name,
				AttachmentDescriptions: pass.AttachmentDescriptions,
				SubpassDescriptions:    pass.SubpassDescriptions,
			}, false)
			pass.Name = "custom_overlay"
			check(pass, true)
			pass.Name = "opaque"
			check(pass, false)
		}
	}
}

func TestCombinedTargetDrawCacheKeepsAlternatingSignatures(t *testing.T) {
	meshCache := NewMeshCache(nil, nil)
	device := &GPUDevice{}
	device.Painter.caches = combinedTargetTestCaches{meshCache: &meshCache}
	combineMat := &Material{
		Id:         "combine",
		Instances:  make(map[MaterialInstanceKey]*Material),
		renderPass: &RenderPass{},
	}
	basePosition := &Texture{Key: "position"}
	baseNormal := &Texture{Key: "normal"}
	specA := []combinedTargetSpec{{
		sort:     1,
		color:    &Texture{Key: "color-a"},
		position: basePosition,
		normal:   baseNormal,
	}}
	specB := []combinedTargetSpec{{
		sort:     1,
		color:    &Texture{Key: "color-b"},
		position: basePosition,
		normal:   baseNormal,
	}}

	var cache combinedTargetDrawCache
	entryA, err := cache.Prepare(device, combinedTargetSignature(specA), specA, combineMat, combinedDrawingCuller{})
	if err != nil {
		t.Fatalf("Prepare A returned error: %v", err)
	}
	entryB, err := cache.Prepare(device, combinedTargetSignature(specB), specB, combineMat, combinedDrawingCuller{})
	if err != nil {
		t.Fatalf("Prepare B returned error: %v", err)
	}
	entryAAgain, err := cache.Prepare(device, combinedTargetSignature(specA), specA, combineMat, combinedDrawingCuller{})
	if err != nil {
		t.Fatalf("Prepare A again returned error: %v", err)
	}

	if entryA == nil || entryB == nil {
		t.Fatalf("prepared entries must not be nil")
	}
	if entryA == entryB {
		t.Fatalf("different combined target signatures reused the same entry")
	}
	if entryAAgain != entryA {
		t.Fatalf("alternating back to a prior signature rebuilt the combine drawings")
	}
	if cache.EntryCount() != 2 {
		t.Fatalf("entry count = %d, want 2", cache.EntryCount())
	}
}

func TestCombinedTargetSignatureDistinguishesSameKeyTexturePointers(t *testing.T) {
	sharedPosition := &Texture{Key: "position"}
	sharedNormal := &Texture{Key: "normal"}
	specA := []combinedTargetSpec{{
		sort:     1,
		color:    &Texture{Key: "same-key"},
		position: sharedPosition,
		normal:   sharedNormal,
	}}
	specB := []combinedTargetSpec{{
		sort:     1,
		color:    &Texture{Key: "same-key"},
		position: sharedPosition,
		normal:   sharedNormal,
	}}

	if combinedTargetSignature(specA) == combinedTargetSignature(specB) {
		t.Fatalf("signature should include texture identity, not only texture key")
	}
}

func TestCombinedTargetSignatureTracksRecreatedView(t *testing.T) {
	color := &Texture{Key: "color"}
	specs := []combinedTargetSpec{{color: color}}
	color.TextureId.View.Handle = 1
	before := combinedTargetSignature(specs)
	color.TextureId.View.Handle = 2
	if combinedTargetSignature(specs) == before {
		t.Fatal("replacing a texture view reused the old draw signature")
	}
}

func TestCombinedTargetSignatureTracksDistortion(t *testing.T) {
	specs := []combinedTargetSpec{{scene: true, color: &Texture{Key: "opaque.color"}}}
	plain := combinedTargetSignature(specs)
	offset := &Texture{Key: "vfx_distortion.offset"}
	specs[0].distortion = offset
	warped := combinedTargetSignature(specs)
	offset.TextureId.View.Handle = 3
	if plain == warped || warped == combinedTargetSignature(specs) {
		t.Fatal("changing the distortion field must invalidate the cached compositor bindings")
	}
}

func TestDistortionBurstReusesWarmedCompositor(t *testing.T) {
	for _, first := range []int{0, 1} {
		meshCache := NewMeshCache(nil, nil)
		device := &GPUDevice{}
		device.Painter.caches = combinedTargetTestCaches{meshCache: &meshCache}
		cache := &device.Painter.combinedTargets
		mat := &Material{Id: "combine", Instances: make(map[MaterialInstanceKey]*Material), renderPass: &RenderPass{}}
		specs := []combinedTargetSpec{{scene: true, color: &Texture{Key: "color"}, position: &Texture{Key: "position"}, normal: &Texture{Key: "normal"}}}
		offsets := [2]*Texture{nil, {Key: "vfx_distortion.offset"}}
		var key []byte
		prepare := func(i int) *combinedTargetDrawEntry {
			cache.beginFrame(device)
			specs[0].distortion = offsets[i]
			key = appendCombinedTargetSignature(key[:0], specs)
			entry, err := cache.prepareBytes(device, key, specs, mat, &device.Painter.combinedDrawingCuller)
			if err != nil {
				t.Fatal(err)
			}
			return entry
		}
		a, b := prepare(first), prepare(1-first)
		if a == b || len(a.InstanceGroups()[0].MaterialInstance.Textures) != 3+first {
			t.Fatal("compositor pipeline variants need distinct sampler sets")
		}
		if n := testing.AllocsPerRun(32, func() {
			for range maxFramesInFlight + 1 {
				if prepare(1-first) != b {
					t.Fatal("replaced an active compositor")
				}
			}
			if prepare(first) != a {
				t.Fatal("burst recreated the cached compositor")
			}
		}); n != 0 {
			t.Fatalf("burst allocated %v times", n)
		}
		for range maxFramesInFlight + 1 {
			cache.beginFrame(device)
		}
		if cache.EntryCount() != 0 {
			t.Fatal("unused pair leaked after scene teardown")
		}
	}
}

func TestCombinedTargetCacheRetiresOnlyInactiveEntries(t *testing.T) {
	cache := combinedTargetDrawCache{entries: map[string]*combinedTargetDrawEntry{
		"old": {}, "active": {},
	}}
	for range maxFramesInFlight {
		cache.beginFrame(nil)
	}
	if cache.EntryCount() != 2 {
		t.Fatal("retired a draw within the in-flight window")
	}
	cache.entries["active"].lastUsed = cache.frame
	cache.beginFrame(nil)
	if cache.EntryCount() != 1 || cache.entries["active"] == nil {
		t.Fatal("expected only the active drawing to remain")
	}
}

func TestCombinedTargetDrawsIgnoreRenderViewCameraCulling(t *testing.T) {
	meshCache := NewMeshCache(nil, nil)
	device := &GPUDevice{}
	device.Painter.caches = combinedTargetTestCaches{meshCache: &meshCache}
	combineMat := &Material{
		Id:         "combine",
		Instances:  make(map[MaterialInstanceKey]*Material),
		renderPass: &RenderPass{},
	}
	specs := []combinedTargetSpec{{
		sort:     1,
		color:    &Texture{Key: "color"},
		position: &Texture{Key: "position"},
		normal:   &Texture{Key: "normal"},
	}}

	var cache combinedTargetDrawCache
	entry, err := cache.Prepare(device, combinedTargetSignature(specs), specs, combineMat, combinedDrawingCuller{})
	if err != nil {
		t.Fatalf("Prepare returned error: %v", err)
	}
	groups := entry.InstanceGroups()
	if len(groups) != 1 {
		t.Fatalf("instance group count = %d, want 1", len(groups))
	}
	if groups[0].EffectiveLayer() != RenderLayerUI {
		t.Fatalf("combine group layer = %v, want UI", groups[0].EffectiveLayer())
	}

	view := newRenderView(RenderViewOptions{
		Name:   "stage",
		Camera: &testViewCuller{inView: false, viewChanged: true},
	}, 0)
	groups[0].CaptureDataForView(LightsForRender{}, newRenderViewFrame(view))
	if groups[0].VisibleCountForView(view) != 1 {
		t.Fatalf("combine quad was culled by the render view camera")
	}
}
