package aidriver

import (
	"testing"

	"kaijuengine.com/engine"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
)

func TestGameTimeline(t *testing.T) {
	host := engine.NewHost("timeline", nil, nil)
	e := engine.NewEntity(host.WorkGroup())
	e.SetName("Ball")
	host.SetEntityId(e, "id")
	if _, err := entityOperation(host, "id", "game.play", nil); err == nil {
		t.Fatal("played a missing clip")
	}
	const raw = `{"name":"Bounce","mode":"loop","speed":1,"autoplay":false,"keyframes":[{"time":0,"position":[0,0,0],"rotation":[0,0,0],"scale":[1,1,1],"interpolation":"linear"},{"time":1,"position":[0,10,0],"interpolation":"linear"}]}`
	tween.TimelineEntityData{Clip: raw}.Init(e, host)
	v, err := entityOperation(host, "id", "game.timeline", nil)
	if err != nil || v["name"] != "Bounce" || v["playing"] != false {
		t.Fatal(v, err)
	}
	v, err = entityOperation(host, "Ball", "game.play", nil)
	if err != nil || v["playing"] != true {
		t.Fatal(v, err)
	}
	v, err = entityOperation(host, "Ball", "game.pause_timeline", nil)
	if err != nil || v["playing"] != false {
		t.Fatal(v, err)
	}
	time := .25
	v, err = entityOperation(host, "id", "game.seek", &time)
	if err != nil || v["time"] != .25 || v["playing"] != false || e.Transform.Position()[1] != 2.5 {
		t.Fatal(v, err)
	}
	time = 1
	v, err = entityOperation(host, "id", "game.seek", &time)
	if err != nil || v["time"] != 1.0 || e.Transform.Position()[1] != 10 {
		t.Fatal(v, err)
	}
	other := engine.NewEntity(nil)
	other.SetName("Ball")
	host.SetEntityId(other, "other")
	if _, err := entityOperation(host, "Ball", "game.play", nil); err == nil {
		t.Fatal("ambiguous entity name")
	}
}
