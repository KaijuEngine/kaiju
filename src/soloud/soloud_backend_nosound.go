package soloud

// This file corresponds to src/backend/nosound/soloud_nosound.cpp (SoLoud
// 20200207) — a thread + timed mix() backend. It lives in package soloud
// for the same reason as the null driver (see soloud_backend_null.go) and
// is always compiled in (plan §3.12); registration happens in the package
// init in soloud.go. Per plan §3.6: the SoLoud-owned thread becomes a
// goroutine via CreateThread, and the timed wait keeps the exact
// startwait/overflow accounting of the C++ loop.

import "sync/atomic"

// SoLoudNosoundData mirrors struct SoLoudNosoundData. The C++ `bool
// mRunning` is cross-thread shared; atomic.Bool provides the same
// visibility guarantees (and keeps the Go race detector quiet) without
// changing the observable semantics.
type SoLoudNosoundData struct {
	// mBuffer mirrors AlignedFloatBuffer mBuffer.
	mBuffer AlignedFloatBuffer
	// mSoloud mirrors Soloud *mSoloud.
	mSoloud *Soloud
	// mSamples mirrors int mSamples.
	mSamples int
	// mSamplerate mirrors int mSamplerate.
	mSamplerate int
	// mThreadHandle mirrors Thread::ThreadHandle mThreadHandle.
	mThreadHandle ThreadHandle
	// mRunning mirrors bool mRunning.
	mRunning atomic.Bool
}

// nosoundThread mirrors static void nosoundThread(LPVOID aParam).
func nosoundThread(aParam any) {
	data := aParam.(*SoLoudNosoundData)
	delay := (1000 * data.mSamples) / data.mSamplerate
	overflow := 0
	for data.mRunning.Load() {
		data.mSoloud.Mix(data.mBuffer.mData, uint(data.mSamples))
		startwait := GetTimeMillis() - overflow
		var t int
		for {
			Sleep(1)
			t = GetTimeMillis() - startwait
			if t >= delay {
				break
			}
		}
		overflow = t - delay
	}
}

// nosoundCleanup mirrors static void nosoundCleanup(Soloud *aSoloud).
func nosoundCleanup(aSoloud *Soloud) {
	if aSoloud.mBackendData == nil {
		return
	}
	data := aSoloud.mBackendData.(*SoLoudNosoundData)
	data.mRunning.Store(false)
	if data.mThreadHandle != nil {
		Wait(data.mThreadHandle)
		Release(data.mThreadHandle)
	}
	aSoloud.mBackendData = nil
}

// nosoundInit mirrors nosound_init(Soloud*, aFlags, aSamplerate, aBuffer,
// aChannels).
func nosoundInit(aSoloud *Soloud, aFlags uint, aSamplerate uint, aBuffer uint, aChannels uint) Result {
	data := &SoLoudNosoundData{}
	aSoloud.mBackendData = data
	aSoloud.mBackendCleanupFunc = nosoundCleanup
	data.mSamples = int(aBuffer)
	data.mSamplerate = int(aSamplerate)
	data.mSoloud = aSoloud
	data.mBuffer.Init(aBuffer * aChannels)
	data.mRunning.Store(true)
	// C++ quirk kept 1:1: the buffer size passed to postinit is
	// mSamples * aChannels (not aBuffer).
	aSoloud.postinit_internal(aSamplerate, uint(data.mSamples*int(aChannels)), aFlags, aChannels)
	data.mThreadHandle = CreateThread(nosoundThread, data)
	if data.mThreadHandle == nil {
		return UNKNOWN_ERROR
	}
	aSoloud.mBackendString = "NoSound"
	return 0
}
