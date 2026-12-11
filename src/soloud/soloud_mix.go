package soloud

// This file corresponds to the mixing half of src/core/soloud.cpp
// (SoLoud 20200207): resample, panAndExpand, mixBus_internal,
// mapResampleBuffers_internal, calcActiveVoices_internal, mix_internal,
// Mix/MixSigned16, the interlace helpers, clip_internal and the audio
// mutex helpers. Soloud::init/deinit/postinit_internal and the ctor live
// in soloud.go.
//
// Numerical parity notes (plan Â§3.3, Â§3.7):
//   - The 20.20 fixed point resampler keeps uint32/int integer math; do NOT
//     switch to float. mSrcOffset is uint32 so that the C++ unsigned int
//     wraparound of `mSrcOffset += writesamples * step_fixed` is preserved.
//   - Only the scalar clip_internal is ported (the #else fallback of the
//     reference build); the SSE path is skipped per plan Â§3.7. The fixture
//     generator compiles the C++ with DISABLE_SIMD so both sides run the
//     same scalar reference.
//   - All sample math is float32, evaluated left-to-right like the C++.

import "math"

// FIXPOINT_FRAC_BITS mirrors #define FIXPOINT_FRAC_BITS 20 (20.20 fixed
// point). FIXPOINT_FRAC_MUL and FIXPOINT_FRAC_MASK are untyped constants so
// they adapt to the uint32/int contexts of their C++ use sites.
const (
	fixpointFracBits = 20
	fixpointFracMul  = 1 << fixpointFracBits
	fixpointFracMask = (1 << fixpointFracBits) - 1
)

// fixpointInvFracMul is 1 / (float)FIXPOINT_FRAC_MUL — an exact power of
// two, so the float32 value is exact.
const fixpointInvFracMul = 1.0 / float32(fixpointFracMul)

// resample mirrors resample(float *aSrc, float *aSrc1, float *aDst, int
// aSrcOffset, int aDstSampleCount, float aSrcSamplerate, float
// aDstSamplerate, int aStepFixed) — the RESAMPLER_LINEAR branch. The
// samplerate parameters are unused (kept for signature parity, like the
// unnamed C++ parameters). The `#if 0` and point-sample branches are not
// ported (RESAMPLER_LINEAR is the only configured resampler).
//
// aSrc/aSrc1 are the per-channel blocks of the ping-pong buffers (the caller
// slices at SAMPLE_GRANULARITY*j), aDst starts at the write offset. The C++
// `int` arithmetic is kept; pos stays well below 2^31 for any reachable
// state (the writesamples derivation caps p < SAMPLE_GRANULARITY).
func resample(aSrc []float32, aSrc1 []float32, aDst []float32, aSrcOffset int, aDstSampleCount int, aSrcSamplerate float32, aDstSamplerate float32, aStepFixed int) {
	pos := aSrcOffset

	for i := 0; i < aDstSampleCount; i, pos = i+1, pos+aStepFixed {
		p := pos >> fixpointFracBits
		f := pos & fixpointFracMask
		// _DEBUG guard omitted: "This should never actually happen" (and the
		// writesamples derivation guarantees p < SAMPLE_GRANULARITY).
		s1 := aSrc1[SAMPLE_GRANULARITY-1]
		s2 := aSrc[p]
		if p != 0 {
			s1 = aSrc[p-1]
		}
		aDst[i] = s1 + (s2-s1)*float32(f)*fixpointInvFracMul
	}
}

// panAndExpand mirrors panAndExpand(AudioSourceInstance *aVoice, ...): the
// full target-channel × source-channel switch. All branches are ported 1:1;
// the per-sample `pan[k] += pani[k]` ramp and the fixed coefficients
// (0.2/0.3/0.5/0.7/0.25) are kept exactly.
func panAndExpand(aVoice *AudioSourceInstance, aBuffer []float32, aSamplesToRead uint, aBufferSize uint, aScratch []float32, aChannels uint) {
	var pan [MAX_CHANNELS]float32  // current speaker volume
	var pand [MAX_CHANNELS]float32 // destination speaker volume
	var pani [MAX_CHANNELS]float32 // speaker volume increment per sample
	var j, k uint
	for k = 0; k < aChannels; k++ {
		pan[k] = aVoice.mCurrentChannelVolume[k]
		pand[k] = aVoice.mChannelVolume[k] * aVoice.mOverallVolume
		// TODO: this is a bit inconsistent.. but it's a hack to begin with
		pani[k] = (pand[k] - pan[k]) / float32(aSamplesToRead)
	}

	switch aChannels {
	case 1: // Target is mono. Sum everything. (1->1, 2->1, 4->1, 6->1, 8->1)
		ofs := 0
		for j = 0; j < aVoice.mChannels; j, ofs = j+1, ofs+int(aBufferSize) {
			pan[0] = aVoice.mCurrentChannelVolume[0]
			for k = 0; k < aSamplesToRead; k++ {
				pan[0] += pani[0]
				aBuffer[k] += aScratch[ofs+int(k)] * pan[0]
			}
		}
	case 2:
		switch aVoice.mChannels {
		case 8: // 8->2, just sum lefties and righties, add a bit of center and sub?
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				s5 := aScratch[aBufferSize*4+j]
				s6 := aScratch[aBufferSize*5+j]
				s7 := aScratch[aBufferSize*6+j]
				s8 := aScratch[aBufferSize*7+j]
				aBuffer[j+0] += 0.2 * (s1 + s3 + s4 + s5 + s7) * pan[0]
				aBuffer[j+aBufferSize] += 0.2 * (s2 + s3 + s4 + s6 + s8) * pan[1]
			}
		case 6: // 6->2, just sum lefties and righties, add a bit of center and sub?
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				s5 := aScratch[aBufferSize*4+j]
				s6 := aScratch[aBufferSize*5+j]
				aBuffer[j+0] += 0.3 * (s1 + s3 + s4 + s5) * pan[0]
				aBuffer[j+aBufferSize] += 0.3 * (s2 + s3 + s4 + s6) * pan[1]
			}
		case 4: // 4->2, just sum lefties and righties
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				aBuffer[j+0] += 0.5 * (s1 + s3) * pan[0]
				aBuffer[j+aBufferSize] += 0.5 * (s2 + s4) * pan[1]
			}
		case 2: // 2->2
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
			}
		case 1: // 1->2
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				s := aScratch[j]
				aBuffer[j+0] += s * pan[0]
				aBuffer[j+aBufferSize] += s * pan[1]
			}
		}
	case 4:
		switch aVoice.mChannels {
		case 8: // 8->4, add a bit of center, sub?
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				s5 := aScratch[aBufferSize*4+j]
				s6 := aScratch[aBufferSize*5+j]
				s7 := aScratch[aBufferSize*6+j]
				s8 := aScratch[aBufferSize*7+j]
				c := (s3 + s4) * 0.7
				aBuffer[j+0] += s1*pan[0] + c
				aBuffer[j+aBufferSize] += s2*pan[1] + c
				aBuffer[j+aBufferSize*2] += 0.5 * (s5 + s7) * pan[2]
				aBuffer[j+aBufferSize*3] += 0.5 * (s6 + s8) * pan[3]
			}
		case 6: // 6->4, add a bit of center, sub?
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				s5 := aScratch[aBufferSize*4+j]
				s6 := aScratch[aBufferSize*5+j]
				c := (s3 + s4) * 0.7
				aBuffer[j+0] += s1*pan[0] + c
				aBuffer[j+aBufferSize] += s2*pan[1] + c
				aBuffer[j+aBufferSize*2] += s5 * pan[2]
				aBuffer[j+aBufferSize*3] += s6 * pan[3]
			}
		case 4: // 4->4
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += s3 * pan[2]
				aBuffer[j+aBufferSize*3] += s4 * pan[3]
			}
		case 2: // 2->4
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += s1 * pan[2]
				aBuffer[j+aBufferSize*3] += s2 * pan[3]
			}
		case 1: // 1->4
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				s := aScratch[j]
				aBuffer[j+0] += s * pan[0]
				aBuffer[j+aBufferSize] += s * pan[1]
				aBuffer[j+aBufferSize*2] += s * pan[2]
				aBuffer[j+aBufferSize*3] += s * pan[3]
			}
		}
	case 6:
		switch aVoice.mChannels {
		case 8: // 8->6
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				s5 := aScratch[aBufferSize*4+j]
				s6 := aScratch[aBufferSize*5+j]
				s7 := aScratch[aBufferSize*6+j]
				s8 := aScratch[aBufferSize*7+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += s3 * pan[2]
				aBuffer[j+aBufferSize*3] += s4 * pan[3]
				aBuffer[j+aBufferSize*4] += 0.5 * (s5 + s7) * pan[4]
				aBuffer[j+aBufferSize*5] += 0.5 * (s6 + s8) * pan[5]
			}
		case 6: // 6->6
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				s5 := aScratch[aBufferSize*4+j]
				s6 := aScratch[aBufferSize*5+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += s3 * pan[2]
				aBuffer[j+aBufferSize*3] += s4 * pan[3]
				aBuffer[j+aBufferSize*4] += s5 * pan[4]
				aBuffer[j+aBufferSize*5] += s6 * pan[5]
			}
		case 4: // 4->6
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += 0.5 * (s1 + s2) * pan[2]
				aBuffer[j+aBufferSize*3] += 0.25 * (s1 + s2 + s3 + s4) * pan[3]
				aBuffer[j+aBufferSize*4] += s3 * pan[4]
				aBuffer[j+aBufferSize*5] += s4 * pan[5]
			}
		case 2: // 2->6
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += 0.5 * (s1 + s2) * pan[2]
				aBuffer[j+aBufferSize*3] += 0.5 * (s1 + s2) * pan[3]
				aBuffer[j+aBufferSize*4] += s1 * pan[4]
				aBuffer[j+aBufferSize*5] += s2 * pan[5]
			}
		case 1: // 1->6
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				s := aScratch[j]
				aBuffer[j+0] += s * pan[0]
				aBuffer[j+aBufferSize] += s * pan[1]
				aBuffer[j+aBufferSize*2] += s * pan[2]
				aBuffer[j+aBufferSize*3] += s * pan[3]
				aBuffer[j+aBufferSize*4] += s * pan[4]
				aBuffer[j+aBufferSize*5] += s * pan[5]
			}
		}
	case 8:
		switch aVoice.mChannels {
		case 8: // 8->8
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				pan[6] += pani[6]
				pan[7] += pani[7]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				s5 := aScratch[aBufferSize*4+j]
				s6 := aScratch[aBufferSize*5+j]
				s7 := aScratch[aBufferSize*6+j]
				s8 := aScratch[aBufferSize*7+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += s3 * pan[2]
				aBuffer[j+aBufferSize*3] += s4 * pan[3]
				aBuffer[j+aBufferSize*4] += s5 * pan[4]
				aBuffer[j+aBufferSize*5] += s6 * pan[5]
				aBuffer[j+aBufferSize*6] += s7 * pan[6]
				aBuffer[j+aBufferSize*7] += s8 * pan[7]
			}
		case 6: // 6->8
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				pan[6] += pani[6]
				pan[7] += pani[7]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				s5 := aScratch[aBufferSize*4+j]
				s6 := aScratch[aBufferSize*5+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += s3 * pan[2]
				aBuffer[j+aBufferSize*3] += s4 * pan[3]
				aBuffer[j+aBufferSize*4] += 0.5 * (s5 + s1) * pan[4]
				aBuffer[j+aBufferSize*5] += 0.5 * (s6 + s2) * pan[5]
				aBuffer[j+aBufferSize*6] += s5 * pan[6]
				aBuffer[j+aBufferSize*7] += s6 * pan[7]
			}
		case 4: // 4->8
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				pan[6] += pani[6]
				pan[7] += pani[7]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				s3 := aScratch[aBufferSize*2+j]
				s4 := aScratch[aBufferSize*3+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += 0.5 * (s1 + s2) * pan[2]
				aBuffer[j+aBufferSize*3] += 0.25 * (s1 + s2 + s3 + s4) * pan[3]
				aBuffer[j+aBufferSize*4] += 0.5 * (s1 + s3) * pan[4]
				aBuffer[j+aBufferSize*5] += 0.5 * (s2 + s4) * pan[5]
				aBuffer[j+aBufferSize*6] += s3 * pan[4]
				aBuffer[j+aBufferSize*7] += s4 * pan[5]
			}
		case 2: // 2->8
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				pan[6] += pani[6]
				pan[7] += pani[7]
				s1 := aScratch[j]
				s2 := aScratch[aBufferSize+j]
				aBuffer[j+0] += s1 * pan[0]
				aBuffer[j+aBufferSize] += s2 * pan[1]
				aBuffer[j+aBufferSize*2] += 0.5 * (s1 + s2) * pan[2]
				aBuffer[j+aBufferSize*3] += 0.5 * (s1 + s2) * pan[3]
				aBuffer[j+aBufferSize*4] += s1 * pan[4]
				aBuffer[j+aBufferSize*5] += s2 * pan[5]
				aBuffer[j+aBufferSize*6] += s1 * pan[6]
				aBuffer[j+aBufferSize*7] += s2 * pan[7]
			}
		case 1: // 1->8
			for j = 0; j < aSamplesToRead; j++ {
				pan[0] += pani[0]
				pan[1] += pani[1]
				pan[2] += pani[2]
				pan[3] += pani[3]
				pan[4] += pani[4]
				pan[5] += pani[5]
				pan[6] += pani[6]
				pan[7] += pani[7]
				s := aScratch[j]
				aBuffer[j+0] += s * pan[0]
				aBuffer[j+aBufferSize] += s * pan[1]
				aBuffer[j+aBufferSize*2] += s * pan[2]
				aBuffer[j+aBufferSize*3] += s * pan[3]
				aBuffer[j+aBufferSize*4] += s * pan[4]
				aBuffer[j+aBufferSize*5] += s * pan[5]
				aBuffer[j+aBufferSize*6] += s * pan[6]
				aBuffer[j+aBufferSize*7] += s * pan[7]
			}
		}
	}

	for k = 0; k < aChannels; k++ {
		aVoice.mCurrentChannelVolume[k] = pand[k]
	}
}

// mixBus_internal mirrors Soloud::mixBus_internal: perform mixing for a
// specific bus.
func (s *Soloud) mixBus_internal(aBuffer []float32, aSamplesToRead uint, aBufferSize uint, aScratch []float32, aBus uint, aSamplerate float32, aChannels uint) {
	var i, j uint
	// Clear accumulation buffer
	for i = 0; i < aSamplesToRead; i++ {
		for j = 0; j < aChannels; j++ {
			aBuffer[i+j*aBufferSize] = 0
		}
	}

	// Accumulate sound sources
	for i = 0; i < s.mActiveVoiceCount; i++ {
		voice := s.mVoice[s.mActiveVoice[i]]
		if voice != nil &&
			voice.mBusHandle == Handle(aBus) &&
			voice.mFlags&PAUSED == 0 &&
			voice.mFlags&INAUDIBLE == 0 {
			step := voice.mSamplerate / aSamplerate
			// avoid step overflow
			if step > 1<<(32-fixpointFracBits) {
				step = 0
			}
			// C++: unsigned int step_fixed = (int)floor(step * FIXPOINT_FRAC_MUL)
			// — the int cast then implicit conversion to unsigned is mirrored
			// via int32.
			stepFixed := uint32(int32(math.Floor(float64(step * fixpointFracMul))))
			var outofs uint

			if voice.mDelaySamples != 0 {
				if voice.mDelaySamples > uint32(aSamplesToRead) {
					outofs = aSamplesToRead
					voice.mDelaySamples -= uint32(aSamplesToRead)
				} else {
					outofs = uint(voice.mDelaySamples)
					voice.mDelaySamples = 0
				}

				// Clear scratch where we're skipping
				var k uint
				for k = 0; k < voice.mChannels; k++ {
					ofs := k * aBufferSize
					for n := ofs; n < ofs+outofs; n++ {
						aScratch[n] = 0
					}
				}
			}

			for stepFixed != 0 && outofs < aSamplesToRead {
				if voice.mLeftoverSamples == 0 {
					// Swap resample buffers (ping-pong)
					t := voice.mResampleData[0]
					voice.mResampleData[0] = voice.mResampleData[1]
					voice.mResampleData[1] = t

					// Get a block of source data

					readcount := 0
					if !voice.HasEnded() || voice.mFlags&LOOPING != 0 {
						readcount = int(voice.GetAudio(voice.mResampleData[0].mData, SAMPLE_GRANULARITY, SAMPLE_GRANULARITY))
						if readcount < SAMPLE_GRANULARITY {
							if voice.mFlags&LOOPING != 0 {
								for readcount < SAMPLE_GRANULARITY && voice.Seek(voice.mLoopPoint, s.mScratch.mData, s.mScratchSize) == SO_NO_ERROR {
									voice.mLoopCount++
									inc := int(voice.GetAudio(voice.mResampleData[0].mData[readcount:], uint(SAMPLE_GRANULARITY-readcount), SAMPLE_GRANULARITY))
									readcount += inc
									if inc == 0 {
										break
									}
								}
							}
						}
					}

					// Clear remaining of the resample data if the full scratch wasn't used
					if readcount < SAMPLE_GRANULARITY {
						var k uint
						for k = 0; k < voice.mChannels; k++ {
							base := readcount + SAMPLE_GRANULARITY*int(k)
							for n := 0; n < SAMPLE_GRANULARITY-readcount; n++ {
								voice.mResampleData[0].mData[base+n] = 0
							}
						}
					}

					// If we go past zero, crop to zero (a bit of a kludge)
					if voice.mSrcOffset < SAMPLE_GRANULARITY*fixpointFracMul {
						voice.mSrcOffset = 0
					} else {
						// We have new block of data, move pointer backwards
						voice.mSrcOffset -= SAMPLE_GRANULARITY * fixpointFracMul
					}

					// Run the per-stream filters to get our source data

					for j = 0; j < FILTERS_PER_STREAM; j++ {
						if voice.mFilter[j] != nil {
							voice.mFilter[j].Filter(
								voice.mResampleData[0].mData,
								SAMPLE_GRANULARITY,
								voice.mChannels,
								voice.mSamplerate,
								s.mStreamTime)
						}
					}
				} else {
					voice.mLeftoverSamples = 0
				}

				// Figure out how many samples we can generate from this source data.
				// The value may be zero.

				var writesamples uint32

				if voice.mSrcOffset < SAMPLE_GRANULARITY*fixpointFracMul {
					writesamples = ((SAMPLE_GRANULARITY*fixpointFracMul)-voice.mSrcOffset)/stepFixed + 1

					// avoid reading past the current buffer..
					if (writesamples*stepFixed+voice.mSrcOffset)>>fixpointFracBits >= SAMPLE_GRANULARITY {
						writesamples--
					}
				}

				// If this is too much for our output buffer, don't write that many:
				if uint(writesamples)+outofs > aSamplesToRead {
					voice.mLeftoverSamples = (writesamples + uint32(outofs)) - uint32(aSamplesToRead)
					writesamples = uint32(aSamplesToRead - outofs)
				}

				// Call resampler to generate the samples, once per channel
				if writesamples != 0 {
					for j = 0; j < voice.mChannels; j++ {
						resample(voice.mResampleData[0].mData[SAMPLE_GRANULARITY*int(j):],
							voice.mResampleData[1].mData[SAMPLE_GRANULARITY*int(j):],
							aScratch[aBufferSize*j+outofs:],
							int(int32(voice.mSrcOffset)),
							int(writesamples),
							voice.mSamplerate,
							aSamplerate,
							int(int32(stepFixed)))
					}
				}

				// Keep track of how many samples we've written so far
				outofs += uint(writesamples)

				// Move source pointer onwards (writesamples may be zero)
				voice.mSrcOffset += writesamples * stepFixed
			}

			// Handle panning and channel expansion (and/or shrinking)
			panAndExpand(voice, aBuffer, aSamplesToRead, aBufferSize, aScratch, aChannels)

			// clear voice if the sound is over
			if voice.mFlags&LOOPING == 0 && voice.HasEnded() {
				s.stopVoice_internal(s.mActiveVoice[i])
			}
		} else if voice != nil &&
			voice.mBusHandle == Handle(aBus) &&
			voice.mFlags&PAUSED == 0 &&
			voice.mFlags&INAUDIBLE != 0 &&
			voice.mFlags&INAUDIBLE_TICK != 0 {
			// Inaudible but needs ticking. Do minimal work (keep counters up to
			// date and ask audiosource for data)
			step := voice.mSamplerate / aSamplerate
			stepFixed := uint32(int32(math.Floor(float64(step * fixpointFracMul))))
			var outofs uint

			if voice.mDelaySamples != 0 {
				if voice.mDelaySamples > uint32(aSamplesToRead) {
					outofs = aSamplesToRead
					voice.mDelaySamples -= uint32(aSamplesToRead)
				} else {
					outofs = uint(voice.mDelaySamples)
					voice.mDelaySamples = 0
				}
			}

			for stepFixed != 0 && outofs < aSamplesToRead {
				if voice.mLeftoverSamples == 0 {
					// Swap resample buffers (ping-pong)
					t := voice.mResampleData[0]
					voice.mResampleData[0] = voice.mResampleData[1]
					voice.mResampleData[1] = t

					// Get a block of source data

					readcount := 0
					if !voice.HasEnded() || voice.mFlags&LOOPING != 0 {
						readcount = int(voice.GetAudio(voice.mResampleData[0].mData, SAMPLE_GRANULARITY, SAMPLE_GRANULARITY))
						if readcount < SAMPLE_GRANULARITY {
							if voice.mFlags&LOOPING != 0 {
								for readcount < SAMPLE_GRANULARITY && voice.Seek(voice.mLoopPoint, s.mScratch.mData, s.mScratchSize) == SO_NO_ERROR {
									voice.mLoopCount++
									readcount += int(voice.GetAudio(voice.mResampleData[0].mData[readcount:], uint(SAMPLE_GRANULARITY-readcount), SAMPLE_GRANULARITY))
								}
							}
						}
					}

					// If we go past zero, crop to zero (a bit of a kludge)
					if voice.mSrcOffset < SAMPLE_GRANULARITY*fixpointFracMul {
						voice.mSrcOffset = 0
					} else {
						// We have new block of data, move pointer backwards
						voice.mSrcOffset -= SAMPLE_GRANULARITY * fixpointFracMul
					}

					// Skip filters
				} else {
					voice.mLeftoverSamples = 0
				}

				// Figure out how many samples we can generate from this source data.
				// The value may be zero.

				var writesamples uint32

				if voice.mSrcOffset < SAMPLE_GRANULARITY*fixpointFracMul {
					writesamples = ((SAMPLE_GRANULARITY*fixpointFracMul)-voice.mSrcOffset)/stepFixed + 1

					// avoid reading past the current buffer..
					if (writesamples*stepFixed+voice.mSrcOffset)>>fixpointFracBits >= SAMPLE_GRANULARITY {
						writesamples--
					}
				}

				// If this is too much for our output buffer, don't write that many:
				if uint(writesamples)+outofs > aSamplesToRead {
					voice.mLeftoverSamples = (writesamples + uint32(outofs)) - uint32(aSamplesToRead)
					writesamples = uint32(aSamplesToRead - outofs)
				}

				// Skip resampler

				// Keep track of how many samples we've written so far
				outofs += uint(writesamples)

				// Move source pointer onwards (writesamples may be zero)
				voice.mSrcOffset += writesamples * stepFixed
			}

			// clear voice if the sound is over
			if voice.mFlags&LOOPING == 0 && voice.HasEnded() {
				s.stopVoice_internal(s.mActiveVoice[i])
			}
		}
	}
}

// mapResampleBuffers_internal mirrors Soloud::mapResampleBuffers_internal:
// map resample buffers to active voices.
func (s *Soloud) mapResampleBuffers_internal() {
	// SOLOUD_ASSERT(mMaxActiveVoices < 256)
	var live [256]byte
	for i := 0; i < int(s.mMaxActiveVoices); i++ {
		live[i] = 0
	}
	var i, j uint
	for i = 0; i < s.mMaxActiveVoices; i++ {
		for j = 0; j < s.mMaxActiveVoices; j++ {
			if s.mResampleDataOwner[i] != nil && s.mResampleDataOwner[i] == s.mVoice[s.mActiveVoice[j]] {
				live[i] |= 1 // Live channel
				live[j] |= 2 // Live voice
			}
		}
	}

	for i = 0; i < s.mMaxActiveVoices; i++ {
		if live[i]&1 == 0 && s.mResampleDataOwner[i] != nil { // For all dead channels with owners..
			s.mResampleDataOwner[i].mResampleData[0] = nil
			s.mResampleDataOwner[i].mResampleData[1] = nil
			s.mResampleDataOwner[i] = nil
		}
	}

	latestfree := 0
	for i = 0; i < s.mActiveVoiceCount; i++ {
		if live[i]&2 == 0 && s.mVoice[s.mActiveVoice[i]] != nil { // For all live voices with no channel..
			found := -1
			for jj := latestfree; found == -1 && jj < int(s.mMaxActiveVoices); jj++ {
				if s.mResampleDataOwner[jj] == nil {
					found = jj
				}
			}
			// SOLOUD_ASSERT(found != -1)
			s.mResampleDataOwner[found] = s.mVoice[s.mActiveVoice[i]]
			s.mResampleDataOwner[found].mResampleData[0] = &s.mResampleData[found*2+0]
			s.mResampleDataOwner[found].mResampleData[1] = &s.mResampleData[found*2+1]
			s.mResampleDataOwner[found].mResampleData[0].Clear()
			s.mResampleDataOwner[found].mResampleData[1].Clear()
			latestfree = found + 1
		}
	}
}

// calcActiveVoices_internal mirrors Soloud::calcActiveVoices_internal:
// update list of active voices.
func (s *Soloud) calcActiveVoices_internal() {
	// TODO: consider whether we need to re-evaluate the active voices all the time.
	// It is a must when new voices are started, but otherwise we could get away
	// with postponing it sometimes..

	s.mActiveVoiceDirty = false

	// Populate
	var i, candidates, mustlive uint
	candidates = 0
	mustlive = 0
	for i = 0; i < s.mHighestVoice; i++ {
		if s.mVoice[i] != nil && (s.mVoice[i].mFlags&(INAUDIBLE|PAUSED) == 0 || s.mVoice[i].mFlags&INAUDIBLE_TICK != 0) {
			s.mActiveVoice[candidates] = i
			candidates++
			if s.mVoice[i].mFlags&INAUDIBLE_TICK != 0 {
				s.mActiveVoice[candidates-1] = s.mActiveVoice[mustlive]
				s.mActiveVoice[mustlive] = i
				mustlive++
			}
		}
	}

	// Check for early out
	if candidates <= s.mMaxActiveVoices {
		// everything is audible, early out
		s.mActiveVoiceCount = candidates
		s.mapResampleBuffers_internal()
		return
	}

	s.mActiveVoiceCount = s.mMaxActiveVoices

	if mustlive >= s.mMaxActiveVoices {
		// Oopsie. Well, nothing to sort, since the "must live" voices already
		// ate all our active voice slots.
		// This is a potentially an error situation, but we have no way to report
		// error from here. And asserting could be bad, too.
		return
	}

	// If we get this far, there's nothing to it: we'll have to sort the voices to find the most audible.

	// Iterative partial quicksort:
	left := 0
	var stack [24]int
	pos := 0
	length := int(candidates - mustlive)
	// C++: unsigned int *data = mActiveVoice + mustlive
	data := s.mActiveVoice[mustlive:]
	k := int(s.mActiveVoiceCount)
	for {
		for ; left+1 < length; length++ {
			if pos == 24 {
				pos = 0
				length = stack[pos]
			}
			pivot := int(data[left])
			pivotvol := s.mVoice[pivot].mOverallVolume
			stack[pos] = length
			pos++
			right := left - 1
			for {
				for {
					right++
					if !(s.mVoice[data[right]].mOverallVolume > pivotvol) {
						break
					}
				}
				for {
					length--
					if !(pivotvol > s.mVoice[data[length]].mOverallVolume) {
						break
					}
				}
				if right >= length {
					break
				}
				data[right], data[length] = data[length], data[right]
			}
		}
		if pos == 0 {
			break
		}
		if left >= k {
			break
		}
		left = length
		length = stack[pos-1]
		pos--
	}
	// TODO: should the rest of the voices be flagged INAUDIBLE?
	s.mapResampleBuffers_internal()
}

// mix_internal mirrors Soloud::mix_internal: mix N samples * M channels.
// Called by other mix_ functions. The FLOATING_POINT_DEBUG / _MCW_DN /
// SOLOUD_SSE_INTRINSICS FPU-control prologues are x86-host only and are not
// ported (Go has no x87/SSE control word; plan Â§3.7).
func (s *Soloud) mix_internal(aSamples uint) {
	buffertime := float32(aSamples) / float32(s.mSamplerate)
	var globalVolume [2]float32
	s.mStreamTime += float64(buffertime)
	s.mLastClockedTime = 0

	globalVolume[0] = s.mGlobalVolume
	if s.mGlobalVolumeFader.mActive != 0 {
		s.mGlobalVolume = s.mGlobalVolumeFader.Get(s.mStreamTime)
	}
	globalVolume[1] = s.mGlobalVolume

	// Process faders. May change scratch size.
	for i := 0; i < int(s.mHighestVoice); i++ {
		if s.mVoice[i] != nil && s.mVoice[i].mFlags&PAUSED == 0 {
			var volume [2]float32
			// (volume[] is computed but not read in the C++ either — kept
			// for structural parity.)
			_ = volume

			s.mVoice[i].mActiveFader = 0

			if s.mGlobalVolumeFader.mActive > 0 {
				s.mVoice[i].mActiveFader = 1
			}

			s.mVoice[i].mStreamTime += float64(buffertime)
			s.mVoice[i].mStreamPosition += float64(buffertime) * float64(s.mVoice[i].mOverallRelativePlaySpeed)

			// TODO: this is actually unstable, because mStreamTime depends on the relative
			// play speed.
			if s.mVoice[i].mRelativePlaySpeedFader.mActive > 0 {
				speed := s.mVoice[i].mRelativePlaySpeedFader.Get(s.mVoice[i].mStreamTime)
				s.setVoiceRelativePlaySpeed_internal(uint(i), speed)
			}

			volume[0] = s.mVoice[i].mOverallVolume
			if s.mVoice[i].mVolumeFader.mActive > 0 {
				s.mVoice[i].mSetVolume = s.mVoice[i].mVolumeFader.Get(s.mVoice[i].mStreamTime)
				s.mVoice[i].mActiveFader = 1
				s.updateVoiceVolume_internal(uint(i))
				s.mActiveVoiceDirty = true
			}
			volume[1] = s.mVoice[i].mOverallVolume

			if s.mVoice[i].mPanFader.mActive > 0 {
				pan := s.mVoice[i].mPanFader.Get(s.mVoice[i].mStreamTime)
				s.setVoicePan_internal(uint(i), pan)
				s.mVoice[i].mActiveFader = 1
			}

			if s.mVoice[i].mPauseScheduler.mActive != 0 {
				s.mVoice[i].mPauseScheduler.Get(s.mVoice[i].mStreamTime)
				if s.mVoice[i].mPauseScheduler.mActive == -1 {
					s.mVoice[i].mPauseScheduler.mActive = 0
					s.setVoicePause_internal(uint(i), 1)
				}
			}

			if s.mVoice[i].mStopScheduler.mActive != 0 {
				s.mVoice[i].mStopScheduler.Get(s.mVoice[i].mStreamTime)
				if s.mVoice[i].mStopScheduler.mActive == -1 {
					s.mVoice[i].mStopScheduler.mActive = 0
					s.stopVoice_internal(uint(i))
				}
			}
		}
	}

	if s.mActiveVoiceDirty {
		s.calcActiveVoices_internal()
	}

	// Resize scratch if needed.
	if s.mScratchSize < s.mScratchNeeded {
		s.mScratchSize = s.mScratchNeeded
		s.mScratch.Init(s.mScratchSize * MAX_CHANNELS)
	}

	s.mixBus_internal(s.mOutputScratch.mData, aSamples, aSamples, s.mScratch.mData, 0, float32(s.mSamplerate), s.mChannels)

	for i := 0; i < FILTERS_PER_STREAM; i++ {
		if s.mFilterInstance[i] != nil {
			s.mFilterInstance[i].Filter(s.mOutputScratch.mData, aSamples, s.mChannels, float32(s.mSamplerate), s.mStreamTime)
		}
	}

	s.clip_internal(&s.mOutputScratch, &s.mScratch, aSamples, globalVolume[0], globalVolume[1])

	if s.mFlags&ENABLE_VISUALIZATION != 0 {
		for i := 0; i < MAX_CHANNELS; i++ {
			s.mVisualizationChannelVolume[i] = 0
		}
		if aSamples > 255 {
			for i := 0; i < 256; i++ {
				s.mVisualizationWaveData[i] = 0
				for j := 0; j < int(s.mChannels); j++ {
					sample := s.mScratch.mData[i+j*int(aSamples)]
					absvol := float32(math.Abs(float64(sample)))
					if s.mVisualizationChannelVolume[j] < absvol {
						s.mVisualizationChannelVolume[j] = absvol
					}
					s.mVisualizationWaveData[i] += sample
				}
			}
		} else {
			// Very unlikely failsafe branch
			for i := 0; i < 256; i++ {
				s.mVisualizationWaveData[i] = 0
				for j := 0; j < int(s.mChannels); j++ {
					sample := s.mScratch.mData[(i%int(aSamples))+j*int(aSamples)]
					absvol := float32(math.Abs(float64(sample)))
					if s.mVisualizationChannelVolume[j] < absvol {
						s.mVisualizationChannelVolume[j] = absvol
					}
					s.mVisualizationWaveData[i] += sample
				}
			}
		}
	}
}

// Mix mirrors Soloud::mix: returns mixed float samples in buffer. Called by
// the back-end, or user with null driver.
func (s *Soloud) Mix(aBuffer []float32, aSamples uint) {
	s.lockAudioMutex_internal()
	defer s.unlockAudioMutex_internal()
	s.mix_internal(aSamples)
	InterlaceSamplesFloat(s.mScratch.mData, aBuffer, aSamples, s.mChannels)
}

// MixSigned16 mirrors Soloud::mixSigned16: returns mixed 16-bit signed
// integer samples in buffer. Called by the back-end, or user with null
// driver.
func (s *Soloud) MixSigned16(aBuffer []int16, aSamples uint) {
	s.lockAudioMutex_internal()
	defer s.unlockAudioMutex_internal()
	s.mix_internal(aSamples)
	InterlaceSamplesS16(s.mScratch.mData, aBuffer, aSamples, s.mChannels)
}

// DeinterlaceSamplesFloat mirrors deinterlace_samples_float (soloud_internal.h):
// deinterlace samples in a buffer. From 12121212 to 11112222. Note the C++
// `aSourceBuffer[i + j]` indexing quirk — kept 1:1 (deinterlace is not on
// the mixer path; it is part of the public internal API).
func DeinterlaceSamplesFloat(aSourceBuffer []float32, aDestBuffer []float32, aSamples uint, aChannels uint) {
	// 121212 -> 111222
	var i, j, c uint
	c = 0
	for j = 0; j < aChannels; j++ {
		for i = j; i < aSamples; i += aChannels {
			aDestBuffer[c] = aSourceBuffer[i+j]
			c++
		}
	}
}

// InterlaceSamplesFloat mirrors interlace_samples_float
// (soloud_internal.h): interlace samples in a buffer. From 11112222 to
// 12121212.
func InterlaceSamplesFloat(aSourceBuffer []float32, aDestBuffer []float32, aSamples uint, aChannels uint) {
	// 111222 -> 121212
	var i, j, c uint
	c = 0
	for j = 0; j < aChannels; j++ {
		for i = j; i < aSamples*aChannels; i += aChannels {
			aDestBuffer[i] = aSourceBuffer[c]
			c++
		}
	}
}

// InterlaceSamplesS16 mirrors interlace_samples_s16
// (soloud_internal.h): convert to 16-bit and interlace samples in a buffer.
// From 11112222 to 12121212. The `#if 0` SSE mono/stereo variants are not
// ported (plan Â§3.7).
func InterlaceSamplesS16(aSourceBuffer []float32, aDestBuffer []int16, aSamples uint, aChannels uint) {
	// 111222 -> 121212
	var i, j, c uint
	c = 0
	for j = 0; j < aChannels; j++ {
		for i = j; i < aSamples*aChannels; i += aChannels {
			aDestBuffer[i] = int16(aSourceBuffer[c] * 0x7fff)
			c++
		}
	}
}

// clip_internal mirrors Soloud::clip_internal — the scalar fallback path
// (the reference build's #else branch; the SSE variant is skipped per plan
// Â§3.7).
func (s *Soloud) clip_internal(aBuffer *AlignedFloatBuffer, aDestBuffer *AlignedFloatBuffer, aSamples uint, aVolume0 float32, aVolume1 float32) {
	vd := (aVolume1 - aVolume0) / float32(aSamples)
	v := aVolume0
	var i, j, c, d uint
	samplequads := (aSamples + 3) / 4 // rounded up
	// Clip
	if s.mFlags&CLIP_ROUNDOFF != 0 {
		c = 0
		d = 0
		for j = 0; j < s.mChannels; j++ {
			v = aVolume0
			for i = 0; i < samplequads; i++ {
				f1 := aBuffer.mData[c] * v
				c++
				v += vd
				f2 := aBuffer.mData[c] * v
				c++
				v += vd
				f3 := aBuffer.mData[c] * v
				c++
				v += vd
				f4 := aBuffer.mData[c] * v
				c++
				v += vd

				f1 = clipRoundoff(f1)
				f2 = clipRoundoff(f2)
				f3 = clipRoundoff(f3)
				f4 = clipRoundoff(f4)

				aDestBuffer.mData[d] = f1 * s.mPostClipScaler
				d++
				aDestBuffer.mData[d] = f2 * s.mPostClipScaler
				d++
				aDestBuffer.mData[d] = f3 * s.mPostClipScaler
				d++
				aDestBuffer.mData[d] = f4 * s.mPostClipScaler
				d++
			}
		}
	} else {
		c = 0
		d = 0
		for j = 0; j < s.mChannels; j++ {
			v = aVolume0
			for i = 0; i < samplequads; i++ {
				f1 := aBuffer.mData[c] * v
				c++
				v += vd
				f2 := aBuffer.mData[c] * v
				c++
				v += vd
				f3 := aBuffer.mData[c] * v
				c++
				v += vd
				f4 := aBuffer.mData[c] * v
				c++
				v += vd

				f1 = clipHard(f1)
				f2 = clipHard(f2)
				f3 = clipHard(f3)
				f4 = clipHard(f4)

				aDestBuffer.mData[d] = f1 * s.mPostClipScaler
				d++
				aDestBuffer.mData[d] = f2 * s.mPostClipScaler
				d++
				aDestBuffer.mData[d] = f3 * s.mPostClipScaler
				d++
				aDestBuffer.mData[d] = f4 * s.mPostClipScaler
				d++
			}
		}
	}
}

// clipRoundoff is the CLIP_ROUNDOFF ternary of clip_internal:
// (f <= -1.65f) ? -0.9862875f : (f >= 1.65f) ? 0.9862875f
//
//	: (0.87f * f - 0.1f * f * f * f)
func clipRoundoff(f float32) float32 {
	if f <= -1.65 {
		return -0.9862875
	}
	if f >= 1.65 {
		return 0.9862875
	}
	return 0.87*f - 0.1*f*f*f
}

// clipHard is the non-CLIP_ROUNDOFF clamp of clip_internal:
// (f <= -1) ? -1 : (f >= 1) ? 1 : f
func clipHard(f float32) float32 {
	if f <= -1 {
		return -1
	}
	if f >= 1 {
		return 1
	}
	return f
}

// GetWave mirrors Soloud::getWave: get 256 floats of wave data for
// visualization. Visualization has to be enabled before use.
func (s *Soloud) GetWave() []float32 {
	s.lockAudioMutex_internal()
	for i := 0; i < 256; i++ {
		s.mWaveData[i] = s.mVisualizationWaveData[i]
	}
	s.unlockAudioMutex_internal()
	return s.mWaveData[:]
}

// GetApproximateVolume mirrors Soloud::getApproximateVolume: get
// approximate output volume for a channel for visualization.
func (s *Soloud) GetApproximateVolume(aChannel uint) float32 {
	if aChannel > s.mChannels {
		return 0
	}
	var vol float32
	s.lockAudioMutex_internal()
	vol = s.mVisualizationChannelVolume[aChannel]
	s.unlockAudioMutex_internal()
	return vol
}

// CalcFFT mirrors Soloud::calcFFT: calculate and get 256 floats of FFT data
// for visualization. Visualization has to be enabled before use.
func (s *Soloud) CalcFFT() []float32 {
	s.lockAudioMutex_internal()
	var temp [1024]float32
	for i := 0; i < 256; i++ {
		temp[i*2] = s.mVisualizationWaveData[i]
		temp[i*2+1] = 0
		temp[i+512] = 0
		temp[i+768] = 0
	}
	s.unlockAudioMutex_internal()

	fftNamespace{}.Fft1024(temp[:])

	for i := 0; i < 256; i++ {
		real := temp[i*2]
		imag := temp[i*2+1]
		s.mFFTData[i] = float32(math.Sqrt(float64(real*real + imag*imag)))
	}

	return s.mFFTData[:]
}

// lockAudioMutex_internal mirrors Soloud::lockAudioMutex_internal.
func (s *Soloud) lockAudioMutex_internal() {
	if s.mAudioThreadMutex != nil {
		LockMutex(s.mAudioThreadMutex)
	}
	// SOLOUD_ASSERT(!mInsideAudioThreadMutex)
	s.mInsideAudioThreadMutex = true
}

// unlockAudioMutex_internal mirrors Soloud::unlockAudioMutex_internal.
func (s *Soloud) unlockAudioMutex_internal() {
	// SOLOUD_ASSERT(mInsideAudioThreadMutex)
	s.mInsideAudioThreadMutex = false
	if s.mAudioThreadMutex != nil {
		UnlockMutex(s.mAudioThreadMutex)
	}
}
