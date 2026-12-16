package aidriver

import (
	"bytes"
	"encoding/json"
	"errors"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/platform/audio"
)

type audioQuery struct {
	ID, Trigger string
	After       uint64
	Limit       int
}

type audioLevels struct {
	Master, Music, Sound *float32
	Reset                bool
}

func (b *batch) inspectAudio(name string, raw []byte) (any, error) {
	h := b.d.host
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if name == "game.audio_mix" {
		var m audioLevels
		if err := dec.Decode(&m); err != nil {
			return nil, err
		}
		hasLevels := m.Master != nil || m.Sound != nil || m.Music != nil
		if hasLevels == m.Reset {
			return nil, errors.New("game.audio_mix needs one or more levels or reset=true")
		}
		for _, v := range []*float32{m.Master, m.Music, m.Sound} {
			if v != nil && (*v < 0 || *v > 1) {
				return nil, errors.New("game.audio_mix levels must be between 0 and 1")
			}
		}
		applied, err := dispatch(b.ctx, h, func(ch chan bool) { ch <- m.apply(h.Audio()) })
		if err == nil && !applied {
			return nil, errors.New("audio device unavailable")
		}
		return applied, err
	}
	q := audioQuery{Limit: 100}
	if err := dec.Decode(&q); err != nil {
		return nil, err
	}
	if q.Limit < 1 || q.Limit > 500 {
		return nil, errors.New("game.audio limit must be 1..500")
	}
	return dispatch(b.ctx, h, func(ch chan session.Args) { ch <- q.snapshot(h) })
}

func (m audioLevels) apply(a *audio.Audio) bool {
	if a == nil || a.BackendName() == "" {
		return false
	}
	mix := a.DiagnosticMix()
	if m.Reset {
		mix = audio.DiagnosticMix{Master: 1, Music: 1, Sound: 1}
	}
	if m.Master != nil {
		mix.Master = *m.Master
	}
	if m.Music != nil {
		mix.Music = *m.Music
	}
	if m.Sound != nil {
		mix.Sound = *m.Sound
	}
	return a.SetDiagnosticMix(mix)
}

func (q audioQuery) snapshot(h *engine.Host) session.Args {
	all, history, cursor := stageaudio.GameInspection(h)
	matches := func(s stageaudio.SourceStatus) bool {
		return (q.ID == "" || q.ID == s.ID || q.ID == s.Name) && (q.Trigger == "" || q.Trigger == s.Trigger)
	}
	sources := []stageaudio.SourceStatus{}
	events := []stageaudio.AudioEvent{}
	truncated := false
	for _, s := range all {
		if !matches(s) {
			continue
		}
		if len(sources) == q.Limit {
			truncated = true
			break
		}
		sources = append(sources, s)
	}
	for _, e := range history {
		if e.Sequence > q.After && matches(e.SourceStatus) {
			events = append(events, e)
		}
	}
	result := session.Args{
		"sources": sources, "events": events, "cursor": cursor, "truncated": truncated,
		"historyLost": q.After > cursor || q.After < cursor-uint64(len(history)),
		"backend":     "unavailable",
	}
	if a := h.Audio(); a != nil && a.BackendName() != "" {
		result["backend"] = a.BackendName()
		music, sound := a.ActiveVoices()
		result["mixer"] = session.Args{"music": a.MusicVolume(), "sound": a.SoundVolume(), "musicVoices": music, "soundVoices": sound, "trim": a.DiagnosticMix()}
	}
	return result
}
