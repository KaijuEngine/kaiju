package aidriver

import (
	"encoding/json"
	"slices"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/platform/audio"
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
	for _, raw := range []string{`{"query":"game.audio_mix","sound":0}`, `{"query":"game.audio","limit":-1}`, `{"query":"game.audio","unknown":true}`, `{"query":"game.audio","after":-1}`, `{"query":"game.audio","directAfter":-1}`} {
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
	if d := before["direct"].(session.Args); d["cursor"] != uint64(0) || d["historyLost"] != false {
		t.Fatal("no device", d)
	}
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

func TestDirectAudioInspection(t *testing.T) {
	if !build.Ai_driver {
		t.Skip("instrumented builds only")
	}
	a, err := audio.NewCapture(8000, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	const wav = "RIFF\x2c\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
		"\x40\x1f\x00\x00\x40\x1f\x00\x00\x01\x00\x08\x00data\x08\x00\x00\x00\x80\xb0\xf0\xb0\x80\x50\x10\x50"
	clip, err := a.LoadSound(assets.NewMockDB(map[string][]byte{"coin": []byte(wav)}), "coin")
	if err != nil {
		t.Fatal(err)
	}
	q := audioQuery{Limit: 1, After: 99}
	a.Play(clip)
	h := a.ForSource("id", "Token").PlayWithGain(clip, .5)
	d := q.directSnapshot(a)
	if d["cursor"] != uint64(2) || d["historyLost"] != false || d["truncated"] != true || len(d["voices"].([]audio.DirectVoice)) != 1 || len(d["events"].([]audio.DirectEvent)) != 2 {
		t.Fatal(d)
	}
	q.DirectAfter = 1
	for _, id := range []string{"id", "Token"} {
		q.ID = id
		d = q.directSnapshot(a)
		events := d["events"].([]audio.DirectEvent)
		if d["truncated"] != false || len(events) != 1 || events[0].Voice != h {
			t.Fatal(d)
		}
	}
	q.Trigger = "loot"
	d = q.directSnapshot(a)
	if len(d["voices"].([]audio.DirectVoice))+len(d["events"].([]audio.DirectEvent)) != 0 {
		t.Fatal("Stage trigger matched direct voice")
	}
	q.DirectAfter = 2
	for range 129 {
		a.PlaySound("missing")
	}
	if q.directSnapshot(a)["historyLost"] != true {
		t.Fatal("lost cursor undetected")
	}
}
