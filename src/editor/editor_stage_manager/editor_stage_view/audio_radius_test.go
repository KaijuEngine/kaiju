package editor_stage_view

import (
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/engine/cameras"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/matrix"
)

func TestAudioRadiusWireProjection(t *testing.T) {
	cam := cameras.NewStandardCamera(640, 480, 640, 480, matrix.Vec3Zero())
	lines := []matrix.Vec3{{-1, 0, -5}, {1, 0, -5}}
	if !radiusWireHit(cam, lines, matrix.Vec2{320, 243}, 4) || radiusWireHit(cam, lines, matrix.Vec2{320, 245}, 4) || radiusWireHit(cam, lines, matrix.Vec2{620, 240}, 4) {
		t.Fatal("radius hit must respect wire endpoints and screen pixel tolerance")
	}
}

func TestAudioRadiusGesture(t *testing.T) {
	entry := new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(codegen.GeneratedTypeFromValue(stageaudio.SoundBindingKey(), stageaudio.PlaySoundEntityData{}))
	entry.SetFieldByName("Radius", float32(2))
	edits := 0
	tool := audioRadiusTool{data: entry, center: matrix.Vec2{100, 100}, startRadius: 2, startDistance: 25, OnEdit: func(d *entity_data_binding.EntityDataEntry, from, to float32) {
		if d != entry || from != 2 || to != 4 {
			t.Fatal("invalid radius edit", from, to)
		}
		edits++
	}}
	tool.drag(matrix.Vec2{150, 100}, false)
	if entry.FieldValueByName("Radius") != float32(4) || edits != 0 {
		t.Fatal("live gesture should not commit")
	}
	tool.cancel()
	if entry.FieldValueByName("Radius") != float32(2) || edits != 0 {
		t.Fatal("cancel should restore radius")
	}
	tool.data = entry
	tool.drag(matrix.Vec2{100, 140}, false)
	tool.drag(matrix.Vec2{100, 150}, true)
	if edits != 1 || tool.data != nil || entry.FieldValueByName("Radius") != float32(4) {
		t.Fatal("expected one committed edit")
	}
}
