package soloud

// This file corresponds to src/core/soloud_core_voicegroup.cpp (SoLoud
// 20200207): voice group operations.
//
// Layout quirk kept 1:1: for each group, element [0] is the number of
// allocated indices; handles live at [1..]; a zero element terminates the
// used range. The initial allocation sizes differ in C++ (16 for a reused
// slot, 17 for a fresh one) and are preserved.

// CreateVoiceGroup mirrors Soloud::createVoiceGroup: create a voice group.
// Returns 0 if unable (out of voice groups / out of memory).
func (s *Soloud) CreateVoiceGroup() Handle {
	s.lockAudioMutex_internal()

	var i uint
	// Check if there's any deleted voice groups and re-use if found
	for i = 0; i < s.mVoiceGroupCount; i++ {
		if s.mVoiceGroup[i] == nil {
			s.mVoiceGroup[i] = make([]uint, 16)
			s.mVoiceGroup[i][0] = 16
			s.mVoiceGroup[i][1] = 0
			s.unlockAudioMutex_internal()
			return Handle(0xfffff000) | Handle(i)
		}
	}
	if s.mVoiceGroupCount == 4096 {
		s.unlockAudioMutex_internal()
		return 0
	}
	oldcount := s.mVoiceGroupCount
	if s.mVoiceGroupCount == 0 {
		s.mVoiceGroupCount = 4
	}
	s.mVoiceGroupCount *= 2
	// new unsigned int *[mVoiceGroupCount] + NULL-fill; the C++ NULL check
	// on new[] is unreachable in Go (documented benign difference).
	vg := make([][]uint, s.mVoiceGroupCount)
	for i = 0; i < oldcount; i++ {
		vg[i] = s.mVoiceGroup[i]
	}
	// for (; i < mVoiceGroupCount; i++) vg[i] = NULL — Go zero values.
	s.mVoiceGroup = vg
	i = oldcount
	s.mVoiceGroup[i] = make([]uint, 17)
	s.mVoiceGroup[i][0] = 16
	s.mVoiceGroup[i][1] = 0
	s.unlockAudioMutex_internal()
	return Handle(0xfffff000) | Handle(i)
}

// DestroyVoiceGroup mirrors Soloud::destroyVoiceGroup(handle
// aVoiceGroupHandle): destroy a voice group.
func (s *Soloud) DestroyVoiceGroup(aVoiceGroupHandle Handle) Result {
	if !s.IsVoiceGroup(aVoiceGroupHandle) {
		return INVALID_PARAMETER
	}
	c := int(aVoiceGroupHandle & 0xfff)

	s.lockAudioMutex_internal()
	// delete[] mVoiceGroup[c] — GC no-op; the structural change is kept.
	s.mVoiceGroup[c] = nil
	s.unlockAudioMutex_internal()
	return SO_NO_ERROR
}

// AddVoiceToGroup mirrors Soloud::addVoiceToGroup(handle aVoiceGroupHandle,
// handle aVoiceHandle): add a voice handle to a voice group.
func (s *Soloud) AddVoiceToGroup(aVoiceGroupHandle Handle, aVoiceHandle Handle) Result {
	if !s.IsVoiceGroup(aVoiceGroupHandle) {
		return INVALID_PARAMETER
	}

	// Don't consider adding invalid voice handles as an error, since the
	// voice may just have ended.
	if !s.IsValidVoiceHandle(aVoiceHandle) {
		return SO_NO_ERROR
	}

	s.trimVoiceGroup_internal(aVoiceGroupHandle)

	c := int(aVoiceGroupHandle & 0xfff)
	var i uint

	s.lockAudioMutex_internal()

	for i = 1; i < s.mVoiceGroup[c][0]; i++ {
		if s.mVoiceGroup[c][i] == uint(aVoiceHandle) {
			s.unlockAudioMutex_internal()
			return SO_NO_ERROR // already there
		}

		if s.mVoiceGroup[c][i] == 0 {
			s.mVoiceGroup[c][i] = uint(aVoiceHandle)
			s.mVoiceGroup[c][i+1] = 0

			s.unlockAudioMutex_internal()
			return SO_NO_ERROR
		}
	}

	// Full group, allocate more memory
	n := make([]uint, s.mVoiceGroup[c][0]*2+1)
	for i = 0; i < s.mVoiceGroup[c][0]; i++ {
		n[i] = s.mVoiceGroup[c][i]
	}
	// C++: n[n[0]] = aVoiceHandle; n[n[0]+1] = 0; n[0] *= 2; — the n[n[0]]
	// writes use the OLD n[0] before it is doubled.
	n[s.mVoiceGroup[c][0]] = uint(aVoiceHandle)
	n[s.mVoiceGroup[c][0]+1] = 0
	n[0] = s.mVoiceGroup[c][0] * 2
	s.mVoiceGroup[c] = n
	s.unlockAudioMutex_internal()
	return SO_NO_ERROR
}

// IsVoiceGroup mirrors Soloud::isVoiceGroup(handle aVoiceGroupHandle): is
// this handle a valid voice group?
func (s *Soloud) IsVoiceGroup(aVoiceGroupHandle Handle) bool {
	if (aVoiceGroupHandle & 0xfffff000) != 0xfffff000 {
		return false
	}
	c := uint(aVoiceGroupHandle & 0xfff)
	if c >= s.mVoiceGroupCount {
		return false
	}

	s.lockAudioMutex_internal()
	res := s.mVoiceGroup[c] != nil
	s.unlockAudioMutex_internal()

	return res
}

// IsVoiceGroupEmpty mirrors Soloud::isVoiceGroupEmpty(handle
// aVoiceGroupHandle): is this voice group empty?
func (s *Soloud) IsVoiceGroupEmpty(aVoiceGroupHandle Handle) bool {
	// If not a voice group, yeah, we're empty alright..
	if !s.IsVoiceGroup(aVoiceGroupHandle) {
		return true
	}
	s.trimVoiceGroup_internal(aVoiceGroupHandle)
	c := int(aVoiceGroupHandle & 0xfff)

	s.lockAudioMutex_internal()
	res := s.mVoiceGroup[c][1] == 0
	s.unlockAudioMutex_internal()

	return res
}

// trimVoiceGroup_internal mirrors Soloud::trimVoiceGroup_internal: remove
// all non-active voices from group. The unlock-before-isValidVoiceHandle
// dance is kept exactly (the C++ unlocks because IsValidVoiceHandle locks).
func (s *Soloud) trimVoiceGroup_internal(aVoiceGroupHandle Handle) {
	if !s.IsVoiceGroup(aVoiceGroupHandle) {
		return
	}
	c := int(aVoiceGroupHandle & 0xfff)

	s.lockAudioMutex_internal()
	// empty group
	if s.mVoiceGroup[c][1] == 0 {
		s.unlockAudioMutex_internal()
		return
	}

	var i uint
	// first item in voice group is number of allocated indices
	for i = 1; i < s.mVoiceGroup[c][0]; i++ {
		// If we hit a voice in the group that's not set, we're done
		if s.mVoiceGroup[c][i] == 0 {
			s.unlockAudioMutex_internal()
			return
		}

		s.unlockAudioMutex_internal()
		for !s.IsValidVoiceHandle(Handle(s.mVoiceGroup[c][i])) { // function locks mutex, so we need to unlock it before the call
			s.lockAudioMutex_internal()
			// current index is an invalid handle, move all following handles backwards
			var j uint
			for j = i; j < s.mVoiceGroup[c][0]-1; j++ {
				s.mVoiceGroup[c][j] = s.mVoiceGroup[c][j+1]
				// not a full group, we can stop copying
				if s.mVoiceGroup[c][j] == 0 {
					break
				}
			}
			// be sure to mark the last one as unused in any case
			s.mVoiceGroup[c][s.mVoiceGroup[c][0]-1] = 0
			// did we end up with an empty group? we're done then
			if s.mVoiceGroup[c][i] == 0 {
				s.unlockAudioMutex_internal()
				return
			}
			s.unlockAudioMutex_internal()
		}
		s.lockAudioMutex_internal()
	}
	s.unlockAudioMutex_internal()
}

// voiceGroupHandleToArray_internal mirrors
// Soloud::voiceGroupHandleToArray_internal. Returns nil instead of the C++
// NULL. Like the C++ (declared const), it performs no locking; callers hold
// the audio mutex.
func (s *Soloud) voiceGroupHandleToArray_internal(aVoiceGroupHandle Handle) []uint {
	if (aVoiceGroupHandle & 0xfffff000) != 0xfffff000 {
		return nil
	}
	c := uint(aVoiceGroupHandle & 0xfff)
	if c >= s.mVoiceGroupCount {
		return nil
	}
	if s.mVoiceGroup[c] == nil {
		return nil
	}
	// C++: return mVoiceGroup[c] + 1 — the slice starting after the
	// allocation-size element.
	return s.mVoiceGroup[c][1:]
}
