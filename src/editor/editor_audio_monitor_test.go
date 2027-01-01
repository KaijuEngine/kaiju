package editor

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestGameAudioMonitorUI(t *testing.T) {
	db, err := assets.NewFileDatabase("editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := engine.NewHost("Monitor", nil, db)
	*h.TextureCache() = rendering.NewTextureCache(nil, db)
	h.Window = windowing.NewHeadless(1280, 720)
	h.UIUpdater, h.UILateUpdater = engine.NewUpdater(), engine.NewUpdater()
	h.UIThreads().Start()
	h.Threads().Start()
	defer h.UIThreads().Stop()
	defer h.Threads().Stop()
	ed := &Editor{host: h, blurred: 1}
	if err := ed.showAudioMonitor(); err != nil {
		t.Fatal(err)
	}
	m := ed.audioMonitor
	defer m.close(nil)
	m.ready = true
	m.data.Backend = "capture"
	m.data.Sources = []stageaudio.SourceStatus{{Name: "Vault", Trigger: "open", Playing: true, EntityActive: true, Gain: .5}}
	m.draw()
	row, _ := m.doc.GetElementById("row0")
	if !row.UI.IsActive() || row.Children[0].InnerLabel().Text() != "Playing" || !strings.Contains(row.Children[1].InnerLabel().Text(), "Vault") {
		t.Fatal("missing active voice")
	}
	button, _ := m.doc.GetElementById("pause")
	button.UI.ExecuteEvent(ui.EventTypeClick)
	if !m.frozen || button.UI.ToButton().Label().Text() != "Resume" {
		t.Fatal("monitor failed to freeze")
	}
	m.busy = true
	for _, el := range m.doc.Elements {
		if el.Attribute("data-bus") == "Sound" && el.Attribute("data-step") == "1" {
			el.UI.ExecuteEvent(ui.EventTypeClick)
			el.UI.ExecuteEvent(ui.EventTypeClick)
			break
		}
	}
	if m.queued["sound"] != float32(.2) {
		t.Fatal("dropped a mixer change while polling", m.queued)
	}
}

func TestGameAudioMonitor(t *testing.T) {
	ed := &Editor{}
	ed.initializeActions()
	if _, ok := ed.actions.Registry().Registered(ActionStageAudioMonitor); !ok {
		t.Fatal("monitor missing")
	}

	calls := 0
	call := func(ctx context.Context, tool string, data json.RawMessage) (mcp.Result, error) {
		calls++
		if calls == 1 {
			if tool != "execute" || !strings.Contains(string(data), "audio_mix") || !strings.Contains(string(data), `"master":0.4`) {
				t.Fatal(tool, string(data))
			}
			return mcp.Result{}, nil
		}
		if tool != "inspect" || !strings.Contains(string(data), "game.audio") {
			t.Fatal(tool, string(data))
		}
		return mcp.Result{Data: json.RawMessage(`{"result":{"backend":"capture","cursor":1,"mixer":{"soundVoices":1,"trim":{"master":0.4}},"events":[{"event":"started","trigger":"ring","voice":2,"gain":0.2}]}}`)}, nil
	}
	s, err := readGameAudio(t.Context(), call, map[string]any{"master": .4})
	if err != nil || s.Backend != "capture" || s.Mixer.SoundVoices != 1 || s.Mixer.Trim.Master != .4 || len(s.Events) != 1 || s.Events[0].Trigger != "ring" {
		t.Fatal(s, err)
	}
	state, label, gain := monitorRow(nil, s.Events[0].SourceStatus, "started")
	if state != "started" || !strings.Contains(label, "ring") || !strings.Contains(gain, "0.20") {
		t.Fatal(state, label, gain)
	}
	state, label, _ = monitorRow(nil, stageaudio.SourceStatus{Error: "missing clip"}, "")
	if state != "Failed" || !strings.Contains(label, "missing clip") {
		t.Fatal(state, label)
	}
}

func TestMonitorIncludesDirectAudio(t *testing.T) {
	call := func(context.Context, string, json.RawMessage) (mcp.Result, error) {
		return mcp.Result{Data: json.RawMessage(`{"result":{
			"backend":"capture","cursor":1,"events":[{"event":"started","tick":5,"voice":1}],
			"direct":{"cursor":2,"voices":[{"kind":"sound","voice":2,"clip":"coin","gain":0.5}],
				"events":[{"event":"failed","clip":"bad","error":"missing","tick":4},{"event":"started","tick":7,"voice":2}]}
		}}`)}, nil
	}
	s, err := readGameAudio(t.Context(), call, nil)
	if err != nil || s.directCount != 1 || len(s.Sources) != 1 || s.Cursor != 3 || len(s.Events) != 3 ||
		s.Events[0].Error != "missing" || s.Events[1].Voice != 1 || s.Events[2].Voice != 2 {
		t.Fatal(s, err)
	}
	state, label, _ := monitorRow(nil, s.Sources[0], "")
	if state != "Playing" || !strings.Contains(label, "direct sound") || !strings.Contains(label, "coin") {
		t.Fatal(state, label)
	}
}
