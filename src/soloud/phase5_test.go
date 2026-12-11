package soloud

// Phase 5 tests: filters.
//
//   - TestFilters is the port of testFilters() from sanity.cpp. All ten
//     filters are the real Phase 5 code; generateTestWave/Wav (Phase 7) is
//     substituted with the synthetic tone source (same policy as Phases 3-4),
//     and CHECKLASTKNOWN calls are checkLastKnownDeferred no-ops until the
//     Wav source lands (the committed reference lastknown.wav records the
//     C++ Wav stream).
//   - The remaining tests are behavioral checks per filter (echo impulse
//     response, DC removal convergence, FFT high-cut, bassboost bin scaling,
//     lofi quantization, waveshaper transform, robotize period, freeverb
//     stereo processing) plus the SetParams validation tables and the
//     getParam* metadata of every filter.

import (
	"math"
	"testing"
)

// TestFilters is the port of testFilters() from sanity.cpp.
func TestFilters(t *testing.T) {
	var scratch [2048]float32
	var ref [2048]float32
	var ref2 [2048]float32
	var res Result
	soloud := NewSoloud()
	wav := NewWav()
	generateTestWave(wav) // generateTestWave(wav): the C++ wav is mono
	biquad := NewBiquadResonantFilter()
	lofi := NewLofiFilter()
	echo := NewEchoFilter()
	bass := NewBassboostFilter()
	flang := NewFlangerFilter()
	dc := NewDCRemovalFilter()
	fft := NewFFTFilter()
	rob := NewRobotizeFilter()
	wshap := NewWaveShaperFilter()

	res = soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2)
	checkRes(t, res)

	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref[:], 1000)
	soloud.StopAll()
	checkLastKnown(t, ref[:], 2000)

	lofi.SetParams(4000, 5)
	wav.SetFilter(0, lofi)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref2[:], 1000)
	checkLastKnown(t, ref2[:], 2000)
	checkBufDiff(t, ref[:], ref2[:], 2000)
	soloud.StopAll()
	lofi.SetParams(2000, 3)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref2[:], scratch[:], 2000)
	soloud.StopAll()
	// Note: like the C++, the following three blocks do NOT stopAll — the
	// voices accumulate until the biquad block's stopAll.
	lofi.SetParams(4000, 5)
	h := soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetFilterParameter(h, 0, 0, 0.5)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	lofi.SetParams(4000, 5)
	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.FadeFilterParameter(h, 0, 0, 0.5, 1.0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)
	lofi.SetParams(4000, 5)
	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.OscillateFilterParameter(h, 0, 0, 0.25, 0.75, 0.5)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref[:], scratch[:], 2000)

	biquad.SetParams(LOWPASS, 2000, 5)
	wav.SetFilter(0, biquad)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref2[:], 1000)
	checkLastKnown(t, ref2[:], 2000)
	checkBufDiff(t, ref[:], ref2[:], 2000)
	soloud.StopAll()
	biquad.SetParams(HIGHPASS, 1000, 5)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref2[:], scratch[:], 2000)
	soloud.StopAll()

	echo.SetParams(0.05, 0.5, 0.5)
	wav.SetFilter(0, echo)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref2[:], 1000)
	checkLastKnown(t, ref2[:], 2000)
	checkBufDiff(t, ref[:], ref2[:], 2000)
	soloud.StopAll()
	echo.SetParams(0.01, 0.75, 0.1)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref2[:], scratch[:], 2000)
	soloud.StopAll()

	bass.SetParams(2)
	wav.SetFilter(0, bass)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref2[:], 1000)
	checkLastKnown(t, ref2[:], 2000)
	checkBufDiff(t, ref[:], ref2[:], 2000)
	soloud.StopAll()
	bass.SetParams(10)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref2[:], scratch[:], 2000)
	soloud.StopAll()

	dc.SetParams(0.1)
	wav.SetFilter(0, dc)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref2[:], 1000)
	checkLastKnown(t, ref2[:], 2000)
	checkBufDiff(t, ref[:], ref2[:], 2000)
	soloud.StopAll()
	dc.SetParams(0.5)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref2[:], scratch[:], 2000)
	soloud.StopAll()

	flang.SetParams(0.05, 10)
	wav.SetFilter(0, flang)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref2[:], 1000)
	checkLastKnown(t, ref2[:], 2000)
	checkBufDiff(t, ref[:], ref2[:], 2000)
	soloud.StopAll()
	flang.SetParams(0.005, 5)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref2[:], scratch[:], 2000)
	soloud.StopAll()
	wav.SetFilter(0, nil)
	soloud.SetGlobalFilter(0, flang)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref2[:], scratch[:], 2000)
	soloud.StopAll()

	wav.SetFilter(0, fft)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref2[:], 1000)
	checkLastKnown(t, ref2[:], 2000)
	checkBufDiff(t, ref[:], ref2[:], 2000)
	soloud.StopAll()
	wav.SetFilter(0, nil)

	wav.SetFilter(0, rob)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref2[:], 1000)
	checkLastKnown(t, ref2[:], 2000)
	checkBufDiff(t, ref[:], ref2[:], 2000)
	soloud.StopAll()
	wav.SetFilter(0, nil)

	wshap.SetParams(0.05)
	wav.SetFilter(0, wshap)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref2[:], 1000)
	checkLastKnown(t, ref2[:], 2000)
	checkBufDiff(t, ref[:], ref2[:], 2000)
	soloud.StopAll()
	wshap.SetParams(0.005)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkLastKnown(t, scratch[:], 2000)
	checkBufDiff(t, ref2[:], scratch[:], 2000)
	soloud.StopAll()
	wav.SetFilter(0, nil)

	soloud.Deinit()
}

func rmsOf(x []float32, n int) float64 {
	var s float64
	for i := 0; i < n; i++ {
		s += float64(x[i]) * float64(x[i])
	}
	return math.Sqrt(s / float64(n))
}

func allFinite(x []float32, n int) bool {
	for i := 0; i < n; i++ {
		if math.IsNaN(float64(x[i])) || math.IsInf(float64(x[i]), 0) {
			return false
		}
	}
	return true
}

// TestBiquadResonantFilterBehavior: the lowpass passes DC (gain 1) and kills
// nyquist-rate input; the filter state updates per channel-0 call.
func TestBiquadResonantFilterBehavior(t *testing.T) {
	bq := NewBiquadResonantFilter() // LOWPASS 1000 Hz, resonance 2

	// Nyquist-rate input (alternating ±1) must be strongly attenuated. The
	// resonance rings from the initial transient, so settle for a while and
	// measure only the tail.
	fi := NewBiquadResonantFilterInstance(bq)
	buf := make([]float32, 8192)
	for i := range buf {
		if i%2 == 0 {
			buf[i] = 1
		} else {
			buf[i] = -1
		}
	}
	fi.Filter(buf, 8192, 1, 44100, 0)
	if rmsOf(buf[7168:], 1024) > 0.01 {
		t.Fatalf("lowpass did not attenuate nyquist input: rms %v", rmsOf(buf[7168:], 1024))
	}

	// Constant (DC) input must pass with ~unity gain after settling.
	fi = NewBiquadResonantFilterInstance(bq)
	for i := range buf {
		buf[i] = 0.25
	}
	fi.Filter(buf, 512, 1, 44100, 0)
	for i := 400; i < 512; i++ {
		if math.Abs(float64(buf[i])-0.25) > 0.01 {
			t.Fatalf("lowpass DC gain off at %d: %v", i, buf[i])
		}
	}

	// A 1-sample channel (the odd-sample patch path) must not panic and must
	// copy the previous sample.
	fi = NewBiquadResonantFilterInstance(bq)
	one := []float32{0.5, 0.25}
	fi.Filter(one, 2, 1, 44100, 0)
	if !allFinite(one, 2) {
		t.Fatal("odd-sample patch produced non-finite output")
	}
}

// TestBiquadResonantFilterSetParamsValidation mirrors the setParams guards.
func TestBiquadResonantFilterSetParamsValidation(t *testing.T) {
	bq := NewBiquadResonantFilter()
	if res := bq.SetParams(-1, 1000, 2); res != INVALID_PARAMETER {
		t.Fatalf("type < 0 accepted: %v", res)
	}
	if res := bq.SetParams(4, 1000, 2); res != INVALID_PARAMETER {
		t.Fatalf("type > 3 accepted: %v", res)
	}
	if res := bq.SetParams(LOWPASS, 0, 2); res != INVALID_PARAMETER {
		t.Fatalf("frequency <= 0 accepted: %v", res)
	}
	if res := bq.SetParams(LOWPASS, 1000, 0); res != INVALID_PARAMETER {
		t.Fatalf("resonance <= 0 accepted: %v", res)
	}
	if res := bq.SetParams(BANDPASS, 1000, 2); res != SO_NO_ERROR {
		t.Fatalf("valid params rejected: %v", res)
	}
	if bq.mFilterType != BANDPASS || bq.mFrequency != 1000 || bq.mResonance != 2 {
		t.Fatal("valid params not stored")
	}
}

// TestEchoFilterImpulseResponse: with filter=0, decay=d, the output is the
// input plus echoes at the delay distance scaled by d^k.
func TestEchoFilterImpulseResponse(t *testing.T) {
	echo := NewEchoFilter()
	if res := echo.SetParams(0.01, 0.5, 0); res != SO_NO_ERROR {
		t.Fatal("SetParams rejected")
	}
	fi := NewEchoFilterInstance(echo)
	if fi.mBufferLength != 0 || fi.mBufferMaxLength != 0 {
		t.Fatal("instance buffers must start empty")
	}

	buf := make([]float32, 100)
	buf[0] = 1
	fi.Filter(buf, 100, 1, 1000, 0) // delay 0.01s * 1000Hz = 10 samples

	if math.Abs(float64(buf[0])-1) > checkTolerance {
		t.Fatalf("buf[0] = %v, want 1", buf[0])
	}
	for i := 1; i < 10; i++ {
		if math.Abs(float64(buf[i])) > checkTolerance {
			t.Fatalf("buf[%d] = %v, want 0", i, buf[i])
		}
	}
	if math.Abs(float64(buf[10])-0.5) > checkTolerance {
		t.Fatalf("buf[10] = %v, want 0.5", buf[10])
	}
	if math.Abs(float64(buf[20])-0.25) > checkTolerance {
		t.Fatalf("buf[20] = %v, want 0.25", buf[20])
	}
	if math.Abs(float64(buf[90])-math.Pow(0.5, 9)) > checkTolerance {
		t.Fatalf("buf[90] = %v, want %v", buf[90], math.Pow(0.5, 9))
	}
}

// TestEchoFilterSetParamsValidation mirrors the setParams guards.
func TestEchoFilterSetParamsValidation(t *testing.T) {
	e := NewEchoFilter()
	if res := e.SetParams(0, 0.7, 0); res != INVALID_PARAMETER {
		t.Fatalf("delay <= 0 accepted: %v", res)
	}
	if res := e.SetParams(0.3, 0, 0); res != INVALID_PARAMETER {
		t.Fatalf("decay <= 0 accepted: %v", res)
	}
	if res := e.SetParams(0.3, 0.7, -0.1); res != INVALID_PARAMETER {
		t.Fatalf("filter < 0 accepted: %v", res)
	}
	if res := e.SetParams(0.3, 0.7, 1.0); res != INVALID_PARAMETER {
		t.Fatalf("filter >= 1 accepted: %v", res)
	}
	if res := e.SetParams(0.3, 0.7, 0.5); res != SO_NO_ERROR {
		t.Fatalf("valid params rejected: %v", res)
	}
	// The getParamMax quirk: DELAY max returns the current mDelay.
	if e.GetParamMax(ECHO_DELAY) != 0.3 {
		t.Fatalf("getParamMax(DELAY) = %v, want mDelay", e.GetParamMax(ECHO_DELAY))
	}
}

// TestDCRemovalFilterConvergence: a constant input converges to zero at the
// wet=1 blend, and the first output sample is in - avg(window)/len with an
// empty window.
func TestDCRemovalFilterConvergence(t *testing.T) {
	dc := NewDCRemovalFilter()
	if res := dc.SetParams(0.01); res != SO_NO_ERROR {
		t.Fatal("SetParams rejected")
	}
	fi := NewDCRemovalFilterInstance(dc)

	buf := make([]float32, 100)
	for i := range buf {
		buf[i] = 0.5
	}
	fi.Filter(buf, 100, 1, 1000, 0) // window = 10 samples

	if math.Abs(float64(buf[0])-0.45) > checkTolerance {
		t.Fatalf("buf[0] = %v, want 0.45", buf[0])
	}
	if math.Abs(float64(buf[50])) > checkTolerance {
		t.Fatalf("buf[50] = %v, want 0", buf[50])
	}
	if math.Abs(float64(buf[99])) > checkTolerance {
		t.Fatalf("buf[99] = %v, want 0", buf[99])
	}

	// Stereo: the totals are per channel (channel 1's block starts at
	// bchofs = j * aSamples). DC removal drives ANY constant input to zero,
	// in both channels.
	fi2 := NewDCRemovalFilterInstance(dc)
	stereo := make([]float32, 40)
	for i := 0; i < 20; i++ {
		stereo[i] = 0.5      // L block
		stereo[20+i] = -0.25 // R block
	}
	fi2.Filter(stereo, 20, 2, 1000, 0)
	if math.Abs(float64(stereo[15])) > checkTolerance || math.Abs(float64(stereo[35])) > checkTolerance {
		t.Fatalf("stereo DC removal wrong: L %v R %v", stereo[15], stereo[35])
	}
}

// TestDCRemovalFilterSetParamsValidation mirrors the setParams guard.
func TestDCRemovalFilterSetParamsValidation(t *testing.T) {
	dc := NewDCRemovalFilter()
	if res := dc.SetParams(0); res != INVALID_PARAMETER {
		t.Fatalf("length <= 0 accepted: %v", res)
	}
	if res := dc.SetParams(0.2); res != SO_NO_ERROR {
		t.Fatalf("valid params rejected: %v", res)
	}
}

// TestFlangerFilterBehavior: output differs from input, stays finite, and the
// LFO index advances by aSamples * inc per mono call.
func TestFlangerFilterBehavior(t *testing.T) {
	fl := NewFlangerFilter()
	if res := fl.SetParams(0.001, 10); res != SO_NO_ERROR {
		t.Fatal("SetParams rejected")
	}
	fi := NewFlangerFilterInstance(fl)
	if fi.mBufferLength != 0 {
		t.Fatal("instance buffer must start empty")
	}

	buf := make([]float32, 512)
	for i := range buf {
		buf[i] = float32(i%128)*(1.0/64.0) - 1.0
	}
	in := append([]float32(nil), buf...)
	fi.Filter(buf, 512, 1, 44100, 0)

	if !allFinite(buf, 512) {
		t.Fatal("flanger produced non-finite output")
	}
	if bufSameWithinTolerance(buf, in, 512) {
		t.Fatal("flanger did not change the buffer")
	}
	// delay must stay within [0, maxsamples]; verify via the modulated read
	// staying inside the allocated buffer (would panic otherwise) and the
	// mIndex advance: inc = 10 * M_PI * 2 / 44100 per sample.
	wantIndex := 512 * (float64(fl.mFreq) * M_PI * 2 / 44100)
	if math.Abs(fi.mIndex-wantIndex) > 1e-9 {
		t.Fatalf("mIndex = %v, want %v", fi.mIndex, wantIndex)
	}
}

// TestFlangerFilterSetParamsValidation mirrors the setParams guards.
func TestFlangerFilterSetParamsValidation(t *testing.T) {
	f := NewFlangerFilter()
	if res := f.SetParams(0, 10); res != INVALID_PARAMETER {
		t.Fatalf("delay <= 0 accepted: %v", res)
	}
	if res := f.SetParams(0.005, 0); res != INVALID_PARAMETER {
		t.Fatalf("freq <= 0 accepted: %v", res)
	}
	if res := f.SetParams(0.005, 10); res != SO_NO_ERROR {
		t.Fatalf("valid params rejected: %v", res)
	}
}

// TestFFTFilterCutsHighs: the base fftFilterChannel shifts the whole spectrum
// down by 4 complex bins and zeroes the top four; time-domain nyquist input
// loses most of its energy. The input buffer also keeps the 0x2f byte-fill
// quirk in the untouched region.
func TestFFTFilterCutsHighs(t *testing.T) {
	// Frequency-domain transcription check on the base implementation:
	// bin i (re=i, im=-i) moves to bin i-4; bins 124..127 become zero.
	fi := &FFTFilterInstance{}
	spec := make([]float32, 256)
	for i := 0; i < 128; i++ {
		spec[2*i] = float32(i)
		spec[2*i+1] = float32(-i)
	}
	fi.baseFFTFilterChannel(spec, 128, 44100, 0, 0, 1)
	for i := 0; i < 124; i++ {
		if spec[2*i] != float32(i+4) || spec[2*i+1] != float32(-(i+4)) {
			t.Fatalf("bin %d = (%v,%v), want (%v,%v)", i, spec[2*i], spec[2*i+1], i+4, -(i + 4))
		}
	}
	for i := 124; i < 128; i++ {
		if spec[2*i] != 0 || spec[2*i+1] != 0 {
			t.Fatalf("bin %d not zeroed: (%v,%v)", i, spec[2*i], spec[2*i+1])
		}
	}

	// The FFTFilterChannel virtual dispatches to the base when no override is
	// installed, and to the override otherwise.
	fi = NewFFTFilterInstance()
	for i := 0; i < 256; i++ {
		spec[i] = float32(i)
	}
	fi.FFTFilterChannel(spec, 128, 44100, 0, 0, 1)
	// Bin 4 (spec[8], spec[9]) moves to bin 0.
	if spec[0] != 8 || spec[1] != 9 {
		t.Fatalf("base dispatch wrong: %v", spec[:4])
	}
	called := false
	fi.vFFTFilterChannel = func(aFFTBuffer []float32, aSamples uint, aSamplerate float32, aTime float64, aChannel uint, aChannels uint) {
		called = true
	}
	fi.FFTFilterChannel(spec, 128, 44100, 0, 0, 1)
	if !called {
		t.Fatal("override was not dispatched")
	}

	// Time domain: nyquist-rate input loses most of its energy (the shifted
	// spectrum smears against the overlap windows).
	fft := NewFFTFilter()
	fi2 := fft.CreateInstance() // must dispatch through the FFTFilter factory
	buf := make([]float32, 512)
	for i := range buf {
		if i%2 == 0 {
			buf[i] = 1
		} else {
			buf[i] = -1
		}
	}
	in := append([]float32(nil), buf...)
	fi2.Filter(buf, 512, 1, 44100, 0)
	if !allFinite(buf, 512) {
		t.Fatal("fft filter produced non-finite output")
	}
	if rmsOf(buf, 512) > 0.5*rmsOf(in, 512) {
		t.Fatalf("fft filter did not attenuate nyquist input: %v -> %v", rmsOf(in, 512), rmsOf(buf, 512))
	}

	// The C++ memset(mInputBuffer, 0x2f, ...) is a byte fill: floats the
	// algorithm never overwrites keep Float32frombits(0x2f2f2f2f). Verify on
	// the concrete type: a 384-sample call (3 rolling 128-sample blocks)
	// writes positions 128..511, leaving 0..127 filled.
	concrete := NewFFTFilterInstanceForParent(fft)
	region := make([]float32, 384)
	concrete.filterChannel(region, 384, 44100, 0, 0, 1)
	if concrete.mInputBuffer[64] != math.Float32frombits(0x2f2f2f2f) {
		t.Fatalf("mInputBuffer not 0x2f byte-filled: %v", concrete.mInputBuffer[64])
	}
}

// TestBassboostFilterScalesBins: the override scales the imaginary parts of
// the first two complex bins and nothing else, and the virtual dispatch is
// wired in CreateInstance.
func TestBassboostFilterScalesBins(t *testing.T) {
	b := NewBassboostFilter()
	if res := b.SetParams(3); res != SO_NO_ERROR {
		t.Fatal("SetParams rejected")
	}
	bi := NewBassboostFilterInstance(b)

	fftBuf := []float32{1, 2, 3, 4, 5, 6}
	bi.FFTFilterChannel(fftBuf, 3, 44100, 0, 0, 1)
	want := []float32{1, 6, 3, 12, 5, 6}
	for i := range want {
		if fftBuf[i] != want[i] {
			t.Fatalf("fftBuf[%d] = %v, want %v", i, fftBuf[i], want[i])
		}
	}

	// The instance returned by CreateInstance must route FilterChannel
	// through the FFT loop into the boost override.
	fi := b.CreateInstance()
	if fi.vFilterChannel == nil {
		t.Fatal("CreateInstance did not install the filterChannel override")
	}
	if bi.vFFTFilterChannel == nil {
		t.Fatal("boost override not installed")
	}
	if b.GetParamCount() != 2 || b.GetParamName(1) != "Boost" ||
		b.GetParamMax(1) != 10 || b.GetParamMin(1) != 0 {
		t.Fatal("bassboost param metadata mismatch")
	}
	if res := b.SetParams(-1); res != INVALID_PARAMETER {
		t.Fatalf("negative boost accepted: %v", res)
	}
}

// TestLofiFilterQuantizes: with bitdepth 3 the first sample is quantized to
// floor(8*x)/8 and held while samples are skipped.
func TestLofiFilterQuantizes(t *testing.T) {
	l := NewLofiFilter() // 4000 Hz, bitdepth 3
	fi := NewLofiFilterInstance(l)

	buf := []float32{0.3, 0.9, 0.9, 0.9}
	fi.FilterChannel(buf, 4, 44100, 0, 0, 1)

	// q = 2^3 = 8; floor(8*0.3)/8 = 0.25; wet=1 blends exactly to the held
	// sample. The next recompute happens after ~11 samples, so the whole
	// buffer holds 0.25.
	for i := range buf {
		if math.Abs(float64(buf[i])-0.25) > checkTolerance {
			t.Fatalf("buf[%d] = %v, want 0.25", i, buf[i])
		}
	}
	if fi.mChannelData[0].mSamplesToSkip <= 0 {
		t.Fatalf("samplesToSkip not accumulated: %v", fi.mChannelData[0].mSamplesToSkip)
	}

	if res := l.SetParams(0, 3); res != INVALID_PARAMETER {
		t.Fatalf("samplerate <= 0 accepted: %v", res)
	}
	if res := l.SetParams(4000, 0); res != INVALID_PARAMETER {
		t.Fatalf("bitdepth <= 0 accepted: %v", res)
	}
}

// TestRobotizeFilterPeriod: the output repeats with period
// samplerate/freq and blends the waveform+0.5 factor.
func TestRobotizeFilterPeriod(t *testing.T) {
	r := NewRobotizeFilter()
	r.SetParams(30, WAVE_SQUARE) // void return, no validation in C++
	fi := NewRobotizeFilterInstance(r)
	if fi.mParam[ROBOTIZE_FREQ] != 30 || fi.mParam[WAVE] != WAVE_SQUARE {
		t.Fatal("instance params not seeded from parent")
	}

	const n = 2048
	buf := make([]float32, n)
	for i := range buf {
		buf[i] = 0.5
	}
	fi.FilterChannel(buf, n, 44100, 0, 0, 1)

	// period = 44100/30 = 1470; wpos = (i % period)/period; wet=1.
	for i := 0; i < n; i++ {
		want := float64(0.5 * (GenerateWaveform(WAVE_SQUARE, float32(i%1470)/1470) + 0.5))
		if math.Abs(float64(buf[i])-want) > checkTolerance {
			t.Fatalf("buf[%d] = %v, want %v", i, buf[i], want)
		}
	}
	// Periodicity: the pattern repeats every 1470 samples.
	if !bufSameWithinTolerance(buf[0:512], buf[1470:1470+512], 512) {
		t.Fatal("robotize output is not periodic with samplerate/freq")
	}
}

// TestWaveShaperFilterTransform checks the (1+k)x / (1+k|x|) curve and the
// mParam[1] == 1 branch.
func TestWaveShaperFilterTransform(t *testing.T) {
	w := NewWaveShaperFilter()
	_ = w.SetParams(0.5)
	fi := NewWaveShaperFilterInstance(w)
	if fi.mParam[AMOUNT] != 0.5 {
		t.Fatal("amount not seeded from parent")
	}

	// k = 2*0.5/(1-0.5) = 2; x=0.5: wet = 3*0.5/(1+2*0.5) = 0.75.
	buf := []float32{0.5}
	fi.FilterChannel(buf, 1, 44100, 0, 0, 1)
	if math.Abs(float64(buf[0])-0.75) > checkTolerance {
		t.Fatalf("waveshaper(0.5) = %v, want 0.75", buf[0])
	}

	// mParam[1] == 1 branch: k = 2*1/0.01 = 200; x=0.5 ->
	// 201*0.5/(1+200*0.5) = 100.5/101.
	fi.mParam[AMOUNT] = 1
	buf[0] = 0.5
	fi.FilterChannel(buf, 1, 44100, 0, 0, 1)
	want := float32(201*0.5) / float32(1+200*0.5)
	if math.Abs(float64(buf[0])-float64(want)) > checkTolerance {
		t.Fatalf("waveshaper k=200: %v, want %v", buf[0], want)
	}

	if res := w.SetParams(-1.1); res != INVALID_PARAMETER {
		t.Fatalf("amount < -1 accepted: %v", res)
	}
	if res := w.SetParams(1.1); res != INVALID_PARAMETER {
		t.Fatalf("amount > 1 accepted: %v", res)
	}
	if res := w.SetParams(-1); res != SO_NO_ERROR {
		t.Fatalf("amount == -1 rejected: %v", res)
	}
	if res := w.SetParams(1); res != SO_NO_ERROR {
		t.Fatalf("amount == 1 rejected: %v", res)
	}
}

// TestFreeverbFilterStereo: the combs are delay lines (1116..1617 samples),
// so the reverb tail starts after the first comb period; an impulse produces
// a finite stereo tail that decays in normal mode and persists in freeze
// mode. Parameter changes propagate to the model via mParamChanged.
func TestFreeverbFilterStereo(t *testing.T) {
	fv := NewFreeverbFilter()
	fi := NewFreeverbFilterInstance(fv)

	// Defaults from the ctor's setParams(0, 0.5, 0.5, 1).
	if fi.mParam[FREEZE] != 0 || fi.mParam[ROOMSIZE] != 0.5 ||
		fi.mParam[DAMP] != 0.5 || fi.mParam[WIDTH] != 1 || fi.mParam[WET] != 1 {
		t.Fatal("freeverb defaults not seeded")
	}

	impulse := make([]float32, 1024) // 512 L + 512 R
	impulse[0] = 1                   // impulse in L
	impulse[512] = 0.5               // impulse in R
	fi.Filter(impulse, 512, 2, 44100, 0)

	// 8 more silent blocks: 4096 samples past the first comb delay (1116),
	// so the tail is audible in both channels.
	var tail []float32
	for k := 0; k < 8; k++ {
		tail = make([]float32, 1024)
		fi.Filter(tail, 512, 2, 44100, 0)
	}
	if !allFinite(tail, 1024) {
		t.Fatal("freeverb produced non-finite output")
	}
	tailRMS := rmsOf(tail, 1024)
	if tailRMS == 0 {
		t.Fatal("freeverb tail is silent")
	}

	// The tail decays: after ~2 seconds of silence the room is quiet.
	for k := 0; k < 200; k++ {
		fi.Filter(make([]float32, 1024), 512, 2, 44100, 0)
	}
	quiet := make([]float32, 1024)
	fi.Filter(quiet, 512, 2, 44100, 0)
	if rmsOf(quiet, 1024) > tailRMS/100 {
		t.Fatalf("freeverb tail does not decay: %v -> %v", tailRMS, rmsOf(quiet, 1024))
	}

	// Freeze mode: mGain becomes gMuted, so NEW input is muted while the
	// existing comb contents recirculate forever (feedback 1, damp 0). The
	// test must therefore load a tail in normal mode first and then freeze.
	// (A parameter change must reach the model via mParamChanged.)
	fi2 := NewFreeverbFilterInstance(fv)
	fi2Impulse := make([]float32, 1024) // fresh: Filter REPLACES buffer contents
	fi2Impulse[0] = 1
	fi2Impulse[512] = 0.5
	fi2.Filter(fi2Impulse, 512, 2, 44100, 0)
	for k := 0; k < 8; k++ {
		fi2.Filter(make([]float32, 1024), 512, 2, 44100, 0)
	}
	fi2.SetFilterParameter(FREEZE, 1)
	for k := 0; k < 20; k++ {
		fi2.Filter(make([]float32, 1024), 512, 2, 44100, 0)
	}
	frozen := make([]float32, 1024)
	fi2.Filter(frozen, 512, 2, 44100, 0)
	if !allFinite(frozen, 1024) {
		t.Fatal("frozen freeverb produced non-finite output")
	}
	if rmsOf(frozen, 1024) < 1e-5 {
		t.Fatalf("frozen freeverb tail vanished: %v", rmsOf(frozen, 1024))
	}

	if fv.GetParamType(FREEZE) != BOOL_PARAM {
		t.Fatal("FREEZE must be BOOL_PARAM")
	}
	if fv.GetParamName(ROOMSIZE) != "Room size" || fv.GetParamCount() != 5 {
		t.Fatal("freeverb param metadata mismatch")
	}
}

// TestFilterParamMetadata checks the getParamCount/name/type/max/min tables
// of every filter against the C++ values.
func TestFilterParamMetadata(t *testing.T) {
	cases := []struct {
		name   string
		filter Filter
		count  int
		names  []string
		// beyondRange mirrors what the C++ getParamName returns for an index
		// past the table: NULL (mapped to "") for filters with an explicit
		// range guard, "Wet" for the fall-through implementations.
		beyondRange string
	}{
		{"biquad", NewBiquadResonantFilter(), 4, []string{"Wet", "Type", "Frequency", "Resonance"}, ""},
		{"lofi", NewLofiFilter(), 3, []string{"Wet", "Samplerate", "Bitdepth"}, ""},
		{"echo", NewEchoFilter(), 4, []string{"Wet", "Delay", "Decay", "Filter"}, ""},
		{"bassboost", NewBassboostFilter(), 2, []string{"Wet", "Boost"}, "Wet"},
		{"flanger", NewFlangerFilter(), 3, []string{"Wet", "Delay", "Freq"}, ""},
		{"dcremoval", NewDCRemovalFilter(), 1, []string{"Wet"}, "Wet"},
		{"fftfilter", NewFFTFilter(), 1, []string{"Wet"}, "Wet"},
		{"robotize", NewRobotizeFilter(), 3, []string{"Wet", "Frequency", "Waveform"}, ""},
		{"waveshaper", NewWaveShaperFilter(), 2, []string{"Wet", "Amount"}, "Wet"},
		{"freeverb", NewFreeverbFilter(), 5, []string{"Wet", "Freeze", "Room size", "Damp", "Width"}, "Wet"},
	}
	for _, c := range cases {
		if got := c.filter.GetParamCount(); got != c.count {
			t.Errorf("%s: param count %d, want %d", c.name, got, c.count)
		}
		for i, want := range c.names {
			if got := c.filter.GetParamName(uint(i)); got != want {
				t.Errorf("%s: param name %d = %q, want %q", c.name, i, got, want)
			}
		}
		if got := c.filter.GetParamName(uint(c.count)); got != c.beyondRange {
			t.Errorf("%s: param name %d = %q, want %q", c.name, c.count, got, c.beyondRange)
		}
	}

	// Param types.
	bq := NewBiquadResonantFilter()
	if bq.GetParamType(TYPE) != INT_PARAM || bq.GetParamType(FREQUENCY) != FLOAT_PARAM {
		t.Error("biquad param types wrong")
	}
	if bq.GetParamMax(FREQUENCY) != 8000 || bq.GetParamMax(RESONANCE) != 20 ||
		bq.GetParamMax(TYPE) != 2 {
		t.Error("biquad param maxima wrong")
	}
	if bq.GetParamMin(FREQUENCY) != 10 || bq.GetParamMin(RESONANCE) != 0.1 {
		t.Error("biquad param minima wrong")
	}
	rob := NewRobotizeFilter()
	if rob.GetParamType(WAVE) != INT_PARAM || rob.GetParamMax(WAVE) != 6 ||
		rob.GetParamMax(ROBOTIZE_FREQ) != 100 || rob.GetParamMin(ROBOTIZE_FREQ) != 0.1 {
		t.Error("robotize param metadata wrong")
	}
	l := NewLofiFilter()
	if l.GetParamMax(SAMPLERATE) != 22000 || l.GetParamMin(SAMPLERATE) != 100 ||
		l.GetParamMax(BITDEPTH) != 16 || l.GetParamMin(BITDEPTH) != 0.5 {
		t.Error("lofi param metadata wrong")
	}
	f := NewFlangerFilter()
	if f.GetParamMax(FLANGER_DELAY) != 0.1 || f.GetParamMax(FLANGER_FREQ) != 100 ||
		f.GetParamMin(FLANGER_DELAY) != 0.001 {
		t.Error("flanger param metadata wrong")
	}
}
