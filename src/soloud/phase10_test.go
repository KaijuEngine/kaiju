package soloud

// Phase 10 tests: test-suite completion.
//
//   - TestMixer is the port of sanity.cpp's testMixer(), which the C++
//     main() leaves commented out; the plan (§4.2) has the Go suite enable
//     it. It mixes a loud ±0.8 two-sample loop ten times into 100-sample
//     slices and prints the zero-ranges of the result. The C++ has no
//     CHECK macros — it is a diagnostic — so the port keeps the print 1:1
//     (via printinfo) and adds a non-silence assertion WITHOUT touching
//     the shared tests/errorcount counters: the suite summary must stay
//     identical to the bin/sanity_x86.exe oracle ("271 tests, 0 error(s)"
//     in compare mode, since CHECKLASTKNOWN only counts there).
//   - TestSpeedThings is the port of testSpeedThings(), likewise commented
//     out of the C++ main(). It is the timing harness behind the C++
//     file's "4.8 base / 5.1 disable_simd / 4.6 with DAZ/FTZ" notes; the
//     Go port keeps the 10×500×(10 plays + 20 mixes of 1000) structure and
//     getmsec() timing 1:1. -short runs a single outer loop.
//   - TestSmokeNull ports demos/null/main.cpp: Speech "Hello!" on the
//     NULLDRIVER at global volume 10, mixing 256-frame buffers until the
//     voice count drops to zero while rendering the ASCII oscilloscope
//     lines. The log-assertion form checks the lifecycle (voice count
//     reaches 0), non-silent finite output, and that the oscilloscope
//     actually drew markers.

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// TestMixer ports sanity.cpp testMixer() 1:1 (Wav.loadRawWave of a 2-sample
// 441 Hz loop, setLooping, play, 10× mix into 200-float strides, then the
// zero-range scan). The init result is ignored exactly like the C++.
func TestMixer(t *testing.T) {
	soloud := NewSoloud()
	wav := NewWav()
	soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2) // result ignored, like the C++

	val := []float32{0.8, -0.8, 0.8, -0.8, 0.8, -0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8}
	wav.LoadRawWave(val, 2, 441, 1, true, true)
	var scratch [2048]float32
	wav.SetLooping(true)
	soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	for i := 0; i < 10; i++ {
		soloud.Mix(scratch[200*i:], 100)
	}

	// The zero-range scan, printing "Zero at index N - M" ranges exactly
	// like the C++ printf sequence.
	var out bytes.Buffer
	waszero := false
	for i := 0; i < 2000; i++ {
		if float64(scratch[i]) < 0.00001 {
			if !waszero {
				fmt.Fprintf(&out, "Zero at index %d", i)
			}
			waszero = true
		} else {
			if waszero {
				fmt.Fprintf(&out, " - %d\n", i-1)
			}
			waszero = false
		}
	}
	if waszero {
		fmt.Fprintf(&out, " - %d\n", 1999) // C++ prints i-1 with i == 2000
	}
	if out.Len() > 0 {
		printinfo("%s", out.String())
		t.Logf("testMixer zero-ranges: %s", out.String())
	}

	// The C++ test asserts nothing, but a silent mix would be a port bug:
	// the source is a loud ±0.8 loop. Kept out of the shared counters.
	if !bufNonZero(scratch[:], 2000) {
		t.Error("testMixer: silent mix of a ±0.8 looped wave")
	}

	soloud.StopAll()
	soloud.Deinit()
}

// TestSpeedThings ports sanity.cpp testSpeedThings() 1:1: generateTestWave,
// then 10 outer loops of 500 iterations, each playing the wave 10 times and
// mixing 20×1000 samples, timed with getmsec(). The C++ CHECK_RES is kept
// out of the shared counters (the test is not part of the C++ main() run).
func TestSpeedThings(t *testing.T) {
	var scratch [2048]float32
	soloud := NewSoloud()
	wav := NewWav()
	res := soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2)
	if res != SO_NO_ERROR {
		t.Fatalf("init: %s", GetErrorString(res))
	}
	generateTestWave(wav)

	loops := 10
	if testing.Short() {
		loops = 1 // -short: one outer loop still exercises the full path
	}
	fst := getmsec()
	for k := 0; k < loops; k++ {
		st := getmsec()
		for j := 0; j < 500; j++ {
			for i := 0; i < 10; i++ {
				soloud.Play(&wav.AudioSource, -1, 0, false, 0)
			}
			for i := 0; i < 20; i++ {
				soloud.Mix(scratch[:], 1000)
			}
		}
		et := getmsec()
		printinfo("Mix loop took %3.3f sec\n", float64(et-st)/1000.0)
	}
	fet := getmsec()
	printinfo("Total %3.3f sec\n", float64(fet-fst)/1000.0)
	t.Logf("testSpeedThings: %d outer loop(s) in %d msec", loops, fet-fst)
	soloud.Deinit()
}

// TestSmokeNull ports demos/null/main.cpp: the ASCII oscilloscope of Speech
// "Hello!" on the NULLDRIVER, as a log-assertion test.
func TestSmokeNull(t *testing.T) {
	speech := NewSpeech()
	speech.SetText("Hello!")

	soloud := NewSoloud()
	if res := soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2); res != SO_NO_ERROR {
		t.Fatalf("init: %s", GetErrorString(res))
	}

	soloud.SetGlobalVolume(10)
	soloud.Play(&speech.AudioSource, -1, 0, false, 0)

	var lines []string
	sawMarker := false
	sawSound := false
	mixes := 0
	for soloud.GetActiveVoiceCount() > 0 {
		var buf [256 * 2]float32
		soloud.Mix(buf[:], 256)
		mixes++
		if !bufFinite(buf[:], len(buf)) {
			t.Fatal("smoke null: non-finite output")
		}
		if bufNonZero(buf[:], len(buf)) {
			sawSound = true
		}
		for i := 0; i < 256; i++ {
			d := int(buf[i*2+0]*30 + 30) // C++ int truncation
			line := "|"
			for j := 0; j < 60; j++ {
				if j == d {
					line += "o"
				} else if (d < 30 && j < 30 && j > d) || (d >= 30 && j >= 30 && j < d) {
					line += "-"
				} else {
					line += " "
				}
			}
			line += "|"
			if bytes.ContainsRune([]byte(line), 'o') {
				sawMarker = true
			}
			lines = append(lines, line)
		}
		if mixes > 10000 {
			t.Fatal("smoke null: speech never ended (voice count stuck > 0)")
		}
	}

	if mixes == 0 {
		t.Fatal("smoke null: no buffers mixed (voice never became active)")
	}
	if !sawSound {
		t.Error("smoke null: every mixed buffer was silent")
	}
	if !sawMarker {
		t.Error("smoke null: oscilloscope never drew a marker")
	}
	// The lifecycle assertion: the loop above exits only when the voice
	// count reached 0; re-check it explicitly.
	if soloud.GetActiveVoiceCount() != 0 {
		t.Error("smoke null: active voice count did not reach 0")
	}
	t.Logf("smoke null: %d buffers (256 frames each), %d oscilloscope lines", mixes, len(lines))
	// A taste of the ASCII scope, like the demo's stdout.
	for i := 0; i < len(lines) && i < 3; i++ {
		t.Logf("%s", lines[i])
	}

	soloud.Deinit()
}

// sfxrTestParamsBlob builds a minimal version-102 Sfxr parameter blob with
// the same layout TestSfxrLoadParamsFile (phase8_test.go) exercises:
// wave_type 1 (sawtooth), p_base_freq 0.4, p_freq_dramp 0.1, p_arp_mod 0.3,
// filter off.
func sfxrTestParamsBlob() []byte {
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
	return blob
}

// TestFileLoaderVariants closes the API-coverage gaps TestAPICoverage
// reported: the File-based loader variants (Wav.loadFile, WavStream.loadFile/
// loadToMem/loadFileToMem, Monotone.loadFile, TedSid.loadFile/loadToMem/
// loadFileToMem), Sfxr.loadParams/loadParamsFile/resetParams, and
// Noise.setOctaveScale. Like the rest of Phase 10, assertions stay out of
// the shared sanity counters (the C++ oracle's 271-test summary must not
// move).
func TestFileLoaderVariants(t *testing.T) {
	const wsPath = "testdata/drwav/pcm_u8_1ch.wav"

	// --- Wav.loadFile: the File* variant loads the same PCM as loadMem.
	wavBytes := mustReadFixture(t, wsPath)
	wm := NewWav()
	if res := wm.LoadMem(wavBytes, uint32(len(wavBytes)), false, false); res != SO_NO_ERROR {
		t.Fatalf("Wav.LoadMem: %s", GetErrorString(res))
	}
	wf := NewWav()
	df := NewDiskFile()
	if res := df.Open(wsPath); res != SO_NO_ERROR {
		t.Fatalf("DiskFile.Open: %s", GetErrorString(res))
	}
	if res := wf.LoadFile(df); res != SO_NO_ERROR {
		t.Fatalf("Wav.LoadFile: %s", GetErrorString(res))
	}
	df.Close()
	if wf.GetLength() != wm.GetLength() {
		t.Fatalf("Wav.LoadFile length %v != LoadMem length %v", wf.GetLength(), wm.GetLength())
	}
	instM := wm.createInstance()
	instM.Init(&wm.AudioSource, 0)
	instF := wf.createInstance()
	instF.Init(&wf.AudioSource, 0)
	am := make([]float32, 512)
	af := make([]float32, 512)
	n1 := instM.GetAudio(am, 512, 512)
	n2 := instF.GetAudio(af, 512, 512)
	if n1 != n2 {
		t.Fatalf("Wav LoadFile/LoadMem instance sample counts differ: %d vs %d", n1, n2)
	}
	for i := uint(0); i < n1; i++ {
		if am[i] != af[i] {
			t.Fatalf("Wav LoadFile/LoadMem sample %d differs: %v vs %v", i, am[i], af[i])
		}
	}

	// --- WavStream.loadFile: stream straight from the File.
	wsF := NewWavStream()
	dfWs := NewDiskFile()
	if res := dfWs.Open(wsPath); res != SO_NO_ERROR {
		t.Fatalf("DiskFile.Open: %s", GetErrorString(res))
	}
	defer dfWs.Close()
	if res := wsF.LoadFile(dfWs); res != SO_NO_ERROR {
		t.Fatalf("WavStream.LoadFile: %s", GetErrorString(res))
	}
	if wsF.mFiletype != WAVSTREAM_WAV || wsF.mSampleCount != 997 || wsF.mChannels != 1 {
		t.Fatalf("WavStream.LoadFile metadata: type=%d count=%d ch=%d", wsF.mFiletype, wsF.mSampleCount, wsF.mChannels)
	}
	soloud := newNullDriverSoloud(t)
	defer soloud.Deinit()
	soloud.Play(&wsF.AudioSource, -1, 0, false, 0)
	var scratch [2048]float32
	soloud.Mix(scratch[:], 1000)
	if !bufNonZero(scratch[:], 2000) {
		t.Error("WavStream.LoadFile: silent mix")
	}

	// --- WavStream.loadToMem / loadFileToMem: same stream, fully in memory.
	wsTM := NewWavStream()
	if res := wsTM.LoadToMem(wsPath); res != SO_NO_ERROR {
		t.Fatalf("WavStream.LoadToMem: %s", GetErrorString(res))
	}
	if wsTM.mSampleCount != 997 || wsTM.mChannels != 1 {
		t.Fatalf("WavStream.LoadToMem metadata: count=%d ch=%d", wsTM.mSampleCount, wsTM.mChannels)
	}
	wsFTM := NewWavStream()
	mfWs := NewMemoryFile()
	if res := mfWs.OpenToMem(wsPath); res != SO_NO_ERROR {
		t.Fatalf("MemoryFile.OpenToMem: %s", GetErrorString(res))
	}
	if res := wsFTM.LoadFileToMem(mfWs); res != SO_NO_ERROR {
		t.Fatalf("WavStream.LoadFileToMem: %s", GetErrorString(res))
	}
	if wsFTM.mSampleCount != 997 || wsFTM.mChannels != 1 {
		t.Fatalf("WavStream.LoadFileToMem metadata: count=%d ch=%d", wsFTM.mSampleCount, wsFTM.mChannels)
	}

	// --- Monotone.loadFile (skipped like the other snapshot fixtures).
	if _, err := os.Stat(monotoneFixturePath); err == nil {
		m := NewMonotone()
		dfM := NewDiskFile()
		if res := dfM.Open(monotoneFixturePath); res != SO_NO_ERROR {
			t.Fatalf("DiskFile.Open(monotone): %s", GetErrorString(res))
		}
		if res := m.LoadFile(dfM); res != SO_NO_ERROR {
			t.Errorf("Monotone.LoadFile: %s", GetErrorString(res))
		}
		dfM.Close()
		if m.mSong.mVersion != 1 {
			t.Errorf("Monotone.LoadFile: song version %d, want 1", m.mSong.mVersion)
		}
	} else {
		t.Logf("monotone fixture missing, LoadFile uncovered: %v", err)
	}

	// --- TedSid.loadToMem / loadFileToMem / loadFile.
	if _, err := os.Stat(tedSidFixturePath); err == nil {
		tsTM := NewTedSid()
		if res := tsTM.LoadToMem(tedSidFixturePath); res != SO_NO_ERROR {
			t.Errorf("TedSid.LoadToMem: %s", GetErrorString(res))
		}
		tsFTM := NewTedSid()
		mfTS := NewMemoryFile()
		if res := mfTS.OpenToMem(tedSidFixturePath); res != SO_NO_ERROR {
			t.Fatalf("MemoryFile.OpenToMem(tedsid): %s", GetErrorString(res))
		}
		if res := tsFTM.LoadFileToMem(mfTS); res != SO_NO_ERROR {
			t.Errorf("TedSid.LoadFileToMem: %s", GetErrorString(res))
		}
		tsF := NewTedSid()
		dfTS := NewDiskFile()
		if res := dfTS.Open(tedSidFixturePath); res != SO_NO_ERROR {
			t.Fatalf("DiskFile.Open(tedsid): %s", GetErrorString(res))
		}
		if res := tsF.LoadFile(dfTS); res != SO_NO_ERROR {
			t.Errorf("TedSid.LoadFile: %s", GetErrorString(res))
		}
		dfTS.Close()
	} else {
		t.Logf("tedsid fixture missing, LoadFile/LoadToMem/LoadFileToMem uncovered: %v", err)
	}

	// --- Sfxr.loadParams (filename) and loadParamsFile (File*).
	blob := sfxrTestParamsBlob()
	paramsPath := filepath.Join(t.TempDir(), "params.sfx")
	if err := os.WriteFile(paramsPath, blob, 0o644); err != nil {
		t.Fatal(err)
	}
	sParams := NewSfxr()
	if res := sParams.LoadParams(paramsPath); res != SO_NO_ERROR {
		t.Errorf("Sfxr.LoadParams: %s", GetErrorString(res))
	} else if sParams.mParams.wave_type != 1 || sParams.mParams.p_base_freq != 0.4 {
		t.Errorf("Sfxr.LoadParams: wave_type %d base_freq %v", sParams.mParams.wave_type, sParams.mParams.p_base_freq)
	}
	sFile := NewSfxr()
	mfS := NewMemoryFile()
	if res := mfS.OpenMem(blob, uint32(len(blob)), false, false); res != SO_NO_ERROR {
		t.Fatalf("MemoryFile.OpenMem: %s", GetErrorString(res))
	}
	if res := sFile.LoadParamsFile(mfS); res != SO_NO_ERROR {
		t.Errorf("Sfxr.LoadParamsFile: %s", GetErrorString(res))
	} else if sFile.mParams.wave_type != 1 {
		t.Errorf("Sfxr.LoadParamsFile: wave_type %d, want 1", sFile.mParams.wave_type)
	}

	// --- Sfxr.resetParams: restores the ctor defaults after a preset.
	sReset := NewSfxr()
	if res := sReset.LoadPreset(SFXR_LASER, 1); res != SO_NO_ERROR {
		t.Fatalf("LoadPreset: %s", GetErrorString(res))
	}
	sReset.resetParams()
	if sReset.mParams.wave_type != 0 {
		t.Errorf("resetParams: wave_type %d, want 0", sReset.mParams.wave_type)
	}
	if sReset.mParams.p_base_freq != 0.3 {
		t.Errorf("resetParams: p_base_freq %v, want 0.3", sReset.mParams.p_base_freq)
	}

	// --- Noise.setOctaveScale: accepted and still produces finite output.
	n := NewNoise()
	n.SetOctaveScale(1.1, 0.9, 1.2, 0.8, 1.0, 1.0, 1.0, 1.0, 1.0, 1.0)
	soloud.StopAll()
	soloud.Play(&n.AudioSource, -1, 0, false, 0)
	soloud.Mix(scratch[:], 1000)
	if !bufNonZero(scratch[:], 2000) {
		t.Error("noise with octave scale: silent output")
	}
	if !bufFinite(scratch[:], 2000) {
		t.Error("noise with octave scale: non-finite output")
	}
}
