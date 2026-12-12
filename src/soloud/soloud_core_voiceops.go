package soloud

// This file corresponds to src/core/soloud_core_voiceops.cpp (SoLoud
// 20200207) — direct voice operations (no mutexes - called from other
// functions). The SOLOUD_ASSERT(aVoice < VOICE_COUNT) and
// SOLOUD_ASSERT(mInsideAudioThreadMutex) asserts mirror as debug-mode
// helpers; like the C++ (asserts are debug-only), they are compiled out
// here until the plan §3.10 assert helper lands.

import "math"

// setVoiceRelativePlaySpeed_internal mirrors
// Soloud::setVoiceRelativePlaySpeed_internal.
func (s *Soloud) setVoiceRelativePlaySpeed_internal(aVoice uint, aSpeed float32) Result {
	if aSpeed <= 0.0 {
		return INVALID_PARAMETER
	}

	if s.mVoice[aVoice] != nil {
		s.mVoice[aVoice].mSetRelativePlaySpeed = aSpeed
		s.updateVoiceRelativePlaySpeed_internal(aVoice)
	}

	return 0
}

// setVoicePause_internal mirrors Soloud::setVoicePause_internal.
func (s *Soloud) setVoicePause_internal(aVoice uint, aPause int) {
	s.mActiveVoiceDirty = true
	if s.mVoice[aVoice] != nil {
		s.mVoice[aVoice].mPauseScheduler.mActive = 0

		if aPause != 0 {
			s.mVoice[aVoice].mFlags |= PAUSED
		} else {
			s.mVoice[aVoice].mFlags &^= PAUSED
		}
	}
}

// setVoicePan_internal mirrors Soloud::setVoicePan_internal.
func (s *Soloud) setVoicePan_internal(aVoice uint, aPan float32) {
	if s.mVoice[aVoice] != nil {
		if aPan > 1 {
			aPan = 1
		}
		if aPan < -1 {
			aPan = -1
		}
		s.mVoice[aVoice].mPan = aPan
		// C++: float l = (float)cos((aPan + 1) * M_PI / 4); the expression is
		// evaluated in double, then cast — the truncated M_PI literal is
		// kept (see soloud.go).
		l := float32(math.Cos(float64(aPan+1) * M_PI / 4))
		r := float32(math.Sin(float64(aPan+1) * M_PI / 4))
		s.mVoice[aVoice].mChannelVolume[0] = l
		s.mVoice[aVoice].mChannelVolume[1] = r
		if s.mVoice[aVoice].mChannels == 4 {
			s.mVoice[aVoice].mChannelVolume[2] = l
			s.mVoice[aVoice].mChannelVolume[3] = r
		}
		if s.mVoice[aVoice].mChannels == 6 {
			s.mVoice[aVoice].mChannelVolume[2] = 1.0 / float32(math.Sqrt(2.0))
			s.mVoice[aVoice].mChannelVolume[3] = 1
			s.mVoice[aVoice].mChannelVolume[4] = l
			s.mVoice[aVoice].mChannelVolume[5] = r
		}
		if s.mVoice[aVoice].mChannels == 8 {
			s.mVoice[aVoice].mChannelVolume[2] = 1.0 / float32(math.Sqrt(2.0))
			s.mVoice[aVoice].mChannelVolume[3] = 1
			s.mVoice[aVoice].mChannelVolume[4] = l
			s.mVoice[aVoice].mChannelVolume[5] = r
			s.mVoice[aVoice].mChannelVolume[6] = l
			s.mVoice[aVoice].mChannelVolume[7] = r
		}
	}
}

// setVoiceVolume_internal mirrors Soloud::setVoiceVolume_internal.
func (s *Soloud) setVoiceVolume_internal(aVoice uint, aVolume float32) {
	s.mActiveVoiceDirty = true
	if s.mVoice[aVoice] != nil {
		s.mVoice[aVoice].mSetVolume = aVolume
		s.updateVoiceVolume_internal(aVoice)
	}
}

// stopVoice_internal mirrors Soloud::stopVoice_internal: stop voice (not
// handle). The C++ delete becomes a GC no-op, but the structural changes
// (nil out the slot and the resample data owners) are kept 1:1.
func (s *Soloud) stopVoice_internal(aVoice uint) {
	s.mActiveVoiceDirty = true
	if s.mVoice[aVoice] != nil {
		// Delete via temporary variable to avoid recursion
		v := s.mVoice[aVoice]
		s.mVoice[aVoice] = nil

		for i := uint(0); i < s.mMaxActiveVoices; i++ {
			if s.mResampleDataOwner[i] == v {
				s.mResampleDataOwner[i] = nil
			}
		}
	}
}

// updateVoiceRelativePlaySpeed_internal mirrors
// Soloud::updateVoiceRelativePlaySpeed_internal.
func (s *Soloud) updateVoiceRelativePlaySpeed_internal(aVoice uint) {
	s.mVoice[aVoice].mOverallRelativePlaySpeed = s.m3dData[aVoice].mDopplerValue * s.mVoice[aVoice].mSetRelativePlaySpeed
	s.mVoice[aVoice].mSamplerate = s.mVoice[aVoice].mBaseSamplerate * s.mVoice[aVoice].mOverallRelativePlaySpeed
}

// updateVoiceVolume_internal mirrors Soloud::updateVoiceVolume_internal.
func (s *Soloud) updateVoiceVolume_internal(aVoice uint) {
	s.mVoice[aVoice].mOverallVolume = s.mVoice[aVoice].mSetVolume * s.m3dData[aVoice].m3dVolume
	if s.mVoice[aVoice].mFlags&PAUSED != 0 {
		for i := 0; i < MAX_CHANNELS; i++ {
			s.mVoice[aVoice].mCurrentChannelVolume[i] = s.mVoice[aVoice].mChannelVolume[i] * s.mVoice[aVoice].mOverallVolume
		}
	}
}
