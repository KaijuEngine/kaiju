package soloud

// Exported peer-access surface for the device backends of Phases 11-13
// (wasapi, winmm, alsa, oss, webaudio, ...).
//
// The device backends live in the backend/ sub-package (PORTING.md, Phase 3
// notes) and cannot reach the unexported postinit_internal method or the
// mBackendData / mBackendCleanupFunc / mBackendString fields that the C++
// xxx_init functions write directly. These four accessors expose exactly
// that surface — nothing more — so the backend ports can stay 1:1 with the
// C++ init/cleanup bodies. MixSigned16 and the Thread helpers are already
// exported and need no wrapper.
//
// These methods are Go-port plumbing, not part of the SoLoud public API;
// they are deliberately absent from testdata/api_coverage.txt (which lists
// only the codegen'd C++ API).

// BackendPostInit exposes postinit_internal to the device backends: handle
// rest of initialization (called from backend).
func (s *Soloud) BackendPostInit(aSamplerate uint, aBufferSize uint, aFlags uint, aChannels uint) {
	s.postinit_internal(aSamplerate, aBufferSize, aFlags, aChannels)
}

// BackendData returns mBackendData (the C++ void*; nil when unset). The
// backend cleanup functions mirror the C++ `if (0 == mBackendData) return;`
// guard through this getter.
func (s *Soloud) BackendData() any {
	return s.mBackendData
}

// SetBackendData sets mBackendData.
func (s *Soloud) SetBackendData(aData any) {
	s.mBackendData = aData
}

// SetBackendCleanupFunc sets mBackendCleanupFunc, called by Deinit.
func (s *Soloud) SetBackendCleanupFunc(aFunc SoloudCallFunction) {
	s.mBackendCleanupFunc = aFunc
}

// SetBackendString sets mBackendString.
func (s *Soloud) SetBackendString(aString string) {
	s.mBackendString = aString
}
