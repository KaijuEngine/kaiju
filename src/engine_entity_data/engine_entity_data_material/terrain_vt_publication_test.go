// Copyright (c) 2015-present Brent Farris. MIT License.

package engine_entity_data_material

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// Simulate direct writes into the destination texture without touching the
// CPU atlas. A subsequent whole-image upload would erase all these marks.
type testDirectVolume struct {
	v     *terrainVolume
	fail  bool
	tiles []image.Rectangle
}

func (b *testDirectVolume) RenderRVTPages(pages []terrainvt.RenderPage) error {
	target := b.v.renderTarget
	if target == nil || target.MipLevels != 1 {
		return errors.New("missing direct destination")
	}
	if b.fail {
		return errors.New("simulated compute failure")
	}
	temp := image.NewNRGBA(b.v.cache.Atlas.Rect)
	mark := image.NewUniform(color.NRGBA{R: 17, G: 32, B: 198, A: 255})
	var dirty []image.Rectangle
	for _, p := range pages {
		for layer := range 3 {
			r := p.Tile.Rect.Add(p.AtlasOffset).Add(image.Pt(0, layer*p.LayerHeight))
			draw.Draw(temp, r, mark, image.Point{}, draw.Src)
			dirty = append(dirty, r)
		}
	}
	b.tiles = append(b.tiles, dirty...)
	return target.WriteRegions(nil, temp, dirty)
}

func TestRVTDirectVolumeMixedPatches(t *testing.T) {
	h := engine.NewHost("RVT publication", nil, assets.NewMockDB(nil))
	*h.TextureCache() = rendering.NewTextureCache(nil, h.AssetDatabase())
	cfg := vt.DefaultAsset()
	cfg.VirtualSide, cfg.PhysicalSide, cfg.TileSize, cfg.UploadsPerFrame, cfg.Layout = 8, 4, 8, 4, vt.LayoutExtended
	v := terrainVolume{key: volumeKey{h, "shared", true}, config: cfg}
	v.start()
	defer v.closeIfEmpty()
	backend := &testDirectVolume{v: &v}
	verts, idx := rendering.MeshPlaneData()
	for i := range verts {
		verts[i].Position = verts[i].Position.Scale(8).Add(matrix.Vec3{4, 1, 4})
	}
	tris, err := writerTriangles(verts, idx)
	if err != nil {
		t.Fatal(err)
	}
	reset := func() {
		t.Helper()
		v.cache, err = terrainvt.NewRVT(matrix.Vec3{}, matrix.Vec3{8, 2, 8}, tris, cfg)
		if err != nil {
			t.Fatal(err)
		}
		v.cache.SetBatchRenderer(backend)
		backend.tiles = nil
	}
	texels := func(tex *rendering.Texture) []byte {
		t.Helper()
		data, err := h.TextureCache().TexturePixels(tex.Key, tex.Filter)
		if err != nil {
			t.Fatal(err)
		}
		return data.Mem
	}
	publish := func() {
		t.Helper()
		if err := v.publish(); err != nil {
			t.Fatal(err)
		}
		if v.renderTarget != nil || v.current.source != v.cache || !bytes.Equal(texels(v.current.table), v.cache.Table.Pix) {
			t.Fatal("published table does not match its atlas generation")
		}
		imageData := texels(v.current.atlas)
		for _, r := range backend.tiles {
			offset := v.cache.Atlas.PixOffset(r.Min.X, r.Min.Y)
			if imageData[offset] != 17 || v.cache.Atlas.Pix[offset] != 0 {
				t.Fatal("a CPU patch overwrote the direct tile", r)
			}
		}
		for _, r := range v.cache.AtlasChanges {
			for y := r.Min.Y; y < r.Max.Y; y++ {
				start := v.cache.Atlas.PixOffset(r.Min.X, y)
				end := start + 4*r.Dx()
				if !bytes.Equal(imageData[start:end], v.cache.Atlas.Pix[start:end]) {
					t.Fatal("lost CPU patch", r)
				}
			}
		}
	}
	reset()
	publish()
	first := v.current
	if len(backend.tiles) != 12 || len(v.cache.AtlasChanges) != 0 {
		t.Fatal("expected four direct three-layer tiles", v.stats())
	}
	backend.fail = true
	publish()
	if v.current != first || len(v.cache.AtlasChanges) != 12 || v.stats().DirectResident != 4 || v.stats().GPUFallbacks != 4 {
		t.Fatal("fallback replaced the atlas or lost mixed residency", v.stats())
	}
	backend.fail = false
	publish()
	if v.current != first || v.stats().DirectResident != 8 {
		t.Fatal("GPU did not resume on same atlas", v.stats())
	}
	if err := v.cache.SetWriter(0, nil); err != nil {
		t.Fatal(err)
	}
	publish()
	if v.stats().Resident != 0 || v.cache.Table.NRGBAAt(0, 0).B != 0 || v.current != first {
		t.Fatal("writer removal left stale mappings")
	}
	reset()
	publish()
	if v.current == first || v.current.atlas == first.atlas {
		t.Fatal("new generation reused an obsolete atlas")
	}
	for _, tex := range []*rendering.Texture{first.table, first.atlas} {
		if _, ok := h.TextureCache().Find(tex.Key, tex.Filter); ok {
			t.Fatal("retired texture remains cached", tex.Key)
		}
	}
}

func TestRVTVolumeRebuildsAfterLostTexture(t *testing.T) {
	h := engine.NewHost("RVT rebuild", nil, assets.NewMockDB(nil))
	*h.TextureCache() = rendering.NewTextureCache(nil, h.AssetDatabase())
	cfg := vt.DefaultAsset()
	cfg.VirtualSide, cfg.PhysicalSide, cfg.TileSize = 8, 4, 8
	volume := engine.NewEntity(h.WorkGroup())
	writer := engine.NewEntity(h.WorkGroup())
	writer.Transform.SetPosition(matrix.Vec3{1, 1, 1})
	var table, atlas *rendering.Texture
	tris, err := writerTriangles(rendering.MeshPlaneData())
	if err != nil {
		t.Fatal(err)
	}
	v := terrainVolume{key: volumeKey{h, "asset", true}, volume: volume, hi: matrix.Vec3{8, 2, 8}, config: cfg,
		members: []*volumeParticipant{
			{owner: writer, source: tris, id: 1},
			{owner: volume, bind: func(a, b *rendering.Texture) { table, atlas = a, b }},
		},
	}
	// A first-time bake constructs the CPU cache without publishing an
	// image. The next render still needs to initialize both resources.
	v.prepare(true)
	if v.cache == nil || table != nil || atlas != nil {
		t.Fatal("manual preparation published the incomplete cache")
	}
	v.update()
	if table == nil || atlas == nil || v.stats().Resident == 0 {
		t.Fatal("first frame did not publish the prepared cache")
	}
	oldTable, oldAtlas := table, atlas
	// Simulate an invalid GPU destination without modifying the CPU cache.
	atlas.Width--
	writer.Transform.SetPosition(matrix.Vec3{6, 1, 6})
	v.update()
	if v.cache != nil || table != nil || atlas != nil {
		t.Fatal("failed transfer left stale receiver bindings")
	}
	v.update()
	if table == nil || atlas == nil || oldTable == table || oldAtlas == atlas || v.stats().Resident == 0 {
		t.Fatal("failed generation was not rebuilt")
	}
	volume.Deactivate()
	v.update()
	if v.cache != nil || table != nil || atlas != nil {
		t.Fatal("inactive volume retained its published generation")
	}
	volume.Activate()
	v.update()
	if table == nil || atlas == nil || v.stats().Resident == 0 {
		t.Fatal("reactivated volume lost its writers")
	}
	v.swap(volumePair{})
}
