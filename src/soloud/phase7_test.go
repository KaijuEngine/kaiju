package soloud

// Phase 7 tests: Wav & WavStream.
//
//   - TestWavFixtureGolden / TestWavStreamFixtureGolden replay the committed
//     Phase 6 decoder fixtures through the full Wav/WavStream pipeline and
//     compare against the C-header reference dumps (the plan's "wav/wavstream
//     playback golden buffers": the references are the C decoders' output, so
//     this is a C++-derived golden, not a Go-internal one).
//   - TestWavRawLoaders, TestWavInstanceLifecycle, TestWavStreamHasEndedQuirk
//     and TestWavLoadValidation cover the rest of soloud_wav.cpp /
//     soloud_wavstream.cpp 1:1.
//   - TestGenerateSampleSmoke ports the generate_sample part of
//     demos/c_test (the Queue rotation half lands with Phase 9).
//
// The CHECKLASTKNOWN comparisons for the sanity suite live in the phase3/4/5
// test files (enabled with the real Wav in Phase 7); this file adds the
// Wav/WavStream-specific coverage sanity.cpp defers to its TODO list
// (Wav.load/loadMem/loadFile/loadRawWave*, WavStream.*).

import (
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"testing"

	"kaijuengine.com/soloud/decoders"
)

// mustReadFixture reads a testdata file, skipping the test if the Phase 6
// fixtures are not present.
func mustReadFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("missing fixture %s (run the testdata generators): %v", path, err)
	}
	return data
}

// deinterleave converts an interleaved f32 reference (frames × channels) to
// the Wav's channel-major layout.
func deinterleave(t *testing.T, ref []byte, frames, channels int) []float32 {
	t.Helper()
	if len(ref) != frames*channels*4 {
		t.Fatalf("reference size %d, want %d", len(ref), frames*channels*4)
	}
	out := make([]float32, frames*channels)
	for i := 0; i < frames; i++ {
		for c := 0; c < channels; c++ {
			out[c*frames+i] = math.Float32frombits(binary.LittleEndian.Uint32(ref[(i*channels+c)*4:]))
		}
	}
	return out
}

// wavFixture describes one decoder fixture replayed through Wav/WavStream.
type wavFixture struct {
	path     string // fixture file under testdata/
	refPath  string // interleaved f32 reference
	channels int
	frames   int
	// refHeader is the byte size of the reference's frame-count header
	// (0 for the raw drwav dumps, 8 for the u64-prefixed dr_mp3/dr_flac
	// dumps).
	refHeader  int
	sampleRate uint32
}

// drmp3ActiveRef maps a dr_mp3 reference base to the ACTIVE configuration's
// dump (the SIMD paths round differently from the scalar ones; each is
// pinned bit-exactly by its own Phase 6 test).
func drmp3ActiveRef(base string) string {
	if decoders.Drmp3UsesSIMD() {
		return base[:len(base)-len(".f32ref")] + ".f32simdref"
	}
	return base
}

// oggFixture is replayed separately: its reference is chunked
// (u32 frameCount; per frame u32 n + n*channels plane floats).
const oggFixturePath = "testdata/stbvorbis/ogg_mono_22050.ogg"

func TestWavFixtureGolden(t *testing.T) {
	fixtures := []wavFixture{
		{path: "testdata/drwav/pcm_u8_1ch.wav", refPath: "testdata/drwav/pcm_u8_1ch.wav.f32ref",
			channels: 1, frames: 997, refHeader: 0, sampleRate: 22050},
		{path: "testdata/drwav/pcm_s16_2ch.wav", refPath: "testdata/drwav/pcm_s16_2ch.wav.f32ref",
			channels: 2, frames: 997, refHeader: 0, sampleRate: 44100},
		{path: "testdata/drmp3/cbr_44100_mono_64.mp3", refPath: drmp3ActiveRef("testdata/drmp3/cbr_44100_mono_64.mp3.f32ref"),
			channels: 1, refHeader: 8, sampleRate: 44100},
		{path: "testdata/drflac/real_s16_mono.flac", refPath: "testdata/drflac/real_s16_mono.f32ref",
			channels: 1, refHeader: 8, sampleRate: 48000},
		{path: "testdata/drflac/real_s16_noise_stereo.flac", refPath: "testdata/drflac/real_s16_noise_stereo.f32ref",
			channels: 2, refHeader: 8, sampleRate: 48000},
	}

	for _, fx := range fixtures {
		fx := fx
		t.Run(fx.path, func(t *testing.T) {
			data := mustReadFixture(t, fx.path)
			ref := mustReadFixture(t, fx.refPath)

			wav := NewWav()
			if res := wav.LoadMem(data, uint32(len(data)), false, false); res != SO_NO_ERROR {
				t.Fatalf("LoadMem: %s", GetErrorString(res))
			}

			frames := fx.frames
			if frames == 0 {
				// dr_mp3/dr_flac references carry the frame count in
				// their header; the Wav must agree with it.
				if fx.refHeader != 8 {
					t.Fatalf("internal test error: frames unknown")
				}
				frames = (len(ref) - fx.refHeader) / 4 / fx.channels
			}
			if wav.mSampleCount != uint(frames) {
				t.Errorf("mSampleCount = %d, want %d", wav.mSampleCount, frames)
			}
			if wav.mChannels != uint(fx.channels) {
				t.Errorf("mChannels = %d, want %d", wav.mChannels, fx.channels)
			}
			if wav.mBaseSamplerate != float32(fx.sampleRate) {
				t.Errorf("mBaseSamplerate = %v, want %v", wav.mBaseSamplerate, fx.sampleRate)
			}
			if wav.GetLength() != float64(frames)/float64(fx.sampleRate) {
				t.Errorf("getLength() = %v", wav.GetLength())
			}

			// Full instance read must reproduce the C decoder's
			// interleaved output, re-ordered to the Wav's channel-major
			// layout, bit-exact.
			want := deinterleave(t, ref[fx.refHeader:], frames, fx.channels)
			inst := wav.createInstance()
			inst.Init(&wav.AudioSource, 0)
			got := make([]float32, frames*fx.channels)
			if n := inst.GetAudio(got, uint(frames), uint(frames)); n != uint(frames) {
				t.Fatalf("getAudio returned %d, want %d", n, frames)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("sample %d = %v, want %v (bit-exact golden mismatch)", i, got[i], want[i])
				}
			}

			// hasEnded after the full read; rewind + re-read replays.
			if !inst.HasEnded() {
				t.Fatal("instance has not ended after the full read")
			}
			if res := inst.Rewind(); res != SO_NO_ERROR {
				t.Fatalf("rewind: %s", GetErrorString(res))
			}
			got2 := make([]float32, frames*fx.channels)
			if n := inst.GetAudio(got2, uint(frames), uint(frames)); n != uint(frames) {
				t.Fatalf("replay getAudio returned %d, want %d", n, frames)
			}
			for i := range want {
				if got2[i] != want[i] {
					t.Fatalf("replay sample %d differs", i)
				}
			}
		})
	}
}

// TestWavLoadOggGolden replays the ogg fixture: the reference is the chunked
// get_frame_float dump (u32 frameCount; per frame u32 n + n*channels plane
// floats), which loadogg concatenates into the channel-major mData.
func TestWavLoadOggGolden(t *testing.T) {
	data := mustReadFixture(t, oggFixturePath)
	ref := mustReadFixture(t, "testdata/stbvorbis/ogg_mono_22050.f32ref")

	wav := NewWav()
	if res := wav.LoadMem(data, uint32(len(data)), false, false); res != SO_NO_ERROR {
		t.Fatalf("LoadMem: %s", GetErrorString(res))
	}

	// Parse the chunked reference (stbvorbis_test.go's parseF32Chunks
	// shape): u32 frameCount, frameCount u32 chunk lengths, then the
	// per-frame channel-major plane data.
	if len(ref) < 4 {
		t.Fatal("short ogg reference")
	}
	frameCount := binary.LittleEndian.Uint32(ref)
	pos := 4
	lens := make([]uint32, frameCount)
	for i := uint32(0); i < frameCount; i++ {
		lens[i] = binary.LittleEndian.Uint32(ref[pos:])
		pos += 4
	}
	total := 0
	for _, n := range lens {
		total += int(n)
	}
	planes := make([]float32, total) // mono: one plane per frame, concatenated
	for i := 0; i < total; i++ {
		planes[i] = math.Float32frombits(binary.LittleEndian.Uint32(ref[pos:]))
		pos += 4
	}

	if wav.mSampleCount != uint(total) {
		t.Fatalf("mSampleCount = %d, want %d", wav.mSampleCount, total)
	}
	if wav.mChannels != 1 || wav.mBaseSamplerate != 22050 {
		t.Fatalf("config ch=%d rate=%v", wav.mChannels, wav.mBaseSamplerate)
	}

	inst := wav.createInstance()
	inst.Init(&wav.AudioSource, 0)
	got := make([]float32, total)
	if n := inst.GetAudio(got, uint(total), uint(total)); n != uint(total) {
		t.Fatalf("getAudio returned %d, want %d", n, total)
	}
	for i := range planes {
		if got[i] != planes[i] {
			t.Fatalf("sample %d = %v, want %v", i, got[i], planes[i])
		}
	}
}

// TestWavStreamFixtureGolden streams the same fixtures through
// WavStreamInstance in 512-frame chunks and compares against the references;
// then rewinds and replays.
func TestWavStreamFixtureGolden(t *testing.T) {
	fixtures := []wavFixture{
		{path: "testdata/drwav/pcm_s16_2ch.wav", refPath: "testdata/drwav/pcm_s16_2ch.wav.f32ref",
			channels: 2, frames: 997, refHeader: 0, sampleRate: 44100},
		{path: "testdata/drmp3/cbr_44100_mono_64.mp3", refPath: drmp3ActiveRef("testdata/drmp3/cbr_44100_mono_64.mp3.f32ref"),
			channels: 1, refHeader: 8, sampleRate: 44100},
		{path: "testdata/drflac/real_s16_noise_stereo.flac", refPath: "testdata/drflac/real_s16_noise_stereo.f32ref",
			channels: 2, refHeader: 8, sampleRate: 48000},
	}

	const chunk = 512
	for _, fx := range fixtures {
		fx := fx
		t.Run(fx.path, func(t *testing.T) {
			data := mustReadFixture(t, fx.path)
			ref := mustReadFixture(t, fx.refPath)

			ws := NewWavStream()
			if res := ws.LoadMem(data, uint32(len(data)), false, false); res != SO_NO_ERROR {
				t.Fatalf("LoadMem: %s", GetErrorString(res))
			}
			frames := fx.frames
			if frames == 0 {
				frames = (len(ref) - fx.refHeader) / 4 / fx.channels
			}
			if ws.mSampleCount != uint(frames) {
				t.Errorf("mSampleCount = %d, want %d", ws.mSampleCount, frames)
			}
			if ws.mChannels != uint(fx.channels) {
				t.Errorf("mChannels = %d, want %d", ws.mChannels, fx.channels)
			}

			want := deinterleave(t, ref[fx.refHeader:], frames, fx.channels)
			inst := ws.createInstance()
			inst.Init(&ws.AudioSource, 0)

			got := make([]float32, frames*fx.channels)
			buf := make([]float32, chunk*fx.channels)
			total := 0
			for total < frames {
				n := inst.GetAudio(buf, chunk, chunk)
				if n == 0 {
					break
				}
				for c := 0; c < fx.channels; c++ {
					copy(got[c*frames+total:c*frames+total+int(n)], buf[c*chunk:c*chunk+int(n)])
				}
				total += int(n)
			}
			if total != frames {
				t.Fatalf("streamed %d frames, want %d", total, frames)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("sample %d = %v, want %v (bit-exact golden mismatch)", i, got[i], want[i])
				}
			}

			// Rewind and replay must reproduce the stream.
			if res := inst.Rewind(); res != SO_NO_ERROR {
				t.Fatalf("rewind: %s", GetErrorString(res))
			}
			total = 0
			for total < frames {
				n := inst.GetAudio(buf, chunk, chunk)
				if n == 0 {
					break
				}
				for c := 0; c < fx.channels; c++ {
					for i := 0; i < int(n); i++ {
						if buf[c*chunk+i] != want[total+i+c*frames] {
							t.Fatalf("replay sample %d (ch %d) differs", total+i, c)
						}
					}
				}
				total += int(n)
			}
			if total != frames {
				t.Fatalf("replay streamed %d frames, want %d", total, frames)
			}
		})
	}
}

// TestWavStreamFromFile exercises the filename path (the instance opens its
// own DiskFile) end-to-end through the NULLDRIVER mixer.
func TestWavStreamFromFile(t *testing.T) {
	ws := NewWavStream()
	if res := ws.Load("testdata/drwav/pcm_u8_1ch.wav"); res != SO_NO_ERROR {
		t.Fatalf("Load: %s", GetErrorString(res))
	}
	if ws.mFiletype != WAVSTREAM_WAV || ws.mSampleCount != 997 || ws.mChannels != 1 {
		t.Fatalf("parse metadata: type=%d count=%d ch=%d", ws.mFiletype, ws.mSampleCount, ws.mChannels)
	}

	soloud := NewSoloud()
	if res := soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2); res != SO_NO_ERROR {
		t.Fatal("init failed")
	}
	defer soloud.Deinit()

	h := soloud.Play(&ws.AudioSource, -1, 0, false, 0)
	if !soloud.IsValidVoiceHandle(h) {
		t.Fatal("handle invalid")
	}
	var scratch [2048]float32
	soloud.Mix(scratch[:], 1000)
	nonzero := false
	for i := 0; i < 2000; i++ {
		if scratch[i] != 0 {
			nonzero = true
			break
		}
	}
	if !nonzero {
		t.Fatal("streamed playback through the mixer is silent")
	}
	// The 997-frame stream at 22050Hz through a 44100Hz mixer ends after
	// ~2 buffers.
	for i := 0; i < 10; i++ {
		soloud.Mix(scratch[:], 1000)
	}
	if soloud.GetVoiceCount() != 0 {
		t.Fatalf("stream did not end: %d voices", soloud.GetVoiceCount())
	}
}

// TestWavRawLoaders mirrors the loadRawWave* family, including the C++
// aLength-smaller-than-buffer quirk that testMixer relies on.
func TestWavRawLoaders(t *testing.T) {
	// loadRawWave8: (signed)aMem[i] - 128) / 128.
	w := NewWav()
	bytes_ := []byte{0x80, 0x7f, 0x00, 0xff}
	if res := w.LoadRawWave8(bytes_, uint(len(bytes_)), 8000, 1); res != SO_NO_ERROR {
		t.Fatal("loadRawWave8 rejected")
	}
	want := []float32{(-128 - 128) / 128.0, (127 - 128) / 128.0, (0 - 128) / 128.0, (-1 - 128) / 128.0}
	for i := range want {
		if w.mData[i] != want[i] {
			t.Errorf("loadRawWave8[%d] = %v, want %v", i, w.mData[i], want[i])
		}
	}
	if w.mSampleCount != 4 || w.mChannels != 1 || w.mBaseSamplerate != 8000 {
		t.Error("loadRawWave8 metadata wrong")
	}

	// loadRawWave16: aMem[i] / 32768.
	w16 := NewWav()
	ints := []int16{-32768, 32767, 0, 16384}
	if res := w16.LoadRawWave16(ints, uint(len(ints)), 44100, 2); res != SO_NO_ERROR {
		t.Fatal("loadRawWave16 rejected")
	}
	if w16.mSampleCount != 2 || w16.mChannels != 2 {
		t.Errorf("loadRawWave16 metadata: count=%d ch=%d", w16.mSampleCount, w16.mChannels)
	}
	if w16.mData[0] != -1 || w16.mData[1] != 32767.0/32768.0 {
		t.Errorf("loadRawWave16 data wrong: %v", w16.mData[:2])
	}

	// loadRawWave with aCopy: the source slice is cloned.
	src := []float32{0.25, -0.5, 0.75, -0.25}
	wf := NewWav()
	if res := wf.LoadRawWave(src, 4, 44100, 1, true, false); res != SO_NO_ERROR {
		t.Fatal("loadRawWave rejected")
	}
	src[0] = 99
	if wf.mData[0] != 0.25 {
		t.Error("loadRawWave(aCopy=true) did not clone")
	}
	// loadRawWave takeover: the slice is used directly (C++ pointer steal).
	wf2 := NewWav()
	if res := wf2.LoadRawWave(src, 4, 44100, 1, false, true); res != SO_NO_ERROR {
		t.Fatal("loadRawWave takeover rejected")
	}
	src[0] = 0.25
	if wf2.mData[0] != 0.25 {
		t.Error("loadRawWave takeover does not alias the slice")
	}

	// The testMixer quirk: aLength may be smaller than the buffer.
	wq := NewWav()
	val := []float32{0.8, -0.8, 0.8, -0.8, 0.8, -0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8, 0.8}
	if res := wq.LoadRawWave(val, 2, 441, 1, true, false); res != SO_NO_ERROR {
		t.Fatal("loadRawWave quirk rejected")
	}
	if wq.mSampleCount != 2 || wq.mData[0] != 0.8 || wq.mData[1] != -0.8 {
		t.Errorf("aLength quirk: count=%d data=%v", wq.mSampleCount, wq.mData[:2])
	}

	// Validation.
	if res := w.LoadRawWave8(nil, 0, 8000, 1); res != INVALID_PARAMETER {
		t.Error("loadRawWave8 nil accepted")
	}
	if res := w.LoadRawWave16(nil, 0, 8000, 1); res != INVALID_PARAMETER {
		t.Error("loadRawWave16 nil accepted")
	}
	if res := w.LoadRawWave(nil, 0, 8000, 1, true, false); res != INVALID_PARAMETER {
		t.Error("loadRawWave nil accepted")
	}
	if res := w.LoadRawWave8(bytes_, 4, 0, 1); res != INVALID_PARAMETER {
		t.Error("loadRawWave8 rate<=0 accepted")
	}
	if res := w.LoadRawWave8(bytes_, 4, 8000, 0); res != INVALID_PARAMETER {
		t.Error("loadRawWave8 channels<1 accepted")
	}
}

// TestWavInstanceLifecycle covers hasEnded/looping/seek interactions of
// WavInstance through the mixer.
func TestWavInstanceLifecycle(t *testing.T) {
	soloud := NewSoloud()
	if res := soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2); res != SO_NO_ERROR {
		t.Fatal("init failed")
	}
	defer soloud.Deinit()

	wav := NewWav()
	generateTestWave(wav) // 16000 frames @ 8000Hz = 2s

	// Non-looping: the voice ends after the full stream.
	h := soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	if !soloud.IsValidVoiceHandle(h) {
		t.Fatal("handle invalid")
	}
	var scratch [2048]float32
	for i := 0; i < 100; i++ { // 100 × 1000 frames @ 44100 > 2s of stream
		soloud.Mix(scratch[:], 1000)
	}
	if soloud.GetVoiceCount() != 0 {
		t.Fatalf("non-looping wav did not end: %d voices", soloud.GetVoiceCount())
	}

	// Looping: the voice survives the same number of mixes.
	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	soloud.SetLooping(h, true)
	for i := 0; i < 100; i++ {
		soloud.Mix(scratch[:], 1000)
	}
	if soloud.GetVoiceCount() == 0 {
		t.Fatal("looping wav ended")
	}
	if soloud.GetLoopCount(h) == 0 {
		t.Error("loop count is zero after looping")
	}
	soloud.StopAll()

	// Seek forward changes the stream position.
	h = soloud.Play(&wav.AudioSource, -1, 0, false, 0)
	if res := soloud.Seek(h, 1.0); res != SO_NO_ERROR {
		t.Fatalf("seek: %s", GetErrorString(res))
	}
	if pos := soloud.GetStreamPosition(h); math.Abs(pos-1.0) > 0.00001 {
		t.Errorf("stream position after seek = %v, want 1.0", pos)
	}
}

// TestWavStreamHasEndedQuirk pins the upstream quirk that
// WavStreamInstance::hasEnded ignores the LOOPING flag (unlike
// WavInstance::hasEnded): a looping WavStream still reports ended once its
// offset reaches the sample count.
func TestWavStreamHasEndedQuirk(t *testing.T) {
	data := mustReadFixture(t, "testdata/drwav/pcm_u8_1ch.wav")
	ws := NewWavStream()
	if res := ws.LoadMem(data, uint32(len(data)), false, false); res != SO_NO_ERROR {
		t.Fatal("LoadMem failed")
	}
	inst := ws.createInstance()
	inst.Init(&ws.AudioSource, 0)
	inst.mFlags |= LOOPING

	buf := make([]float32, 997)
	if n := inst.GetAudio(buf, 997, 997); n != 997 {
		t.Fatalf("getAudio returned %d", n)
	}
	if !inst.HasEnded() {
		t.Fatal("WavStreamInstance::hasEnded must ignore LOOPING (upstream quirk)")
	}
}

// TestWavLoadValidation covers the format sniffing dispatch and failure
// paths of testAndLoadFile / parse.
func TestWavLoadValidation(t *testing.T) {
	w := NewWav()
	if res := w.LoadMem(nil, 0, false, false); res != INVALID_PARAMETER {
		t.Errorf("nil LoadMem = %s, want INVALID_PARAMETER", GetErrorString(res))
	}

	// Garbage: falls through all four loaders.
	if res := w.LoadMem([]byte{1, 2, 3, 4, 5, 6, 7, 8}, 8, false, false); res != FILE_LOAD_FAILED {
		t.Errorf("garbage LoadMem = %s, want FILE_LOAD_FAILED", GetErrorString(res))
	}

	// A truncated tag of each magic fails cleanly (the loaders see the
	// right tag but the body is invalid).
	for _, magic := range []string{"OggS", "RIFF", "fLaC"} {
		w := NewWav()
		blob := append([]byte(magic), make([]byte, 32)...)
		if res := w.LoadMem(blob, uint32(len(blob)), false, false); res != FILE_LOAD_FAILED {
			t.Errorf("%s tag with garbage body: %s, want FILE_LOAD_FAILED", magic, GetErrorString(res))
		}
	}

	// Load of a missing file.
	if res := w.Load("testdata/does_not_exist.wav"); res != FILE_NOT_FOUND {
		t.Errorf("missing file = %s, want FILE_NOT_FOUND", GetErrorString(res))
	}

	// WavStream validation.
	ws := NewWavStream()
	if res := ws.LoadMem(nil, 0, false, false); res != INVALID_PARAMETER {
		t.Errorf("nil WavStream LoadMem = %s", GetErrorString(res))
	}
	if res := ws.LoadMem([]byte{9, 9, 9, 9, 9, 9, 9, 9}, 8, false, false); res != FILE_LOAD_FAILED {
		t.Errorf("garbage WavStream LoadMem = %s, want FILE_LOAD_FAILED", GetErrorString(res))
	}
	if res := ws.Load("testdata/does_not_exist.wav"); res != FILE_NOT_FOUND {
		t.Errorf("missing file = %s, want FILE_NOT_FOUND", GetErrorString(res))
	}
}

// generateSample mirrors generate_sample() from demos/c_test/main.c: 2048
// samples of a 220/230 Hz beat with LCG-free noise (libc rand is replaced by
// a fixed-seed math/rand source per plan §4.6) and a 10-second fade.
func generateSample(buf []float32, count *int, rnd *rand.Rand) {
	base := *count
	for i := 0; i < 2048; i++ {
		buf[i] = float32(math.Sin(220*3.14*2*float64(base)*(1/44100.0))) -
			float32(math.Sin(230*3.14*2*float64(base)*(1/44100.0)))
		buf[i] += (float32(rnd.Intn(1024)-512) / 512.0) *
			float32(math.Sin(60*3.14*2*float64(base)*(1/44100.0))) *
			float32(math.Sin(1*3.14*2*float64(base)*(1/44100.0)))
		fade := float32(44100*10-base) / (44100 * 10.0)
		buf[i] *= fade * fade
		base++
	}
	*count = base
}

// TestGenerateSampleSmoke ports the generate_sample half of demos/c_test's
// queue_test: four generated Wavs play back-to-back through the NULLDRIVER
// (the Queue rotation itself lands with Phase 9).
func TestGenerateSampleSmoke(t *testing.T) {
	soloud := NewSoloud()
	if res := soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2); res != SO_NO_ERROR {
		t.Fatal("init failed")
	}
	defer soloud.Deinit()

	rnd := rand.New(rand.NewSource(20200207))
	var count int
	buf := make([]float32, 2048)
	wavs := make([]*Wav, 4)
	for i := 0; i < 4; i++ {
		wavs[i] = NewWav()
	}

	nonSilent := 0
	for i := 0; i < 4; i++ {
		generateSample(buf, &count, rnd)
		if res := wavs[i].LoadRawWave(buf, 2048, 44100, 1, true, false); res != SO_NO_ERROR {
			t.Fatalf("LoadRawWave: %s", GetErrorString(res))
		}
		if wavs[i].GetLength() != 2048.0/44100.0 {
			t.Errorf("wav %d length = %v", i, wavs[i].GetLength())
		}

		// Play this segment to the end (the c_test queues them; the
		// sequential playback asserts the same non-silence + lifecycle).
		h := soloud.Play(&wavs[i].AudioSource, -1, 0, false, 0)
		if !soloud.IsValidVoiceHandle(h) {
			t.Fatalf("wav %d: handle invalid", i)
		}
		var scratch [2048]float32
		anyNonZero := false
		for v := 0; v < 20; v++ { // 2048 frames @ 44100 < 20 × 1000 frames
			soloud.Mix(scratch[:], 1000)
			for j := 0; j < 2000; j++ {
				if scratch[j] != 0 {
					anyNonZero = true
				}
			}
		}
		if !anyNonZero {
			t.Errorf("wav %d played silent", i)
		}
		if anyNonZero {
			nonSilent++
		}
		if soloud.GetVoiceCount() != 0 {
			t.Fatalf("wav %d did not end", i)
		}
	}
	if nonSilent != 4 {
		t.Fatalf("only %d of 4 segments were non-silent", nonSilent)
	}
}
