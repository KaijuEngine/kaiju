//go:build darwin && !ios && (amd64 || arm64)

// CoreAudio backend for macOS. An AudioQueue plays the mixer, and a dispatch
// semaphore stands in for the callback Go cannot receive without CGO.
package backend

import (
	"log/slog"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/soloud"
)

const (
	coreAudioChannels  = 2
	coreAudioBuffers   = 3
	coreAudioFrameSize = coreAudioChannels * uint(unsafe.Sizeof(float32(0)))

	audioFormatLinearPCM = 0x6C70636D // 'lpcm'
	audioFormatFloat     = 1 << 0
	audioFormatPacked    = 1 << 3

	qosClassUserInteractive = 0x21
	dispatchTimeForever     = math.MaxUint64
)

// audioStreamFormat is AudioStreamBasicDescription.
type audioStreamFormat struct {
	sampleRate       float64
	formatID         uint32
	formatFlags      uint32
	bytesPerPacket   uint32
	framesPerPacket  uint32
	bytesPerFrame    uint32
	channelsPerFrame uint32
	bitsPerChannel   uint32
	reserved         uint32
}

// audioQueueBuffer is the head of AudioQueueBuffer. AudioToolbox owns it and
// the samples it points to.
type audioQueueBuffer struct {
	capacity uint32
	samples  *float32
	byteSize uint32
}

type coreAudioProcs struct {
	newOutput, allocate, enqueue, start, stop, dispose uintptr
	semCreate, semSignal, semWait, semRelease, setQoS  uintptr
	dispatchTime                                       uintptr
}

type coreAudioData struct {
	soloud    *soloud.Soloud
	procs     coreAudioProcs
	queue     uintptr
	returned  uintptr // dispatch semaphore, signalled once for each played buffer
	buffers   [coreAudioBuffers]*audioQueueBuffer
	frames    uint
	stopping  atomic.Bool
	completed atomic.Uint64
	done      chan struct{}
}

// Keep the two libraries loaded for the lifetime of their cached entry points.
var loadCoreAudio = sync.OnceValues(func() (p coreAudioProcs, err error) {
	toolbox, err := dynlib.Open("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox")
	if err != nil {
		return p, err
	}
	system, err := dynlib.Open("/usr/lib/libSystem.B.dylib")
	if err != nil {
		toolbox.Close()
		return p, err
	}
	for _, s := range []struct {
		library dynlib.Library
		name    string
		proc    *uintptr
	}{
		{toolbox, "AudioQueueNewOutput", &p.newOutput},
		{toolbox, "AudioQueueAllocateBuffer", &p.allocate},
		{toolbox, "AudioQueueEnqueueBuffer", &p.enqueue},
		{toolbox, "AudioQueueStart", &p.start},
		{toolbox, "AudioQueueStop", &p.stop},
		{toolbox, "AudioQueueDispose", &p.dispose},
		{system, "dispatch_semaphore_create", &p.semCreate},
		{system, "dispatch_semaphore_signal", &p.semSignal},
		{system, "dispatch_semaphore_wait", &p.semWait},
		{system, "dispatch_time", &p.dispatchTime},
		{system, "dispatch_release", &p.semRelease},
		{system, "pthread_set_qos_class_self_np", &p.setQoS},
	} {
		if *s.proc, err = s.library.Lookup(s.name); err != nil {
			system.Close()
			toolbox.Close()
			return p, err
		}
	}
	return p, nil
})

// open creates the queue. Without CGO, Go code cannot run on the thread
// AudioToolbox uses for its callback. dispatch_semaphore_signal takes the
// callback's first argument and ignores the rest, so it is the callback and
// the semaphore is its user data. The mixer goroutine waits for it.
func (d *coreAudioData) open(rate uint) bool {
	const frameSize = uint32(coreAudioFrameSize)
	format := audioStreamFormat{
		sampleRate: float64(rate), formatID: audioFormatLinearPCM,
		formatFlags:    audioFormatFloat | audioFormatPacked,
		bytesPerPacket: frameSize, framesPerPacket: 1, bytesPerFrame: frameSize,
		channelsPerFrame: coreAudioChannels, bitsPerChannel: 32,
	}
	if osStatus(dynlib.Call7(d.procs.newOutput, uintptr(unsafe.Pointer(&format)), d.procs.semSignal,
		d.returned, 0, 0, 0, uintptr(unsafe.Pointer(&d.queue)))) != 0 {
		return false
	}
	size := d.frames * coreAudioFrameSize
	for i := range d.buffers {
		if osStatus(dynlib.Call3(d.procs.allocate, d.queue, uintptr(size),
			uintptr(unsafe.Pointer(&d.buffers[i])))) != 0 {
			return false
		}
		b := d.buffers[i]
		if b == nil || b.samples == nil || uint(b.capacity) < size {
			return false
		}
	}
	return true
}

func osStatus(result uintptr) int32 { return int32(result) }

// mix fills a buffer the queue no longer owns and hands it back.
func (d *coreAudioData) mix(b *audioQueueBuffer) int32 {
	d.soloud.Mix(unsafe.Slice(b.samples, d.frames*coreAudioChannels), d.frames)
	b.byteSize = uint32(d.frames * coreAudioFrameSize)
	return osStatus(dynlib.Call4(d.procs.enqueue, d.queue, uintptr(unsafe.Pointer(b)), 0, 0))
}

func (d *coreAudioData) start() bool {
	for _, b := range d.buffers {
		if d.mix(b) != 0 {
			return false
		}
	}
	return osStatus(dynlib.Call2(d.procs.start, d.queue, 0)) == 0
}

// After synchronous disposal, drain any final buffer notifications before
// reusing the semaphore. Shutdown can interrupt the retry delay at any point.
func (d *coreAudioData) waitForRetry() bool {
	deadline := dynlib.Call2(d.procs.dispatchTime, 0, uintptr(time.Second))
	for !d.stopping.Load() {
		if dynlib.Call2(d.procs.semWait, d.returned, deadline) != 0 {
			return !d.stopping.Load()
		}
	}
	return false
}

// run refills buffers in the order the queue plays them.
func (d *coreAudioData) run() {
	// The raised priority belongs to this thread. Exiting while locked ends
	// the thread instead of returning it to the scheduler.
	runtime.LockOSThread()
	defer close(d.done)
	dynlib.Call2(d.procs.setQoS, qosClassUserInteractive, 0)
	for {
		for i := 0; ; i = (i + 1) % coreAudioBuffers {
			dynlib.Call2(d.procs.semWait, d.returned, dispatchTimeForever)
			if d.stopping.Load() {
				return
			}
			if status := d.mix(d.buffers[i]); status != 0 {
				slog.Warn("CoreAudio enqueue failed, reopening output", "status", status)
				break
			}
			d.completed.Add(1)
		}
		// Keep the mixer and its voices intact. A new queue starts at buffer 0.
		d.closeQueue()
		for {
			if !d.waitForRetry() {
				return
			}
			if d.open(d.soloud.GetBackendSamplerate()) && d.start() {
				break
			}
			d.closeQueue()
		}
	}
}

func (d *coreAudioData) closeQueue() {
	if d.queue != 0 {
		dynlib.Call2(d.procs.stop, d.queue, 1)
		dynlib.Call2(d.procs.dispose, d.queue, 1)
		d.queue = 0
		clear(d.buffers[:])
	}
}

// The semaphore stays valid across queue replacements until the mixer exits.
func (d *coreAudioData) close() {
	d.closeQueue()
	dynlib.Call1(d.procs.semRelease, d.returned)
}

func (d *coreAudioData) cleanup(s *soloud.Soloud) {
	d.stopping.Store(true)
	dynlib.Call1(d.procs.semSignal, d.returned)
	<-d.done
	d.close()
	s.SetBackendData(nil)
}

func coreAudioInit(s *soloud.Soloud, flags, rate, buffer, _ uint) soloud.Result {
	// AudioQueueAllocateBuffer takes a UInt32 byte count, even on 64-bit Macs.
	if buffer == 0 || buffer > math.MaxUint32/coreAudioFrameSize {
		return soloud.INVALID_PARAMETER
	}
	procs, err := loadCoreAudio()
	if err != nil {
		return soloud.DLL_NOT_FOUND
	}
	d := &coreAudioData{soloud: s, procs: procs, frames: buffer, done: make(chan struct{})}
	if d.returned = dynlib.Call1(procs.semCreate, 0); d.returned == 0 {
		return soloud.UNKNOWN_ERROR
	}
	if !d.open(rate) {
		d.close()
		return soloud.UNKNOWN_ERROR
	}
	s.BackendPostInit(rate, buffer, flags, coreAudioChannels)
	if !d.start() {
		d.close()
		return soloud.UNKNOWN_ERROR
	}
	s.SetBackendData(d)
	s.SetBackendCleanupFunc(d.cleanup)
	s.SetBackendString("CoreAudio")
	// goroutine
	go d.run()
	return soloud.SO_NO_ERROR
}

// Three buffers of 512 frames at 48 kHz queue 32 ms ahead of the device.
func init() {
	soloud.RegisterBackend(soloud.COREAUDIO, coreAudioInit, true, 512, 48000)
}
