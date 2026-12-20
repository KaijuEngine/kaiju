/******************************************************************************/
/* soloud.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package audio

import (
	"errors"
	"fmt"
	"math"
	"runtime"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/klib"
)

// VoiceHandle uniquely identifies a voice (an active playback of an AudioClip)
// on the current platform.
type VoiceHandle = uint32

// InvalidVoiceHandle is the sentinel VoiceHandle that is never returned by a
// successful play.
const InvalidVoiceHandle = VoiceHandle(0)

// platformClip holds decoded audio shared by voices playing the same clip.
type platformClip interface {
	length() float64
}

// platformAudio is the contract each platform backend must implement. The
// common Audio type owns all of the higher level state (clips, volumes,
// muting, handles) and defers only the raw playback work to the backend.
type platformAudio interface {
	close()
	newClip(data []byte) (platformClip, error)
	play(clip *AudioClip, volume float32) VoiceHandle
	stop(handle VoiceHandle)
	stopSource(clip *AudioClip)
	isValidVoiceHandle(handle VoiceHandle) bool
	seek(handle VoiceHandle, seconds float64) bool
	setLooping(handle VoiceHandle, looping bool)
	setVolume(handle VoiceHandle, volume float32)
	setPitch(handle VoiceHandle, speed float32)
	setClipVolume(clip *AudioClip, volume float32)
	// streamTime reports how much audio the voice has rendered.
	streamTime(handle VoiceHandle) float64
	// backendName reports the active backend for diagnostics ("WASAPI",
	// "NoSound", "WebAudio", ...).
	backendName() string
}

// mixPulled is an optional platformAudio extension: a backend whose mix is
// rendered manually by the caller (the wav-capture path) instead of by a
// device thread. Only the desktop SoLoud NULLDRIVER instance implements it.
type mixPulled interface {
	mixSigned16(samples int) []int16
}

// AudioClip is a loaded music or sound clip. The platform-specific decoded
// audio lives in platform; playback state that the common audio owns lives
// here.
type AudioClip struct {
	key   string
	isSFX bool

	platform platformClip
}

// Audio owns the clip caches and playback controls. Use its methods on the
// owning game or editor thread. Device mixing runs on a separate thread.
type Audio struct {
	mix              *DiagnosticMix
	direct           *directHistory
	diagnosticTick   uint64
	cleanup          runtime.Cleanup
	musicGains       map[VoiceHandle]float32
	soundGains       map[VoiceHandle]float32 // relative levels of live attenuated one-shots
	platform         platformAudio
	sfxVolume        float32
	bgmVolume        float32
	sfxUnmutedVolume float32
	bgmUnmutedVolume float32
	sfx              map[string]*AudioClip
	bgm              map[string]*AudioClip
}

// New opens the preferred device or a real-time silent mixer.
func New() (*Audio, error) {
	audio := &Audio{
		sfx: make(map[string]*AudioClip),
		bgm: make(map[string]*AudioClip),
	}
	platform, err := newPlatformAudio()
	if err != nil {
		return nil, err
	}
	return newWithPlatform(audio, platform), nil
}

// NewCapture creates a device-free mixer. Only PullMix advances its voices.
// Supported channel counts are 1, 2, 4, 6 and 8.
func NewCapture(sampleRate, channels int) (*Audio, error) {
	audio := &Audio{
		sfx: make(map[string]*AudioClip),
		bgm: make(map[string]*AudioClip),
	}
	platform, err := newCapturePlatformAudio(sampleRate, channels)
	if err != nil {
		return nil, err
	}
	return newWithPlatform(audio, platform), nil
}

// newWithPlatform finishes initializing an Audio struct around a live
// platform backend (the shared tail of New and NewCapture).
func newWithPlatform(audio *Audio, platform platformAudio) *Audio {
	audio.platform = platform
	audio.cleanup = runtime.AddCleanup(audio, func(p platformAudio) { p.close() }, platform)
	audio.SetSoundVolume(0.5)
	audio.SetMusicVolume(0.5)
	// Cache the unmuted volumes so a stray Unmute* without a prior Mute*
	// restores the defaults instead of silencing everything (the caches'
	// zero value would set the volume to 0 — Mute* refreshes them, but
	// nothing else does).
	audio.sfxUnmutedVolume = audio.sfxVolume
	audio.bgmUnmutedVolume = audio.bgmVolume
	return audio
}

// Close stops the mixer and releases the output device. Call it on the audio
// owner thread after playback has finished. Repeated calls are harmless.
func (a *Audio) Close() {
	if a == nil || a.platform == nil {
		return
	}
	a.cleanup.Stop()
	a.platform.close()
	a.platform = nil
	a.direct = nil
	clear(a.sfx)
	clear(a.bgm)
	clear(a.musicGains)
	clear(a.soundGains)
}

// PullMix renders samples frames of the current mix and returns them as
// interleaved 16-bit samples (samples*channels values). It only works on a
// capture Audio (NewCapture); a device-backed system has no manual mix
// (the device thread owns it) and returns false.
func (a *Audio) PullMix(samples int) ([]int16, bool) {
	if mp, ok := a.platform.(mixPulled); ok && samples > 0 {
		pcm := mp.mixSigned16(samples)
		return pcm, pcm != nil
	}
	return nil, false
}

func (a *Audio) MusicById(id string) (*AudioClip, bool) {
	c, ok := a.bgm[id]
	return c, ok
}

func (a *Audio) SoundById(id string) (*AudioClip, bool) {
	c, ok := a.sfx[id]
	return c, ok
}

func (a *Audio) SoundVolume() float32 {
	return a.sfxVolume
}

func (a *Audio) MusicVolume() float32 {
	return a.bgmVolume
}

func (a *Audio) IsSoundMuted() bool {
	return a.sfxVolume <= math.SmallestNonzeroFloat32
}

func (a *Audio) IsMusicMuted() bool {
	return a.bgmVolume <= math.SmallestNonzeroFloat32
}

func (a *Audio) UnloadClip(clip *AudioClip) {
	if clip == nil || a.platform == nil {
		return
	}
	a.StopSource(clip)
	if cache := a.cache(clip.isSFX); cache[clip.key] == clip {
		delete(cache, clip.key)
	}
}

func (a *Audio) MuteSounds() {
	if !a.IsSoundMuted() {
		a.sfxUnmutedVolume = a.sfxVolume
	}
	a.SetSoundVolume(0)
}

func (a *Audio) UnmuteSounds() {
	a.SetSoundVolume(a.sfxUnmutedVolume)
}

func (a *Audio) MuteMusic() {
	if !a.IsMusicMuted() {
		a.bgmUnmutedVolume = a.bgmVolume
	}
	a.SetMusicVolume(0)
}

func (a *Audio) UnmuteMusic() {
	a.SetMusicVolume(a.bgmUnmutedVolume)
}

func (a *Audio) LoadMusic(adb assets.Database, key string) (*AudioClip, error) {
	return a.load(adb, key, false)
}

func (a *Audio) LoadSound(adb assets.Database, key string) (*AudioClip, error) {
	return a.load(adb, key, true)
}

// RenameClip retains playback state while changing a project asset key.
func (a *Audio) RenameClip(from, to string) {
	for _, cache := range []map[string]*AudioClip{a.sfx, a.bgm} {
		if clip := cache[from]; clip != nil && cache[to] == nil {
			delete(cache, from)
			clip.key = to
			cache[to] = clip
		}
	}
}

func (a *Audio) cache(sound bool) map[string]*AudioClip {
	if sound {
		return a.sfx
	}
	return a.bgm
}

func (a *Audio) load(db assets.Database, key string, sound bool) (*AudioClip, error) {
	if c := a.cache(sound)[key]; c != nil {
		return c, nil
	}
	clip, err := a.LoadPreview(db, key, sound)
	if err != nil {
		return nil, err
	}
	a.cache(sound)[key] = clip
	return clip, nil
}

// LoadPreview reads the current asset without replacing or reusing a cached
// clip. An editor audition must not stop other voices using the same asset.
func (a *Audio) LoadPreview(db assets.Database, key string, sound bool) (*AudioClip, error) {
	if a == nil || a.platform == nil {
		return nil, errors.New("audio device is closed")
	}
	if key == "" {
		return nil, errors.New("blank audio asset key")
	}
	data, err := db.Read(key)
	if err != nil {
		return nil, err
	}
	platform, err := a.platform.newClip(data)
	if err != nil {
		return nil, fmt.Errorf("decode audio %q: %w", key, err)
	}
	clip := &AudioClip{key: key, platform: platform, isSFX: sound}
	a.platform.setClipVolume(clip, a.BusGain(sound))
	return clip, nil
}

func (a *Audio) Play(clip *AudioClip) VoiceHandle {
	// A preview clip may outlive the mix it was loaded under.
	return a.PlayWithGain(clip, 1)
}

// PlayWithGain applies a per-voice multiplier without changing the cached clip.
// Start even silent loops so the playhead advances while muted or out of range.
func (a *Audio) PlayWithGain(clip *AudioClip, gain float32) VoiceHandle {
	return a.ForSource("", "").PlayWithGain(clip, gain)
}

// PlayWithGain starts a clip associated with this source.
func (p Playback) PlayWithGain(clip *AudioClip, gain float32) VoiceHandle {
	a := p.device
	if a == nil || a.platform == nil || clip == nil {
		p.failure(clip, "missing clip or audio device")
		return InvalidVoiceHandle
	}
	if math.IsNaN(float64(gain)) {
		p.failure(clip, "invalid gain")
		return InvalidVoiceHandle
	}
	gain = klib.Clamp(gain, 0, 1)
	gains := &a.musicGains
	if clip.isSFX {
		gains = &a.soundGains
	}
	h := a.platform.play(clip, gain*a.BusGain(clip.isSFX))
	a.trackGain(gains, h, gain)
	if build.Ai_driver {
		p.started(clip, h, DirectVoice{Volume: gain})
	}
	return h
}

// Forget completed voices as new ones enter a category, including when
// its master volume stays constant for the lifetime of the game.
func (a *Audio) trackGain(gains *map[VoiceHandle]float32, h VoiceHandle, gain float32) {
	if h == InvalidVoiceHandle {
		return
	}
	if *gains == nil {
		*gains = make(map[VoiceHandle]float32)
	}
	for old := range *gains {
		if !a.platform.isValidVoiceHandle(old) {
			if build.Ai_driver {
				a.finishDirect(old)
			}
			delete(*gains, old)
		}
	}
	(*gains)[h] = gain
}

func (a *Audio) Stop(handle VoiceHandle) {
	if a.platform == nil {
		return
	}
	if build.Ai_driver {
		a.stopDirect(handle)
	}
	a.platform.stop(handle)
	delete(a.soundGains, handle)
	delete(a.musicGains, handle)
}

func (a *Audio) StopSource(clip *AudioClip) {
	if clip != nil && a.platform != nil {
		if build.Ai_driver && a.direct != nil {
			for h, v := range a.direct.live {
				if v.clip == clip {
					a.stopDirect(h)
				}
			}
		}
		a.platform.stopSource(clip)
	}
}

func (a *Audio) IsValidVoiceHandle(handle VoiceHandle) bool {
	return a.platform != nil && a.platform.isValidVoiceHandle(handle)
}

// Seek returns true when a live voice successfully seeks to seconds.
func (a *Audio) Seek(handle VoiceHandle, seconds float64) bool {
	return seconds >= 0 && !math.IsInf(seconds, 0) && a.IsValidVoiceHandle(handle) && a.platform.seek(handle, seconds)
}

func (a *Audio) PlaySound(key string) (*AudioClip, VoiceHandle) {
	if sfx, ok := a.sfx[key]; ok {
		return sfx, a.Play(sfx)
	}
	a.missingClip(key, true)
	return nil, 0
}

// PlaySoundWithGain starts a cached one-shot at a level relative to the SFX
// slider. Set the initial voice level before playback to avoid a loud attack.
func (a *Audio) PlaySoundWithGain(key string, gain float32) VoiceHandle {
	clip := a.sfx[key]
	if clip == nil {
		a.missingClip(key, true)
		return InvalidVoiceHandle
	}
	if !(gain > 0) || a.sfxVolume == 0 {
		return InvalidVoiceHandle
	}
	return a.PlayWithGain(clip, gain)
}

func (a *Audio) PlayMusic(key string) (*AudioClip, VoiceHandle) {
	if bgm, ok := a.bgm[key]; ok {
		return bgm, a.PlayMusicVoice(bgm, 1)
	}
	a.missingClip(key, false)
	return nil, 0
}

func (a *Audio) SetLooping(handle VoiceHandle, looping bool) {
	if a.platform != nil {
		a.platform.setLooping(handle, looping)
		if build.Ai_driver && a.direct != nil {
			if v := a.direct.live[handle]; v != nil {
				v.Loop = looping
			}
		}
	}
}

// SetPitch changes a voice's playback speed relative to its natural rate
// (1 = normal). Invalid handles are ignored.
func (a *Audio) SetPitch(handle VoiceHandle, speed float32) {
	if a.platform != nil {
		a.platform.setPitch(handle, speed)
	}
}

// StreamTime reports how much of the voice has actually rendered in
// seconds (diagnostics: a dead device thread leaves it at 0 while the
// voice handle still reports valid).
func (a *Audio) StreamTime(handle VoiceHandle) float64 {
	if a.platform == nil {
		return 0
	}
	return a.platform.streamTime(handle)
}

// BackendName reports the platform backend's name (diagnostics: a silent
// NoSound fallback looks identical to a muted system from the game code).
func (a *Audio) BackendName() string {
	if a.platform == nil {
		return ""
	}
	return a.platform.backendName()
}

func (a *Audio) SetSoundVolume(volume float32) {
	a.sfxVolume = klib.Clamp(volume, 0.0, 1.0)
	level := a.BusGain(true)
	for _, clip := range a.sfx {
		a.platform.setClipVolume(clip, level)
	}
	for h, gain := range a.soundGains {
		if a.platform.isValidVoiceHandle(h) {
			a.platform.setVolume(h, gain*level)
		} else {
			if build.Ai_driver {
				a.finishDirect(h)
			}
			delete(a.soundGains, h)
		}
	}
}

func (a *Audio) SetMusicVolume(volume float32) {
	a.bgmVolume = klib.Clamp(volume, 0.0, 1.0)
	level := a.BusGain(false)
	for handle, gain := range a.musicGains {
		if a.platform.isValidVoiceHandle(handle) {
			a.platform.setVolume(handle, gain*level)
		} else {
			if build.Ai_driver {
				a.finishDirect(handle)
			}
			delete(a.musicGains, handle)
		}
	}
	for _, clip := range a.bgm {
		a.platform.setClipVolume(clip, level)
	}
}

func (c *AudioClip) Length() float64 {
	return c.platform.length()
}
