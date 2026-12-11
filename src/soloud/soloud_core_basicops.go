package soloud

// This file corresponds to src/core/soloud_core_basicops.cpp (SoLoud
// 20200207): core "basic" operations — play, stop, etc.
//
// C++ default arguments (soloud.h) must be passed explicitly, matching the
// Init() convention established in Phase 3:
//   - play:            aVolume = -1.0f, aPan = 0.0f, aPaused = 0, aBus = 0
//   - playClocked:     aVolume = -1.0f, aPan = 0.0f, aBus = 0
//   - playBackground:  aVolume = -1.0f, aPaused = 0, aBus = 0

import "math"

// Play mirrors Soloud::play(AudioSource &aSound, float aVolume, float aPan,
// bool aPaused, unsigned int aBus): play a sound.
func (s *Soloud) Play(aSound *AudioSource, aVolume float32, aPan float32, aPaused bool, aBus uint) Handle {
	if aSound.mFlags&SINGLE_INSTANCE != 0 {
		// Only one instance allowed, stop others
		aSound.Stop()
	}

	// Creation of an audio instance may take significant amount of time,
	// so let's not do it inside the audio thread mutex.
	aSound.mSoloud = s
	instance := aSound.CreateInstance()

	s.lockAudioMutex_internal()
	ch := s.findFreeVoice_internal()
	if ch < 0 {
		s.unlockAudioMutex_internal()
		// delete instance — GC no-op.
		// C++ returns the handle-typed UNKNOWN_ERROR value.
		return Handle(UNKNOWN_ERROR)
	}
	if aSound.mAudioSourceID == 0 {
		aSound.mAudioSourceID = s.mAudioSourceID
		s.mAudioSourceID++
	}
	s.mVoice[ch] = instance
	s.mVoice[ch].mAudioSourceID = aSound.mAudioSourceID
	s.mVoice[ch].mBusHandle = Handle(aBus)
	s.mVoice[ch].Init(aSound, int(s.mPlayIndex))
	s.m3dData[ch].Init(aSound)

	s.mPlayIndex++

	// 20 bits, skip the last one (top bits full = voice group)
	if s.mPlayIndex == 0xfffff {
		s.mPlayIndex = 0
	}

	if aPaused {
		s.mVoice[ch].mFlags |= PAUSED
	}

	s.setVoicePan_internal(uint(ch), aPan)
	if aVolume < 0 {
		s.setVoiceVolume_internal(uint(ch), aSound.mVolume)
	} else {
		s.setVoiceVolume_internal(uint(ch), aVolume)
	}

	// Fix initial voice volume ramp up
	for i := 0; i < MAX_CHANNELS; i++ {
		s.mVoice[ch].mCurrentChannelVolume[i] = s.mVoice[ch].mChannelVolume[i] * s.mVoice[ch].mOverallVolume
	}

	s.setVoiceRelativePlaySpeed_internal(uint(ch), 1)

	for i := 0; i < FILTERS_PER_STREAM; i++ {
		if aSound.mFilter[i] != nil {
			s.mVoice[ch].mFilter[i] = aSound.mFilter[i].CreateInstance()
		}
	}

	s.mActiveVoiceDirty = true

	s.unlockAudioMutex_internal()

	return s.getHandleFromVoice_internal(uint(ch))
}

// PlayClocked mirrors Soloud::playClocked(time aSoundTime, AudioSource
// &aSound, float aVolume, float aPan, unsigned int aBus): play a sound
// delayed relative to the last playClocked call.
func (s *Soloud) PlayClocked(aSoundTime float64, aSound *AudioSource, aVolume float32, aPan float32, aBus uint) Handle {
	h := s.Play(aSound, aVolume, aPan, true, aBus)
	s.lockAudioMutex_internal()
	// mLastClockedTime is cleared to zero at start of every output buffer
	lasttime := s.mLastClockedTime
	if lasttime == 0 {
		s.mLastClockedTime = aSoundTime
		lasttime = aSoundTime
	}
	s.unlockAudioMutex_internal()
	// C++: (int)floor((aSoundTime - lasttime) * mSamplerate) — time is
	// double, mSamplerate (unsigned int) promotes to double.
	samples := int(math.Floor((aSoundTime - lasttime) * float64(s.mSamplerate)))
	// Make sure we don't delay too much (or overflow)
	if samples < 0 || samples > 2048 {
		samples = 0
	}
	s.SetDelaySamples(h, uint32(samples))
	s.SetPause(h, false)
	return h
}

// PlayBackground mirrors Soloud::playBackground(AudioSource &aSound, float
// aVolume, bool aPaused, unsigned int aBus): play a sound in "background"
// mode (both channels at full volume).
func (s *Soloud) PlayBackground(aSound *AudioSource, aVolume float32, aPaused bool, aBus uint) Handle {
	h := s.Play(aSound, aVolume, 0.0, aPaused, aBus)
	s.SetPanAbsolute(h, 1.0, 1.0, 0, 0, 0, 0)
	return h
}

// Seek mirrors Soloud::seek(handle aVoiceHandle, time aSeconds).
func (s *Soloud) Seek(aVoiceHandle Handle, aSeconds float64) Result {
	res := SO_NO_ERROR
	singleres := SO_NO_ERROR
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		singleres = s.mVoice[ch].Seek(aSeconds, s.mScratch.mData, s.mScratchSize)
		if singleres != SO_NO_ERROR {
			res = singleres
		} else {
			// Discard samples prefetched at the old playback position.
			s.mVoice[ch].mLeftoverSamples = 0
			s.mVoice[ch].mSrcOffset = 0
		}
	})
	return res
}

// Stop mirrors Soloud::stop(handle aVoiceHandle): stop playing a sound.
func (s *Soloud) Stop(aVoiceHandle Handle) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.stopVoice_internal(uint(ch))
	})
}

// StopAudioSource mirrors Soloud::stopAudioSource(AudioSource &aSound):
// stop all instances of the audio source.
func (s *Soloud) StopAudioSource(aSound *AudioSource) {
	if aSound.mAudioSourceID != 0 {
		s.lockAudioMutex_internal()

		for i := 0; i < int(s.mHighestVoice); i++ {
			if s.mVoice[i] != nil && s.mVoice[i].mAudioSourceID == aSound.mAudioSourceID {
				s.stopVoice_internal(uint(i))
			}
		}
		s.unlockAudioMutex_internal()
	}
}

// StopAll mirrors Soloud::stopAll: stop all voices. (Ported early in Phase 3
// because Deinit needs it; body unchanged.)
func (s *Soloud) StopAll() {
	s.lockAudioMutex_internal()
	for i := 0; i < int(s.mHighestVoice); i++ {
		s.stopVoice_internal(uint(i))
	}
	s.unlockAudioMutex_internal()
}

// CountAudioSource mirrors Soloud::countAudioSource(AudioSource &aSound):
// count instances of the audio source currently playing.
func (s *Soloud) CountAudioSource(aSound *AudioSource) int {
	count := 0
	if aSound.mAudioSourceID != 0 {
		s.lockAudioMutex_internal()

		for i := 0; i < int(s.mHighestVoice); i++ {
			if s.mVoice[i] != nil && s.mVoice[i].mAudioSourceID == aSound.mAudioSourceID {
				count++
			}
		}
		s.unlockAudioMutex_internal()
	}
	return count
}
