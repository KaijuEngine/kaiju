package audio

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/soloud"
)

func (s *soloudAudio) playSpatial(clip *AudioClip, p matrix.Vec3, inner, outer, gain float32, loop bool) VoiceHandle {
	source := &clip.platform.(*soloudClip).wav.AudioSource
	// Play3d copies these defaults into the new voice before its first mix.
	source.Set3dMinMaxDistance(inner, outer)
	source.Set3dAttenuation(soloud.LINEAR_DISTANCE, 1)
	h := s.engine.Play3d(source, float32(p[0]), float32(p[1]), float32(p[2]), 0, 0, 0, gain, true, 0)
	if !s.engine.IsValidVoiceHandle(h) {
		return InvalidVoiceHandle
	}
	s.engine.SetInaudibleBehavior(h, !loop, false)
	s.engine.SetLooping(h, loop)
	s.engine.SetPause(h, false)
	return VoiceHandle(h)
}

func (s *soloudAudio) moveSpatial(h VoiceHandle, p matrix.Vec3, inner, outer float32) {
	s.engine.Set3dSourcePosition(soloud.Handle(h), float32(p[0]), float32(p[1]), float32(p[2]))
	s.engine.Set3dSourceMinMaxDistance(soloud.Handle(h), inner, outer)
}

func (s *soloudAudio) listener(p, f, up matrix.Vec3) {
	s.engine.Set3dListenerParameters(float32(p[0]), float32(p[1]), float32(p[2]), float32(f[0]), float32(f[1]), float32(f[2]), float32(up[0]), float32(up[1]), float32(up[2]), 0, 0, 0)
}

func (s *soloudAudio) updateSpatial() { s.engine.Update3dAudio() }
func (s *soloudAudio) playbackPosition(h VoiceHandle) float64 {
	return s.engine.GetStreamPosition(soloud.Handle(h))
}
