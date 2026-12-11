package soloud

// This file corresponds to src/core/soloud_core_filterops.cpp (SoLoud
// 20200207): core operations related to filters.

// SetGlobalFilter mirrors Soloud::setGlobalFilter(unsigned int aFilterId,
// Filter *aFilter). The C++ delete of the old instance is a GC no-op.
func (s *Soloud) SetGlobalFilter(aFilterId uint, aFilter Filter) {
	if aFilterId >= FILTERS_PER_STREAM {
		return
	}

	s.lockAudioMutex_internal()
	s.mFilterInstance[aFilterId] = nil

	s.mFilter[aFilterId] = aFilter
	if aFilter != nil {
		s.mFilterInstance[aFilterId] = s.mFilter[aFilterId].CreateInstance()
	}
	s.unlockAudioMutex_internal()
}

// GetFilterParameter mirrors Soloud::getFilterParameter(handle
// aVoiceHandle, unsigned int aFilterId, unsigned int aAttributeId). Note the
// C++ quirk of returning INVALID_PARAMETER (as a float, 2.0) on failure.
func (s *Soloud) GetFilterParameter(aVoiceHandle Handle, aFilterId uint, aAttributeId uint) float32 {
	ret := float32(INVALID_PARAMETER)
	if aFilterId >= FILTERS_PER_STREAM {
		return ret
	}

	if aVoiceHandle == 0 {
		s.lockAudioMutex_internal()
		if s.mFilterInstance[aFilterId] != nil {
			ret = s.mFilterInstance[aFilterId].GetFilterParameter(aAttributeId)
		}
		s.unlockAudioMutex_internal()
		return ret
	}

	ch := s.getVoiceFromHandle_internal(aVoiceHandle)
	if ch == -1 {
		return ret
	}
	s.lockAudioMutex_internal()
	if s.mVoice[ch] != nil &&
		s.mVoice[ch].mFilter[aFilterId] != nil {
		ret = s.mVoice[ch].mFilter[aFilterId].GetFilterParameter(aAttributeId)
	}
	s.unlockAudioMutex_internal()

	return ret
}

// SetFilterParameter mirrors Soloud::setFilterParameter(handle
// aVoiceHandle, unsigned int aFilterId, unsigned int aAttributeId, float
// aValue).
func (s *Soloud) SetFilterParameter(aVoiceHandle Handle, aFilterId uint, aAttributeId uint, aValue float32) {
	if aFilterId >= FILTERS_PER_STREAM {
		return
	}

	if aVoiceHandle == 0 {
		s.lockAudioMutex_internal()
		if s.mFilterInstance[aFilterId] != nil {
			s.mFilterInstance[aFilterId].SetFilterParameter(aAttributeId, aValue)
		}
		s.unlockAudioMutex_internal()
		return
	}

	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		if s.mVoice[ch] != nil &&
			s.mVoice[ch].mFilter[aFilterId] != nil {
			s.mVoice[ch].mFilter[aFilterId].SetFilterParameter(aAttributeId, aValue)
		}
	})
}

// FadeFilterParameter mirrors Soloud::fadeFilterParameter(handle
// aVoiceHandle, unsigned int aFilterId, unsigned int aAttributeId, float
// aTo, double aTime).
func (s *Soloud) FadeFilterParameter(aVoiceHandle Handle, aFilterId uint, aAttributeId uint, aTo float32, aTime float64) {
	if aFilterId >= FILTERS_PER_STREAM {
		return
	}

	if aVoiceHandle == 0 {
		s.lockAudioMutex_internal()
		if s.mFilterInstance[aFilterId] != nil {
			s.mFilterInstance[aFilterId].FadeFilterParameter(aAttributeId, aTo, aTime, s.mStreamTime)
		}
		s.unlockAudioMutex_internal()
		return
	}

	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		if s.mVoice[ch] != nil &&
			s.mVoice[ch].mFilter[aFilterId] != nil {
			s.mVoice[ch].mFilter[aFilterId].FadeFilterParameter(aAttributeId, aTo, aTime, s.mStreamTime)
		}
	})
}

// OscillateFilterParameter mirrors Soloud::oscillateFilterParameter(handle
// aVoiceHandle, unsigned int aFilterId, unsigned int aAttributeId, float
// aFrom, float aTo, double aTime).
func (s *Soloud) OscillateFilterParameter(aVoiceHandle Handle, aFilterId uint, aAttributeId uint, aFrom float32, aTo float32, aTime float64) {
	if aFilterId >= FILTERS_PER_STREAM {
		return
	}

	if aVoiceHandle == 0 {
		s.lockAudioMutex_internal()
		if s.mFilterInstance[aFilterId] != nil {
			s.mFilterInstance[aFilterId].OscillateFilterParameter(aAttributeId, aFrom, aTo, aTime, s.mStreamTime)
		}
		s.unlockAudioMutex_internal()
		return
	}

	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		if s.mVoice[ch] != nil &&
			s.mVoice[ch].mFilter[aFilterId] != nil {
			s.mVoice[ch].mFilter[aFilterId].OscillateFilterParameter(aAttributeId, aFrom, aTo, aTime, s.mStreamTime)
		}
	})
}
