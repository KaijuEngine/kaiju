package soloud

// Phase 9 tests: Bus & Queue.
//
//   - TestBusMixBusParity is the bus-in-bus golden-buffer check: a voice
//     routed through a Bus must produce exactly the direct-play output
//     times one extra identity pan stage (pan(0) = cos(pi/4), computed with
//     the truncated M_PI like setVoicePan_internal). It works at the
//     mixBus_internal level because the final Mix output runs through the
//     nonlinear clipRoundoff soft clipper, which does not commute with
//     scaling.
//   - TestBusOutputDeterministic is the black-box counterpart: the bus
//     output is non-silent, finite, bit-reproducible across runs, and
//     differs from the direct-play output.
//   - TestQueueRotationSmoke ports demos/c_test main.c queue_test(): the
//     generate_sample loop feeding 2048-sample waves into a Queue through
//     the NULLDRIVER, bounded to the generated 10 seconds of audio.
//   - TestMixbussesDemo translates megademo's mixbusses.cpp to assertions:
//     three busses on the root, speech ticks with random volume/pan/speed,
//     looping ogg music/sfx loops, and bus visualization data.
//   - TestBusApi / TestQueueApi cover the remaining 1:1 API surface
//     (validation guards, flags, annexSound, setFilter, queue overflow...).

import (
	"math"
	"math/rand"
	"testing"
)

// newSineWav builds a mono sine Wav (the c_test/mixbusses stand-in for
// loaded files where the exact waveform does not matter).
func newSineWav(t *testing.T, n int, samplerate float32, amp float32) *Wav {
	t.Helper()
	src := make([]float32, n)
	for i := range src {
		src[i] = amp * float32(math.Sin(float64(i)*220*2*math.Pi/float64(samplerate)))
	}
	w := NewWav()
	if res := w.LoadRawWave(src, uint(len(src)), samplerate, 1, true, false); res != SO_NO_ERROR {
		t.Fatalf("LoadRawWave: %s", GetErrorString(res))
	}
	return w
}

// TestBusMixBusParity verifies the bus routing math: mixing the root bus of
// a soloud with a child voice on a Bus equals the direct-play mix scaled by
// exactly one extra pan(0) = cos(pi/4) stage (the bus instance's own pan),
// because the bus instance's channel volumes are the identity for its own
// stereo output and the 44100->44100 resampler steps are exact.
func TestBusMixBusParity(t *testing.T) {
	const samples = 512

	run := func(viaBus bool) []float32 {
		s := newNullDriverSoloud(t)
		defer s.Deinit()
		w := newSineWav(t, 4096, 44100, 0.25)
		if viaBus {
			bus := NewBus()
			// The bus must be played on the root first so it has an
			// instance and a channel handle (as in megademo mixbusses).
			s.Play(&bus.AudioSource, -1, 0, false, 0)
			if h := bus.Play(&w.AudioSource, 1, 0, false); h == 0 {
				t.Fatal("bus.play returned 0")
			}
		} else {
			s.Play(&w.AudioSource, -1, 0, false, 0)
		}
		// mixBus_internal walks mActiveVoice, which mix_internal refreshes
		// when dirty; do the same refresh (this also hands out the voice's
		// resample data, exactly like the C++ play path).
		s.lockAudioMutex_internal()
		if s.mActiveVoiceDirty {
			s.calcActiveVoices_internal()
		}
		out := make([]float32, samples*2)
		s.mixBus_internal(out, samples, samples, s.mScratch.mData, 0, float32(s.mSamplerate), s.mChannels)
		s.unlockAudioMutex_internal()
		return out
	}

	direct := run(false)
	routed := run(true)

	// pan(0): setVoicePan_internal computes cos((0+1)*M_PI/4) with the
	// truncated M_PI constant.
	k := float32(math.Cos((0 + 1) * M_PI / 4))
	// Each resampler stage delays the signal by exactly one sample
	// (resample at p == 0 interpolates from aSrc1[SAMPLE_GRANULARITY-1],
	// the previous block's last sample). The routed path has two stages
	// (child->bus, bus->root) versus direct's one, so routed[i] equals
	// direct[i-1] * pan.
	for c := 0; c < 2; c++ {
		if routed[0+samples*c] != 0 {
			t.Fatalf("channel %d sample 0: routed %v, want 0", c, routed[0+samples*c])
		}
		for i := 1; i < samples; i++ {
			idx := i + samples*c
			want := direct[idx-1] * k
			got := routed[idx]
			if math.Abs(float64(got-want)) > 1e-5 {
				t.Fatalf("channel %d sample %d: routed %v, want direct[i-1]*pan %v", c, i, got, want)
			}
		}
	}
}

// TestBusOutputDeterministic is the black-box Mix-level check: bus output is
// non-silent, finite, bit-reproducible, and differs from direct play.
func TestBusOutputDeterministic(t *testing.T) {
	run := func(viaBus bool) []float32 {
		s := newNullDriverSoloud(t)
		defer s.Deinit()
		w := newSineWav(t, 8192, 44100, 0.25)
		if viaBus {
			bus := NewBus()
			s.Play(&bus.AudioSource, -1, 0, false, 0)
			bus.Play(&w.AudioSource, 1, 0, false)
		} else {
			s.Play(&w.AudioSource, -1, 0, false, 0)
		}
		out := make([]float32, 2048)
		s.Mix(out, 1000)
		return out
	}

	a := run(true)
	b := run(true)
	if !bufNonZero(a, 2000) {
		t.Error("bus output is silent")
	}
	if !bufFinite(a, 2000) {
		t.Error("bus output is non-finite")
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("bus output not reproducible at %d: %v vs %v", i, a[i], b[i])
		}
	}

	direct := run(false)
	// Go-only black-box check: stays out of the shared sanity counters.
	if bufSameWithinTolerance(a, direct, 2000) {
		t.Error("bus output equals direct play output")
	}
}

// TestQueueRotationSmoke ports demos/c_test main.c queue_test() (bounded to
// the generated 10 seconds): generated 2048-sample waves are queued while
// the queue drains through the NULLDRIVER; the 4-wav rotation guarantees a
// wav is only reloaded after its previous instance was consumed.
func TestQueueRotationSmoke(t *testing.T) {
	soloud := newNullDriverSoloud(t)
	defer soloud.Deinit()

	queue := NewQueue()
	soloud.Play(&queue.AudioSource, -1, 0, false, 0)

	wav := [4]*Wav{NewWav(), NewWav(), NewWav(), NewWav()}
	buf := make([]float32, 2048)
	count := 0
	cycle := 0
	// c_test uses libc rand(); a fixed local source keeps the port
	// deterministic (plan §4.6).
	rng := rand.New(rand.NewSource(20200207))
	generateSample := func(buf []float32, count *int) {
		base := *count
		for i := 0; i < 2048; i++ {
			base++
			buf[i] = float32(math.Sin(220*3.14*2*float64(base)*(1/44100.0))) -
				float32(math.Sin(230*3.14*2*float64(base)*(1/44100.0)))
			buf[i] += (float32(rng.Intn(1024)-512) / 512.0) *
				float32(math.Sin(60*3.14*2*float64(base)*(1/44100.0))) *
				float32(math.Sin(1*3.14*2*float64(base)*(1/44100.0)))
			fade := float32(44100*10-base) / (44100 * 10.0)
			buf[i] *= fade * fade
		}
		*count = base
	}
	loadAndPlay := func(i int) {
		generateSample(buf, &count)
		if res := wav[i].LoadRawWave(buf, 2048, 44100, 1, true, false); res != SO_NO_ERROR {
			t.Fatalf("LoadRawWave: %s", GetErrorString(res))
		}
		if res := queue.Play(&wav[i].AudioSource); res != SO_NO_ERROR {
			t.Fatalf("Queue.play: %s", GetErrorString(res))
		}
	}

	// c_test queues four samples before entering the main loop.
	for i := 0; i < 4; i++ {
		loadAndPlay(i)
	}

	sawNonZero := false
	scratch := make([]float32, 2048)
	for count < 44100*10 && soloud.GetVoiceCount() > 0 {
		if queue.GetQueueCount() < 3 {
			loadAndPlay(cycle)
			cycle = (cycle + 1) % 4
		}
		soloud.Mix(scratch, 1000)
		if !bufFinite(scratch, 2000) {
			t.Fatal("queue output is non-finite")
		}
		if bufNonZero(scratch, 2000) {
			sawNonZero = true
		}
	}

	// Drain the tail (bounded so a port bug cannot hang the test).
	for i := 0; i < 2000 && soloud.GetVoiceCount() > 0; i++ {
		soloud.Mix(scratch, 1000)
	}
	if soloud.GetVoiceCount() != 0 {
		t.Fatal("queue never drained")
	}
	if queue.GetQueueCount() != 0 {
		t.Errorf("queue count = %d, want 0 after drain", queue.GetQueueCount())
	}
	if !sawNonZero {
		t.Error("queue output was silent for the whole run")
	}
}

// mixbussesFixturePaths point at the megademo's music/sfx loops.
const (
	mixbussesWarLoopPath     = "testdata/stbvorbis/ogg_mono_22050.ogg"
	mixbussesAlgebraLoopPath = "testdata/stbvorbis/ogg_stereo_44100.ogg"
)

// TestMixbussesDemo translates megademo's mixbusses.cpp to assertions: three
// busses played on the root, speech ticks with random volume/pan/speed on
// the speech bus, looping ogg loops on the sfx/music busses, and bus
// visualization data (getWave/calcFFT/getApproximateVolume).
func TestMixbussesDemo(t *testing.T) {
	soloud := NewSoloud()
	if res := soloud.Init(CLIP_ROUNDOFF|ENABLE_VISUALIZATION, NULLDRIVER, AUTO, AUTO, 2); res != SO_NO_ERROR {
		t.Fatalf("init: %s", GetErrorString(res))
	}
	defer soloud.Deinit()
	soloud.SetGlobalVolume(0.75)
	soloud.SetPostClipScaler(0.75)

	speechbus := NewBus()
	sfxbus := NewBus()
	musicbus := NewBus()
	speechbusHandle := soloud.Play(&speechbus.AudioSource, -1, 0, false, 0)
	sfxbusHandle := soloud.Play(&sfxbus.AudioSource, -1, 0, false, 0)
	musicbusHandle := soloud.Play(&musicbus.AudioSource, -1, 0, false, 0)
	if speechbusHandle == 0 || sfxbusHandle == 0 || musicbusHandle == 0 {
		t.Fatal("playing a bus on the root returned handle 0")
	}

	texts := []string{
		"There is flaky pastry in my volkswagon.",
		"The fragmentation of empiricism is hardly influential in its interdependence.",
		"Sorry, my albatros is not inflatable.",
		"The clairvoyance of omnipotence is in fact quite closed-minded in its ecology.",
		"Cheese is quite nice.",
		"Pineapple Scones with Squash and Pastrami Sandwich",
		"The smart trader nowadays will be sure not to prorate OTC special-purpose entities.",
		"The penguins are in the toilets.",
		"Don't look, but there is a mountain lion stalking your children",
		"The train has already gone, would you like to hire a bicycle?",
	}
	var speeches [10]*Speech
	for i, txt := range texts {
		speeches[i] = NewSpeech()
		speeches[i].SetText(txt)
	}

	sfxloop := NewWav()
	if res := sfxloop.Load(mixbussesWarLoopPath); res != SO_NO_ERROR {
		t.Fatalf("load war_loop.ogg: %s", GetErrorString(res))
	}
	sfxloop.SetLooping(true)
	musicloop := NewWav()
	if res := musicloop.Load(mixbussesAlgebraLoopPath); res != SO_NO_ERROR {
		t.Fatalf("load algebra_loop.ogg: %s", GetErrorString(res))
	}
	musicloop.SetLooping(true)

	sfxbus.Play(&sfxloop.AudioSource, 1, 0, false)
	musicbus.Play(&musicloop.AudioSource, 1, 0, false)
	speechbus.SetVisualizationEnable(true)

	// The demo main loop, bounded: one speech every 4 ticks with the
	// demo's random volume/pan/speed ranges.
	rng := rand.New(rand.NewSource(20200207))
	scratch := make([]float32, 2048)
	speechtick := 0
	speechcount := 0
	sawWaveData := false
	sawFFT := false
	sawApproxVolume := false
	for tick := 0; tick < 60; tick++ {
		if tick >= speechtick {
			h := speechbus.Play(&speeches[speechcount%10].AudioSource, float32(rng.Intn(200))/50.0+2, float32(rng.Intn(20))/10.0-1, false)
			if h == 0 {
				t.Fatal("speechbus.play returned 0")
			}
			speechcount++
			soloud.SetRelativePlaySpeed(h, float32(rng.Intn(100))/200.0+0.75)
			soloud.FadePan(h, float32(rng.Intn(20))/10.0-1, 2)
			speechtick += 4
		}
		soloud.Mix(scratch, 1000)
		if !bufFinite(scratch, 2000) {
			t.Fatalf("non-finite output at tick %d", tick)
		}
		for _, v := range speechbus.GetWave() {
			if v != 0 {
				sawWaveData = true
			}
		}
		for _, v := range speechbus.CalcFFT()[:128] {
			if v > 0 {
				sawFFT = true
			}
		}
		if speechbus.GetApproximateVolume(0) > 0 {
			sawApproxVolume = true
		}
		if soloud.GetActiveVoiceCount() == 0 {
			t.Fatalf("no active voices at tick %d (busses never end)", tick)
		}
	}

	if !sawWaveData {
		t.Error("speech bus visualization wave data never non-zero")
	}
	if !sawFFT {
		t.Error("speech bus FFT data never non-zero")
	}
	if !sawApproxVolume {
		t.Error("speech bus approximate volume never non-zero")
	}

	// The megademo control panel: per-bus volume sliders.
	soloud.SetVolume(speechbusHandle, 0.5)
	if v := soloud.GetVolume(speechbusHandle); v != 0.5 {
		t.Errorf("speech bus volume = %v, want 0.5", v)
	}
	soloud.SetVolume(sfxbusHandle, 1.5)
	if v := soloud.GetVolume(sfxbusHandle); v != 1.5 {
		t.Errorf("sfx bus volume = %v, want 1.5", v)
	}
	soloud.SetVolume(musicbusHandle, 0.25)
	if v := soloud.GetVolume(musicbusHandle); v != 0.25 {
		t.Errorf("music bus volume = %v, want 0.25", v)
	}
}

// TestVis is the 1:1 port of sanity.cpp testVis(): visualization data
// through both the Soloud and a Bus playing an Sfxr preset (preset 4 =
// SFXR_HURT), on the NULLDRIVER.
func TestVis(t *testing.T) {
	var scratch [2048]float32
	var res Result
	soloud := NewSoloud()
	sfxr := NewSfxr()
	bus := NewBus()
	res = soloud.Init(CLIP_ROUNDOFF, NULLDRIVER, AUTO, AUTO, 2)
	checkRes(t, res)
	res = sfxr.LoadPreset(SFXR_HURT, 0)
	checkRes(t, res)

	soloud.Play(&bus.AudioSource, -1, 0, false, 0)
	bus.Play(&sfxr.AudioSource, 1, 0, false)
	soloud.SetVisualizationEnable(true)
	bus.SetVisualizationEnable(true)

	soloud.Mix(scratch[:], 1000)
	approxvol := soloud.GetApproximateVolume(0)
	check(t, approxvol != 0, "soloud.getApproximateVolume(0) != 0")

	w := soloud.GetWave()
	check(t, w != nil, "soloud.getWave() != NULL")
	nonzero := false
	for i := 0; i < 256; i++ {
		if w[i] != 0 {
			nonzero = true
		}
	}
	check(t, nonzero, "soloud.getWave() nonzero")

	approxvol = bus.GetApproximateVolume(0)
	check(t, approxvol != 0, "bus.getApproximateVolume(0) != 0")

	w = bus.GetWave()
	check(t, w != nil, "bus.getWave() != NULL")
	nonzero = false
	for i := 0; i < 256; i++ {
		if w[i] != 0 {
			nonzero = true
		}
	}
	check(t, nonzero, "bus.getWave() nonzero")

	w = soloud.CalcFFT()
	check(t, w != nil, "soloud.calcFFT() != NULL")
	nonzero = false
	for i := 0; i < 256; i++ {
		if w[i] != 0 {
			nonzero = true
		}
	}
	check(t, nonzero, "soloud.calcFFT() nonzero")

	w = bus.CalcFFT()
	check(t, w != nil, "bus.calcFFT() != NULL")
	nonzero = false
	for i := 0; i < 256; i++ {
		if w[i] != 0 {
			nonzero = true
		}
	}
	check(t, nonzero, "bus.calcFFT() nonzero")

	soloud.Deinit()
}

// TestBusApi covers the remaining Bus surface 1:1: setChannels validation,
// instance flags/hasEnded, play guards, getApproximateVolume guards,
// annexSound routing and setFilter.
func TestBusApi(t *testing.T) {
	bus := NewBus()

	// Bus::setChannels validation.
	for _, bad := range []uint{0, 3, 5, 7, MAX_CHANNELS + 1} {
		if res := bus.SetChannels(bad); res != INVALID_PARAMETER {
			t.Errorf("SetChannels(%d) = %s, want INVALID_PARAMETER", bad, GetErrorString(res))
		}
	}
	for _, good := range []uint{1, 2, 4, 6, 8} {
		if res := bus.SetChannels(good); res != SO_NO_ERROR {
			t.Errorf("SetChannels(%d) = %s, want SO_NO_ERROR", good, GetErrorString(res))
		}
	}
	bus.SetChannels(2)

	// Play on a bus that was never played: mInstance/mSoloud are nil.
	dummy := NewNoise()
	if h := bus.Play(&dummy.AudioSource, 1, 0, false); h != 0 {
		t.Errorf("play on unattached bus = %d, want 0", h)
	}

	// BusInstance flags and lifecycle.
	bi := NewBusInstance(bus)
	if bi.mFlags&PROTECTED == 0 || bi.mFlags&INAUDIBLE_TICK == 0 {
		t.Error("bus instance flags must include PROTECTED | INAUDIBLE_TICK")
	}
	if bi.HasEnded() {
		t.Error("busses never stop for fear of going under 50mph")
	}

	// getApproximateVolume guards: aChannel > mChannels is 0 (C++ `>`),
	// and aChannel == mChannels == MAX_CHANNELS must not read out of
	// bounds (the C++ reads mVisualizationChannelVolume[8] as UB).
	bus.SetChannels(8)
	if v := bus.GetApproximateVolume(9); v != 0 {
		t.Errorf("GetApproximateVolume(9) = %v, want 0", v)
	}
	if v := bus.GetApproximateVolume(8); v != 0 {
		t.Errorf("GetApproximateVolume(8) = %v, want 0 (OOB guard)", v)
	}

	// annexSound moves a live voice to the bus; it then mixes through it
	// and counts as the bus' child.
	s := newNullDriverSoloud(t)
	defer s.Deinit()
	bus2 := NewBus()
	s.Play(&bus2.AudioSource, -1, 0, false, 0)
	w := newSineWav(t, 8192, 44100, 0.25)
	wh := s.Play(&w.AudioSource, -1, 0, false, 0)
	if c := bus2.GetActiveVoiceCount(); c != 0 {
		t.Fatalf("active voice count = %d, want 0 before annex", c)
	}
	bus2.AnnexSound(wh)
	if c := bus2.GetActiveVoiceCount(); c != 1 {
		t.Fatalf("active voice count = %d, want 1 after annexSound", c)
	}
	out := make([]float32, 2048)
	s.Mix(out, 1000)
	if !bufNonZero(out, 2000) {
		t.Error("annexed voice produced silent output")
	}
	if !bufFinite(out, 2000) {
		t.Error("annexed voice produced non-finite output")
	}

	// Bus::setFilter changes the bus output; an id >= FILTERS_PER_STREAM
	// is ignored, and nil clears the slot.
	runFiltered := func(filter Filter) []float32 {
		s := newNullDriverSoloud(t)
		defer s.Deinit()
		b := NewBus()
		s.Play(&b.AudioSource, -1, 0, false, 0)
		w := newSineWav(t, 8192, 44100, 0.25)
		b.Play(&w.AudioSource, 1, 0, false)
		if filter != nil {
			b.SetFilter(0, filter)
		}
		out := make([]float32, 2048)
		s.Mix(out, 1000)
		return out
	}
	clean := runFiltered(nil)
	// 1 ms delay so the echo lands inside the first mixed buffer.
	echo := NewEchoFilter()
	if res := echo.SetParams(0.001, 0.5, 0); res != SO_NO_ERROR {
		t.Fatalf("echo SetParams: %s", GetErrorString(res))
	}
	filtered := runFiltered(echo)
	// Go-only black-box check: stays out of the shared sanity counters.
	if bufSameWithinTolerance(clean, filtered, 2000) {
		t.Error("echo filter did not change the bus output")
	}

	bus2.SetFilter(0, echo)
	if bus2.mFilter[0] == nil {
		t.Error("SetFilter did not store the filter")
	}
	bus2.SetFilter(FILTERS_PER_STREAM, echo) // must be ignored
	bus2.SetFilter(0, nil)
	if bus2.mFilter[0] != nil {
		t.Error("SetFilter(nil) did not clear the filter")
	}
}

// TestQueueApi covers the remaining Queue surface 1:1: play guards, param
// setters, isCurrentlyPlaying, the 32-slot overflow, and the drain
// lifecycle (count, loop count, PROTECTED flag).
func TestQueueApi(t *testing.T) {
	// Queue::play without a Soloud: INVALID_PARAMETER.
	q := NewQueue()
	w := newSineWav(t, 1024, 44100, 0.25)
	if res := q.Play(&w.AudioSource); res != INVALID_PARAMETER {
		t.Errorf("Queue.play without soloud = %s, want INVALID_PARAMETER", GetErrorString(res))
	}

	// Queue::setParams validation and effect.
	if res := q.SetParams(44100, 0); res != INVALID_PARAMETER {
		t.Errorf("SetParams channels 0 = %s, want INVALID_PARAMETER", GetErrorString(res))
	}
	if res := q.SetParams(44100, MAX_CHANNELS+1); res != INVALID_PARAMETER {
		t.Errorf("SetParams channels 9 = %s, want INVALID_PARAMETER", GetErrorString(res))
	}
	if res := q.SetParams(22050, 1); res != SO_NO_ERROR {
		t.Errorf("SetParams(22050, 1) = %s, want SO_NO_ERROR", GetErrorString(res))
	}
	if q.mBaseSamplerate != 22050 || q.mChannels != 1 {
		t.Errorf("SetParams did not stick: rate %v channels %d", q.mBaseSamplerate, q.mChannels)
	}

	// Queue::setParamsFromAudioSource reads rate/channels from the source.
	stereo := newSineWav(t, 1024, 11025, 0.25)
	stereo.mChannels = 2
	if res := q.SetParamsFromAudioSource(&stereo.AudioSource); res != SO_NO_ERROR {
		t.Errorf("SetParamsFromAudioSource = %s, want SO_NO_ERROR", GetErrorString(res))
	}
	if q.mBaseSamplerate != 11025 || q.mChannels != 2 {
		t.Errorf("SetParamsFromAudioSource did not stick: rate %v channels %d", q.mBaseSamplerate, q.mChannels)
	}

	s := newNullDriverSoloud(t)
	defer s.Deinit()

	// Playing into a queue whose own voice does not exist yet: the queue
	// handle is 0 -> INVALID_PARAMETER.
	if res := q.Play(&w.AudioSource); res != INVALID_PARAMETER {
		t.Errorf("Queue.play before queue is played = %s, want INVALID_PARAMETER", GetErrorString(res))
	}

	h := s.Play(&q.AudioSource, -1, 0, false, 0)
	if h == 0 {
		t.Fatal("playing the queue returned handle 0")
	}
	if q.mInstance == nil || q.mInstance.mFlags&PROTECTED == 0 {
		t.Error("queue instance must be PROTECTED")
	}

	// Queue three short sources; check count and isCurrentlyPlaying.
	shorts := []*Wav{
		newSineWav(t, 1000, 44100, 0.25),
		newSineWav(t, 1000, 44100, 0.25),
		newSineWav(t, 1000, 44100, 0.25),
	}
	for i, sw := range shorts {
		if res := q.Play(&sw.AudioSource); res != SO_NO_ERROR {
			t.Fatalf("Queue.play %d: %s", i, GetErrorString(res))
		}
	}
	if c := q.GetQueueCount(); c != 3 {
		t.Fatalf("GetQueueCount = %d, want 3", c)
	}
	if !q.IsCurrentlyPlaying(&shorts[0].AudioSource) {
		t.Error("isCurrentlyPlaying(first) = false, want true")
	}
	if q.IsCurrentlyPlaying(&shorts[1].AudioSource) {
		t.Error("isCurrentlyPlaying(second) = true, want false")
	}
	neverPlayed := NewWav() // mAudioSourceID == 0
	if q.IsCurrentlyPlaying(&neverPlayed.AudioSource) {
		t.Error("isCurrentlyPlaying(source with id 0) = true, want false")
	}

	// Drain: the queue instance consumes all three, bumps its loop count
	// once per source, and ends.
	out := make([]float32, 2048)
	for i := 0; i < 100 && s.GetVoiceCount() > 0; i++ {
		s.Mix(out, 1000)
		if !bufFinite(out, 2000) {
			t.Fatalf("non-finite queue output at iteration %d", i)
		}
	}
	if s.GetVoiceCount() != 0 {
		t.Fatal("queue never drained")
	}
	if c := q.GetQueueCount(); c != 0 {
		t.Errorf("GetQueueCount after drain = %d, want 0", c)
	}
	if q.mInstance.mLoopCount != 3 {
		t.Errorf("queue instance loop count = %d, want 3", q.mInstance.mLoopCount)
	}
	if !q.mInstance.HasEnded() {
		t.Error("queue instance must report ended after draining")
	}

	// Overflow: 32 sources fit, the 33rd returns OUT_OF_MEMORY.
	q2 := NewQueue()
	s2 := newNullDriverSoloud(t)
	defer s2.Deinit()
	s2.Play(&q2.AudioSource, -1, 0, false, 0)
	for i := 0; i < SOLOUD_QUEUE_MAX; i++ {
		wi := newSineWav(t, 8, 44100, 0.25)
		if res := q2.Play(&wi.AudioSource); res != SO_NO_ERROR {
			t.Fatalf("Queue.play %d: %s", i, GetErrorString(res))
		}
	}
	extra := newSineWav(t, 8, 44100, 0.25)
	if res := q2.Play(&extra.AudioSource); res != OUT_OF_MEMORY {
		t.Errorf("33rd Queue.play = %s, want OUT_OF_MEMORY", GetErrorString(res))
	}
}
