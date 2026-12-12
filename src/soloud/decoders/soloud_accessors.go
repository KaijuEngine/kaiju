package decoders

// This file is a Go-only addition for Phase 7 (soloud_wav.cpp /
// soloud_wavstream.cpp): the C++ code reads the decoder structs' public
// members directly (decoder.channels, decoder.sampleRate,
// decoder.totalPCMFrameCount), but the 1:1 port keeps those fields
// unexported (internal C members). These accessors expose exactly the
// members SoLoud reads, without altering the mirrored structs.

// Channels mirrors reading drwav.channels.
func (pWav *DrWav) Channels() uint16 { return pWav.channels }

// SampleRate mirrors reading drwav.sampleRate.
func (pWav *DrWav) SampleRate() uint32 { return pWav.sampleRate }

// TotalPCMFrameCount mirrors reading drwav.totalPCMFrameCount.
func (pWav *DrWav) TotalPCMFrameCount() uint64 { return pWav.totalPCMFrameCount }

// Channels mirrors reading drmp3.channels.
func (pMP3 *Drmp3) Channels() uint32 { return pMP3.channels }

// SampleRate mirrors reading drmp3.sampleRate.
func (pMP3 *Drmp3) SampleRate() uint32 { return pMP3.sampleRate }

// Exported aliases for the seek-origin constants (public API values in the
// C headers, kept unexported in the 1:1 ports because nothing outside the
// package used them until Phase 7's File shims).

const (
	DrflacSeekOriginStart   = drflac_seek_origin_start
	DrflacSeekOriginCurrent = drflac_seek_origin_current
	Drmp3SeekOriginStart    = drmp3_seek_origin_start
	Drmp3SeekOriginCurrent  = drmp3_seek_origin_current
	DrwavSeekOriginStart    = drwav_seek_origin_start
	DrwavSeekOriginCurrent  = drwav_seek_origin_current
)

// Drmp3UsesSIMD reports whether the active build runs the C's
// DR_MP3_ONLY_SIMD synthesis paths (whose oracle dumps carry the
// .f32simdref/.s16simdref/.seeksimdref suffixes) instead of the scalar ones.
// Phase 7's golden replay must compare against the matching configuration's
// reference, exactly like the Phase 6 decoder tests.
func Drmp3UsesSIMD() bool { return drmp3HaveSIMD && !drmp3ForceScalarForTest }

// SetDrmp3ForceScalarForTest exposes the test-only scalar-force switch to
// the soloud package's tests (the variable itself stays unexported).
func SetDrmp3ForceScalarForTest(v bool) { drmp3ForceScalarForTest = v }
