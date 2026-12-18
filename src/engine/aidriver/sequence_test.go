package aidriver

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/sequence"
	runtimeSequence "kaijuengine.com/engine_entity_data/engine_entity_data_sequence"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
)

func TestGameSequenceControls(t *testing.T) {
	h := engine.NewHost("sequence", nil, nil)
	h.Updater, h.LateUpdater = engine.NewUpdater(), engine.NewUpdater()
	h.FixedClock().SetFixedTimeStep(.25)
	e := h.NewEntity()
	h.SetEntityId(e, "controller")
	const raw = `{"root":"intro","clips":[{"id":"intro","name":"Intro","mode":"once","speed":1,"duration":1,"tracks":[{"property":"event","keys":[{"time":0.5,"value":"line"}]}]}]}`
	runtimeSequence.SequenceEntityData{Sequence: raw}.Init(e, h)
	const clip = `{"name":"Jump","mode":"loop","speed":1,"keyframes":[{"time":0,"position":[0,0,0],"rotation":[0,0,0],"scale":[1,1,1],"interpolation":"linear"},{"time":1,"position":[0,10,0],"interpolation":"linear"}]}`
	tween.TimelineEntityData{Clip: clip}.Init(e, h)
	time := .25
	v, err := entityOperation(h, "controller", "game.seek", &time)
	if err != nil || v["kind"] != "sequence" || v["eventCount"] != uint64(0) {
		t.Fatal(v, err)
	}
	if v, err = playbackOperation(h, "controller", "game.seek", &time, "timeline"); err != nil || v["name"] != "Jump" || e.Transform.Position()[1] != 2.5 {
		t.Fatal(v, err)
	}
	if v, err = entityOperation(h, "controller", "game.play", nil); err != nil || v["playing"] != true {
		t.Fatal(v, err)
	}
	h.StepSimulation()
	h.AdvanceSimulation(1)
	v, err = entityOperation(h, "controller", "game.pause_timeline", nil)
	if err != nil || v["playing"] != false || v["time"] != .5 || v["eventCount"] != uint64(1) || v["lastEvent"].(sequence.Cue).Value != "line" {
		t.Fatal(v, err)
	}
	if _, err := playbackOperation(h, "controller", "game.play", nil, "sprite"); err == nil {
		t.Fatal("retargeted missing player")
	}
}
