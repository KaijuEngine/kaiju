package soloud

// This file corresponds to src/core/soloud_core_getters.cpp (SoLoud
// 20200207): getters — return information about SoLoud state.
//
// GetSpeakerPosition's C++ reference out-parameters (float &aX, ...) map to
// Go return values.

// GetVersion mirrors Soloud::getVersion: query SoLoud version number (should
// equal to SOLOUD_VERSION macro).
func (s *Soloud) GetVersion() uint {
	return SOLOUD_VERSION
}

// GetPostClipScaler mirrors Soloud::getPostClipScaler.
func (s *Soloud) GetPostClipScaler() float32 {
	return s.mPostClipScaler
}

// GetGlobalVolume mirrors Soloud::getGlobalVolume.
func (s *Soloud) GetGlobalVolume() float32 {
	return s.mGlobalVolume
}

// getHandleFromVoice_internal mirrors Soloud::getHandleFromVoice_internal.
func (s *Soloud) getHandleFromVoice_internal(aVoice uint) Handle {
	if s.mVoice[aVoice] == nil {
		return 0
	}
	// C++: (aVoice + 1) | (mVoice[aVoice]->mPlayIndex << 12) — 32-bit
	// unsigned arithmetic; mPlayIndex is kept below 0xfffff by play().
	return Handle(aVoice+1) | Handle(s.mVoice[aVoice].mPlayIndex<<12)
}

// getVoiceFromHandle_internal mirrors Soloud::getVoiceFromHandle_internal.
func (s *Soloud) getVoiceFromHandle_internal(aVoiceHandle Handle) int {
	// If this is a voice group handle, pick the first handle from the group
	if h := s.voiceGroupHandleToArray_internal(aVoiceHandle); h != nil {
		aVoiceHandle = Handle(h[0])
	}

	if aVoiceHandle == 0 {
		return -1
	}

	ch := int(aVoiceHandle&0xfff) - 1
	idx := uint(aVoiceHandle >> 12)
	// The low 12 bits of a handle produced by getHandleFromVoice_internal
	// are at most 0x400, so ch < VOICE_COUNT for valid handles; the bounds
	// check replaces the C++ out-of-bounds read's silent UB for crafted
	// handles (mirrors the MemoryFile wrap decision from Phase 1).
	if ch < 0 || ch >= VOICE_COUNT {
		return -1
	}
	if s.mVoice[ch] != nil &&
		(s.mVoice[ch].mPlayIndex&0xfffff) == idx {
		return ch
	}
	return -1
}

// GetMaxActiveVoiceCount mirrors Soloud::getMaxActiveVoiceCount.
func (s *Soloud) GetMaxActiveVoiceCount() uint {
	return s.mMaxActiveVoices
}

// GetActiveVoiceCount mirrors Soloud::getActiveVoiceCount.
func (s *Soloud) GetActiveVoiceCount() uint {
	s.lockAudioMutex_internal()
	if s.mActiveVoiceDirty {
		s.calcActiveVoices_internal()
	}
	c := s.mActiveVoiceCount
	s.unlockAudioMutex_internal()
	return c
}

// GetVoiceCount mirrors Soloud::getVoiceCount.
func (s *Soloud) GetVoiceCount() uint {
	s.lockAudioMutex_internal()
	c := 0
	for i := 0; i < int(s.mHighestVoice); i++ {
		if s.mVoice[i] != nil {
			c++
		}
	}
	s.unlockAudioMutex_internal()
	return uint(c)
}

// IsValidVoiceHandle mirrors Soloud::isValidVoiceHandle(handle
// aVoiceHandle): check if a handle is still valid.
func (s *Soloud) IsValidVoiceHandle(aVoiceHandle Handle) bool {
	// voice groups are not valid voice handles
	if (aVoiceHandle & 0xfffff000) == 0xfffff000 {
		return false
	}

	s.lockAudioMutex_internal()
	if s.getVoiceFromHandle_internal(aVoiceHandle) != -1 {
		s.unlockAudioMutex_internal()
		return true
	}
	s.unlockAudioMutex_internal()
	return false
}

// GetLoopPoint mirrors Soloud::getLoopPoint(handle aVoiceHandle).
func (s *Soloud) GetLoopPoint(aVoiceHandle Handle) float64 {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 0
	}
	v := s.mVoice[ch].mLoopPoint
	s.unlockAudioMutex_internal()
	return v
}

// GetLooping mirrors Soloud::getLooping(handle aVoiceHandle).
func (s *Soloud) GetLooping(aVoiceHandle Handle) bool {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return false
	}
	v := s.mVoice[ch].mFlags&LOOPING != 0
	s.unlockAudioMutex_internal()
	return v
}

// GetInfo mirrors Soloud::getInfo(handle aVoiceHandle, unsigned int
// mInfoKey).
func (s *Soloud) GetInfo(aVoiceHandle Handle, mInfoKey uint) float32 {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 0
	}
	v := s.mVoice[ch].GetInfo(mInfoKey)
	s.unlockAudioMutex_internal()
	return v
}

// GetVolume mirrors Soloud::getVolume(handle aVoiceHandle).
func (s *Soloud) GetVolume(aVoiceHandle Handle) float32 {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 0
	}
	v := s.mVoice[ch].mSetVolume
	s.unlockAudioMutex_internal()
	return v
}

// GetOverallVolume mirrors Soloud::getOverallVolume(handle aVoiceHandle).
func (s *Soloud) GetOverallVolume(aVoiceHandle Handle) float32 {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 0
	}
	v := s.mVoice[ch].mOverallVolume
	s.unlockAudioMutex_internal()
	return v
}

// GetPan mirrors Soloud::getPan(handle aVoiceHandle).
func (s *Soloud) GetPan(aVoiceHandle Handle) float32 {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 0
	}
	v := s.mVoice[ch].mPan
	s.unlockAudioMutex_internal()
	return v
}

// GetStreamTime mirrors Soloud::getStreamTime(handle aVoiceHandle).
func (s *Soloud) GetStreamTime(aVoiceHandle Handle) float64 {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 0
	}
	v := s.mVoice[ch].mStreamTime
	s.unlockAudioMutex_internal()
	return v
}

// GetStreamPosition mirrors Soloud::getStreamPosition(handle aVoiceHandle).
func (s *Soloud) GetStreamPosition(aVoiceHandle Handle) float64 {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 0
	}
	v := s.mVoice[ch].mStreamPosition
	s.unlockAudioMutex_internal()
	return v
}

// GetRelativePlaySpeed mirrors Soloud::getRelativePlaySpeed(handle
// aVoiceHandle).
func (s *Soloud) GetRelativePlaySpeed(aVoiceHandle Handle) float32 {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 1
	}
	v := s.mVoice[ch].mSetRelativePlaySpeed
	s.unlockAudioMutex_internal()
	return v
}

// GetSamplerate mirrors Soloud::getSamplerate(handle aVoiceHandle).
func (s *Soloud) GetSamplerate(aVoiceHandle Handle) float32 {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 0
	}
	v := s.mVoice[ch].mBaseSamplerate
	s.unlockAudioMutex_internal()
	return v
}

// GetPause mirrors Soloud::getPause(handle aVoiceHandle).
func (s *Soloud) GetPause(aVoiceHandle Handle) bool {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return false
	}
	v := s.mVoice[ch].mFlags&PAUSED != 0
	s.unlockAudioMutex_internal()
	return v
}

// GetProtectVoice mirrors Soloud::getProtectVoice(handle aVoiceHandle).
func (s *Soloud) GetProtectVoice(aVoiceHandle Handle) bool {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return false
	}
	v := s.mVoice[ch].mFlags&PROTECTED != 0
	s.unlockAudioMutex_internal()
	return v
}

// findFreeVoice_internal mirrors Soloud::findFreeVoice_internal.
func (s *Soloud) findFreeVoice_internal() int {
	lowestPlayIndexValue := uint(0xffffffff)
	lowestPlayIndex := -1

	// (slowly) drag the highest active voice index down
	if s.mHighestVoice > 0 && s.mVoice[s.mHighestVoice-1] == nil {
		s.mHighestVoice--
	}

	for i := 0; i < VOICE_COUNT; i++ {
		if s.mVoice[i] == nil {
			if i+1 > int(s.mHighestVoice) {
				s.mHighestVoice = uint(i + 1)
			}
			return i
		}
		if s.mVoice[i].mFlags&PROTECTED == 0 &&
			s.mVoice[i].mPlayIndex < lowestPlayIndexValue {
			lowestPlayIndexValue = s.mVoice[i].mPlayIndex
			lowestPlayIndex = i
		}
	}
	s.stopVoice_internal(uint(lowestPlayIndex))
	return lowestPlayIndex
}

// GetLoopCount mirrors Soloud::getLoopCount(handle aVoiceHandle).
func (s *Soloud) GetLoopCount(aVoiceHandle Handle) uint {
	s.lockAudioMutex_internal()
	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		s.unlockAudioMutex_internal()
		return 0
	}
	v := s.mVoice[ch].mLoopCount
	s.unlockAudioMutex_internal()
	return v
}

// GetBackendId mirrors Soloud::getBackendId: returns current backend ID.
func (s *Soloud) GetBackendId() uint {
	return s.mBackendID
}

// GetBackendString mirrors Soloud::getBackendString: returns current backend
// string. May be NULL in C++; the NULL state is "" here.
func (s *Soloud) GetBackendString() string {
	return s.mBackendString
}

// GetBackendChannels mirrors Soloud::getBackendChannels: returns current
// backend channel count (1 mono, 2 stereo, etc).
func (s *Soloud) GetBackendChannels() uint {
	return s.mChannels
}

// GetBackendSamplerate mirrors Soloud::getBackendSamplerate: returns current
// backend sample rate.
func (s *Soloud) GetBackendSamplerate() uint {
	return s.mSamplerate
}

// GetBackendBufferSize mirrors Soloud::getBackendBufferSize: returns current
// backend buffer size.
func (s *Soloud) GetBackendBufferSize() uint {
	return s.mBufferSize
}

// GetSpeakerPosition mirrors Soloud::getSpeakerPosition(unsigned int
// aChannel, float &aX, float &aY, float &aZ): get speaker position in 3d
// space. The reference out-parameters become return values.
func (s *Soloud) GetSpeakerPosition(aChannel uint) (aX float32, aY float32, aZ float32, result Result) {
	if aChannel >= s.mChannels {
		return 0, 0, 0, INVALID_PARAMETER
	}
	aX = s.m3dSpeakerPosition[3*aChannel+0]
	aY = s.m3dSpeakerPosition[3*aChannel+1]
	aZ = s.m3dSpeakerPosition[3*aChannel+2]
	return aX, aY, aZ, SO_NO_ERROR
}
