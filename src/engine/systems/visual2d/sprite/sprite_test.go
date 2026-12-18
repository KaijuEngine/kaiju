package sprite

import (
	"bytes"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func TestLegacySpriteSheetRoundTripAndPlayback(t *testing.T) {
	first := SpriteSheetFrame{Hold: 2, Rectangle: matrix.Vec4{0, 0, 16, 16}}
	second := SpriteSheetFrame{Hold: 1, Rectangle: matrix.Vec4{16, 0, 16, 16}}
	sheet := NewSheetFromClips([]SpriteSheetClip{{"Walk", []SpriteSheetFrame{first, second}}, {"Idle", []SpriteSheetFrame{second}}})
	if sheet.FirstClip().Name != "Idle" {
		t.Fatal("unstable default clip")
	}
	raw, err := sheet.ToJson()
	if err != nil {
		t.Fatal(err)
	}
	fromJSON, err := NewSheetFromJson(raw)
	if err != nil || !reflect.DeepEqual(fromJSON, sheet) {
		t.Fatal(fromJSON, err)
	}
	bin, err := fromJSON.ToBin()
	if err != nil {
		t.Fatal(err)
	}
	fromBin, err := NewSheetFromBin(bin)
	if err != nil || !reflect.DeepEqual(fromBin, sheet) {
		t.Fatal(fromBin, err)
	}
	again, err := fromBin.ToBin()
	if err != nil || !bytes.Equal(bin, again) {
		t.Fatal("non-deterministic sprite clip encoding", err)
	}
	for i := range len(bin) {
		if _, err := NewSheetFromBin(bin[:i]); err == nil {
			t.Fatalf("accepted truncation at %d", i)
		}
	}
	s := Sprite{spriteSheet: fromBin, fps: 10}
	s.Entity.Init(nil)
	s.drawings = []rendering.Drawing{{Material: &rendering.Material{Textures: []*rendering.Texture{{Width: 32, Height: 16}}}, ShaderData: &shader_data_registry.ShaderDataUnlit{}}}
	if !s.SetSheetClip("Walk") || s.SetSheetClip("missing") {
		t.Fatal("clip selection")
	}
	s.update(.11)
	if s.currentFrame != 0 {
		t.Fatal("ignored Hold")
	}
	s.StopAnimation()
	s.update(.2)
	if s.currentFrame != 0 {
		t.Fatal("ignored pause")
	}
	s.PlayAnimation()
	s.update(.1)
	if s.currentFrame != 1 || s.ShaderData(0).UVs != second.UVs(matrix.Vec2{32, 16}) {
		t.Fatal("wrong UVs", s.ShaderData(0).UVs)
	}
	s.SetSheetClip("Idle")
	s.SetFrame(1)
	if s.currentFrame != 0 {
		t.Fatal("out of range frame")
	}
}
