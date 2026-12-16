package aidriver

import (
	"encoding/json"
	"slices"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/platform/windowing"
)

func TestGameAudioInspection(t *testing.T) {
	h := &engine.Host{Window: &windowing.Window{}}
	defer h.OnClose.Execute()
	s := NewSession(h)
	if slices.Contains(s.Capabilities, "game.audio") != build.Ai_driver {
		t.Fatal(s.Capabilities)
	}
	call := s.Handler()
	for _, raw := range []string{`{"query":"game.audio_mix","sound":0}`, `{"query":"game.audio","limit":-1}`, `{"query":"game.audio","unknown":true}`, `{"query":"game.audio","after":-1}`} {
		if _, err := call(t.Context(), "inspect", json.RawMessage(raw)); err == nil {
			t.Fatal(raw)
		}
	}
	if !build.Ai_driver {
		if _, err := call(t.Context(), "inspect", json.RawMessage(`{"query":"game.audio"}`)); err == nil {
			t.Fatal("diagnostics outside instrumented build")
		}
		return
	}
	for _, raw := range []string{`{"script":"kaiju.game.audio_mix{master=1.2}"}`, `{"script":"kaiju.game.audio_mix{reset=true,music=0}"}`, `{"script":"kaiju.game.audio_mix{}"}`} {
		if _, err := call(t.Context(), "execute", json.RawMessage(raw)); err == nil {
			t.Fatal(raw)
		}
	}
	e := engine.NewEntity(nil)
	e.SetName("Chime")
	stageaudio.PlayMusicEntityData{}.Init(e, h)
	stageaudio.PlaySoundEntityData{SoundId: "door", Trigger: "open"}.Init(e, h)
	q := audioQuery{Limit: 1}
	before := q.snapshot(h)
	if before["truncated"] != true || before["cursor"] != uint64(2) || before["backend"] != "unavailable" {
		t.Fatal(before)
	}
	q.After = 1
	q.Trigger = "open"
	q.ID = "Chime"
	after := q.snapshot(h)
	events := after["events"].([]stageaudio.AudioEvent)
	if len(events) != 1 || events[0].Event != "failed" || events[0].Error != "audio device unavailable" || events[0].Clip != "door" || after["historyLost"] != false {
		t.Fatal(after)
	}
	q.After = 3
	if q.snapshot(h)["historyLost"] != true {
		t.Fatal("future cursor accepted")
	}
}
