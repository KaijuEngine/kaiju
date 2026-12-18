package engine_entity_data_audio

import (
	"log/slog"
	"sync/atomic"
	"weak"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/audio"
)

// Player is one Stage audio source with one independently controlled voice.
// Re-triggering a source restarts it. Separate sources may share the clip.
type Player struct {
	host                  weak.Pointer[engine.Host]
	Clip                  *audio.AudioClip
	Handle                audio.VoiceHandle
	trigger               string
	volume, radius, delay float32
	loop                  bool
	requested             atomic.Bool
	remaining             float32
	trace                 *sourceTrace
}

type MusicPlayer = Player

func (p *Player) Volume() float32 { return p.volume }

// SetVolume changes the per-source gain without restarting its voice.
func (p *Player) SetVolume(gain float32) {
	p.volume = min(max(gain, 0), 1)
	if h := p.host.Value(); h != nil && h.Audio() != nil && p.Handle != 0 {
		h.Audio().SetSoundVoiceGain(p.Handle, p.volume)
		h.Audio().SetMusicVoiceGain(p.Handle, p.volume)
	}
}

// Trigger requests playback on matching sources. Calls from gameplay updaters
// are coalesced and applied on the host thread after the simulation tick.
func Trigger(e *engine.Entity, name string) bool {
	if e == nil || name == "" {
		return false
	}
	matched := false
	for _, key := range []string{MusicBindingKey(), SoundBindingKey()} {
		for _, item := range e.NamedData(key) {
			if p, ok := item.(*Player); ok && p.trigger == name {
				p.requested.Store(true)
				matched = true
			}
		}
	}
	return matched
}

func (p *Player) load(h *engine.Host, e *engine.Entity, id string, sound bool) {
	kind, key := "music", MusicBindingKey()
	if sound {
		kind, key = "sound", SoundBindingKey()
	}
	if build.Ai_driver {
		p.host = weak.Make(h)
		p.monitor(h, e, kind, id)
	}
	a := h.Audio()
	if id == "" {
		p.record(a, "failed", "no clip assigned")
		return
	}
	if a == nil {
		p.record(a, "failed", "audio device unavailable")
		return
	}
	var err error
	if sound {
		p.Clip, err = a.LoadSound(h.AssetDatabase(), id)
	} else {
		p.Clip, err = a.LoadMusic(h.AssetDatabase(), id)
	}
	if err != nil {
		slog.Error("failed to load audio clip", "id", id, "error", err)
		p.record(a, "failed", err.Error())
		return
	}
	p.record(a, "loaded", "")
	p.attach(h, e, key)
}

func (p *Player) attach(h *engine.Host, e *engine.Entity, key string) {
	p.host = weak.Make(h)
	e.AddNamedData(key, p)
	if p.trigger == "" {
		p.requested.Store(true)
		// Wait for the first complete camera and entity poses for 3D sources.
		if p.radius <= 0 {
			p.tick(h.Audio(), e, 0)
		}
	}
	cancel := h.AddPoseFollower(func(dt float64) {
		p.tick(h.Audio(), e, float32(dt))
	})
	e.OnDestroy.Add(func() { cancel(); p.Stop() })
}

func (p *Player) tick(a *audio.Audio, e *engine.Entity, dt float32) {
	requested := p.requested.Swap(false)
	if a == nil {
		return
	}
	if p.trace != nil && p.Handle != 0 && !a.IsValidVoiceHandle(p.Handle) {
		p.record(a, "finished", "")
		p.Handle = 0
	}
	if !e.IsActive() {
		if p.Handle != 0 {
			a.Stop(p.Handle)
			p.record(a, "stopped", "")
			p.Handle = 0
		}
		p.remaining = 0
		if p.trigger == "" && (requested || p.loop) {
			p.requested.Store(true)
		} else if requested {
			p.record(a, "inactive", "")
		}
		return
	}
	if requested {
		p.remaining = max(p.delay, 0)
		p.record(a, "requested", "")
	}
	start := requested || p.remaining > 0
	if start {
		p.remaining = max(0, p.remaining-dt)
		start = p.remaining == 0
	}
	if start && p.Handle != 0 {
		a.Stop(p.Handle)
		p.record(a, "stopped", "")
		p.Handle = 0
	}
	gain := min(max(p.volume, 0), 1)
	if p.radius > 0 {
		if !start && (p.Handle == 0 || !a.IsValidVoiceHandle(p.Handle)) {
			p.Handle = 0
			return
		}
		if h := p.host.Value(); h != nil {
			h.FollowAudioCamera()
		}
		position := e.Transform.WorldPosition()
		inner := min(1, p.radius*0.1)
		if start {
			p.Handle = a.Play3D(p.Clip, position, inner, p.radius, gain, p.loop)
		} else {
			a.Move3D(p.Handle, position, inner, p.radius, gain)
		}
	} else if start {
		p.Handle = a.PlayWithGain(p.Clip, gain)
		if p.Handle != 0 && p.loop {
			a.SetLooping(p.Handle, true)
		}
	}
	if start {
		if p.Handle == 0 {
			p.record(a, "failed", "mixer could not start voice")
		} else {
			p.record(a, "started", "")
		}
	}
}

// Stop cancels both scheduled and currently playing audio on the host thread.
func (p *Player) Stop() {
	p.requested.Store(false)
	p.remaining = 0
	if host := p.host.Value(); host != nil && host.Audio() != nil && p.Handle != 0 {
		host.Audio().Stop(p.Handle)
		p.record(host.Audio(), "stopped", "")
	}
	p.Handle = 0
}
