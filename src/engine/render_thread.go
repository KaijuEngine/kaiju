/******************************************************************************/
/* render_thread.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

// A frame can still be queued when the host requests the next preparation.
// Give both messages room without parking the producer on a channel send.
// The prepared reply remains the ownership barrier before the next capture.
const renderThreadRequestCapacity = 2

type RenderThread struct {
	host        *Host
	requests    chan renderThreadRequest
	requestWait renderWait
	initDone    chan error
	done        chan error
	stopOnce    sync.Once
	stopped     chan struct{}
	threadID    atomic.Uint64
	externalMu  sync.Mutex
	stopping    bool
	drainMu     sync.Mutex
	drained     chan error
	drainWait   renderWait
	// The automatic frame producer acquires this slot only after the
	// previous submission and pending resource processing have completed.
	prepared     chan framePreparation
	preparedWait renderWait
	spare        *renderFrameStorage
	timing       *FramePreparationTiming
	clock        chrono.HighResolutionTimer
}

type framePreparation struct {
	slot *renderFrameStorage
	err  error
}

// FramePreparationTiming measures the main-thread barrier and capture.
// Wait overlaps the previous render and must not be added to render time.
type FramePreparationTiming struct {
	Wait, Capture time.Duration
}

// TrackFramePreparation writes each automatic frame's timings into dst.
// Register and read on the main thread only. Pass nil to stop sampling.
func (host *Host) TrackFramePreparation(dst *FramePreparationTiming) {
	if r := host.renderThread; r != nil {
		r.timing = dst
	}
}

type renderThreadRequest struct {
	frame   *RenderFrame
	slot    *renderFrameStorage
	prepare bool
	call    func(*rendering.GPUDevice) error
	done    chan error
	stop    bool
}

func NewRenderThread(host *Host) *RenderThread {
	return &RenderThread{
		host:     host,
		requests: make(chan renderThreadRequest, renderThreadRequestCapacity),
		initDone: make(chan error, 1),
		done:     make(chan error, 1),
		stopped:  make(chan struct{}),
		prepared: make(chan framePreparation, 1),
		drained:  make(chan error, 1),
	}
}

// RenderThreadNextFrame captures and queues one frame from the main loop.
// The preparation barrier also protects the per-view draw data, which must
// not be recaptured while the prior submission still reads it.
func (host *Host) RenderThreadNextFrame() error {
	r := host.renderThread
	if r == nil {
		host.Render()
		return host.frameError()
	}
	if r.timing != nil {
		r.clock.Start()
	}
	if err := r.enqueue(renderThreadRequest{prepare: true}); err != nil {
		return err
	}
	prepared, ok := renderReceive(&r.preparedWait, r.prepared)
	if !ok {
		return errors.New("render thread stopped during frame preparation")
	}
	if prepared.err != nil {
		return prepared.err
	}
	slot := prepared.slot
	if r.timing != nil {
		r.timing.Wait = r.clock.Elapsed()
	}
	host.prepareRenderFrame(slot)
	if r.timing != nil {
		r.timing.Capture = r.clock.Elapsed() - r.timing.Wait
	}
	return r.enqueue(renderThreadRequest{slot: slot})
}

func (host *Host) StartRenderThread() error {
	if host.renderThread != nil {
		return nil
	}
	thread := NewRenderThread(host)
	host.renderThread = thread
	if err := thread.Start(); err != nil {
		host.renderThread = nil
		return err
	}
	return nil
}

func (host *Host) RenderThreadActive() bool {
	return host.renderThread != nil
}

// WaitForRenderThread waits on the host thread for all previously queued
// work, including presentation and callbacks. GPU execution may still be in
// flight. Never call it from a render-thread callback.
func (host *Host) WaitForRenderThread() error {
	r := host.renderThread
	if r == nil {
		return nil
	}
	if r.IsRenderThread() {
		return errors.New("render thread cannot wait for its own queue")
	}
	// A request with only a completion channel is a FIFO barrier. Reuse the
	// reply channel so measuring a frame interval doesn't itself allocate.
	r.drainMu.Lock()
	defer r.drainMu.Unlock()
	if err := r.enqueueExternal(renderThreadRequest{done: r.drained}); err != nil {
		return err
	}
	err, _ := renderReceive(&r.drainWait, r.drained)
	return err
}

func (host *Host) RenderThreadProcessPending() error {
	if host.renderThread == nil {
		host.ProcessPendingRenderResources()
		return nil
	}
	return host.renderThread.ProcessPending()
}

func (host *Host) SubmitRenderFrame(frame RenderFrame) error {
	if host.renderThread == nil {
		host.renderCapturedFrame(frame)
		return host.frameError()
	}
	return host.renderThread.Submit(frame)
}

func (host *Host) SubmitRenderFrameAndWait(frame RenderFrame) error {
	if host.renderThread == nil {
		host.renderCapturedFrame(frame)
		return host.frameError()
	}
	return host.renderThread.SubmitAndWait(frame)
}

func (r *RenderThread) Start() error {
	r.requestWait.initialize()
	r.preparedWait.initialize()
	r.drainWait.initialize()
	go r.loop()
	return <-r.initDone
}

func (r *RenderThread) ProcessPending() error {
	return r.runSync(func(*rendering.GPUDevice) error {
		r.host.ProcessPendingRenderResources()
		return nil
	})
}

func (r *RenderThread) Submit(frame RenderFrame) error {
	return r.enqueueExternal(renderThreadRequest{frame: &frame})
}

func (r *RenderThread) SubmitAndWait(frame RenderFrame) error {
	done := make(chan error, 1)
	if err := r.enqueueExternal(renderThreadRequest{frame: &frame, done: done}); err != nil {
		return err
	}
	return <-done
}

func (r *RenderThread) Run(call func(*rendering.GPUDevice)) {
	if call == nil {
		return
	}
	if r.IsRenderThread() {
		call(r.host.Window.GpuInstance.PrimaryDevice())
		return
	}
	_ = r.runSync(func(device *rendering.GPUDevice) error {
		call(device)
		return nil
	})
}

func (r *RenderThread) IsRenderThread() bool {
	id := currentOSThreadID()
	return id != 0 && id == r.threadID.Load()
}

func (r *RenderThread) Stop() error {
	if r == nil {
		return nil
	}
	var err error
	r.stopOnce.Do(func() {
		done := make(chan error, 1)
		err = r.enqueueExternal(renderThreadRequest{stop: true, done: done})
		if err == nil {
			err = <-done
		}
		<-r.stopped
	})
	return err
}

func (r *RenderThread) runSync(call func(*rendering.GPUDevice) error) error {
	done := make(chan error, 1)
	if err := r.enqueueExternal(renderThreadRequest{call: call, done: done}); err != nil {
		return err
	}
	return <-done
}

// External submitters can race teardown. Queue their requests before the
// stop message or reject them, since nothing will answer after that message.
// The host owns automatic capture and stops producing frames before Stop.
func (r *RenderThread) enqueueExternal(request renderThreadRequest) error {
	if r == nil {
		return errors.New("render thread is nil")
	}
	r.externalMu.Lock()
	defer r.externalMu.Unlock()
	if r.stopping {
		return errors.New("render thread is stopping")
	}
	r.stopping = request.stop
	return r.enqueue(request)
}

func (r *RenderThread) enqueue(request renderThreadRequest) error {
	if r == nil {
		return errors.New("render thread is nil")
	}
	select {
	case <-r.stopped:
		return errors.New("render thread is stopped")
	default:
	}
	if cap(r.requests) > 0 && len(r.requests) == cap(r.requests) {
		region := tracing.NewRegion("RenderThread.QueueBackpressure")
		r.requests <- request
		region.End()
	} else {
		r.requests <- request
	}
	r.requestWait.notify()
	return nil
}

func (r *RenderThread) loop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(r.stopped)
	defer r.preparedWait.notify()
	defer close(r.prepared)
	r.threadID.Store(currentOSThreadID())
	if err := r.host.InitializeRenderer(); err != nil {
		r.initDone <- err
		r.done <- err
		return
	}
	r.initDone <- nil
	for {
		wait := tracing.NewRegion("RenderThread.WaitForFrame")
		request, _ := renderReceive(&r.requestWait, r.requests)
		wait.End()
		err := r.processRequest(request)
		if request.stop {
			r.done <- err
			return
		}
	}
}

func (r *RenderThread) processRequest(request renderThreadRequest) error {
	err := r.handleRequest(request)
	// A failed preparation still owes the automatic producer a reply.
	// Keep servicing requests until Stop tears down the renderer.
	if request.prepare {
		reply := framePreparation{err: err}
		if err == nil {
			reply.slot, r.spare = r.spare, nil
		}
		r.prepared <- reply
		r.preparedWait.notify()
	}
	if request.done != nil {
		request.done <- err
		if request.done == r.drained {
			r.drainWait.notify()
		}
	}
	return err
}

func (host *Host) frameError() error {
	if host.hasValidRenderer() {
		return host.Window.GpuInstance.PrimaryDevice().FrameError()
	}
	return nil
}

func (r *RenderThread) handleRequest(request renderThreadRequest) error {
	if request.stop {
		r.host.TeardownRenderer()
		return nil
	}
	if err := r.host.frameError(); err != nil {
		return err
	}
	if request.call != nil {
		device := r.host.Window.GpuInstance.PrimaryDevice()
		return request.call(device)
	}
	if request.prepare {
		r.host.ProcessPendingRenderResources()
		if r.spare == nil {
			r.spare = &renderFrameStorage{}
		}
		return r.host.frameError()
	}
	if request.slot != nil {
		request.frame = &request.slot.frame
	}
	if request.frame != nil {
		r.host.runBeforeRenderCallbacks()
		r.host.ProcessPendingRenderResources()
		if !r.host.renderCapturedFrame(*request.frame) && request.slot != nil {
			r.spare = request.slot
		}
		return r.host.frameError()
	}
	return nil
}
