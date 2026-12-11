package soloud

// This file corresponds to include/soloud_internal.h (SoLoud 20200207).
//
// The header's backend init prototypes map to the backendInitFunc /
// backendRegistry dispatch table in soloud.go (Phase 3), and the
// deinterlace/interlace prototypes to the exported helpers in soloud_mix.go.
//
// The FOR_ALL_VOICES_* macro pairs are ported as higher-order helpers. The
// C++ macros expand to a mutex-guarded loop over either a voice group's
// handle array or the single handle:
//
//	#define FOR_ALL_VOICES_PRE \
//		handle *h_ = NULL; \
//		handle th_[2] = { aVoiceHandle, 0 }; \
//		lockAudioMutex_internal(); \
//		h_ = voiceGroupHandleToArray_internal(aVoiceHandle); \
//		if (h_ == NULL) h_ = th_; \
//		while (*h_) { int ch = getVoiceFromHandle_internal(*h_); if (ch != -1) {
//	... body ...
//	#define FOR_ALL_VOICES_POST \
//		} h_++; } unlockAudioMutex_internal();
//
// The _3D variants differ in two ways (kept 1:1): they do NOT take the audio
// mutex (the caller manages locking — set3dSource* run unlocked, matching the
// C++), and they resolve the voice as (handle & 0xfff) - 1 validated against
// m3dData[ch].mHandle instead of getVoiceFromHandle_internal.

// forAllVoices_internal mirrors the FOR_ALL_VOICES_PRE/POST macro pair. The
// body runs once per resolved voice index, under the audio mutex. ch indexes
// mVoice; it is always a valid 0..VOICE_COUNT-1 index here because
// getVoiceFromHandle_internal validates it.
func (s *Soloud) forAllVoices_internal(aVoiceHandle Handle, body func(ch int)) {
	s.lockAudioMutex_internal()
	h := s.voiceGroupHandleToArray_internal(aVoiceHandle)
	var th [2]uint
	if h == nil {
		th[0] = uint(aVoiceHandle)
		th[1] = 0
		h = th[:]
	}
	// C++: while (*h_) — walk until the zero terminator.
	for i := 0; i < len(h) && h[i] != 0; i++ {
		if ch := s.getVoiceFromHandle_internal(Handle(h[i])); ch != -1 {
			body(ch)
		}
	}
	s.unlockAudioMutex_internal()
}

// forAllVoices3d_internal mirrors the FOR_ALL_VOICES_PRE_3D/POST_3D macro
// pair. Like the C++ macros, it performs NO locking of its own.
func (s *Soloud) forAllVoices3d_internal(aVoiceHandle Handle, body func(ch int)) {
	h := s.voiceGroupHandleToArray_internal(aVoiceHandle)
	var th [2]uint
	if h == nil {
		th[0] = uint(aVoiceHandle)
		th[1] = 0
		h = th[:]
	}
	for i := 0; i < len(h) && h[i] != 0; i++ {
		ch := int(h[i]&0xfff) - 1
		// ch comes from the low 12 bits of a valid voice handle, which is
		// at most 0x400 (voice 1023), so ch < VOICE_COUNT holds for every
		// handle produced by getHandleFromVoice_internal; the bounds check
		// replaces the C++ array read's silent UB for crafted handles.
		if ch != -1 && ch < VOICE_COUNT && s.m3dData[ch].mHandle == Handle(h[i]) {
			body(ch)
		}
	}
}
