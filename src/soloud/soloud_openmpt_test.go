package soloud

// TestOpenmpt — the Phase 14 openmpt coverage (plan §1 non-goals, §14).
//
// sanity.cpp lists Openmpt in its TODO block and never tests it, so there is
// no C++ test to mirror 1:1; this suite instead pins the graceful-failure
// behavior the plan requires (DLL absent → DLL_NOT_FOUND, instance silent
// and immediately ended) plus the full public API surface that
// testdata/api_coverage.txt lists for the class (retiring the justified gap
// in api_coverage_test.go).
//
// The tests are written to pass on every platform and with or without
// libopenmpt installed:
//   - Without the library (the CI norm): every shim returns NULL/0, so
//     module creation always fails → DLL_NOT_FOUND / silent instance.
//   - With the library present (a dev box): garbage input still fails
//     module creation, now via the 1:1 FILE_LOAD_FAILED branch; the
//     instance is equally silent. Both outcomes are accepted where they
//     are legitimately environment-dependent, and the environment-independent
//     invariants (state reset, silent instance, ended voice) are always
//     checked.

import (
	"testing"
)

func newTestOpenmpt(t *testing.T) *Openmpt {
	t.Helper()
	o := NewOpenmpt()
	check(t, o.mBaseSamplerate == 44100, "openmpt->mBaseSamplerate == 44100")
	check(t, o.mChannels == 2, "openmpt->mChannels == 2")
	check(t, o.mData == nil, "openmpt->mData == NULL")
	check(t, o.mDataLen == 0, "openmpt->mDataLen == 0")
	return o
}

// TestOpenmptLoadMissingFile mirrors the loadFile(FILE_NOT_FOUND) path: the
// C++ returns before touching the library.
func TestOpenmptLoadMissingFile(t *testing.T) {
	o := newTestOpenmpt(t)
	res := o.Load("this_file_does_not_exist.mod")
	check(t, res == FILE_NOT_FOUND, "openmpt->load(missing) == FILE_NOT_FOUND")
	check(t, o.mData == nil, "mData untouched on failed open")
}

// TestOpenmptLoadMemGraceful exercises loadMem → loadFile with garbage
// input: module creation must fail and the 1:1 state reset must run.
func TestOpenmptLoadMemGraceful(t *testing.T) {
	o := newTestOpenmpt(t)
	garbage := []byte("this is not a tracker module, just bytes")
	res := o.LoadMem(garbage, uint32(len(garbage)), false, true)
	// DLL absent → DLL_NOT_FOUND (plan §1/§14 graceful path); DLL present
	// but module invalid → the 1:1 FILE_LOAD_FAILED.
	check(t, res == DLL_NOT_FOUND || res == FILE_LOAD_FAILED,
		"openmpt->loadMem(garbage) == DLL_NOT_FOUND or FILE_LOAD_FAILED")
	// loadFile's failure branch: delete[] mData; mData = 0; mDataLen = 0.
	check(t, o.mData == nil, "mData reset on failed module create")
	check(t, o.mDataLen == 0, "mDataLen reset on failed module create")

	// A zero-length image must fail the same way (MemoryFile rejects it
	// with INVALID_PARAMETER before the library is ever consulted).
	res = o.LoadMem(garbage, 0, false, true)
	check(t, res == INVALID_PARAMETER, "openmpt->loadMem(len 0) == INVALID_PARAMETER")
}

// TestOpenmptInstanceGraceful pins the voice-level behavior when no module
// could be created: getAudio produces nothing and the voice has ended.
func TestOpenmptInstanceGraceful(t *testing.T) {
	o := newTestOpenmpt(t)
	garbage := []byte("still not a module")
	res := o.LoadMem(garbage, uint32(len(garbage)), false, true)
	check(t, res == DLL_NOT_FOUND || res == FILE_LOAD_FAILED,
		"openmpt->loadMem(garbage) failed gracefully")

	inst := NewOpenmptInstance(o)
	check(t, inst != nil, "NewOpenmptInstance != NULL")
	// OpenmptInstance ctor: mPlaying = mModfile != NULL — with no module,
	// the instance is constructed silent and ended.
	check(t, inst.mModfile == 0, "instance->mModfile == NULL")
	check(t, !inst.mPlaying, "instance->mPlaying == false")

	buf := make([]float32, 1024) // aBufferSize 512, stereo
	n := inst.GetAudio(buf, 512, 512)
	check(t, n == 0, "getAudio() == 0 with no module")
	checkBufZero(t, buf, len(buf))
	check(t, inst.HasEnded(), "hasEnded() with no module")
}

// TestOpenmptAPI exercises the remaining public surface listed for the
// class in testdata/api_coverage.txt (all inherited AudioSource methods —
// called here exactly as sanity.cpp would have, on a fresh source).
func TestOpenmptAPI(t *testing.T) {
	o := newTestOpenmpt(t)

	o.SetVolume(0.75)
	check(t, o.mVolume == 0.75, "openmpt->setVolume(0.75)")

	o.SetLooping(true)
	check(t, o.mFlags&LOOPING != 0, "openmpt->setLooping(true)")
	o.SetLooping(false)
	check(t, o.mFlags&LOOPING == 0, "openmpt->setLooping(false)")

	o.Set3dMinMaxDistance(1, 100)
	check(t, o.m3dMinDistance == 1 && o.m3dMaxDistance == 100, "openmpt->set3dMinMaxDistance(1, 100)")

	o.Set3dAttenuation(EXPONENTIAL_DISTANCE, 0.5)
	check(t, o.m3dAttenuationModel == EXPONENTIAL_DISTANCE, "openmpt->set3dAttenuation(EXPONENTIAL_DISTANCE, 0.5)")

	o.Set3dDopplerFactor(2)
	check(t, o.m3dDopplerFactor == 2, "openmpt->set3dDopplerFactor(2)")

	o.Set3dListenerRelative(true)
	check(t, o.mFlags&LISTENER_RELATIVE != 0, "openmpt->set3dListenerRelative(true)")

	o.Set3dDistanceDelay(true)
	check(t, o.mFlags&DISTANCE_DELAY != 0, "openmpt->set3dDistanceDelay(true)")

	o.Set3dCollider(nil)
	check(t, o.mCollider == nil, "openmpt->set3dCollider(NULL)")

	o.Set3dAttenuator(nil)
	check(t, o.mAttenuator == nil, "openmpt->set3dAttenuator(NULL)")

	o.SetInaudibleBehavior(true, false)
	check(t, o.mFlags&INAUDIBLE_TICK != 0 && o.mFlags&INAUDIBLE_KILL == 0,
		"openmpt->setInaudibleBehavior(true, false)")

	o.SetLoopPoint(1.5)
	check(t, o.GetLoopPoint() == 1.5, "openmpt->setLoopPoint(1.5) / getLoopPoint() == 1.5")

	o.SetFilter(0, nil)
	check(t, o.mFilter[0] == nil, "openmpt->setFilter(0, NULL)")

	o.Stop() // no engine attached: the mSoloud == NULL guard no-ops
}
