package audio

import (
	"cmp"
	"slices"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

// Playback labels calls without changing the cached clip or other voices.
type Playback struct {
	device   *Audio
	id, name string
	stage    bool
}

// ForSource associates new direct voices with an optional entity ID and name.
// Labels are copied at play time. The mixer never holds a gameplay entity.
func (a *Audio) ForSource(id, name string) Playback {
	return Playback{device: a, id: id, name: name}
}

// StagePlayback is reserved for Stage bindings, which already trace the
// playback request and its outcome in their own per-source history.
func (a *Audio) StagePlayback() Playback {
	return Playback{device: a, stage: true}
}

// DirectVoice describes one mixer voice started outside a Stage binding.
// Gain includes the bus and diagnostic mix, before spatial attenuation.
type DirectVoice struct {
	Voice            VoiceHandle `json:"voice"`
	ID               string      `json:"id"`
	Name             string      `json:"name"`
	Clip             string      `json:"clip"`
	Kind             string      `json:"kind"`
	Loop             bool        `json:"loop"`
	Volume           float32     `json:"volume"`
	Gain             float32     `json:"gain"`
	Spatial          bool        `json:"spatial"`
	Position         matrix.Vec3 `json:"position"`
	StreamTime       float64     `json:"streamTime"`
	PlaybackPosition float64     `json:"playbackPosition"`
}

type DirectEvent struct {
	Sequence uint64 `json:"sequence"`
	Tick     uint64 `json:"tick"`
	Event    string `json:"event"`
	Error    string `json:"error,omitempty"`
	DirectVoice
}

type liveVoice struct {
	DirectVoice
	clip *AudioClip
}

// All access is on the mixer owner thread. The device thread never writes
// diagnostics. Completed clips are not retained by the event ring.
type directHistory struct {
	live   map[VoiceHandle]*liveVoice
	cursor uint64
	events [128]DirectEvent
}

func (a *Audio) recordDirect(v DirectVoice, event, problem string) {
	if a.direct == nil {
		a.direct = &directHistory{live: make(map[VoiceHandle]*liveVoice)}
	}
	d := a.direct
	d.cursor++
	d.events[(d.cursor-1)%uint64(len(d.events))] = DirectEvent{
		Sequence: d.cursor, Tick: a.diagnosticTick, Event: event, Error: problem, DirectVoice: v,
	}
}

func (p Playback) describe(c *AudioClip, v *DirectVoice) {
	v.ID, v.Name = p.id, p.name
	if c != nil {
		v.Clip, v.Kind = c.key, "music"
		if c.isSFX {
			v.Kind = "sound"
		}
		v.Gain = v.Volume * p.device.BusGain(c.isSFX)
	}
}

func (a *Audio) missingClip(key string, sound bool) {
	if build.Ai_driver {
		a.ForSource("", "").failure(&AudioClip{key: key, isSFX: sound}, "clip is not loaded")
	}
}

func (p Playback) failure(c *AudioClip, problem string) {
	if build.Ai_driver && !p.stage && p.device != nil {
		var v DirectVoice
		p.describe(c, &v)
		p.device.recordDirect(v, "failed", problem)
	}
}

func (p Playback) started(c *AudioClip, h VoiceHandle, v DirectVoice) {
	if p.stage {
		return
	}
	p.describe(c, &v)
	if h == InvalidVoiceHandle {
		p.device.recordDirect(v, "failed", "mixer could not start voice")
		return
	}
	v.Voice = h
	p.device.recordDirect(v, "started", "")
	p.device.direct.live[h] = &liveVoice{v, c}
}

func (a *Audio) refreshDirect(v *liveVoice) {
	v.Clip = v.clip.key
	if v.clip.isSFX {
		v.Volume = a.soundGains[v.Voice]
	} else {
		v.Volume = a.musicGains[v.Voice]
	}
	v.Gain = v.Volume * a.BusGain(v.clip.isSFX)
}

func (a *Audio) finishDirect(h VoiceHandle) {
	if a.direct == nil {
		return
	}
	if v := a.direct.live[h]; v != nil {
		a.refreshDirect(v)
		a.recordDirect(v.DirectVoice, "finished", "")
		delete(a.direct.live, h)
	}
}

// A mixer can complete or steal a voice before an explicit stop arrives.
func (a *Audio) stopDirect(h VoiceHandle) {
	if a.direct == nil {
		return
	}
	if v := a.direct.live[h]; v != nil {
		if !a.IsValidVoiceHandle(h) {
			a.finishDirect(h)
			return
		}
		a.refreshDirect(v)
		v.StreamTime, v.PlaybackPosition = a.StreamTime(h), a.PlaybackPosition(h)
		a.recordDirect(v.DirectVoice, "stopped", "")
		delete(a.direct.live, h)
	}
}

// PollDirectVoices observes completions on the host thread between ticks.
func (a *Audio) PollDirectVoices(tick uint64) {
	a.diagnosticTick = tick
	if a.direct != nil {
		for h := range a.direct.live {
			if !a.IsValidVoiceHandle(h) {
				a.finishDirect(h)
			}
		}
	}
}

// DirectInspection copies direct voices and their chronological history.
// Inspect on the owner thread. Only ai_driver builds collect these records.
func (a *Audio) DirectInspection() ([]DirectVoice, []DirectEvent, uint64) {
	if a == nil || a.direct == nil {
		return nil, nil, 0
	}
	d := a.direct
	voices := make([]DirectVoice, 0, len(d.live))
	for h, v := range d.live {
		if !a.IsValidVoiceHandle(h) {
			a.finishDirect(h)
			continue
		}
		a.refreshDirect(v)
		v.StreamTime, v.PlaybackPosition = a.StreamTime(h), a.PlaybackPosition(h)
		voices = append(voices, v.DirectVoice)
	}
	slices.SortFunc(voices, func(a, b DirectVoice) int { return cmp.Compare(a.Voice, b.Voice) })
	size := uint64(len(d.events))
	count := min(d.cursor, size)
	events := make([]DirectEvent, count)
	for i := range count {
		events[i] = d.events[(d.cursor-count+i)%size]
	}
	return voices, events, d.cursor
}
