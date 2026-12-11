package audio

import (
	"errors"
	"fmt"
	"math"

	"kaijuengine.com/soloud"
	_ "kaijuengine.com/soloud/backend" // Register available device backends.
)

type SoloudHandle = *soloud.Soloud
type SoloudWav = *soloud.Wav

type soloudAudio struct{ engine SoloudHandle }
type captureAudio struct {
	*soloudAudio
	channels int
}

func newPlatformAudio() (platformAudio, error) {
	return newSoloudPlatformAudio(soloud.AUTO, soloud.AUTO, 2)
}

// The null driver advances only when the caller pulls samples.
func newCapturePlatformAudio(sampleRate, channels int) (platformAudio, error) {
	if sampleRate <= 0 || uint64(sampleRate) > math.MaxUint32 || channels <= 0 {
		return nil, errors.New("invalid capture format")
	}
	device, err := newSoloudPlatformAudio(soloud.NULLDRIVER, uint(sampleRate), channels)
	if err != nil {
		return nil, err
	}
	return &captureAudio{device, channels}, nil
}

func newSoloudPlatformAudio(backend, sampleRate uint, channels int) (*soloudAudio, error) {
	engine := soloud.NewSoloud()
	// The C++ default arguments: CLIP_ROUNDOFF flags, AUTO backend/rate/
	// buffer, stereo output. AUTO resolves to WASAPI on Windows (compiled
	// in by default) and to NOSOUND when no device backend is available.
	if res := engine.Init(soloud.CLIP_ROUNDOFF, backend, sampleRate, soloud.AUTO, uint(channels)); res != soloud.SO_NO_ERROR {
		engine.Deinit()
		return nil, fmt.Errorf("failed to initialize soloud: (%d) %s",
			res, engine.GetErrorString(res))
	}
	return &soloudAudio{engine}, nil
}

func (s *soloudAudio) close() { s.engine.Deinit() }

func (s *soloudAudio) newClip(data []byte) (platformClip, error) {
	if len(data) == 0 || uint64(len(data)) > math.MaxUint32 {
		return nil, errors.New("invalid audio data length")
	}
	wav := soloud.NewWav()
	// aCopy=true mirrors the C wrapper's Wav_loadMemEx(..., copy=1,
	// takeOwnership=0): the decoder owns its own copy of the asset bytes.
	if res := wav.LoadMem(data, uint32(len(data)), true, false); res != soloud.SO_NO_ERROR {
		return nil, errors.New(soloud.GetErrorString(res))
	}
	return &soloudClip{wav: wav}, nil
}

func (s *soloudAudio) play(clip *AudioClip, volume float32) VoiceHandle {
	// Volume -1 mirrors the C wrapper's Soloud_play (the C++ default
	// aVolume = -1.0f keeps the source's own volume).
	return VoiceHandle(s.engine.Play(&clip.platform.(*soloudClip).wav.AudioSource, volume, 0, false, 0))
}

func (s *soloudAudio) stop(handle VoiceHandle) {
	s.engine.Stop(soloud.Handle(handle))
}

func (s *soloudAudio) stopSource(clip *AudioClip) {
	s.engine.StopAudioSource(&clip.platform.(*soloudClip).wav.AudioSource)
}

func (s *soloudAudio) isValidVoiceHandle(handle VoiceHandle) bool {
	return s.engine.IsValidVoiceHandle(soloud.Handle(handle))
}

func (s *soloudAudio) seek(handle VoiceHandle, seconds float64) bool {
	return s.engine.Seek(soloud.Handle(handle), seconds) == soloud.SO_NO_ERROR
}

func (s *soloudAudio) setLooping(handle VoiceHandle, looping bool) {
	s.engine.SetLooping(soloud.Handle(handle), looping)
}

func (s *soloudAudio) setVolume(handle VoiceHandle, volume float32) {
	s.engine.SetVolume(soloud.Handle(handle), volume)
}

func (s *soloudAudio) setClipVolume(clip *AudioClip, volume float32) {
	clip.platform.(*soloudClip).wav.SetVolume(volume)
}

// backendName reports the active SoLoud backend ("WASAPI", "NoSound", ...).
func (s *soloudAudio) backendName() string { return s.engine.GetBackendString() }

// streamTime reports the voice's rendered time (advances only while the
// device thread pulls audio).
func (s *soloudAudio) streamTime(handle VoiceHandle) float64 {
	return s.engine.GetStreamTime(soloud.Handle(handle))
}

func (s *soloudAudio) setPitch(handle VoiceHandle, speed float32) {
	// Relative play speed scales the voice's sample rate (pitch), matching
	// the C wrapper's Soloud_setRelativePlaySpeed mapping.
	s.engine.SetRelativePlaySpeed(soloud.Handle(handle), speed)
}

// mixSigned16 renders the current mix into a fresh interleaved int16 buffer
// (samples*channels values). Only valid on the capture backend (the
// NULLDRIVER instance has no device thread competing for the mix).
func (s *captureAudio) mixSigned16(samples int) []int16 {
	if samples > math.MaxInt/s.channels {
		return nil
	}
	buf := make([]int16, samples*s.channels)
	block := int(s.engine.GetBackendBufferSize())
	for offset := 0; offset < samples; {
		frames := min(samples-offset, block)
		s.engine.MixSigned16(buf[offset*s.channels:(offset+frames)*s.channels], uint(frames))
		offset += frames
	}
	return buf
}

// soloudClip is the SoLoud decoded audio backing an AudioClip on desktop.
type soloudClip struct {
	wav SoloudWav
}

func (c *soloudClip) length() float64 {
	return c.wav.GetLength()
}
