package audio

import (
	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

// Spatial voices use the same clip cache and SFX volume as ordinary sounds.
// Desktop and capture both render these voices through SoLoud.
type spatialBackend interface {
	playSpatial(*AudioClip, matrix.Vec3, float32, float32, float32, bool) VoiceHandle
	moveSpatial(VoiceHandle, matrix.Vec3, float32, float32)
	listener(matrix.Vec3, matrix.Vec3, matrix.Vec3)
	updateSpatial()
}

func (a *Audio) SetListener(position, forward, up matrix.Vec3) {
	if b, ok := a.platform.(spatialBackend); ok {
		b.listener(position, forward, up)
	}
}

func (a *Audio) Update3D() {
	if b, ok := a.platform.(spatialBackend); ok {
		b.updateSpatial()
	}
}

func (a *Audio) Play3D(clip *AudioClip, position matrix.Vec3, inner, outer, gain float32, loop bool) VoiceHandle {
	return a.ForSource("", "").Play3D(clip, position, inner, outer, gain, loop)
}

// Play3D starts a spatial sound associated with this source.
func (p Playback) Play3D(clip *AudioClip, position matrix.Vec3, inner, outer, gain float32, loop bool) VoiceHandle {
	a := p.device
	if a == nil {
		return InvalidVoiceHandle
	}
	if position.IsNaN() || position.IsInf(0) {
		p.failure(clip, "invalid spatial position")
		return InvalidVoiceHandle
	}
	b, ok := a.platform.(spatialBackend)
	if !ok || clip == nil || !clip.isSFX || !(inner > 0 && outer > inner && gain >= 0 && gain <= 1) {
		p.failure(clip, "spatial playback needs a spatial backend, sound clip, 0 < inner < outer and gain in 0..1")
		return InvalidVoiceHandle
	}
	h := b.playSpatial(clip, position, inner, outer, gain*a.BusGain(true), loop)
	if h != InvalidVoiceHandle {
		a.trackGain(&a.soundGains, h, gain)
	}
	if build.Ai_driver {
		p.started(clip, h, DirectVoice{Volume: gain, Loop: loop, Spatial: true, Position: position})
	}
	return h
}

func (a *Audio) Move3D(h VoiceHandle, pos matrix.Vec3, inner, outer, gain float32) {
	previous, tracked := a.soundGains[h]
	if !tracked || !(inner > 0 && outer > inner && gain >= 0 && gain <= 1) || pos.IsNaN() || pos.IsInf(0) {
		return
	}
	if b, ok := a.platform.(spatialBackend); ok {
		b.moveSpatial(h, pos, inner, outer)
		if build.Ai_driver && a.direct != nil {
			if v := a.direct.live[h]; v != nil {
				v.Position = pos
			}
		}
		if previous != gain {
			a.soundGains[h] = gain
			a.platform.setVolume(h, gain*a.BusGain(true))
		}
	}
}

// PlayMusicVoice starts a looping music layer at its own relative gain.
// Music volume changes preserve the balance of a crossfade in progress.
func (a *Audio) PlayMusicVoice(clip *AudioClip, gain float32) VoiceHandle {
	return a.ForSource("", "").PlayMusicVoice(clip, gain)
}

// PlayMusicVoice starts a looping music layer associated with this source.
func (p Playback) PlayMusicVoice(clip *AudioClip, gain float32) VoiceHandle {
	a := p.device
	if a == nil || a.platform == nil || clip == nil || clip.isSFX || !(gain >= 0 && gain <= 1) {
		p.failure(clip, "music playback needs an audio device, music clip and gain in 0..1")
		return InvalidVoiceHandle
	}
	h := a.platform.play(clip, gain*a.BusGain(false))
	if h != InvalidVoiceHandle {
		a.platform.setLooping(h, true)
		a.trackGain(&a.musicGains, h, gain)
	}
	if build.Ai_driver {
		p.started(clip, h, DirectVoice{Volume: gain, Loop: true})
	}
	return h
}

func (a *Audio) SetMusicVoiceGain(h VoiceHandle, gain float32) {
	if _, ok := a.musicGains[h]; ok && gain >= 0 && gain <= 1 {
		a.musicGains[h] = gain
		a.platform.setVolume(h, gain*a.BusGain(false))
	}
}

func (a *Audio) PlaybackPosition(h VoiceHandle) float64 {
	if p, ok := a.platform.(interface{ playbackPosition(VoiceHandle) float64 }); ok {
		return p.playbackPosition(h)
	}
	return a.StreamTime(h)
}
