package engine_entity_data_motion

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
)

func TestMotionStagePlayback(t *testing.T) {
	db := assets.NewMockDB(map[string][]byte{"banner": []byte(`{"version":1,"width":320,"height":180,"duration":2,"loop":true,
		"shapes":[{"id":"dot","type":"circle","radius":8}],"tracks":[{"id":"slide","target":"dot","property":"x","from":0,"to":300,"duration":2}]}`)})
	h := engine.NewHost("test", nil, db)
	first, second := h.NewEntity(), h.NewEntity()
	var load engine.ComponentLoad
	if !load.Bind(h, first, MotionEntityData{Id: "banner", Autoplay: true, Speed: 2, Mode: "inherit", StartTime: 1.5}) ||
		!load.Bind(h, second, MotionEntityData{Id: "banner", Speed: -1, Mode: "once", StartTime: 4}) {
		t.Fatal("binding Motion")
	}
	load.Finish(h)
	a, b := PlayerFor(first), PlayerFor(second)
	if a == nil || b == nil || a == b || !a.Playing || b.Playing || !a.Loop || b.Loop || a.Time() != 1.5 || b.Time() != 2 {
		t.Fatalf("initial players: %+v, %+v", a, b)
	}
	h.AdvanceSimulation(.5)
	if a.Time() != .5 || b.Time() != 2 {
		t.Fatal("loop or paused player", a, b)
	}
	first.Deactivate()
	b.Play()
	h.AdvanceSimulation(.25)
	if a.Time() != .5 || b.Time() != 1.75 {
		t.Fatal("inactive or reverse player", a, b)
	}
	first.Activate()
	h.DestroyEntity(second)
	h.AdvanceSimulation(.25)
	if a.Time() != 1 || b.Time() != 1.75 || PlayerFor(second) != nil {
		t.Fatal("resume or cleanup", a, b)
	}
	h.DestroyEntity(first)
	h.AdvanceSimulation(0)
}
