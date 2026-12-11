package soloud

// Phase 8 tests: synthesized audio sources.
//
//   - TestSpeech is the 1:1 port of sanity.cpp's testSpeech(), including
//     its CHECKLASTKNOWN golden-file comparisons (window base 150000,
//     4×2000 + 1000 floats — see the harness's lastKnownOffsets).
//   - The remaining tests are the plan's Phase 8 smoke tests: every synth
//     source must instantiate, tick, and end (or loop) correctly on the
//     NULLDRIVER with non-silent, finite output; deterministic sources are
//     additionally pinned against their own replay (same seed ⇒ same
//     samples). Monotone and TedSid replay the shipped snapshot fixtures
//     (bin/audio/*.mon, *.dump), skipped when they are absent.

import (
	"math"
	"os"
	"testing"
)

// newNullDriverSoloud is the shared NULLDRIVER init of the sanity suite.
func newNullDriverSoloud(t *testing.T) *Soloud {
	t.Helper()
	s := NewSoloud()
	if res := s.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2); res != SO_NO_ERROR {
		t.Fatalf("init: %s", GetErrorString(res))
	}
	return s
}

// bufNonZero reports whether any of the first n floats is non-zero.
func bufNonZero(x []float32, n int) bool {
	for i := 0; i < n; i++ {
		if x[i] != 0 {
			return true
		}
	}
	return false
}

// bufFinite reports whether all of the first n floats are finite.
func bufFinite(x []float32, n int) bool {
	for i := 0; i < n; i++ {
		if math.IsNaN(float64(x[i])) || math.IsInf(float64(x[i]), 0) {
			return false
		}
	}
	return true
}

// TestSpeech ports sanity.cpp testSpeech() 1:1 (Speech.setText/setParams/
// setLooping/setLoopPoint/getLoopPoint/stop, Soloud.getLoopPoint/
// setLoopPoint).
func TestSpeech(t *testing.T) {
	var scratch [2048]float32
	var ref [2048]float32
	var res Result
	soloud := NewSoloud()
	speech := NewSpeech()
	res = soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2)
	checkRes(t, res)

	speech.SetParams(1330, 10, 0.5, 1)
	speech.SetText("Why is it so loud")
	soloud.Play(&speech.AudioSource, -1, 0, false, 0)
	soloud.Mix(ref[:], 1000)
	checkBufNonzero(t, ref[:], 2000)
	checkLastKnown(t, ref[:], 2000)
	soloud.StopAll()

	speech.SetParams(1330, 10, 0.5, 1)
	speech.SetText("Why is it so loud")
	soloud.Play(&speech.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkBufSame(t, scratch[:], ref[:], 2000)
	checkLastKnown(t, scratch[:], 2000)
	soloud.StopAll()

	speech.SetText("a different text")
	soloud.Play(&speech.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkBufDiff(t, scratch[:], ref[:], 2000)
	checkLastKnown(t, scratch[:], 2000)
	soloud.StopAll()
	speech.SetText("Why is it so loud")

	speech.SetParams(1000, 5, 0, 2)
	soloud.Play(&speech.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	checkBufDiff(t, scratch[:], ref[:], 2000)
	checkLastKnown(t, scratch[:], 2000)
	soloud.StopAll()
	speech.SetParams(1330, 10, 0.5, 1)

	speech.SetLooping(false)
	soloud.Play(&speech.AudioSource, -1, 0, false, 0)
	for i := 0; i < 100; i++ {
		soloud.Mix(scratch[:], 1000)
	}
	check(t, soloud.GetActiveVoiceCount() == 0, "soloud.getActiveVoiceCount() == 0")
	soloud.StopAll()

	speech.SetLooping(true)
	soloud.Play(&speech.AudioSource, -1, 0, false, 0)
	for i := 0; i < 100; i++ {
		soloud.Mix(scratch[:], 1000)
	}
	soloud.Mix(ref[:], 1000)
	check(t, soloud.GetActiveVoiceCount() != 0, "soloud.getActiveVoiceCount() != 0")
	speech.Stop()
	check(t, soloud.GetActiveVoiceCount() == 0, "soloud.getActiveVoiceCount() == 0")
	soloud.StopAll()

	speech.SetLoopPoint(0.1)
	check(t, speech.GetLoopPoint() == 0.1, "speech.getLoopPoint() == 0.1f")
	speech.SetLoopPoint(0.5)
	check(t, speech.GetLoopPoint() != 0.1, "speech.getLoopPoint() != 0.1f")
	handle := soloud.Play(&speech.AudioSource, -1, 0, false, 0)
	soloud.SetLoopPoint(handle, 0.1)
	check(t, soloud.GetLoopPoint(handle) == 0.1, "soloud.getLoopPoint(handle) == 0.1f")
	soloud.SetLoopPoint(handle, 0.5)
	check(t, soloud.GetLoopPoint(handle) != 0.1, "soloud.getLoopPoint(handle) != 0.1f")

	for i := 0; i < 100; i++ {
		soloud.Mix(scratch[:], 1000)
	}
	soloud.Mix(scratch[:], 1000)
	checkBufDiff(t, ref[:], scratch[:], 1000)
	checkLastKnown(t, ref[:], 1000)

	soloud.Deinit()
}

// TestSpeechInstanceEnds checks the instance lifecycle the C++ test relies
// on: a non-looping Speech ends (hasEnded via mSampleCount < 0) and its
// voice is reaped by the mixer.
func TestSpeechInstanceEnds(t *testing.T) {
	soloud := newNullDriverSoloud(t)
	defer soloud.Deinit()

	speech := NewSpeech()
	speech.SetText("ok")
	soloud.Play(&speech.AudioSource, -1, 0, false, 0)
	scratch := make([]float32, 2048)
	ended := false
	for i := 0; i < 600; i++ {
		soloud.Mix(scratch, 1000)
		if !bufFinite(scratch, 2048) {
			t.Fatal("non-finite speech output")
		}
		if soloud.GetActiveVoiceCount() == 0 {
			ended = true
			break
		}
	}
	if !ended {
		t.Fatal("speech never ended")
	}
}

// TestNoiseSmoke ports the plan's noise smoke test: WHITE/PINK/BROWNISH/
// BLUEISH all produce non-silent finite output, and the fixed 0xfade seed
// makes instances bit-reproducible.
func TestNoiseSmoke(t *testing.T) {
	soloud := newNullDriverSoloud(t)
	defer soloud.Deinit()

	scratch := make([]float32, 2048)
	for _, typ := range []int{WHITE, PINK, BROWNISH, BLUEISH} {
		noise := NewNoise()
		noise.SetType(typ)
		soloud.StopAll()
		soloud.Play(&noise.AudioSource, -1, 0, false, 0)
		soloud.Mix(scratch, 1000)
		if !bufNonZero(scratch, 2000) {
			t.Errorf("noise type %d: silent output", typ)
		}
		if !bufFinite(scratch, 2000) {
			t.Errorf("noise type %d: non-finite output", typ)
		}
	}

	// Determinism: two instances of the same source produce identical
	// buffers (the instance PRNG is seeded 0xfade in the ctor).
	n := NewNoise()
	i1 := n.createInstance()
	i1.Init(&n.AudioSource, 0)
	i2 := n.createInstance()
	i2.Init(&n.AudioSource, 0)
	a := make([]float32, 512)
	b := make([]float32, 512)
	i1.GetAudio(a, 512, 512)
	i2.GetAudio(b, 512, 512)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("noise instance mismatch at %d: %v vs %v", i, a[i], b[i])
		}
	}
	// Noise loops forever: hasEnded is always false.
	if i1.HasEnded() {
		t.Errorf("noise instance reports ended")
	}
}

// TestSfxrSmoke ports the plan's sfxr smoke test: every preset generates
// non-silent finite output, ends on the NULLDRIVER, and is reproducible
// from the same preset+seed.
func TestSfxrSmoke(t *testing.T) {
	soloud := newNullDriverSoloud(t)
	defer soloud.Deinit()

	scratch := make([]float32, 2048)
	for preset := SFXR_COIN; preset <= SFXR_BLIP; preset++ {
		sfxr := NewSfxr()
		if res := sfxr.LoadPreset(preset, 42); res != SO_NO_ERROR {
			t.Fatalf("preset %d: %s", preset, GetErrorString(res))
		}
		soloud.StopAll()
		soloud.Play(&sfxr.AudioSource, -1, 0, false, 0)
		soloud.Mix(scratch, 1000)
		if !bufNonZero(scratch, 2000) {
			t.Errorf("preset %d: silent output", preset)
		}
		if !bufFinite(scratch, 2000) {
			t.Errorf("preset %d: non-finite output", preset)
		}
	}

	// Determinism: same preset + seed ⇒ identical samples.
	s1 := NewSfxr()
	s1.LoadPreset(SFXR_LASER, 1234)
	s2 := NewSfxr()
	s2.LoadPreset(SFXR_LASER, 1234)
	i1 := s1.createInstance()
	i1.Init(&s1.AudioSource, 0)
	i2 := s2.createInstance()
	i2.Init(&s2.AudioSource, 0)
	a := make([]float32, 512)
	b := make([]float32, 512)
	n1 := i1.GetAudio(a, 512, 512)
	n2 := i2.GetAudio(b, 512, 512)
	if n1 != n2 {
		t.Fatalf("sfxr instance sample counts differ: %d vs %d", n1, n2)
	}
	for i := uint(0); i < n1; i++ {
		if a[i] != b[i] {
			t.Fatalf("sfxr instance mismatch at %d: %v vs %v", i, a[i], b[i])
		}
	}

	// Invalid preset.
	if res := (NewSfxr()).LoadPreset(-1, 0); res != INVALID_PARAMETER {
		t.Errorf("LoadPreset(-1) = %s, want INVALID_PARAMETER", GetErrorString(res))
	}
	if res := (NewSfxr()).LoadPreset(7, 0); res != INVALID_PARAMETER {
		t.Errorf("LoadPreset(7) = %s, want INVALID_PARAMETER", GetErrorString(res))
	}
}

// TestSfxrLoadParamsFile replays a version-102 parameter blob through
// loadParamsFile (the sfxr .sfx file format), covering every read branch
// including the version-101+ fields.
func TestSfxrLoadParamsFile(t *testing.T) {
	blob := make([]byte, 0, 4+4*25+1)
	appendI32 := func(v int32) {
		blob = append(blob, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	}
	appendF32 := func(v float32) {
		bits := math.Float32bits(v)
		blob = append(blob, byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24))
	}
	appendI32(102)         // version
	appendI32(1)           // wave_type: sawtooth
	appendF32(0.5)         // sound_vol
	appendF32(0.4)         // p_base_freq
	appendF32(0.1)         // p_freq_limit
	appendF32(-0.2)        // p_freq_ramp
	appendF32(0.1)         // p_freq_dramp (version >= 101)
	appendF32(0.3)         // p_duty
	appendF32(0.0)         // p_duty_ramp
	appendF32(0.0)         // p_vib_strength
	appendF32(0.0)         // p_vib_speed
	appendF32(0.0)         // p_vib_delay
	appendF32(0.0)         // p_env_attack
	appendF32(0.2)         // p_env_sustain
	appendF32(0.3)         // p_env_decay
	appendF32(0.1)         // p_env_punch
	blob = append(blob, 0) // filter_on (bool)
	appendF32(0.0)         // p_lpf_resonance
	appendF32(1.0)         // p_lpf_freq
	appendF32(0.0)         // p_lpf_ramp
	appendF32(0.05)        // p_hpf_freq
	appendF32(0.0)         // p_hpf_ramp
	appendF32(0.0)         // p_pha_offset
	appendF32(0.0)         // p_pha_ramp
	appendF32(0.0)         // p_repeat_speed
	appendF32(0.2)         // p_arp_speed (version >= 101)
	appendF32(0.3)         // p_arp_mod (version >= 101)

	s := NewSfxr()
	if res := s.LoadParamsMem(blob, uint32(len(blob)), false, false); res != SO_NO_ERROR {
		t.Fatalf("LoadParamsMem: %s", GetErrorString(res))
	}
	if s.mParams.wave_type != 1 {
		t.Errorf("wave_type = %d, want 1", s.mParams.wave_type)
	}
	if s.mParams.p_base_freq != 0.4 {
		t.Errorf("p_base_freq = %v, want 0.4", s.mParams.p_base_freq)
	}
	if s.mParams.p_freq_dramp != 0.1 {
		t.Errorf("p_freq_dramp = %v, want 0.1", s.mParams.p_freq_dramp)
	}
	if s.mParams.p_arp_mod != 0.3 {
		t.Errorf("p_arp_mod = %v, want 0.3", s.mParams.p_arp_mod)
	}
	if s.mParams.filter_on {
		t.Errorf("filter_on = true, want false")
	}

	// A bad version must fail with FILE_LOAD_FAILED.
	bad := make([]byte, 4)
	bad[0] = 99
	if res := (NewSfxr()).LoadParamsMem(bad, uint32(len(bad)), false, false); res != FILE_LOAD_FAILED {
		t.Errorf("bad version = %s, want FILE_LOAD_FAILED", GetErrorString(res))
	}
}

// monotoneFixturePath / tedSidFixturePath point at the shipped snapshot
// fixtures (skipped like the Phase 6/7 fixtures when absent).
const (
	monotoneFixturePath = "testdata/note.mon"
	tedSidFixturePath   = "testdata/tone.dump"
)

// TestMonotoneSmoke loads the shipped .mon song through the NULLDRIVER and
// asserts non-silent, finite output plus the loader's validation paths.
func TestMonotoneSmoke(t *testing.T) {
	data, err := os.ReadFile(monotoneFixturePath)
	if err != nil {
		t.Skipf("missing monotone fixture: %v", err)
	}

	soloud := newNullDriverSoloud(t)
	defer soloud.Deinit()

	m := NewMonotone()
	if res := m.LoadMem(data, uint32(len(data)), false, false); res != SO_NO_ERROR {
		t.Fatalf("LoadMem: %s", GetErrorString(res))
	}
	if m.mSong.mVersion != 1 || m.mSong.mCellSize != 2 {
		t.Fatalf("bad song header: version %d cellsize %d", m.mSong.mVersion, m.mSong.mCellSize)
	}
	if m.mSong.mTotalTracks == 0 || len(m.mSong.mPatternData) == 0 {
		t.Fatal("song has no tracks/pattern data")
	}

	scratch := make([]float32, 2048)
	soloud.Play(&m.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch, 1000)
	if !bufNonZero(scratch, 2000) {
		t.Error("monotone: silent output")
	}
	if !bufFinite(scratch, 2000) {
		t.Error("monotone: non-finite output")
	}

	// A non-monotone file must fail with FILE_LOAD_FAILED.
	if res := (NewMonotone()).LoadMem([]byte("not a song at all........"), 24, false, false); res != FILE_LOAD_FAILED {
		t.Errorf("garbage load = %s, want FILE_LOAD_FAILED", GetErrorString(res))
	}
}

// TestVicSmoke sets all four oscillators and asserts non-silent finite
// output for both models, plus the register round-trip.
func TestVicSmoke(t *testing.T) {
	soloud := newNullDriverSoloud(t)
	defer soloud.Deinit()

	scratch := make([]float32, 2048)
	for _, model := range []int{VIC_PAL, VIC_NTSC} {
		vic := NewVic()
		vic.SetModel(model)
		if vic.GetModel() != model {
			t.Fatalf("model round trip failed")
		}
		// Highest bit switches an oscillator on; exercise all four.
		vic.SetRegister(VIC_BASS, 128|100)
		vic.SetRegister(VIC_ALTO, 128|120)
		vic.SetRegister(VIC_SOPRANO, 128|200)
		vic.SetRegister(VIC_NOISE, 128|1)
		if vic.GetRegister(VIC_BASS) != 128|100 {
			t.Fatal("register round trip failed")
		}
		soloud.StopAll()
		soloud.Play(&vic.AudioSource, -1, 0, false, 0)
		soloud.Mix(scratch, 1000)
		if !bufNonZero(scratch, 2000) {
			t.Errorf("vic model %d: silent output", model)
		}
		if !bufFinite(scratch, 2000) {
			t.Errorf("vic model %d: non-finite output", model)
		}
	}
}

// TestVizsnSmoke synthesizes a short Finnish word and asserts non-silent,
// finite output and the ended transition.
func TestVizsnSmoke(t *testing.T) {
	soloud := newNullDriverSoloud(t)
	defer soloud.Deinit()

	v := NewVizsn()
	v.SetText("hei")
	soloud.Play(&v.AudioSource, -1, 0, false, 0)
	scratch := make([]float32, 2048)
	nonzero := false
	for i := 0; i < 100; i++ {
		soloud.Mix(scratch, 1000)
		if !bufFinite(scratch, 2048) {
			t.Fatal("vizsn: non-finite output")
		}
		if bufNonZero(scratch, 2048) {
			nonzero = true
		}
		if i < 5 && soloud.GetActiveVoiceCount() == 0 {
			t.Fatalf("vizsn ended too early (iteration %d)", i)
		}
	}
	if !nonzero {
		t.Error("vizsn: silent output")
	}
}

// TestTedSidSmoke replays the shipped TED dump through the NULLDRIVER and
// asserts non-silent, finite output plus the header validation path.
func TestTedSidSmoke(t *testing.T) {
	data, err := os.ReadFile(tedSidFixturePath)
	if err != nil {
		t.Skipf("missing tedsid fixture: %v", err)
	}

	soloud := newNullDriverSoloud(t)
	defer soloud.Deinit()

	ts := NewTedSid()
	if res := ts.LoadMem(data, uint32(len(data)), false, false); res != SO_NO_ERROR {
		t.Fatalf("LoadMem: %s", GetErrorString(res))
	}

	scratch := make([]float32, 2048)
	soloud.Play(&ts.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch, 1000)
	if !bufNonZero(scratch, 2000) {
		t.Error("tedsid: silent output")
	}
	if !bufFinite(scratch, 2000) {
		t.Error("tedsid: non-finite output")
	}

	// getInfo mirrors the register readback.
	inst := ts.createInstance()
	inst.Init(&ts.AudioSource, 0)
	if v := inst.GetInfo(0); v != 0 {
		t.Errorf("getInfo(0) = %v, want 0 (fresh instance)", v)
	}

	// A file with a bad magic must fail with FILE_LOAD_FAILED.
	if res := (NewTedSid()).LoadMem([]byte("XXXX\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"), 16, false, false); res != FILE_LOAD_FAILED {
		t.Errorf("bad magic = %s, want FILE_LOAD_FAILED", GetErrorString(res))
	}
	// A too-short file must fail as well.
	if res := (NewTedSid()).LoadMem([]byte("Dump"), 4, false, false); res != FILE_LOAD_FAILED {
		t.Errorf("short file = %s, want FILE_LOAD_FAILED", GetErrorString(res))
	}
}
