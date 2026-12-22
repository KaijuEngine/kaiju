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

func TestMotionStageTextureValidation(t *testing.T) {
	cfg := MotionEntityData{Id: "banner", Speed: 1, Mode: "inherit", Output: "texture", Width: 1024, Height: 512}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*MotionEntityData){
		func(c *MotionEntityData) { c.Output = "missing" },
		func(c *MotionEntityData) { c.Slot = -1 },
		func(c *MotionEntityData) { c.Width = 0 },
		func(c *MotionEntityData) { c.Height = 8193 },
		func(c *MotionEntityData) { c.Height = 8192; c.Width = 4096 },
	} {
		c := cfg
		change(&c)
		if c.Validate() == nil {
			t.Fatal("accepted", c)
		}
	}
	for _, raw := range []string{"null", "[]", `{"duplicate":1,"duplicate":2}`} {
		if _, err := Overrides(raw); err == nil {
			t.Fatal("accepted malformed parameters", raw)
		}
	}
	db := assets.NewMockDB(map[string][]byte{"banner": []byte(`{"version":1,"width":32,"height":16,"duration":1,"shapes":[]}`)})
	h := engine.NewHost("motion", nil, db)
	e := h.NewEntity()
	views, targets := len(h.RenderViews.Views()), len(h.RenderTargets.Targets())
	cfg.Init(e, h)
	h.AdvanceSimulation(.25)
	if PlaybackFor(e) != nil || len(h.RenderViews.Views()) != views || len(h.RenderTargets.Targets()) != targets {
		t.Fatal("missing mesh left a live output or a screen overlay")
	}
}
