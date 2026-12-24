//go:build darwin && !ios && (amd64 || arm64)

package backend

import (
	"math"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/soloud"
)

// Query the device independently of the backend. A broken binding, queue
// startup failure or failed reopen must not look like a headless runner.
func requireCoreAudioOutput(t *testing.T) {
	t.Helper()
	lib, err := dynlib.Open("/System/Library/Frameworks/CoreAudio.framework/CoreAudio")
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	get, err := lib.Lookup("AudioObjectGetPropertyData")
	if err != nil {
		t.Fatal(err)
	}
	const systemObject = 1 // kAudioObjectSystemObject
	// AudioObjectPropertyAddress: default output ('dOut'), global scope ('glob'), main element.
	address := [3]uint32{0x644F7574, 0x676C6F62, 0}
	var device uint32
	size := uint32(unsafe.Sizeof(device))
	status := osStatus(dynlib.Call6(get, systemObject, uintptr(unsafe.Pointer(&address)), 0, 0,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&device))))
	if status != 0 || size != uint32(unsafe.Sizeof(device)) {
		t.Fatalf("query default output: OSStatus %d, size %d", status, size)
	}
	if device == 0 {
		t.Skip("macOS reports no default output device")
	}
}

func openCoreAudio(t *testing.T) (*soloud.Soloud, *coreAudioData) {
	t.Helper()
	s := soloud.NewSoloud()
	if res := s.Init(soloud.CLIP_ROUNDOFF, soloud.COREAUDIO, soloud.AUTO, soloud.AUTO, 2); res != soloud.SO_NO_ERROR {
		s.Deinit()
		t.Fatalf("CoreAudio initialization failed: %s", soloud.GetErrorString(res))
	}
	return s, s.BackendData().(*coreAudioData)
}

func TestCoreAudioBufferSize(t *testing.T) {
	for _, frames := range []uint{0, math.MaxUint32/coreAudioFrameSize + 1, math.MaxUint} {
		if got := coreAudioInit(soloud.NewSoloud(), 0, 48000, frames, 2); got != soloud.INVALID_PARAMETER {
			t.Fatalf("%d frames: got %v, want INVALID_PARAMETER", frames, got)
		}
	}
}

// Exercise the real callback semaphore even on machines without speakers.
func TestCoreAudioRetry(t *testing.T) {
	p, err := loadCoreAudio()
	if err != nil {
		t.Fatal(err)
	}
	d := coreAudioData{procs: p, returned: dynlib.Call1(p.semCreate, 0)}
	if d.returned == 0 {
		t.Fatal("semaphore creation failed")
	}
	defer d.close()
	for range coreAudioBuffers {
		dynlib.Call1(p.semSignal, d.returned)
	}
	if !d.waitForRetry() || dynlib.Call2(p.semWait, d.returned, 0) == 0 {
		t.Fatal("stale callbacks left over for the next queue")
	}
	result := make(chan bool, 1)
	go func() { result <- d.waitForRetry() }()
	d.stopping.Store(true)
	dynlib.Call1(p.semSignal, d.returned)
	if <-result {
		t.Fatal("shutdown requested another retry")
	}
}

// The device, not the mixer, sets the pace: played frames follow real time.
func TestCoreAudioPlaysInRealTime(t *testing.T) {
	requireCoreAudioOutput(t)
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
	requireCoreAudioOutput(t)
	for range 5 {
		s, _ := openCoreAudio(t)
		s.Deinit()
	}
}

func TestCoreAudioMixDoesNotAllocate(t *testing.T) {
	requireCoreAudioOutput(t)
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
