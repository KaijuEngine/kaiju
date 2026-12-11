/******************************************************************************/
/* audio_test.go                                                              */
/******************************************************************************/

package audio

import "testing"

// newTestAudio builds an Audio without a platform backend — the volume
// paths only touch the clip maps (empty here), so the mute-cache logic is
// testable without an audio device.
func newTestAudio() *Audio {
	a := &Audio{sfx: map[string]*AudioClip{}, bgm: map[string]*AudioClip{}}
	a.SetSoundVolume(0.5)
	a.SetMusicVolume(0.5)
	a.sfxUnmutedVolume = a.sfxVolume
	a.bgmUnmutedVolume = a.bgmVolume
	return a
}

// TestStrayUnmuteKeepsVolume pins the M6 regression: Unmute* called WITHOUT
// a prior Mute* (e.g. a startup "apply enabled settings" pass) must not
// silence the system — it used to restore the zero-valued unmuted cache and
// set the volume to 0, muting all music and SFX.
func TestStrayUnmuteKeepsVolume(t *testing.T) {
	a := newTestAudio()
	a.UnmuteSounds()
	a.UnmuteMusic()
	if a.IsSoundMuted() {
		t.Errorf("stray UnmuteSounds silenced SFX (volume %g)", a.sfxVolume)
	}
	if a.IsMusicMuted() {
		t.Errorf("stray UnmuteMusic silenced music (volume %g)", a.bgmVolume)
	}
	if a.sfxVolume != 0.5 || a.bgmVolume != 0.5 {
		t.Errorf("volumes drifted: sfx %g bgm %g, want 0.5/0.5", a.sfxVolume, a.bgmVolume)
	}
}

// TestMuteUnmuteRoundTrip pins the normal cycle: Mute* records the current
// volume and Unmute* restores exactly that.
func TestMuteUnmuteRoundTrip(t *testing.T) {
	a := newTestAudio()
	a.SetMusicVolume(0.3)
	a.SetSoundVolume(0.7)
	a.MuteMusic()
	a.MuteSounds()
	if !a.IsMusicMuted() || !a.IsSoundMuted() {
		t.Fatal("Mute* did not silence")
	}
	a.UnmuteMusic()
	a.UnmuteSounds()
	if a.bgmVolume != 0.3 || a.sfxVolume != 0.7 {
		t.Errorf("unmute restored %g/%g, want 0.3/0.7", a.bgmVolume, a.sfxVolume)
	}
}

type gainTestPlatform struct {
	platformAudio
	levels map[VoiceHandle]float32
	next   VoiceHandle
}

func (p *gainTestPlatform) play(_ *AudioClip, volume float32) VoiceHandle {
	p.next++
	p.levels[p.next] = volume
	return p.next
}
func (p *gainTestPlatform) isValidVoiceHandle(h VoiceHandle) bool { _, ok := p.levels[h]; return ok }
func (*gainTestPlatform) setClipVolume(*AudioClip, float32)       {}
func (p *gainTestPlatform) setVolume(h VoiceHandle, v float32)    { p.levels[h] = v }

func TestOneShotGainFollowsSoundVolume(t *testing.T) {
	a := newTestAudio()
	p := &gainTestPlatform{levels: make(map[VoiceHandle]float32)}
	a.platform = p
	a.sfx["step"] = &AudioClip{key: "step", isSFX: true}
	near := a.PlaySoundWithGain("step", 1)
	far := a.PlaySoundWithGain("step", .25)
	if p.levels[near] != .5 || p.levels[far] != .125 {
		t.Fatal("initial attenuation", p.levels)
	}
	a.SetSoundVolume(.8)
	if p.levels[near] != .8 || p.levels[far] != .2 {
		t.Fatal("master change", p.levels)
	}
	a.MuteSounds()
	if p.levels[near] != 0 || p.levels[far] != 0 || a.PlaySoundWithGain("step", 1) != InvalidVoiceHandle {
		t.Fatal("mute", p.levels)
	}
	a.UnmuteSounds()
	if p.levels[far] != .2 {
		t.Fatal("unmute lost relative attenuation", p.levels)
	}
	delete(p.levels, near)
	a.PlaySoundWithGain("step", .5)
	if _, kept := a.soundGains[near]; kept {
		t.Fatal("finished one-shot still retained")
	}
}
