package soloud

// Phase 3 tests: core mixer + null/nosound backends.
//
//   - TestMisc is the port of testMisc() from sanity.cpp (the Wav/play
//     parts are substituted with a deterministic synthetic voice until
//     Phase 7; see the comment at the substitution point).
//   - TestMixGoldenFixture replays testdata/mix_fixture.bin, produced by
//     testdata/gen_mix_fixture.cpp (the unmodified snapshot core compiled
//     with -O0 and DISABLE_SIMD), and requires bit-exact float32 output —
//     the Phase 3 exit criterion "mix_internal bit-exact vs C++ on
//     synthetic input (golden buffers)". Rebuild the fixture with the
//     command in the generator header if the mixer changes.
//   - The remaining tests cover the backend dispatch table, the null
//     driver's parameter validation, and the nosound thread lifecycle.

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
	"time"
)

// toneState holds the counter-based synthetic source state, mirroring the
// fields of ToneInstance in testdata/gen_mix_fixture.cpp.
type toneState struct {
	counter     uint32
	endAt       uint32
	scale       float32
	outChannels uint
}

// newToneInstance mirrors ToneInstance (gen_mix_fixture.cpp): a counter
// saw wave, no libm, written per-channel-block like the C++ getAudio
// contract. The returned *AudioSourceInstance is the mixer-facing object;
// the state lives in *toneState so both stay allocation-free per callback.
func newToneInstance(aEndAt uint32, aScale float32, aOutChannels uint) (*AudioSourceInstance, *toneState) {
	st := &toneState{endAt: aEndAt, scale: aScale, outChannels: aOutChannels}
	i := NewAudioSourceInstance()
	i.vGetAudio = func(aBuffer []float32, aSamplesToRead uint, aBufferSize uint) uint {
		var n uint
		for k := uint(0); k < aSamplesToRead; k++ {
			if st.counter >= st.endAt {
				break
			}
			v := float32(st.counter%128)*(1.0/64.0) - 1.0
			v *= st.scale
			for c := uint(0); c < st.outChannels; c++ {
				if c == 0 {
					aBuffer[aBufferSize*c+k] = v
				} else {
					aBuffer[aBufferSize*c+k] = -v
				}
			}
			st.counter++
			n++
		}
		return n
	}
	i.vHasEnded = func() bool { return st.counter >= st.endAt }
	return i, st
}

// injectVoice mirrors injectVoice() in gen_mix_fixture.cpp: play()'s
// mixer-relevant side effects (Phase 4 owns the real play).
func injectVoice(s *Soloud, inst *AudioSourceInstance) {
	inst.mBusHandle = 0
	inst.mOverallVolume = 1.0
	s.mVoice[0] = inst
	s.m3dData[0].m3dVolume = 1.0
	s.mHighestVoice = 1
	s.mActiveVoiceDirty = true
}

// TestMisc is the port of testMisc() from sanity.cpp, now using the real
// Phase 7 Wav (generateTestWave) for the getLength and play checks. The
// rest is 1:1, including the Prg block (also covered standalone by
// TestPrgSanityBlock).
func TestMisc(t *testing.T) {
	var scratch [2048]float32
	var scratchI16 [2048]int16
	var res Result
	soloud := NewSoloud()
	res = soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2)
	checkRes(t, res)
	wav := NewWav()
	generateTestWave(wav)
	check(t, wav.GetLength() != 0, "wav.getLength() != 0")
	ver := soloud.GetVersion()
	check(t, ver == SOLOUD_VERSION, "soloud.getVersion() == SOLOUD_VERSION")
	printinfo("SoLoud version %d\n", ver)
	check(t, soloud.GetErrorString(0) != "", "soloud.getErrorString(0) != 0")
	printinfo("Backend %d: %s, %d channels, %d samplerate, %d buffersize\n",
		soloud.GetBackendId(),
		soloud.GetBackendString(),
		soloud.GetBackendChannels(),
		soloud.GetBackendSamplerate(),
		soloud.GetBackendBufferSize())
	check(t, soloud.GetBackendId() != 0, "soloud.getBackendId() != 0")
	check(t, soloud.GetBackendString() != "", "soloud.getBackendString() != 0")
	check(t, soloud.GetBackendChannels() != 0, "soloud.getBackendChannels() != 0")
	check(t, soloud.GetBackendSamplerate() != 0, "soloud.getBackendSamplerate() != 0")
	check(t, soloud.GetBackendBufferSize() != 0, "soloud.getBackendBufferSize() != 0")

	soloud.Mix(scratch[:], 1000)
	soloud.MixSigned16(scratchI16[:], 1000)
	checkBufZero(t, scratch[:], 2000)
	checkBufZeroI16(t, scratchI16[:], 2000)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	soloud.MixSigned16(scratchI16[:], 1000)
	checkBufNonzero(t, scratch[:], 2000)
	checkBufNonzeroI16(t, scratchI16[:], 2000)

	prg := NewPrg()
	prg.Srand(0x1337)
	a := prg.Rand()
	prg.Srand(0x1337)
	b := prg.Rand()
	check(t, a == b, "a == b")
	a = 0
	for b = 0; b < 100; b++ {
		if prg.Rand() != prg.Rand() {
			a = 1
		}
	}
	check(t, a == 1, "a == 1")

	soloud.Deinit()
}

// Fixture section tags — mirror the enum in gen_mix_fixture.cpp.
const (
	TAG_SILENCE = iota
	TAG_SILENCE_I16
	TAG_TONE_MONO_1
	TAG_TONE_MONO_I16
	TAG_TONE_MONO_2
	TAG_TONE_STEREO
	TAG_TONE_22K_1
	TAG_TONE_22K_2
	TAG_TONE_22K_3
	TAG_TONE_LOUD
	TAG_SHORT_TONE_1
	TAG_SHORT_TONE_2
	TAG_TONE_MONO_OUT
)

// mixFixtureSection is one parsed section of mix_fixture.bin.
type mixFixtureSection struct {
	kind  int32 // 0: float32, 1: int16
	count int32
	f32   []float32
	i16   []int16
}

func loadMixFixture(t *testing.T) map[int32]mixFixtureSection {
	t.Helper()
	data, err := os.ReadFile("testdata/mix_fixture.bin")
	if err != nil {
		t.Skipf("mix fixture not present (generate with testdata/gen_mix_fixture.cpp): %v", err)
	}
	sections := map[int32]mixFixtureSection{}
	off := 0
	readI32 := func() int32 {
		v := int32(binary.LittleEndian.Uint32(data[off:]))
		off += 4
		return v
	}
	for off < len(data) {
		tag := readI32()
		kind := readI32()
		count := readI32()
		sec := mixFixtureSection{kind: kind, count: count}
		if kind == 0 {
			sec.f32 = make([]float32, count)
			for i := 0; i < int(count); i++ {
				sec.f32[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[off:]))
				off += 4
			}
		} else {
			sec.i16 = make([]int16, count)
			for i := 0; i < int(count); i++ {
				sec.i16[i] = int16(binary.LittleEndian.Uint16(data[off:]))
				off += 2
			}
		}
		sections[tag] = sec
	}
	return sections
}

// checkFloatsBitExact asserts bit-exact float32 equality, reporting the
// first differing index with both bit patterns.
func checkFloatsBitExact(t *testing.T, got, want []float32, name string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: length %d, want %d", name, len(got), len(want))
	}
	for i := range got {
		if math.Float32bits(got[i]) != math.Float32bits(want[i]) {
			t.Fatalf("%s: index %d differs: got %v (%08x), want %v (%08x)",
				name, i, got[i], math.Float32bits(got[i]), want[i], math.Float32bits(want[i]))
		}
	}
}

func checkInts16BitExact(t *testing.T, got, want []int16, name string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: length %d, want %d", name, len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s: index %d differs: got %d, want %d", name, i, got[i], want[i])
		}
	}
}

// newNullSoloud mirrors the fixture's init: CLIP_ROUNDOFF + NULLDRIVER,
// AUTO samplerate/buffersize, explicit channel count.
func newNullSoloud(t *testing.T, aChannels uint) *Soloud {
	t.Helper()
	s := NewSoloud()
	res := s.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, aChannels)
	if res != SO_NO_ERROR {
		t.Fatalf("null init failed: %s", GetErrorString(res))
	}
	return s
}

// TestMixGoldenFixture replays the C++ oracle fixture bit-exactly
// (Phase 3 exit criteria). Each block mirrors one scenario in
// gen_mix_fixture.cpp main(), including the Mix/MixSigned16 interleaving
// (mixSigned16 runs its own mix_internal and advances state).
func TestMixGoldenFixture(t *testing.T) {
	sections := loadMixFixture(t)

	// TAG_SILENCE / TAG_SILENCE_I16: no voices.
	{
		s := newNullSoloud(t, 2)
		buf := make([]float32, 2000)
		s.Mix(buf, 1000)
		checkFloatsBitExact(t, buf, sections[TAG_SILENCE].f32, "silence mix")
		i16 := make([]int16, 2000)
		s.MixSigned16(i16, 1000)
		checkInts16BitExact(t, i16, sections[TAG_SILENCE_I16].i16, "silence mixSigned16")
		s.Deinit()
	}

	// TAG_TONE_MONO_1 / TAG_TONE_MONO_I16 / TAG_TONE_MONO_2.
	{
		s := newNullSoloud(t, 2)
		inst, _ := newToneInstance(100000, 1.0, 1)
		injectVoice(s, inst)
		buf := make([]float32, 2000)
		s.Mix(buf, 1000)
		checkFloatsBitExact(t, buf, sections[TAG_TONE_MONO_1].f32, "tone mono 1")
		i16 := make([]int16, 2000)
		s.MixSigned16(i16, 1000)
		checkInts16BitExact(t, i16, sections[TAG_TONE_MONO_I16].i16, "tone mono mixSigned16")
		s.Mix(buf, 1000)
		checkFloatsBitExact(t, buf, sections[TAG_TONE_MONO_2].f32, "tone mono 2")
		s.Deinit()
	}

	// TAG_TONE_STEREO: 2->2 panAndExpand path.
	{
		s := newNullSoloud(t, 2)
		inst, _ := newToneInstance(100000, 1.0, 2)
		inst.mChannels = 2
		injectVoice(s, inst)
		buf := make([]float32, 2000)
		s.Mix(buf, 1000)
		checkFloatsBitExact(t, buf, sections[TAG_TONE_STEREO].f32, "tone stereo")
		s.Deinit()
	}

	// TAG_TONE_22K_1..3: 22050 source on 44100 output, three mixes — the
	// 20.20 fixed-point resampler and the leftover-samples path.
	{
		s := newNullSoloud(t, 2)
		inst, _ := newToneInstance(100000, 1.0, 1)
		inst.mSamplerate = 22050
		inst.mBaseSamplerate = 22050
		injectVoice(s, inst)
		buf := make([]float32, 2000)
		for i := 0; i < 3; i++ {
			s.Mix(buf, 1000)
			checkFloatsBitExact(t, buf, sections[int32(TAG_TONE_22K_1)+int32(i)].f32, "tone 22k")
		}
		s.Deinit()
	}

	// TAG_TONE_LOUD: 4x amplitude, CLIP_ROUNDOFF soft-clip walls.
	{
		s := newNullSoloud(t, 2)
		inst, _ := newToneInstance(100000, 4.0, 1)
		injectVoice(s, inst)
		buf := make([]float32, 2000)
		s.Mix(buf, 1000)
		checkFloatsBitExact(t, buf, sections[TAG_TONE_LOUD].f32, "tone loud")
		s.Deinit()
	}

	// TAG_SHORT_TONE_1/2: ends mid-mix; stopVoice_internal path + empty
	// second mix.
	{
		s := newNullSoloud(t, 2)
		inst, _ := newToneInstance(500, 1.0, 1)
		injectVoice(s, inst)
		buf := make([]float32, 2000)
		s.Mix(buf, 1000)
		checkFloatsBitExact(t, buf, sections[TAG_SHORT_TONE_1].f32, "short tone 1")
		s.Mix(buf, 1000)
		checkFloatsBitExact(t, buf, sections[TAG_SHORT_TONE_2].f32, "short tone 2")
		if s.mVoice[0] != nil {
			t.Fatal("voice not stopped after end")
		}
		s.Deinit()
	}

	// TAG_TONE_MONO_OUT: mono-output Soloud, 1->1 path.
	{
		s := newNullSoloud(t, 1)
		inst, _ := newToneInstance(100000, 1.0, 1)
		injectVoice(s, inst)
		buf := make([]float32, 1000)
		s.Mix(buf, 1000)
		checkFloatsBitExact(t, buf, sections[TAG_TONE_MONO_OUT].f32, "tone mono out")
		s.Deinit()
	}
}

// TestNullDriverValidation covers null_init's INVALID_PARAMETER guards
// (buffer below SAMPLE_GRANULARITY; impossible channel counts rejected by
// Init itself) and the backend metadata of a successful init.
func TestNullDriverValidation(t *testing.T) {
	s := NewSoloud()
	if res := s.Init(CLIP_ROUNDOFF, NULLDRIVER, 44100, 100, 2); res != INVALID_PARAMETER {
		t.Fatalf("small buffer: %s, want INVALID_PARAMETER", GetErrorString(res))
	}
	if res := s.Init(CLIP_ROUNDOFF, NULLDRIVER, 44100, AUTO, 3); res != INVALID_PARAMETER {
		t.Fatalf("3 channels: %s, want INVALID_PARAMETER", GetErrorString(res))
	}
	if res := s.Init(CLIP_ROUNDOFF, NULLDRIVER, 44100, AUTO, 0); res != INVALID_PARAMETER {
		t.Fatalf("0 channels: %s, want INVALID_PARAMETER", GetErrorString(res))
	}
	// An unregistered backend id returns NOT_IMPLEMENTED, matching the C++
	// fall-through for back-ends that were not compiled in.
	if res := s.Init(CLIP_ROUNDOFF, ALSA, AUTO, AUTO, 2); res != NOT_IMPLEMENTED {
		t.Fatalf("unregistered backend: %s, want NOT_IMPLEMENTED", GetErrorString(res))
	}

	s2 := newNullSoloud(t, 2)
	if s2.GetBackendId() != NULLDRIVER || s2.GetBackendString() != "null driver" {
		t.Fatalf("backend metadata: %d %q", s2.GetBackendId(), s2.GetBackendString())
	}
	if s2.GetBackendSamplerate() != 44100 || s2.GetBackendBufferSize() != 2048 || s2.GetBackendChannels() != 2 {
		t.Fatalf("backend config: %d %d %d", s2.GetBackendSamplerate(), s2.GetBackendBufferSize(), s2.GetBackendChannels())
	}
	s2.Deinit()
}

// TestNosoundBackend checks the nosound backend lifecycle: AUTO resolution
// picks it (it is the only auto-capable registered backend), the thread
// mixes, and Deinit stops and joins it.
func TestNosoundBackend(t *testing.T) {
	s := NewSoloud()
	res := s.Init(CLIP_ROUNDOFF, AUTO, 44100, 1024, 2)
	// Go-only backend smoke: stays out of the shared sanity counters.
	if res != SO_NO_ERROR {
		t.Fatalf("init: %s", GetErrorString(res))
	}
	if s.GetBackendId() != NOSOUND || s.GetBackendString() != "NoSound" {
		t.Fatalf("AUTO picked %d %q, want NOSOUND/NoSound", s.GetBackendId(), s.GetBackendString())
	}
	data := s.mBackendData.(*SoLoudNosoundData)
	time.Sleep(60 * time.Millisecond) // ~2 delay periods (23 ms)
	s.Deinit()
	if s.mBackendData != nil {
		t.Fatal("backend data not cleared by nosoundCleanup")
	}
	if data.mRunning.Load() {
		t.Fatal("nosound thread still marked running after deinit")
	}
}

// TestInterlaceHelpers covers deinterlace/interlace round-trips including
// the C++ `aSourceBuffer[i + j]` deinterlace indexing quirk.
func TestInterlaceHelpers(t *testing.T) {
	// 111222 -> 121212 -> (deinterlace) ...
	src := []float32{1, 2, 3, 4, 5, 6} // 3 frames, 2 channels, block layout
	dst := make([]float32, 6)
	InterlaceSamplesFloat(src, dst, 3, 2)
	want := []float32{1, 4, 2, 5, 3, 6}
	for i := range dst {
		if dst[i] != want[i] {
			t.Fatalf("interlace: %v, want %v", dst, want)
		}
	}
	back := make([]float32, 6)
	DeinterlaceSamplesFloat(dst, back, 3, 2)
	// The C++ quirk (aSourceBuffer[i + j], with the loop bounded by
	// aSamples — frames, not frames*channels) yields, for aSamples=3:
	// j=0: i=0,2 -> src[0], src[2]; j=1: i=1 -> src[2]. Only dest[0..2]
	// are written.
	wantBack := []float32{1, 2, 2, 0, 0, 0}
	for i := range back {
		if back[i] != wantBack[i] {
			t.Fatalf("deinterlace (quirk preserved): %v, want %v", back, wantBack)
		}
	}

	// mixSigned16 interlace: 0.5 * 0x7fff.
	f := []float32{0.5, 0.5, 0.25, 0.25}
	o := make([]int16, 4)
	InterlaceSamplesS16(f, o, 2, 2)
	wantI16 := []int16{16383, 8191, 16383, 8191}
	for i := range o {
		if o[i] != wantI16[i] {
			t.Fatalf("interlace s16: %v, want %v", o, wantI16)
		}
	}
}

// TestVisualizationPath drives the ENABLE_VISUALIZATION branch of
// mix_internal (aSamples > 255) and the accessor methods.
func TestVisualizationPath(t *testing.T) {
	s := newNullSoloud(t, 2)
	s.mFlags |= ENABLE_VISUALIZATION
	inst, _ := newToneInstance(100000, 1.0, 1)
	injectVoice(s, inst)
	s.Mix(make([]float32, 2000), 1000)
	if v := s.GetApproximateVolume(0); v == 0 {
		t.Fatal("approximate volume 0 with an active voice")
	}
	if v := s.GetApproximateVolume(99); v != 0 {
		t.Fatal("approximate volume beyond mChannels should be 0")
	}
	w := s.GetWave()
	if len(w) != 256 {
		t.Fatalf("getWave length %d", len(w))
	}
	nonzero := false
	for _, v := range w {
		if v != 0 {
			nonzero = true
		}
	}
	if !nonzero {
		t.Fatal("visualization wave data all zero with an active voice")
	}
	f := s.CalcFFT()
	if len(f) != 256 {
		t.Fatalf("calcFFT length %d", len(f))
	}
	for _, v := range f {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			t.Fatal("calcFFT produced non-finite output")
		}
	}
	s.Deinit()
}
