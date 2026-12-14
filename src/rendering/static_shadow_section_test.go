package rendering

import (
	"testing"
	"weak"
)

func TestStaticShadowSectionSharesPlacementAndDamage(t *testing.T) {
	band, err := pageFixture(t, 65).NewPagedBand(40, 128)
	if err != nil {
		t.Fatal(err)
	}
	band.mesh.bounds = band.bounds
	section := PrepareStaticSection(band.mesh, false)
	camera := section.Place(band)
	sibling := section.Place(band)
	// The proxy overhangs the prototype by two units on X.
	proxy := &Mesh{bounds: band.bounds}
	proxy.bounds.Extent[0] += 2
	camera.SetShadowSection(2, PrepareStaticSection(proxy, false))
	far := camera.shadowSection(2)
	if camera.mesh != band.mesh || camera.shadowSection(0) != camera ||
		camera.shadowSection(1) != camera || sibling.shadowSection(2) != sibling ||
		far.mesh != proxy {
		t.Fatal("shadow override must affect only the configured section and cascade")
	}
	if far.index != band.index || far.pages != band.pages || far.bounds != band.bounds ||
		far.minPixels != 40 || far.maxPixels != 128 || !far.ordered || !far.affine ||
		&far.models[0] != &band.models[0] || &far.packed[0].Words[0] != &band.packed[0].Words[0] {
		t.Fatal("shadow override lost the original placement storage or detail band")
	}
	// Replacing the page selection must affect already-registered sections.
	band.IncludePages(0, 32, false)
	band.IncludePages(32, 32, true)
	if far.shadowSelected(0) || !far.shadowSelected(32) || far.shadowSelected(64) {
		t.Fatal("shadow override ignored the caster list")
	}
	nearVersion, _, nearBox, nearChanged := camera.shadowMembership(0, 1)
	farVersion, _, farBox, farChanged := far.shadowMembership(0, 1)
	if !nearChanged || !farChanged || nearVersion != farVersion ||
		nearBox.Min()[0] != 30 || nearBox.Max()[0] != 67 ||
		farBox.Min()[0] != 28 || farBox.Max()[0] != 69 {
		t.Fatalf("expected only the proxy damage to include overhang, got near %+v and far %+v", nearBox, farBox)
	}
	band.ResetPages()
	band.IncludePages(64, 1, true)
	placement := far.shadowPlacementBounds(64)
	if far.shadowSelected(32) || !far.shadowSelected(64) ||
		!placement.ContainsAABB(proxy.bounds.Transform(band.models[64])) {
		t.Fatal("restaged final leaf must include the complete proxy")
	}
}

func TestStaticShadowSectionMaskedDrawing(t *testing.T) {
	old := lightMaskedDepthMaterial
	defer func() { lightMaskedDepthMaterial = old }()
	nearRoot, farRoot := &Material{}, &Material{}
	lightMaskedDepthMaterial[0] = weak.Make(nearRoot)
	lightMaskedDepthMaterial[2] = weak.Make(farRoot)
	band, err := pageFixture(t, 32).NewPagedBand(128, 420)
	if err != nil {
		t.Fatal(err)
	}
	camera := PrepareStaticSection(band.mesh, false).Place(band)
	proxy := NewMesh("shadow", testVerts(), []uint32{0, 1})
	camera.SetShadowSection(2, PrepareStaticSection(proxy, false))
	source := &testMaskedCaster{}
	leaf := &Texture{Key: "albedo"}
	d := Drawing{Mesh: camera.mesh, Static: camera, ShaderData: source,
		Material: &Material{shaderInfo: ShaderDataCompiled{Name: "pbr_masked"}, Textures: []*Texture{leaf, {}}}}
	near := lightTransformDrawingToDepth(&d, 0, nil)
	far := lightTransformDrawingToDepth(&d, 2, near.ShaderData)
	if d.Mesh != band.mesh || near.Mesh != d.Mesh || near.Static != camera ||
		far.Mesh != proxy || far.Static.mesh != proxy || far.ShaderData != near.ShaderData ||
		near.Material.Root.Value() != nearRoot || far.Material.Root.Value() != farRoot {
		t.Fatal("depth registration changed camera geometry or shared the wrong cascade resources")
	}
	source.Color[3] = .375
	caster := far.ShaderData.(*maskedShadowShaderData)
	caster.SelectLights(LightsForRender{})
	if caster.Opacity != source.Color[3] || len(far.Material.Textures) != 1 || far.Material.Textures[0] != leaf {
		t.Fatal("shadow proxy lost the source texture or live opacity")
	}
}

func TestStaticShadowSectionInvalid(t *testing.T) {
	base := pageFixture(t, 32)
	band, err := base.NewPagedBand(0, 12)
	if err != nil {
		t.Fatal(err)
	}
	fixed := PrepareStaticSection(base.mesh, false)
	assertPanics(t, func() { base.SetShadowSection(0, fixed) })
	assertPanics(t, func() { band.SetShadowSection(-1, fixed) })
	assertPanics(t, func() { band.SetShadowSection(MaxCascades, fixed) })
	assertPanics(t, func() { band.SetShadowSection(0, StaticSection{}) })
	assertPanics(t, func() { band.SetShadowSection(0, StaticSection{mesh: &Mesh{dynamic: true}}) })
	assertPanics(t, func() { band.SetShadowSection(0, StaticSection{mesh: &Mesh{virtual: &virtualMesh{}}}) })
	band.affine = false
	assertPanics(t, func() { band.SetShadowSection(0, fixed) })
}
