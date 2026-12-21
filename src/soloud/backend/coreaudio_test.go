//go:build darwin && !ios && (amd64 || arm64)

package backend

import (
	"math"
	"runtime"
	"testing"
	"time"

	"kaijuengine.com/soloud"
)

func openCoreAudio(t *testing.T) (*soloud.Soloud, *coreAudioData) {
	t.Helper()
	s := soloud.NewSoloud()
	if res := s.Init(soloud.CLIP_ROUNDOFF, soloud.COREAUDIO, soloud.AUTO, soloud.AUTO, 2); res != soloud.SO_NO_ERROR {
		t.Skipf("no usable output device: %s", soloud.GetErrorString(res))
	}
	return s, s.BackendData().(*coreAudioData)
}

// The device, not the mixer, sets the pace: played frames follow real time.
func TestCoreAudioPlaysInRealTime(t *testing.T) {
	s, d := openCoreAudio(t)
	defer s.Deinit()
	for deadline := time.Now().Add(5 * time.Second); d.completed.Load() == 0; {
		if time.Now().After(deadline) {
			t.Fatal("the device returned no buffer")
		}
		time.Sleep(time.Millisecond)
	}
	from, begin := d.completed.Load(), time.Now()
	time.Sleep(time.Second)
	played := float64(d.completed.Load()-from) * float64(d.frames) / 48000
	if elapsed := time.Since(begin).Seconds(); math.Abs(played-elapsed) > 0.1 {
		t.Fatalf("played %.3f s of audio in %.3f s", played, elapsed)
	}
}

func TestCoreAudioReopens(t *testing.T) {
	for range 5 {
		s, _ := openCoreAudio(t)
		s.Deinit()
	}
}

func TestCoreAudioMixDoesNotAllocate(t *testing.T) {
	s, d := openCoreAudio(t)
	defer s.Deinit()
	var before, after runtime.MemStats
	time.Sleep(200 * time.Millisecond)
	from := d.completed.Load()
	runtime.ReadMemStats(&before)
	time.Sleep(500 * time.Millisecond)
	runtime.ReadMemStats(&after)
	mixed := d.completed.Load() - from
	if mixed == 0 {
		t.Fatal("no buffers mixed")
	}
	if n := after.Mallocs - before.Mallocs; n > mixed/2 {
		t.Fatalf("%d allocations while mixing %d buffers", n, mixed)
	}
}
