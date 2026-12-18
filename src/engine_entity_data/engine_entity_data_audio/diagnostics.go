package engine_entity_data_audio

import (
	"slices"
	"sync"

	"kaijuengine.com/engine"
	"kaijuengine.com/platform/audio"
)

// SourceStatus describes a single Stage binding, including a clip that failed
// to load. Gain is before spatial attenuation, not a measurement of loudness.
type SourceStatus struct {
	Instance     uint64            `json:"instance"`
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Kind         string            `json:"kind"`
	Clip         string            `json:"clip"`
	Trigger      string            `json:"trigger"`
	Loop         bool              `json:"loop"`
	EntityActive bool              `json:"entityActive"`
	Decoded      bool              `json:"decoded"`
	Seconds      float64           `json:"seconds"`
	Delay        float32           `json:"delay"`
	Remaining    float32           `json:"remaining"`
	Radius       float32           `json:"radius"`
	Volume       float32           `json:"volume"`
	Gain         float32           `json:"gain"`
	Playing      bool              `json:"playing"`
	Pending      bool              `json:"pending"`
	Voice        audio.VoiceHandle `json:"voice"`
	StreamTime   float64           `json:"streamTime"`
	Error        string            `json:"error,omitempty"`
}

type AudioEvent struct {
	Sequence uint64 `json:"sequence"`
	Tick     uint64 `json:"tick"`
	Event    string `json:"event"`
	SourceStatus
}

const historySize = 128

type sourceTrace struct {
	history *audioHistory
	entity  *engine.Entity
	player  *Player
	status  SourceStatus
}
type audioHistory struct {
	sequence, next uint64
	sources        []*sourceTrace
	events         [historySize]AudioEvent
}

// Initialization, playback and snapshots all run on the owning host thread.
// Trigger only sets an atomic request from gameplay workers. Record coalesced
// requests as the mixer consumes them, never access the device on a worker.
var histories sync.Map // *engine.Host -> *audioHistory

func (p *Player) monitor(h *engine.Host, e *engine.Entity, kind, clip string) {
	raw, ok := histories.Load(h)
	if !ok {
		raw = &audioHistory{}
		histories.Store(h, raw)
		h.OnClose.Add(func() { histories.Delete(h) })
	}
	history := raw.(*audioHistory)
	history.next++
	t := &sourceTrace{history: history, entity: e, player: p, status: SourceStatus{
		Instance: history.next, Kind: kind, Clip: clip, Trigger: p.trigger, Loop: p.loop, Delay: p.delay, Radius: p.radius, Volume: p.volume,
	}}
	p.trace = t
	history.sources = append(history.sources, t)
	e.OnDestroy.Add(func() {
		history.sources = slices.DeleteFunc(history.sources, func(other *sourceTrace) bool { return other == t })
	})
}

func (t *sourceTrace) snapshot(a *audio.Audio) SourceStatus {
	p := t.player
	s := t.status
	s.Volume = p.volume
	s.ID, s.Name, s.EntityActive = string(t.entity.Id()), t.entity.Name(), t.entity.IsActive()
	s.Remaining = p.remaining
	s.Pending = p.requested.Load() || p.remaining > 0
	if a != nil {
		s.Gain = min(max(s.Volume, 0), 1) * a.BusGain(s.Kind == "sound")
		s.Playing = p.Handle != 0 && a.IsValidVoiceHandle(p.Handle)
		if s.Playing {
			s.Voice = p.Handle
			s.StreamTime = a.StreamTime(p.Handle)
		}
	}
	return s
}

func (p *Player) record(a *audio.Audio, event, problem string) {
	t := p.trace
	if t == nil {
		return
	}
	if event == "started" || problem != "" {
		t.status.Error = problem
	}
	if !t.status.Decoded && p.Clip != nil {
		t.status.Decoded = true
		t.status.Seconds = p.Clip.Length()
	}
	var tick uint64
	if h := p.host.Value(); h != nil {
		_, tick, _ = h.SimulationState()
	}
	history := t.history
	history.sequence++
	status := t.snapshot(a)
	// Ended voices can already be invalid when observed.
	status.Voice = p.Handle
	history.events[(history.sequence-1)%historySize] = AudioEvent{history.sequence, tick, event, status}
}

// GameInspection copies current Stage audio and chronological history. Only
// ai_driver builds collect events. Call from the host thread between ticks.
func GameInspection(h *engine.Host) ([]SourceStatus, []AudioEvent, uint64) {
	raw, ok := histories.Load(h)
	if !ok {
		return nil, nil, 0
	}
	t := raw.(*audioHistory)
	sources := make([]SourceStatus, 0, len(t.sources))
	for _, s := range t.sources {
		sources = append(sources, s.snapshot(h.Audio()))
	}
	count := min(t.sequence, historySize)
	events := make([]AudioEvent, count)
	for i := range count {
		events[i] = t.events[(t.sequence-count+i)%historySize]
	}
	return sources, events, t.sequence
}
