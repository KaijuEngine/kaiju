package rendering

import (
	"image"
	"kaijuengine.com/engine/assets"
	vt "kaijuengine.com/rendering/virtual_texture"
	"testing"
)

func TestVirtualTextureInstanceOverrides(t *testing.T) {
	root := &Material{
		Textures:      []*Texture{{Key: "fallback"}, {Key: "table"}, {Key: "atlas"}},
		programConfig: &materialProgramConfig{textures: []MaterialTextureData{{Texture: "source"}}, virtual: []VirtualTextureBinding{{Slot: 0, Table: 1, Atlas: 2}}, sentinel: &Texture{Key: "disabled"}},
	}
	root.shaderInfo.SamplerLabels = []string{"image", "image:vtTable", "image:vtAtlas"}
	custom := &Texture{Key: "replacement", stream: &streamImages{"stone", &Texture{Key: "stone-table"}, &Texture{Key: "stone-atlas"}}}
	a := root.CreateInstance([]*Texture{custom})
	if a.Textures[1] != custom.stream.table || a.Textures[2] != custom.stream.atlas || a.PublicTextureIDs()[0] != "stone" {
		t.Fatal("stream replacement not resolved")
	}
	b := root.DynamicInstance([]*Texture{custom})
	var draws Drawings
	if _, err := draws.BindTextureSlot(b, 1); err == nil {
		t.Fatal("private texture exposed")
	}
	set, err := draws.BindTextureSlot(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	set(&Texture{Key: "still"})
	if b.Textures[1] != root.programConfig.sentinel || b.Textures[2] != root.programConfig.sentinel {
		t.Fatal("stale stream on ordinary override")
	}
	set(nil)
	if b.Textures[1] != custom.stream.table || b.Textures[2] != custom.stream.atlas || a.Textures[1] == root.Textures[1] {
		t.Fatal("restoring dynamic override changed another material")
	}
}

func TestVirtualTextureUDIMFallback(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 2048, 128))
	for i := 0; i < len(source.Pix); i += 4 {
		source.Pix[i+(i/4%2048)/1024] = 255
		source.Pix[i+3] = 255
	}
	raw, err := vt.Encode(source, vt.Linear)
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{vt.AssetKey("grid"): raw})
	cache := NewTextureCache(nil, db)
	d := &MaterialData{Textures: []MaterialTextureData{{Texture: "grid", Filter: "Linear"}, {}, {}}, Program: &MaterialProgram{VirtualTextures: []VirtualTextureBinding{{Slot: 0, Table: 1, Atlas: 2, UDIMCols: 2, UDIMRows: 1}}}}
	mat := &Material{Textures: make([]*Texture, 3)}
	if err := mat.bindVirtualTextures(&cache, d); err != nil {
		t.Fatal(err)
	}
	merged := mat.Textures[0]
	if mat.Textures[1].Width != 2 || mat.Textures[1].Height != 1 || merged.Width != 1024 || merged.Height != 64 {
		t.Fatal("invalid UDIM fallback")
	}
	pixels := merged.takePendingData()
	if pixels.Mem[0] != 255 || pixels.Mem[4*1023+1] != 255 {
		t.Fatal("missing tiles in merged UDIM fallback")
	}
	source = image.NewNRGBA(image.Rect(0, 0, 64, 32))
	raw, err = vt.Encode(source, vt.Linear)
	if err != nil {
		t.Fatal(err)
	}
	db.AddFile(vt.AssetKey("grid"), raw)
	if err = cache.reloadStream("grid"); err != nil || merged.Width != 64 {
		t.Fatal("stale fallback after reimport", err)
	}
}
