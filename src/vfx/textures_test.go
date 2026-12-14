package vfx

import (
	"slices"
	"testing"
)

func TestBuiltinTextures(t *testing.T) {
	infos := BuiltinTextures()
	first := infos[0]
	infos[0].ID = "changed"
	if got, ok := BuiltinTexture(first.ID); !ok || got != first {
		t.Fatal("caller modified the texture catalog")
	}
	seen := map[string]bool{}
	for _, info := range BuiltinTextures() {
		if seen[info.ID] || info.Name == "" {
			t.Fatal(info)
		}
		seen[info.ID] = true
		e := fixture()
		a := &e.Layers[0].Appearance
		a.Shape, a.Texture, a.Flipbook = "sprite", info.ID, info.Flipbook
		plan := mustCompile(t, e)
		if plan.Texture(0) != info.ID || !plan.RGBATexture(0) {
			t.Fatal(info)
		}
		img, err := DecodeTextureMask(info.ID)
		if err != nil {
			t.Fatal(err)
		}
		grid := max(1, info.Flipbook.Columns)
		if img.Rect.Dx() != img.Rect.Dy() || grid != max(1, info.Flipbook.Rows) || img.Rect.Dx()%grid != 0 {
			t.Fatalf("%s expected square frames, got %v", info.ID, img.Rect)
		}
		size := img.Rect.Dx() / grid
		frames := map[string]bool{}
		for j := range grid * grid {
			frame := make([]byte, 0, size*size)
			for y := range size {
				start := img.PixOffset((j%grid)*size, (j/grid)*size+y)
				frame = append(frame, img.Pix[start:start+size]...)
			}
			if slices.Max(frame)-slices.Min(frame) < 128 || frames[string(frame)] {
				t.Fatalf("%s blank or duplicate frame %d", info.ID, j)
			}
			frames[string(frame)] = true
		}
	}
}

func TestBuiltinTextureReferences(t *testing.T) {
	const src = `{"version":1,"name":"Fog","recipes":{},"layers":[
		{"name":"Sheet","recipe":"builtin/smoke","appearance":{"texture":"builtin/vfx/smoke_dense"}},
		{"name":"Project","recipe":"builtin/smoke","appearance":{"texture":"local.png"}}
	]}`
	r, err := Validate([]byte(src))
	if err != nil || !slices.Equal(r.Textures, []string{"local.png"}) {
		t.Fatalf("unexpected project dependencies %v, %v", r.Textures, err)
	}
	for _, id := range []string{"builtin/vfx/../orb", "builtin/vfx/unknown", "builtin/vfx/spark.png"} {
		e := fixture()
		e.Layers[0].Appearance.Texture = id
		if _, err := Compile(e); err == nil {
			t.Fatalf("accepted %q", id)
		}
		if _, err := DecodeTextureMask(id); err == nil {
			t.Fatalf("read %q", id)
		}
	}
	e := fixture()
	a := &e.Layers[0].Appearance
	a.Texture = "builtin/vfx/flame_turbulent"
	if _, err := Compile(e); err == nil {
		t.Error("accepted a flame sheet without its grid")
	}
	a.Flipbook = Flipbook{Columns: 4, Rows: 4}
	if mustCompile(t, e).RGBATexture(0) {
		t.Fatal("glow must sample the red channel")
	}
	a.Texture = "builtin/vfx/orb"
	if _, err := Compile(e); err == nil {
		t.Error("accepted a stale grid")
	}
}
