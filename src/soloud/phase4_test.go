package soloud

// Phase 4 tests: voice & handle management + 3d.
//
//   - TestGetters is the port of testGetters() from sanity.cpp. The Sfxr
//     source (Phase 8) is substituted with a deterministic synthetic tone
//     source and a minimal Filter whose instance carries two params; every
//     getter/setter path exercised is the real Phase 4 code.
//   - TestPlay is the port of testPlay() with the real Phase 7 Wav
//     (generateTestWave). The Bus blocks (Bus.play/playClocked/
//     setChannels) are enabled as of Phase 9.
//   - Test3d is the port of test3d() with the real Wav; the
//     customAttenuatorCollider is a Go type implementing both interfaces.
//   - TestCore is the port of testCore() with the real Wav.
//
// CHECKLASTKNOWN calls compare against the committed C++ reference
// lastknown.wav (1e-5 tolerance). Because Go's cross-file test order
// differs from sanity.cpp's call order, each test consumes its own window
// of the reference — see lastKnownOffsets in sanity_harness_test.go.

import (
	"math"
	"testing"
)

// newTestToneSource builds an AudioSource whose instances are the Phase 3
// counter saw tone, plus Wav-like rewind so the base tape seek (and hence
// looping) works exactly like WavInstance. Replaces generateTestWave(wav)
// until Phase 7.
func newTestToneSource(aEndAt uint32, aChannels uint) *AudioSource {
	a := NewAudioSource()
	a.mChannels = aChannels
	a.vCreateInstance = func() *AudioSourceInstance {
		inst, st := newToneInstance(aEndAt, 1.0, 1)
		// WavInstance-style rewind: restart the stream.
		inst.vRewind = func() Result {
			st.counter = 0
			return SO_NO_ERROR
		}
		return inst
	}
	return a
}

// testFilter substitutes BiquadResonantFilter until Phase 5: a Filter whose
// instance has two FLOAT params (Wet + one more), enough for the
// setFilterParameter/getFilterParameter round trip.
type testFilter struct {
	FilterBase
}

func (f *testFilter) CreateInstance() *FilterInstance {
	fi := NewFilterInstance()
	if res := fi.InitParams(2); res != SO_NO_ERROR {
		panic(res)
	}
	return fi
}

// customAttenuatorCollider mirrors the sanity.cpp class of the same name:
// it implements both AudioCollider and AudioAttenuator, returning 0.5.
type customAttenuatorCollider struct{}

func (customAttenuatorCollider) Collide(aSoloud *Soloud, aAudioInstance3dData *AudioSourceInstance3dData, aUserData int) float32 {
	return 0.5
}

func (customAttenuatorCollider) Attenuate(aDistance float32, aMinDistance float32, aMaxDistance float32, aRolloffFactor float32) float32 {
	return 0.5
}

// TestGetters is the port of testGetters() from sanity.cpp.
func TestGetters(t *testing.T) {
	var scratch [2048]float32
	var res Result
	soloud := NewSoloud()
	// C++: Sfxr sfxr; sfxr.loadPreset(4, 0) — the real Phase 8 Sfxr.
	sfxr := NewSfxr()
	// C++: BiquadResonantFilter filter — substituted (Phase 5).
	filter := &testFilter{}
	res = soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2)
	checkRes(t, res)
	res = sfxr.LoadPreset(4, 0)
	checkRes(t, res)
	sfxr.SetFilter(0, filter)

	check(t, soloud.GetActiveVoiceCount() == 0, "soloud.getActiveVoiceCount() == 0")
	check(t, soloud.GetVoiceCount() == 0, "soloud.getVoiceCount() == 0")

	check(t, !soloud.IsValidVoiceHandle(Handle(0xbaadf00d)), "soloud.isValidVoiceHandle((handle)0xbaadf00d) == 0")
	h := soloud.Play(&sfxr.AudioSource, -1, 0, false, 0)
	check(t, soloud.IsValidVoiceHandle(h), "soloud.isValidVoiceHandle(h)")

	check(t, soloud.GetActiveVoiceCount() == 1, "soloud.getActiveVoiceCount() == 1")
	check(t, soloud.GetVoiceCount() == 1, "soloud.getVoiceCount() == 1")

	var vIn, vOut float32
	vIn = 0.7447
	soloud.SetFilterParameter(h, 0, 0, vIn)
	vOut = soloud.GetFilterParameter(h, 0, 0)
	check(t, math.Abs(float64(vIn-vOut)) < 0.00001, "fabs(v_in - v_out) < 0.00001")

	check(t, soloud.GetStreamTime(h) < 0.00001, "soloud.getStreamTime(h) < 0.00001")
	soloud.Mix(scratch[:], 1000)
	check(t, soloud.GetStreamTime(h) > 0.00001, "soloud.getStreamTime(h) > 0.00001")

	check(t, !soloud.GetPause(h), "soloud.getPause(h) == 0")
	soloud.SetPause(h, true)
	check(t, soloud.GetPause(h), "soloud.getPause(h) != 0")

	oldvol := soloud.GetOverallVolume(h)
	soloud.SetVolume(h, vIn)
	vOut = soloud.GetVolume(h)
	check(t, math.Abs(float64(vIn-vOut)) < 0.00001, "fabs(v_in - v_out) < 0.00001")
	check(t, math.Abs(float64(oldvol-vOut)) > 0.00001, "fabs(oldvol - v_out) > 0.00001")

	soloud.SetPan(h, vIn)
	check(t, math.Abs(float64(vIn-soloud.GetPan(h))) < 0.00001, "fabs(v_in - soloud.getPan(h)) < 0.00001")

	soloud.SetSamplerate(h, vIn)
	check(t, math.Abs(float64(vIn-soloud.GetSamplerate(h))) < 0.00001, "fabs(v_in - soloud.getSamplerate(h)) < 0.00001")

	check(t, !soloud.GetProtectVoice(h), "soloud.getProtectVoice(h) == 0")
	soloud.SetProtectVoice(h, true)
	check(t, soloud.GetProtectVoice(h), "soloud.getProtectVoice(h) != 0")

	soloud.SetRelativePlaySpeed(h, vIn)
	check(t, math.Abs(float64(vIn-soloud.GetRelativePlaySpeed(h))) < 0.00001, "fabs(v_in - soloud.getRelativePlaySpeed(h)) < 0.00001")

	soloud.SetPostClipScaler(vIn)
	check(t, math.Abs(float64(vIn-soloud.GetPostClipScaler())) < 0.00001, "fabs(v_in - soloud.getPostClipScaler()) < 0.00001")

	soloud.SetGlobalVolume(vIn)
	check(t, math.Abs(float64(vIn-soloud.GetGlobalVolume())) < 0.00001, "fabs(v_in - soloud.getGlobalVolume()) < 0.00001")

	check(t, !soloud.GetLooping(h), "soloud.getLooping(h) == 0")
	soloud.SetLooping(h, true)
	check(t, soloud.GetLooping(h), "soloud.getLooping(h) != 0")

	check(t, soloud.GetMaxActiveVoiceCount() > 0, "soloud.getMaxActiveVoiceCount() > 0")
	_ = soloud.SetMaxActiveVoiceCount(123)
	check(t, soloud.GetMaxActiveVoiceCount() == 123, "soloud.getMaxActiveVoiceCount() == 123")

	_ = soloud.Set3dSoundSpeed(123)
	check(t, soloud.Get3dSoundSpeed() == 123, "soloud.get3dSoundSpeed() == 123")

	soloud.Deinit()
}

// TestPlay is the port of testPlay() from sanity.cpp, including the Bus
// blocks (Bus.play/playClocked/setChannels) enabled as of Phase 9.
func TestPlay(t *testing.T) {
	var scratch [2048]float32
	var ref [2048]float32
	var res Result
	soloud := NewSoloud()
	wav := NewWav()
	bus := NewBus()
	generateTestWave(wav) // generateTestWave(wav)
	res = soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2)
	checkRes(t, res)

	h := soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref[:], 1000)
	checkLastKnown(t, ref[:], 2000) // CHECKLASTKNOWN(ref, 2000)
	checkBufNonzero(t, ref[:], 2000)
	soloud.Stop(h)
	soloud.Mix(scratch[:], 1000)
	checkBufZero(t, scratch[:], 2000)
	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.StopAudioSource(&wav.AudioSource)
	soloud.Mix(scratch[:], 1000)
	checkBufZero(t, scratch[:], 2000)
	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.StopAll()
	soloud.Mix(scratch[:], 1000)
	checkBufZero(t, scratch[:], 2000)

	h = soloud.PlayClocked(float64(float32(0.01)), &wav.AudioSource, -1, 0, 0)
	soloud.StopAll()
	h = soloud.PlayClocked(float64(float32(0.015)), &wav.AudioSource, -1, 0, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufNonzero(t, scratch[:], 2000)
	checkBufDiff(t, scratch[:], ref[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, 1, 0, true, 0)
	soloud.SetDelaySamples(h, 10)
	soloud.SetPause(h, false)
	soloud.Mix(scratch[:], 1000)
	checkBufSame(t, scratch[20:], ref[:], 2000-20)
	soloud.StopAll()

	// (The C++ file's own commented-out "not a bug, but a feature of the
	// linear resampler" CHECK_BUF_SAME block is skipped like upstream.)

	// Bus.playClocked block.
	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.PlayClocked(float64(float32(0.01)), &wav.AudioSource, 1, 0)
	soloud.StopAll()
	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.PlayClocked(float64(float32(0.015)), &wav.AudioSource, 1, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufNonzero(t, scratch[:], 2000)
	checkBufDiff(t, scratch[:], ref[:], 2000)
	soloud.StopAll()

	// bus.setChannels(1) block.
	bus.SetChannels(1)
	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.Play(&wav.AudioSource, 1, 0, false)
	soloud.Mix(scratch[:], 1000)
	checkBufNonzero(t, scratch[:], 2000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	soloud.StopAll()

	// bus.setChannels(2) block.
	bus.SetChannels(2)
	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.Play(&wav.AudioSource, 1, 0, false)
	soloud.Mix(scratch[:], 1000)
	checkBufNonzero(t, scratch[:], 2000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	soloud.StopAll()

	// bus.setChannels(4) block.
	bus.SetChannels(4)
	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.Play(&wav.AudioSource, 1, 0, false)
	soloud.Mix(scratch[:], 1000)
	checkBufNonzero(t, scratch[:], 2000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	soloud.StopAll()

	// bus.setChannels(6) block.
	bus.SetChannels(6)
	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.Play(&wav.AudioSource, 1, 0, false)
	soloud.Mix(scratch[:], 1000)
	checkBufNonzero(t, scratch[:], 2000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Seek(h, 0.1)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufNonzero(t, scratch[:], 2000)
	checkBufDiff(t, scratch[:], ref[:], 2000)
	soloud.StopAll()

	h = soloud.PlayBackground(&wav.AudioSource, -1, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufNonzero(t, scratch[:], 2000)
	checkBufGte(t, scratch[:], ref[:], 2000, "scratch", "ref")

	h = soloud.Play(&wav.AudioSource, 0.5, 0, false, 0)
	for i := 0; i < 3000; i++ {
		soloud.Play(&wav.AudioSource, 1.0, 0, false, 0)
	}
	check(t, !soloud.IsValidVoiceHandle(h), "soloud.isValidVoiceHandle(h) == 0")
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, 0.5, 0, false, 0)
	soloud.SetProtectVoice(h, true)
	for i := 0; i < 3000; i++ {
		soloud.Play(&wav.AudioSource, 1.0, 0, false, 0)
	}
	check(t, soloud.IsValidVoiceHandle(h), "soloud.isValidVoiceHandle(h) != 0")
	soloud.StopAll()

	soloud.Deinit()
}

// Test3d is the port of test3d() from sanity.cpp, including the
// Bus.play3d / Bus.play3dClocked blocks at the end (enabled as of Phase 9).
func Test3d(t *testing.T) {
	var customAC customAttenuatorCollider
	var scratch [2048]float32
	var ref [2048]float32
	var res Result
	soloud := NewSoloud()
	wav := NewWav()
	bus := NewBus()
	generateTestWave(wav) // generateTestWave(wav)
	res = soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2)
	checkRes(t, res)
	soloud.Set3dListenerParameters(0, 5, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0)
	soloud.Set3dSoundSpeed(343)
	soloud.SetSpeakerPosition(0, 2, 0, 1)
	soloud.SetSpeakerPosition(0, -2, 0, 1)
	wav.Set3dMinMaxDistance(1, 200)
	wav.Set3dAttenuation(EXPONENTIAL_DISTANCE, 0.5)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(ref[:], 1000)
	checkBufNonzero(t, ref[:], 2000)
	checkLastKnown(t, ref[:], 2000) // CHECKLASTKNOWN(ref, 2000)
	soloud.StopAll()

	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufSame(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	wav.Set3dAttenuation(EXPONENTIAL_DISTANCE, 0.25)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	wav.Set3dAttenuation(EXPONENTIAL_DISTANCE, 0.5)

	wav.Set3dMinMaxDistance(1, 20)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	wav.Set3dMinMaxDistance(1, 200)

	soloud.Play3dClocked(float64(float32(0.01)), &wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, 0)
	soloud.StopAll()
	soloud.Play3dClocked(float64(float32(0.02)), &wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	checkBufNonzero(t, scratch[:], 2000)
	soloud.StopAll()

	soloud.Set3dSoundSpeed(34)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.Set3dSoundSpeed(343)

	soloud.Set3dListenerParameters(1, 1, 1, 0, 1, 0, 1, 0, 0, 1, 0, 0)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.Set3dListenerParameters(0, 5, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0)

	soloud.Set3dListenerPosition(1, 2, 3)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.Set3dListenerParameters(0, 5, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0)

	soloud.Set3dListenerAt(1, 2, 3)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.Set3dListenerParameters(0, 5, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0)

	soloud.Set3dListenerUp(1, 2, 3)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.Set3dListenerParameters(0, 5, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0)

	soloud.Set3dListenerVelocity(1, -1, 0)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.Set3dListenerParameters(0, 5, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0)

	h := soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Set3dSourceAttenuation(h, LINEAR_DISTANCE, 0.5)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Set3dSourceDopplerFactor(h, 2.5)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Set3dSourceMinMaxDistance(h, 1, 20)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Set3dSourcePosition(h, 20, 10, 30)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Set3dSourceVelocity(h, 2, 1, 3)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Set3dSourceParameters(h, 1, 2, 3, 4, 5, 6)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Set3dSourceParameters(h, 1, 2, 3, 4, 5, 6)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	soloud.SetSpeakerPosition(0, 3, -1, -1)
	soloud.SetSpeakerPosition(0, -3, -1, 1)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.SetSpeakerPosition(0, 2, 0, 1)
	soloud.SetSpeakerPosition(0, -2, 0, 1)

	wav.Set3dListenerRelative(true)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	wav.Set3dListenerRelative(false)

	wav.Set3dDistanceDelay(true)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000) // skip time to get to when the sound starts
	soloud.Mix(scratch[:], 1000)
	soloud.Mix(scratch[:], 1000)
	soloud.Mix(scratch[:], 1000)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	wav.Set3dDistanceDelay(false)

	wav.Set3dDopplerFactor(15.0)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	wav.Set3dDopplerFactor(1.0)

	wav.Set3dAttenuator(&customAC)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	wav.Set3dAttenuator(nil)

	wav.Set3dCollider(&customAC)
	soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, -1, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	wav.Set3dCollider(nil)

	wav.SetInaudibleBehavior(false, false) // don't tick, but don't kill if inaudible
	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, 0.0, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	check(t, soloud.IsValidVoiceHandle(h), "soloud.isValidVoiceHandle(h) == 1")
	soloud.StopAll()

	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, 0.0, false, 0)
	soloud.SetInaudibleBehavior(h, false, true) // don't tick, kill if inaudible
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	check(t, !soloud.IsValidVoiceHandle(h), "soloud.isValidVoiceHandle(h) == 0")
	soloud.StopAll()

	wav.SetInaudibleBehavior(false, true) // don't tick, kill if inaudible
	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, 0.0, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	check(t, !soloud.IsValidVoiceHandle(h), "soloud.isValidVoiceHandle(h) == 0")
	soloud.StopAll()

	wav.SetInaudibleBehavior(false, false) // don't tick, but don't kill if inaudible
	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, 0.0, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	soloud.SetVolume(h, 1.0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkBufGte(t, ref[:], scratch[:], 2000, "ref", "scratch") // fails, looks like 3d audio has some initial volume ramp problem..
	soloud.StopAll()

	wav.SetInaudibleBehavior(true, false)
	h = soloud.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, 0.0, false, 0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	soloud.SetVolume(h, 1.0)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	checkBufNonzero(t, scratch[:], 2000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	soloud.StopAll()

	// Bus.play3d block.
	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.Play3d(&wav.AudioSource, 10, 20, 30, 1, 1, 1, 1, false)
	soloud.Update3dAudio()
	soloud.Mix(ref[:], 1000)
	checkBufNonzero(t, ref[:], 2000)
	checkLastKnown(t, ref[:], 2000) // CHECKLASTKNOWN(ref, 2000)
	soloud.StopAll()

	// Bus.play3dClocked block.
	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.Play3dClocked(float64(float32(2.01)), &wav.AudioSource, 10, 20, 30, 1, 1, 1, 1)
	soloud.StopAll()
	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.Play3dClocked(float64(float32(2.02)), &wav.AudioSource, 10, 20, 30, 1, 1, 1, 1)
	soloud.Update3dAudio()
	soloud.Mix(scratch[:], 1000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	checkBufNonzero(t, scratch[:], 2000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	soloud.StopAll()

	var x, y, z float32
	soloud.SetSpeakerPosition(0, 1, 2, 3)
	x, y, z, _ = soloud.GetSpeakerPosition(0)
	check(t, x == 1 && y == 2 && z == 3, "x == 1 && y == 2 && z == 3")
	soloud.SetSpeakerPosition(0, 4, 5, 6)
	x, y, z, _ = soloud.GetSpeakerPosition(0)
	check(t, x != 1 && y != 2 && z != 3, "x != 1 && y != 2 && z != 3")

	soloud.Deinit()
}

// TestCore is the port of testCore() from sanity.cpp — the fader, loop and
// voice-group parts are Phase 4 features; nothing is deferred.
func TestCore(t *testing.T) {
	var scratch [2048]float32
	var ref [2048]float32
	var res Result
	soloud := NewSoloud()
	wav := NewWav()
	generateTestWave(wav) // generateTestWave(wav): finite 16000-sample source
	res = soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2)
	checkRes(t, res)

	soloud.SetPostClipScaler(1.0)
	soloud.SetGlobalVolume(1.0)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref[:], 1000)
	soloud.StopAll()

	soloud.SetGlobalVolume(0.5)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufGte(t, ref[:], scratch[:], 2000, "ref", "scratch")
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.SetGlobalVolume(1.0)

	soloud.SetPostClipScaler(0.5)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufGte(t, ref[:], scratch[:], 2000, "ref", "scratch")
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.SetPostClipScaler(1.0)

	h := soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetPause(h, true)
	soloud.Mix(scratch[:], 1000)
	checkBufZero(t, scratch[:], 2000)
	soloud.StopAll()

	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetPauseAll(true)
	soloud.Mix(scratch[:], 1000)
	checkBufZero(t, scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetRelativePlaySpeed(h, 0.3)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetSamplerate(h, 12345)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetPan(h, 0.75)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetPanAbsolute(h, 0.75, 0.25, 0, 0, 0, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	wav.SetVolume(0.5)
	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufGte(t, ref[:], scratch[:], 2000, "ref", "scratch")
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	wav.SetVolume(1.0)

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetVolume(h, 0.5)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufGte(t, ref[:], scratch[:], 2000, "ref", "scratch")
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.FadeVolume(h, 0.5, 1.0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufGte(t, ref[:], scratch[:], 2000, "ref", "scratch")
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.FadePan(h, 0.75, 1.0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.FadeRelativePlaySpeed(h, 0.5, 1.0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.FadeGlobalVolume(0.5, 1.0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufGte(t, ref[:], scratch[:], 2000, "ref", "scratch")
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.SetGlobalVolume(1.0)

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SchedulePause(h, float64(float32(0.015))) // note: pausescheduler works on mix granularity
	soloud.Mix(scratch[:], 500)
	soloud.Mix(scratch[1000:], 500)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufNonzero(t, scratch[:], 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	check(t, soloud.GetVoiceCount() > 0, "soloud.getVoiceCount() > 0")
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.ScheduleStop(h, float64(float32(0.015))) // note: stopscheduler works on mix granularity
	soloud.Mix(scratch[:], 500)
	soloud.Mix(scratch[1000:], 500)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufNonzero(t, scratch[:], 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	check(t, soloud.GetVoiceCount() == 0, "soloud.getVoiceCount() == 0")
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.OscillateVolume(h, 0.25, 0.75, 0.2)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufGte(t, ref[:], scratch[:], 2000, "ref", "scratch")
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.OscillatePan(h, 0.25, 0.75, 0.2)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.OscillateRelativePlaySpeed(h, 0.75, 1.25, 0.2)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()

	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.OscillateGlobalVolume(0.25, 0.75, 0.2)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000) // CHECKLASTKNOWN(scratch, 2000)
	checkBufGte(t, ref[:], scratch[:], 2000, "ref", "scratch")
	checkBufDiff(t, ref[:], scratch[:], 2000)
	soloud.StopAll()
	soloud.SetGlobalVolume(1.0)

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetLooping(h, false)
	for i := 0; i < 100; i++ {
		soloud.Mix(scratch[:], 1000)
	}
	check(t, soloud.GetVoiceCount() == 0, "soloud.getVoiceCount() == 0")
	soloud.StopAll()

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetLooping(h, true)
	check(t, soloud.GetLoopCount(h) == 0, "soloud.getLoopCount(h) == 0")
	for i := 0; i < 100; i++ {
		soloud.Mix(scratch[:], 1000)
	}
	check(t, soloud.GetVoiceCount() != 0, "soloud.getVoiceCount() != 0")
	check(t, soloud.GetLoopCount(h) != 0, "soloud.getLoopCount(h) != 0")
	soloud.StopAll()

	vg := soloud.CreateVoiceGroup()
	check(t, soloud.IsVoiceGroup(vg), "soloud.isVoiceGroup(vg) != 0")
	check(t, soloud.IsVoiceGroupEmpty(vg), "soloud.isVoiceGroupEmpty(vg) != 0")
	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.AddVoiceToGroup(vg, h)
	check(t, !soloud.IsVoiceGroup(h), "soloud.isVoiceGroup(h) == 0")
	check(t, !soloud.IsVoiceGroupEmpty(vg), "soloud.isVoiceGroupEmpty(vg) == 0")
	soloud.DestroyVoiceGroup(vg)
	check(t, !soloud.IsVoiceGroup(vg), "soloud.isVoiceGroup(vg) == 0")

	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	check(t, soloud.GetStreamPosition(h) == 0, "soloud.getStreamPosition(h) == 0")
	soloud.SetLooping(h, true)
	for i := 0; i < 100; i++ {
		soloud.Mix(scratch[:], 1000)
	}
	check(t, soloud.GetStreamPosition(h) != 0, "soloud.getStreamPosition(h) != 0")
	check(t, soloud.CountAudioSource(&wav.AudioSource) != 0, "soloud.CountAudioSource(&wav.AudioSource) != 0")
	soloud.StopAll()
	check(t, soloud.CountAudioSource(&wav.AudioSource) == 0, "soloud.CountAudioSource(&wav.AudioSource) == 0")

	soloud.Deinit()
}
