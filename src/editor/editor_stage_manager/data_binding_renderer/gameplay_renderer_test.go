package data_binding_renderer

import (
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestAudioPreviewReflectsEdits(t *testing.T) {
	host := engine.NewHost("audio preview", nil, nil)
	var m editor_stage_manager.StageManager
	var history memento.History
	history.Initialize(32)
	m.Initialize(host, &history, nil)
	g := audioGizmo{manager: &m}
	actor := m.AddEntity("Speaker", matrix.Vec3Zero())
	sound := m.AttachEntityData(actor, codegen.GeneratedTypeFromValue(soundKey, stageaudio.PlaySoundEntityData{}))
	g.preview(actor, sound)
	if len(g.outline.points) != 0 {
		t.Fatal("global sound should have no radius")
	}
	if err := sound.TrySetFieldByName("Radius", 3.5); err != nil {
		t.Fatal(err)
	}
	g.preview(actor, sound)
	if len(g.outline.points) != 3*64 || g.outline.points[0] != (matrix.Vec3{3.5, 0, 0}) {
		t.Fatal("missing sound radius")
	}
	for _, p := range g.outline.points {
		if matrix.Abs(p.Length()-3.5) > .0001 {
			t.Fatal("radius is not spherical", p)
		}
	}
	d := rendering.DefaultViewportDisplay()
	d.Markers.Audio = false
	m.SetMarkerDisplay(d)
	g.preview(actor, sound)
	if len(g.outline.points) != 0 {
		t.Fatal("audio radius remained visible after hiding markers")
	}
}
