package aidriver

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/animation"
	anim "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/platform/windowing"
)

func TestGameTimeline(t *testing.T) {
	host := engine.NewHost("timeline", nil, nil)
	e := engine.NewEntity(host.WorkGroup())
	e.SetName("Ball")
	host.SetEntityId(e, "id")
	if _, err := entityOperation(host, "id", "game.play", nil, ""); err == nil {
		t.Fatal("played a missing clip")
	}
	const raw = `{"name":"Bounce","mode":"loop","speed":1,"autoplay":false,"keyframes":[{"time":0,"position":[0,0,0],"rotation":[0,0,0],"scale":[1,1,1],"interpolation":"linear"},{"time":1,"position":[0,10,0],"interpolation":"linear"}]}`
	tween.TimelineEntityData{Clip: raw}.Init(e, host)
	v, err := entityOperation(host, "id", "game.timeline", nil, "")
	if err != nil || v["name"] != "Bounce" || v["playing"] != false {
		t.Fatal(v, err)
	}
	if _, err = entityOperation(host, "Ball", "game.play", nil, "Open"); err == nil {
		t.Fatal("legacy timeline silently accepted an animation player command")
	}
	v, err = entityOperation(host, "Ball", "game.play", nil, "")
	if err != nil || v["playing"] != true {
		t.Fatal(v, err)
	}
	v, err = entityOperation(host, "Ball", "game.pause_timeline", nil, "")
	if err != nil || v["playing"] != false {
		t.Fatal(v, err)
	}
	time := .25
	v, err = entityOperation(host, "id", "game.seek", &time, "")
	if err != nil || v["time"] != .25 || v["playing"] != false || e.Transform.Position()[1] != 2.5 {
		t.Fatal(v, err)
	}
	time = 1
	v, err = entityOperation(host, "id", "game.seek", &time, "")
	if err != nil || v["time"] != 1.0 || e.Transform.Position()[1] != 10 {
		t.Fatal(v, err)
	}
	other := engine.NewEntity(nil)
	other.SetName("Ball")
	host.SetEntityId(other, "other")
	if _, err := entityOperation(host, "Ball", "game.play", nil, ""); err == nil {
		t.Fatal("ambiguous entity name")
	}
}

func TestGameAnimationSession(t *testing.T) {
	h := engine.NewHost("Animation test", nil, assets.NewMockDB(nil))
	h.Window = windowing.NewHeadless(640, 360)
	defer h.OnClose.Execute()
	h.SetSimulationPaused(true)
	e := h.NewEntity()
	e.SetName("Door")
	h.SetEntityId(e, "id")
	open, err := animation.Decode([]byte(`{"name":"Open","duration":1,"tracks":[
		{"property":"position","axis":"y","keys":[{"time":0,"value":0},{"time":1,"value":4}]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	idle, err := animation.Compile(animation.Clip{Name: "Idle", Duration: 3})
	if err != nil {
		t.Fatal(err)
	}
	config := anim.AnimationPlayer{Default: "Idle", Mode: "once", Speed: 1, RestoreOnStop: true}
	p, err := anim.NewPlayer(h, e, config, map[string]*animation.Plan{"Idle": idle, "Open": open}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	call := NewSession(h).Handler()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for _, script := range []string{
		`kaiju.game.play{id="Door",clip=1}`,
		`kaiju.game.play{id="Door",clip=""}`,
		`kaiju.game.seek{id="Door",time=0.5,clip="Open"}`,
	} {
		raw, _ := json.Marshal(session.Args{"script": script})
		if _, err := call(ctx, "execute", raw); err == nil {
			t.Fatal("accepted", script)
		}
	}
	raw, err := json.Marshal(session.Args{"script": `
		local g=kaiju.game
		local clip=kaiju.describe("game.play").schema.parameters[2]
		assert(clip.optional and clip.name=="clip")
		local a=g.timeline{id="Door"}
		assert(a.name=="Idle" and a.duration==3 and not a.playing)
		assert(a.clips[1]=="Idle" and a.clips[2]=="Open")
		a=g.play{id="id",clip="Open"}
		assert(a.playing and a.name=="Open" and a.time==0)
		a=g.seek{id="Door",time=0.5}
		assert(a.time==0.5 and not a.playing)
		assert(g.find("Door").position[2]==2)
		a=g.play{id="Door"}
		assert(a.playing and a.time==0.5)
		assert(not g.pause_timeline{id="Door"}.playing)
		assert(g.play{id="Door",clip="Open"}.time==0)
		g.seek{id="Door",time=0.75}
		a=g.stop_timeline{id="Door"}
		assert(a.name=="Open" and not a.playing and a.time==0)
	`})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := call(ctx, "execute", raw)
		done <- err
	}()
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			if e.Transform.LocalPosition()[1] != 0 {
				t.Fatal("stop failed to restore position")
			}
			if _, err := entityOperation(h, "Door", "game.play", nil, "Unknown"); err == nil || p.Playing() {
				t.Fatal("played an unknown clip")
			}
			return
		default:
			h.Update(1.0 / 60)
			runtime.Gosched()
		}
	}
}
