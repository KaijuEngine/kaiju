package soloud

// This file corresponds to src/backend/null/soloud_null.cpp (SoLoud
// 20200207) — the null driver, the test workhorse. It lives in package
// soloud (not the backend/ subpackage) so that the in-package sanity test
// suite can drive it without an import cycle; see the Phase 3 note in
// PORTING.md. It is always compiled in (plan §3.12) and registered in the
// backend dispatch table by the package init in soloud.go.
//
// The C++ WITH_NULL=0 stub (returning NOT_IMPLEMENTED) has no Go
// counterpart: the backend is always available, like the WITH_NULL build
// of the C++ sanity oracle.

// nullCleanup mirrors static void nullCleanup(Soloud *).
func nullCleanup(aSoloud *Soloud) {
}

// nullInit mirrors null_init(Soloud*, aFlags, aSamplerate, aBuffer,
// aChannels).
func nullInit(aSoloud *Soloud, aFlags uint, aSamplerate uint, aBuffer uint, aChannels uint) Result {
	if aChannels == 0 || aChannels == 3 || aChannels == 5 || aChannels == 7 || aChannels > MAX_CHANNELS || aBuffer < SAMPLE_GRANULARITY {
		return INVALID_PARAMETER
	}
	aSoloud.mBackendData = nil
	aSoloud.mBackendCleanupFunc = nullCleanup

	aSoloud.postinit_internal(aSamplerate, aBuffer, aFlags, aChannels)
	aSoloud.mBackendString = "null driver"
	return SO_NO_ERROR
}
