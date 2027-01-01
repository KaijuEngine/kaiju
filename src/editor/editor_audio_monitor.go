package editor

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/audio"
)

type audioSnapshot struct {
	Backend string
	Mixer   struct {
		Sound, Music             float32
		MusicVoices, SoundVoices int
		Trim                     audio.DiagnosticMix
	}
	Sources     []stageaudio.SourceStatus
	Events      []stageaudio.AudioEvent
	Cursor      uint64
	Truncated   bool
	directCount int
}

type gameAudioMonitor struct {
	ed                          *Editor
	call                        mcp.Handler
	manager                     ui.Manager
	doc                         *document.Document
	cancel                      context.CancelFunc
	queued                      map[string]any
	data                        audioSnapshot
	events, frozen, busy, ready bool
	page                        int
}

const audioRows = 8

func (ed *Editor) showAudioMonitor() error {
	if ed.audioMonitor != nil {
		return nil
	}
	call, _, connectErr := ed.liveGameClient("")
	m := &gameAudioMonitor{ed: ed, call: call}
	m.manager.Init(ed.host)
	cfg := struct {
		Buses []string
		Rows  [audioRows]int
	}{Buses: []string{"Master", "Music", "Sound"}}
	for i := range cfg.Rows {
		cfg.Rows[i] = i
	}
	doc, err := markup.DocumentFromHTMLAsset(&m.manager, "editor/ui/overlay/audio_monitor.go.html", cfg, map[string]func(*document.Element){
		"closeMonitor": m.close,
		"sources":      func(*document.Element) { m.events = false; m.page = 0; m.draw() },
		"events":       func(*document.Element) { m.events = true; m.page = 0; m.draw() },
		"next":         func(*document.Element) { m.page++; m.draw() },
		"previous":     func(*document.Element) { m.page--; m.draw() },
		"pause": func(*document.Element) {
			m.frozen = !m.frozen
			m.text("pause", map[bool]string{true: ed.host.Messages.Label("editor.stage.resume", "Resume"), false: ed.host.Messages.Label("editor.stage.freeze", "Freeze")}[m.frozen])
		},
		"level": m.level,
		"reset": func(*document.Element) {
			if m.ready {
				m.data.Mixer.Trim = audio.DiagnosticMix{Master: 1, Music: 1, Sound: 1}
				m.changeMix()
			}
		},
	})
	if err != nil {
		m.manager.Shutdown()
		return err
	}
	m.doc = doc
	ed.audioMonitor = m
	ed.BlurInterface()
	m.draw()
	if connectErr != nil {
		m.text("status", connectErr.Error())
		return nil
	}
	m.poll()
	return nil
}

func (m *gameAudioMonitor) close(*document.Element) {
	if m.ed.audioMonitor != m {
		return
	}
	m.ed.audioMonitor = nil
	if m.cancel != nil {
		m.cancel()
	}
	m.doc.Destroy()
	m.manager.Shutdown()
	m.ed.FocusInterface()
}

func (m *gameAudioMonitor) text(id, value string) {
	e, _ := m.doc.GetElementById(id)
	l := e.InnerLabel()
	if e.UI.IsType(ui.ElementTypeButton) {
		l = e.UI.ToButton().Label()
	}
	if l != nil && l.Text() != value {
		l.SetText(value)
	}
}

func (m *gameAudioMonitor) poll() {
	if m.ed.audioMonitor != m || m.call == nil {
		return
	}
	if !m.frozen {
		m.fetch(nil)
	}
	m.ed.host.RunAfterTime(400*time.Millisecond, m.poll)
}

func (m *gameAudioMonitor) level(el *document.Element) {
	if !m.ready {
		return
	}
	t := &m.data.Mixer.Trim
	var v *float32
	switch el.Attribute("data-bus") {
	case "Master":
		v = &t.Master
	case "Music":
		v = &t.Music
	case "Sound":
		v = &t.Sound
	default:
		return
	}
	step := 1
	if el.Attribute("data-step") == "-1" {
		step = -1
	}
	*v = float32(min(10, max(0, int(*v*10+.5)+step))) / 10
	m.changeMix()
}

// Coalesce rapid button presses while a previous request is in flight.
func (m *gameAudioMonitor) changeMix() {
	t := m.data.Mixer.Trim
	m.queued = map[string]any{"master": t.Master, "music": t.Music, "sound": t.Sound}
	m.draw()
	m.fetch(m.queued)
}

// Never block the editor on a stalled or exiting game. Bind this monitor to
// one job for its lifetime so a queued change cannot land on a new launch.
func (m *gameAudioMonitor) fetch(levels map[string]any) {
	if m.call == nil || m.busy {
		return
	}
	m.queued = nil
	m.busy = true
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	m.cancel = cancel
	call := m.call
	host := m.ed.host
	go func() {
		defer cancel()
		data, err := readGameAudio(ctx, call, levels)
		host.RunOnMainThread(func() {
			if m.ed.audioMonitor != m {
				return
			}
			m.busy = false
			if err != nil {
				m.text("status", host.Messages.Label("editor.stage.unavailable", "Game audio unavailable.")+" "+err.Error())
				m.ready = false
				m.call = nil
				return
			}
			if m.queued != nil {
				m.fetch(m.queued)
				return
			}
			if !m.frozen || levels != nil {
				m.data = data
				m.ready = true
				m.draw()
			}
		})
	}()
}

func readGameAudio(ctx context.Context, call mcp.Handler, levels map[string]any) (audioSnapshot, error) {
	var response struct {
		Result struct {
			audioSnapshot
			Direct struct {
				Voices    []audio.DirectVoice
				Events    []audio.DirectEvent
				Cursor    uint64
				Truncated bool
			}
		}
	}
	if levels != nil {
		raw, err := json.Marshal(map[string]any{"script": "return kaiju.game.audio_mix(kaiju.params())", "params": levels})
		if err != nil {
			return audioSnapshot{}, err
		}
		if _, err = call(ctx, "execute", raw); err != nil {
			return audioSnapshot{}, err
		}
	}
	res, err := call(ctx, "inspect", json.RawMessage(`{"query":"game.audio","limit":500}`))
	if err != nil {
		return audioSnapshot{}, err
	}
	raw, err := json.Marshal(res.Data)
	if err != nil {
		return audioSnapshot{}, err
	}
	if err = json.Unmarshal(raw, &response); err != nil {
		return audioSnapshot{}, err
	}
	if response.Result.Backend == "" {
		return audioSnapshot{}, errors.New("missing game.audio response")
	}
	// Merge only for display. Keep each stream in sequence order at a
	// shared tick, since the two cursors have no relative ordering.
	d, direct := response.Result.audioSnapshot, response.Result.Direct
	d.directCount = len(direct.Voices)
	d.Cursor += direct.Cursor
	d.Truncated = d.Truncated || direct.Truncated
	for _, v := range direct.Voices {
		d.Sources = append(d.Sources, monitorDirect(v))
	}
	for _, e := range direct.Events {
		s := monitorDirect(e.DirectVoice)
		s.Error = e.Error
		if s.Error != "" && s.Clip != "" {
			s.Name += "  /  " + s.Clip
		}
		d.Events = append(d.Events, stageaudio.AudioEvent{Tick: e.Tick, Event: e.Event, SourceStatus: s})
	}
	if len(direct.Events) != 0 {
		slices.SortStableFunc(d.Events, func(a, b stageaudio.AudioEvent) int { return cmp.Compare(a.Tick, b.Tick) })
	}
	return d, nil
}

func monitorDirect(v audio.DirectVoice) stageaudio.SourceStatus {
	return stageaudio.SourceStatus{
		Name: cmp.Or(v.Name, v.ID), Trigger: "direct " + v.Kind, Clip: v.Clip,
		Kind: v.Kind, Voice: v.Voice, StreamTime: v.StreamTime, Gain: v.Gain, EntityActive: true, Playing: true,
	}
}

func monitorText(m *localization.Messages, text string) string {
	switch text {
	case "failed":
		return m.Label("editor.stage.ui.failedAudio", "failed")
	case "loaded":
		return m.Label("editor.stage.ui.loaded", "loaded")
	case "finished":
		return m.Label("editor.stage.ui.finished", "finished")
	case "stopped":
		return m.Label("editor.stage.ui.stopped", "stopped")
	case "inactive":
		return m.Label("editor.stage.ui.inactive", "inactive")
	case "requested":
		return m.Label("editor.stage.ui.requested", "requested")
	case "started":
		return m.Label("editor.stage.ui.started", "started")
	case "unavailable":
		return m.Label("editor.stage.ui.unavailable", "unavailable")
	case "no clip assigned":
		return m.Label("editor.stage.ui.noClip", "no clip assigned")
	case "audio device unavailable":
		return m.Label("editor.stage.ui.noAudio", "audio device unavailable")
	case "mixer could not start voice":
		return m.Label("editor.stage.ui.noVoice", "mixer could not start voice")
	case "direct sound":
		return m.Label("editor.stage.ui.directSound", "direct sound")
	case "direct music":
		return m.Label("editor.stage.ui.directMusic", "direct music")
	case "music":
		return m.Label("editor.stage.ui.music", "music")
	case "sound":
		return m.Label("editor.stage.ui.sound", "sound")
	}
	return text
}

func monitorRow(msg *localization.Messages, s stageaudio.SourceStatus, event string) (state, name, level string) {
	trigger := s.Trigger
	// Direct voices have no Stage instance. Preserve all user-defined triggers.
	if s.Instance == 0 && s.ID == "" && trigger == "direct "+s.Kind {
		trigger = monitorText(msg, trigger)
		if s.Name == "" {
			s.Name = msg.Label("editor.stage.ui.mixer", "Mixer")
		}
	}
	if trigger == "" {
		trigger = msg.Label("editor.stage.autoplay", "autoplay")
	}
	name = fmt.Sprintf("%s  /  %s  /  %s", s.Name, trigger, s.Clip)
	level = fmt.Sprintf("%s   %s %.2f", monitorText(msg, s.Kind), msg.Label("editor.stage.gain", "gain"), s.Gain)
	if s.Voice != 0 {
		level = fmt.Sprintf("#%d   %.1fs   %.2f", s.Voice, s.StreamTime, s.Gain)
	}
	switch {
	case event != "":
		state = event
	case s.Error != "":
		state = msg.Label("editor.stage.failed", "Failed")
	case !s.EntityActive:
		state = msg.Label("editor.stage.inactive", "Inactive")
	case s.Pending:
		state = fmt.Sprintf("%s %.2fs", msg.Label("editor.stage.pending", "Pending"), s.Remaining)
	case s.Playing && s.Gain == 0:
		state = msg.Label("editor.stage.silent", "Silent")
	case s.Playing:
		state = msg.Label("editor.stage.playing", "Playing")
	default:
		state = msg.Label("editor.stage.idle", "Idle")
	}
	if s.Error != "" {
		name = s.Name + "  /  " + monitorText(msg, s.Error)
	}
	return
}

func (m *gameAudioMonitor) draw() {
	d := m.data
	msg := m.ed.host.Messages
	t := d.Mixer.Trim
	music, sound := msg.Label("editor.music", "Music"), msg.Label("editor.sound", "Sound")
	if m.ready {
		m.text("status", fmt.Sprintf("%s    %s    %s  %d  ·  %.0f%%     %s  %d  ·  %.0f%%", monitorText(msg, d.Backend), msg.Label("editor.stage.voices", "Voices"), music, d.Mixer.MusicVoices, d.Mixer.Music*100, sound, d.Mixer.SoundVoices, d.Mixer.Sound*100))
	}
	for _, bus := range []struct {
		id, label string
		gain      float32
	}{{"Master", msg.Label("editor.stage.master", "Master"), t.Master}, {"Music", music, t.Music}, {"Sound", sound, t.Sound}} {
		label := bus.label
		if m.ready && d.Backend != "unavailable" {
			label = fmt.Sprintf("%s %.0f%%", label, bus.gain*100)
		}
		m.text(bus.id, label)
	}
	n := len(d.Sources)
	summary := fmt.Sprintf("%s  %d", msg.Label("editor.stage.stageSources", "Stage sources"), n-d.directCount)
	if d.directCount > 0 {
		summary += fmt.Sprintf(" · %s  %d", msg.Label("editor.stage.directVoices", "Direct voices"), d.directCount)
	}
	if d.Truncated {
		summary += " " + msg.Label("editor.stage.moreFilter", "(more via game.audio filter)")
	}
	if m.events {
		n = len(d.Events)
		summary = fmt.Sprintf("%s  %d / %d", msg.Label("editor.stage.newest", "Events, newest first"), n, d.Cursor)
	}
	m.text("summary", summary)
	pages := max(1, (n+audioRows-1)/audioRows)
	m.page = min(pages-1, max(m.page, 0))
	m.text("page", fmt.Sprintf("%d / %d", m.page+1, pages))
	for i := range audioRows {
		row, _ := m.doc.GetElementById(fmt.Sprint("row", i))
		j := m.page*audioRows + i
		if j >= n {
			row.UI.Hide()
			continue
		}
		row.UI.Show()
		var status, name, gain string
		if m.events {
			e := d.Events[n-1-j]
			status, name, gain = monitorRow(msg, e.SourceStatus, fmt.Sprintf("%d  %s", e.Tick, monitorText(msg, e.Event)))
		} else {
			status, name, gain = monitorRow(msg, d.Sources[j], "")
		}
		for k, v := range []string{status, name, gain} {
			cell := row.Children[k]
			if l := cell.InnerLabel(); l.Text() != v {
				l.SetText(v)
				cell.SetAttribute("title", v)
			}
		}
	}
}
