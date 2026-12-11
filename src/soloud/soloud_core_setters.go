package soloud

// This file corresponds to src/core/soloud_core_setters.cpp (SoLoud
// 20200207): setters — set various bits of SoLoud state.
//
// C++ default arguments must be passed explicitly (see soloud_core_basicops.go):
//   - setPanAbsolute: aLBVolume = 0, aRBVolume = 0, aCVolume = 0, aSVolume = 0

// SetPostClipScaler mirrors Soloud::setPostClipScaler(float aScaler).
func (s *Soloud) SetPostClipScaler(aScaler float32) {
	s.mPostClipScaler = aScaler
}

// SetGlobalVolume mirrors Soloud::setGlobalVolume(float aVolume).
func (s *Soloud) SetGlobalVolume(aVolume float32) {
	s.mGlobalVolumeFader.mActive = 0
	s.mGlobalVolume = aVolume
}

// SetRelativePlaySpeed mirrors Soloud::setRelativePlaySpeed(handle
// aVoiceHandle, float aSpeed). Note the C++ indentation quirk: the
// FOR_ALL_VOICES_POST macro appears indented inside the loop body, but it
// still closes the loop and unlocks; retVal comes from the last voice.
func (s *Soloud) SetRelativePlaySpeed(aVoiceHandle Handle, aSpeed float32) Result {
	retVal := Result(0)
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mRelativePlaySpeedFader.mActive = 0
		retVal = s.setVoiceRelativePlaySpeed_internal(uint(ch), aSpeed)
	})
	return retVal
}

// SetSamplerate mirrors Soloud::setSamplerate(handle aVoiceHandle, float
// aSamplerate).
func (s *Soloud) SetSamplerate(aVoiceHandle Handle, aSamplerate float32) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mBaseSamplerate = aSamplerate
		s.updateVoiceRelativePlaySpeed_internal(uint(ch))
	})
}

// SetPause mirrors Soloud::setPause(handle aVoiceHandle, bool aPause).
func (s *Soloud) SetPause(aVoiceHandle Handle, aPause bool) {
	pause := 0
	if aPause {
		pause = 1
	}
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.setVoicePause_internal(uint(ch), pause)
	})
}

// SetMaxActiveVoiceCount mirrors Soloud::setMaxActiveVoiceCount(unsigned
// int aVoiceCount). The C++ new[] NULL-checks are unreachable in Go (make
// either succeeds or panics); documented as a benign port difference.
func (s *Soloud) SetMaxActiveVoiceCount(aVoiceCount uint) Result {
	if aVoiceCount == 0 || aVoiceCount >= VOICE_COUNT {
		return INVALID_PARAMETER
	}
	s.lockAudioMutex_internal()
	s.mMaxActiveVoices = aVoiceCount
	// delete[] + new[] -> fresh slices (GC). As in C++, voices holding
	// pointers into the old mResampleData are only valid across this call
	// when no voices are playing.
	s.mResampleData = make([]AlignedFloatBuffer, aVoiceCount*2)
	s.mResampleDataOwner = make([]*AudioSourceInstance, aVoiceCount)
	for i := uint(0); i < aVoiceCount*2; i++ {
		s.mResampleData[i].Init(SAMPLE_GRANULARITY * MAX_CHANNELS)
	}
	for i := uint(0); i < aVoiceCount; i++ {
		s.mResampleDataOwner[i] = nil
	}
	s.mActiveVoiceDirty = true
	s.unlockAudioMutex_internal()
	return SO_NO_ERROR
}

// SetPauseAll mirrors Soloud::setPauseAll(bool aPause).
func (s *Soloud) SetPauseAll(aPause bool) {
	s.lockAudioMutex_internal()
	pause := 0
	if aPause {
		pause = 1
	}
	for ch := 0; ch < int(s.mHighestVoice); ch++ {
		s.setVoicePause_internal(uint(ch), pause)
	}
	s.unlockAudioMutex_internal()
}

// SetProtectVoice mirrors Soloud::setProtectVoice(handle aVoiceHandle, bool
// aProtect).
func (s *Soloud) SetProtectVoice(aVoiceHandle Handle, aProtect bool) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		if aProtect {
			s.mVoice[ch].mFlags |= PROTECTED
		} else {
			s.mVoice[ch].mFlags &^= PROTECTED
		}
	})
}

// SetPan mirrors Soloud::setPan(handle aVoiceHandle, float aPan).
func (s *Soloud) SetPan(aVoiceHandle Handle, aPan float32) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.setVoicePan_internal(uint(ch), aPan)
	})
}

// SetPanAbsolute mirrors Soloud::setPanAbsolute(handle aVoiceHandle, float
// aLVolume, float aRVolume, float aLBVolume, float aRBVolume, float
// aCVolume, float aSVolume). The C++ default arguments aLBVolume/aRBVolume/
// aCVolume/aSVolume = 0 must be passed explicitly.
func (s *Soloud) SetPanAbsolute(aVoiceHandle Handle, aLVolume float32, aRVolume float32, aLBVolume float32, aRBVolume float32, aCVolume float32, aSVolume float32) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mPanFader.mActive = 0
		s.mVoice[ch].mChannelVolume[0] = aLVolume
		s.mVoice[ch].mChannelVolume[1] = aRVolume
		if s.mVoice[ch].mChannels == 4 {
			s.mVoice[ch].mChannelVolume[2] = aLBVolume
			s.mVoice[ch].mChannelVolume[3] = aRBVolume
		}
		if s.mVoice[ch].mChannels == 6 {
			s.mVoice[ch].mChannelVolume[2] = aCVolume
			s.mVoice[ch].mChannelVolume[3] = aSVolume
			s.mVoice[ch].mChannelVolume[4] = aLBVolume
			s.mVoice[ch].mChannelVolume[5] = aRBVolume
		}
		if s.mVoice[ch].mChannels == 8 {
			s.mVoice[ch].mChannelVolume[2] = aCVolume
			s.mVoice[ch].mChannelVolume[3] = aSVolume
			s.mVoice[ch].mChannelVolume[4] = (aLVolume + aLBVolume) * 0.5
			s.mVoice[ch].mChannelVolume[5] = (aRVolume + aRBVolume) * 0.5
			s.mVoice[ch].mChannelVolume[6] = aLBVolume
			s.mVoice[ch].mChannelVolume[7] = aRBVolume
		}
	})
}

// SetInaudibleBehavior mirrors Soloud::setInaudibleBehavior(handle
// aVoiceHandle, bool aMustTick, bool aKill).
func (s *Soloud) SetInaudibleBehavior(aVoiceHandle Handle, aMustTick bool, aKill bool) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mFlags &^= uint(INAUDIBLE_KILL | INAUDIBLE_TICK)
		if aMustTick {
			s.mVoice[ch].mFlags |= INAUDIBLE_TICK
		}
		if aKill {
			s.mVoice[ch].mFlags |= INAUDIBLE_KILL
		}
	})
}

// SetLoopPoint mirrors Soloud::setLoopPoint(handle aVoiceHandle, time
// aLoopPoint).
func (s *Soloud) SetLoopPoint(aVoiceHandle Handle, aLoopPoint float64) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mLoopPoint = aLoopPoint
	})
}

// SetLooping mirrors Soloud::setLooping(handle aVoiceHandle, bool aLooping).
func (s *Soloud) SetLooping(aVoiceHandle Handle, aLooping bool) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		if aLooping {
			s.mVoice[ch].mFlags |= LOOPING
		} else {
			s.mVoice[ch].mFlags &^= LOOPING
		}
	})
}

// SetVolume mirrors Soloud::setVolume(handle aVoiceHandle, float aVolume).
func (s *Soloud) SetVolume(aVoiceHandle Handle, aVolume float32) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mVolumeFader.mActive = 0
		s.setVoiceVolume_internal(uint(ch), aVolume)
	})
}

// SetDelaySamples mirrors Soloud::setDelaySamples(handle aVoiceHandle,
// unsigned int aSamples).
func (s *Soloud) SetDelaySamples(aVoiceHandle Handle, aSamples uint32) {
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mDelaySamples = aSamples
	})
}

// SetVisualizationEnable mirrors Soloud::setVisualizationEnable(bool
// aEnable).
func (s *Soloud) SetVisualizationEnable(aEnable bool) {
	if aEnable {
		s.mFlags |= ENABLE_VISUALIZATION
	} else {
		s.mFlags &^= ENABLE_VISUALIZATION
	}
}

// SetSpeakerPosition mirrors Soloud::setSpeakerPosition(unsigned int
// aChannel, float aX, float aY, float aZ).
func (s *Soloud) SetSpeakerPosition(aChannel uint, aX float32, aY float32, aZ float32) Result {
	if aChannel >= s.mChannels {
		return INVALID_PARAMETER
	}
	s.m3dSpeakerPosition[3*aChannel+0] = aX
	s.m3dSpeakerPosition[3*aChannel+1] = aY
	s.m3dSpeakerPosition[3*aChannel+2] = aZ
	return SO_NO_ERROR
}
