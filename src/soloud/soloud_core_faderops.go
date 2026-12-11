package soloud

// This file corresponds to src/core/soloud_core_faderops.cpp (SoLoud
// 20200207): core operations related to faders (not including filters).

// SchedulePause mirrors Soloud::schedulePause(handle aVoiceHandle, time
// aTime).
func (s *Soloud) SchedulePause(aVoiceHandle Handle, aTime float64) {
	if aTime <= 0 {
		s.SetPause(aVoiceHandle, true)
		return
	}
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mPauseScheduler.Set(1, 0, aTime, s.mVoice[ch].mStreamTime)
	})
}

// ScheduleStop mirrors Soloud::scheduleStop(handle aVoiceHandle, time
// aTime).
func (s *Soloud) ScheduleStop(aVoiceHandle Handle, aTime float64) {
	if aTime <= 0 {
		s.Stop(aVoiceHandle)
		return
	}
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mStopScheduler.Set(1, 0, aTime, s.mVoice[ch].mStreamTime)
	})
}

// FadeVolume mirrors Soloud::fadeVolume(handle aVoiceHandle, float aTo,
// time aTime).
func (s *Soloud) FadeVolume(aVoiceHandle Handle, aTo float32, aTime float64) {
	from := s.GetVolume(aVoiceHandle)
	if aTime <= 0 || aTo == from {
		s.SetVolume(aVoiceHandle, aTo)
		return
	}

	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mVolumeFader.Set(from, aTo, aTime, s.mVoice[ch].mStreamTime)
	})
}

// FadePan mirrors Soloud::fadePan(handle aVoiceHandle, float aTo, time
// aTime).
func (s *Soloud) FadePan(aVoiceHandle Handle, aTo float32, aTime float64) {
	from := s.GetPan(aVoiceHandle)
	if aTime <= 0 || aTo == from {
		s.SetPan(aVoiceHandle, aTo)
		return
	}

	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mPanFader.Set(from, aTo, aTime, s.mVoice[ch].mStreamTime)
	})
}

// FadeRelativePlaySpeed mirrors Soloud::fadeRelativePlaySpeed(handle
// aVoiceHandle, float aTo, time aTime).
func (s *Soloud) FadeRelativePlaySpeed(aVoiceHandle Handle, aTo float32, aTime float64) {
	from := s.GetRelativePlaySpeed(aVoiceHandle)
	if aTime <= 0 || aTo == from {
		s.SetRelativePlaySpeed(aVoiceHandle, aTo)
		return
	}
	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mRelativePlaySpeedFader.Set(from, aTo, aTime, s.mVoice[ch].mStreamTime)
	})
}

// FadeGlobalVolume mirrors Soloud::fadeGlobalVolume(float aTo, time aTime).
func (s *Soloud) FadeGlobalVolume(aTo float32, aTime float64) {
	from := s.GetGlobalVolume()
	if aTime <= 0 || aTo == from {
		s.SetGlobalVolume(aTo)
		return
	}
	s.mGlobalVolumeFader.Set(from, aTo, aTime, s.mStreamTime)
}

// OscillateVolume mirrors Soloud::oscillateVolume(handle aVoiceHandle,
// float aFrom, float aTo, time aTime).
func (s *Soloud) OscillateVolume(aVoiceHandle Handle, aFrom float32, aTo float32, aTime float64) {
	if aTime <= 0 || aTo == aFrom {
		s.SetVolume(aVoiceHandle, aTo)
		return
	}

	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mVolumeFader.SetLFO(aFrom, aTo, aTime, s.mVoice[ch].mStreamTime)
	})
}

// OscillatePan mirrors Soloud::oscillatePan(handle aVoiceHandle, float
// aFrom, float aTo, time aTime).
func (s *Soloud) OscillatePan(aVoiceHandle Handle, aFrom float32, aTo float32, aTime float64) {
	if aTime <= 0 || aTo == aFrom {
		s.SetPan(aVoiceHandle, aTo)
		return
	}

	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mPanFader.SetLFO(aFrom, aTo, aTime, s.mVoice[ch].mStreamTime)
	})
}

// OscillateRelativePlaySpeed mirrors Soloud::oscillateRelativePlaySpeed(
// handle aVoiceHandle, float aFrom, float aTo, time aTime).
func (s *Soloud) OscillateRelativePlaySpeed(aVoiceHandle Handle, aFrom float32, aTo float32, aTime float64) {
	if aTime <= 0 || aTo == aFrom {
		s.SetRelativePlaySpeed(aVoiceHandle, aTo)
		return
	}

	s.forAllVoices_internal(aVoiceHandle, func(ch int) {
		s.mVoice[ch].mRelativePlaySpeedFader.SetLFO(aFrom, aTo, aTime, s.mVoice[ch].mStreamTime)
	})
}

// OscillateGlobalVolume mirrors Soloud::oscillateGlobalVolume(float aFrom,
// float aTo, time aTime).
func (s *Soloud) OscillateGlobalVolume(aFrom float32, aTo float32, aTime float64) {
	if aTime <= 0 || aTo == aFrom {
		s.SetGlobalVolume(aTo)
		return
	}
	s.mGlobalVolumeFader.SetLFO(aFrom, aTo, aTime, s.mStreamTime)
}
