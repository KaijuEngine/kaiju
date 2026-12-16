package data_binding_renderer

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestGameplayPreviewReflectsEdits(t *testing.T) {
	host := engine.NewHost("gameplay preview", nil, nil)
	var m editor_stage_manager.StageManager
	var history memento.History
	history.Initialize(32)
	m.Initialize(host, &history, nil)
	guard := m.AddEntity("Guard", matrix.Vec3Zero())
	patrol := m.AttachEntityData(guard, codegen.GeneratedTypeFromValue(patrolKey, gameplay.Patrol{}))
	stop := m.AddEntity("Stop", matrix.Vec3{0, 0, 4})
	stop.SetParent(&guard.Entity)
	waypoint := m.AttachEntityData(stop, codegen.GeneratedTypeFromValue(waypointKey, gameplay.Waypoint{}))
	if err := waypoint.TrySetFieldByName("Order", 3); err != nil {
		t.Fatal(err)
	}
	cover := m.AddEntity("Case", matrix.Vec3{0, 0, 2})
	footprint := m.AttachEntityData(cover, codegen.GeneratedTypeFromValue(coverKey, gameplay.Cover{}))
	g := gameplayGizmo{manager: &m}
	g.preview(guard, patrol)
	if len(g.stops) != 1 || g.stops[0].Order != 3 || len(g.fan) != 65 || g.fan[32].Subtract(matrix.Vec2{0, 1.5}).Length() > .0001 {
		t.Fatalf("bad initial preview: stops %v fan %v", g.stops, g.fan)
	}
	route := slices.Clone(g.outline.points)
	cover.Transform.SetPosition(matrix.Vec3{4, 0, 2})
	g.preview(stop, waypoint)
	if !slices.Equal(route, g.outline.points) || g.fan[32][1] != 5.2 {
		t.Fatal("moving the case must unclip the preview without changing the route")
	}
	stop.Transform.SetLocalPosition(matrix.Vec3{4, 0, 0})
	g.preview(stop, waypoint)
	if slices.Equal(route, g.outline.points) || g.fan[32][0] != 5.2 {
		t.Fatal("moving waypoint failed to update both route and facing")
	}
	g.preview(cover, footprint)
	if len(g.outline.points) != 8 || len(g.sight.points) > 0 {
		t.Fatal("expected just the cover rectangle")
	}
	pickup := m.AddEntity("Gem", matrix.Vec3Zero())
	item := m.AttachEntityData(pickup, codegen.GeneratedTypeFromValue(pickupKey, gameplay.Pickup{}))
	g.preview(pickup, item)
	if len(g.outline.points) != 64 || g.outline.points[0][0] != .76 {
		t.Fatal("missing pickup ring")
	}
	sound := m.AttachEntityData(pickup, codegen.GeneratedTypeFromValue(soundKey, stageaudio.PlaySoundEntityData{}))
	g.preview(pickup, sound)
	if len(g.outline.points) != 0 {
		t.Fatal("global sound should have no radius")
	}
	if err := sound.TrySetFieldByName("Radius", 3.5); err != nil {
		t.Fatal(err)
	}
	g.preview(pickup, sound)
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
	g.preview(pickup, sound)
	if len(g.outline.points) != 0 {
		t.Fatal("audio radius remained visible after hiding markers")
	}
}
