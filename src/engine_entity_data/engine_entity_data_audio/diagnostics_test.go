package engine_entity_data_audio

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/audio"
	"testing"
)

func TestAudioTracePlayback(t *testing.T) {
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
	h := &engine.Host{}
	defer h.OnClose.Execute()
	e := engine.NewEntity(nil)
	e.SetName("Token")
	p := &Player{Clip: clip, trigger: "loot", volume: .5, delay: .25, loop: true}
	p.monitor(h, e, "sound", "coin")
	p.attach(h, e, SoundBindingKey())
	Trigger(e, "loot")
	Trigger(e, "loot")
	p.tick(a, e, .125)
	if status := p.trace.snapshot(a); !status.Pending || status.Remaining != .125 || status.Playing {
		t.Fatal(status)
	}
	p.tick(a, e, .125)
	a.PullMix(512)
	if status := p.trace.snapshot(a); !status.Playing || status.Voice == 0 || !status.Decoded || status.Gain != .25 {
		t.Fatal(status)
	}
	p.SetVolume(.25)
	if status := p.trace.snapshot(a); status.Volume != .25 || status.Gain != .125 {
		t.Fatal("stale animated gain", status)
	}
	s, events, cursor := GameInspection(h)
	if len(s) != 1 || s[0].Volume != .25 || len(events) != 2 || events[1].Volume != .5 {
		t.Fatal("gain history", s, events)
	}
	if len(s) != 1 || cursor != 2 || events[0].Event != "requested" || events[1].Event != "started" || events[1].Trigger != "loot" || events[1].Name != "Token" {
		t.Fatal(events)
	}
	a.Stop(p.Handle)
	p.tick(a, e, .1)
	_, events, _ = GameInspection(h)
	if events[2].Event != "finished" {
		t.Fatal(events)
	}
	for range historySize + 3 {
		p.record(a, "failed", "example")
	}
	_, events, cursor = GameInspection(h)
	if len(events) != historySize || events[0].Sequence != cursor-historySize+1 || events[len(events)-1].Sequence != cursor {
		t.Fatal("history cursor", cursor)
	}
	e.OnDestroy.Execute()
	if sources, _, _ := GameInspection(h); len(sources) > 0 {
		t.Fatal(sources)
	}
	h.OnClose.Execute()
	if _, events, _ := GameInspection(h); len(events) > 0 {
		t.Fatal("history leaked across sessions")
	}
}
