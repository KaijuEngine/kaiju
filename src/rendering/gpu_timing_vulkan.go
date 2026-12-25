package rendering

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"kaijuengine.com/platform/chrono"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

const maxTimedPasses = 64

// GPUPassTiming includes any virtual geometry compute recorded in the pass.
// Each recorded point light cube face contributes one "point_shadow" entry.
// Passes can overlap on the GPU. Their durations are not additive.
type GPUPassTiming struct {
	Name     string
	Duration time.Duration
}

// GPUFrameTiming is the most recent completed sample. Duration spans the
// measured passes, excluding CPU work and presentation. Repeated names can
// occur in multi-view rendering. Dropped counts passes beyond the fixed cap.
type GPUFrameTiming struct {
	// In the visible mode, these counters belong to this exact submission.
	SurfaceGI                                                          SurfaceGIStats
	OpaqueDepthFrames, OpaqueReplacementCount, OpaqueReplacementFrames uint64
	StationaryProof                                                    string
	// Scene quads known to have no current selection. Temporal masks may
	// still need to resolve selection from earlier submissions.
	SelectionFreeScenes                                int
	Skylight                                           SkylightStats
	Sequence                                           uint64
	Duration                                           time.Duration
	CPU                                                RenderCPUTiming
	Statistics                                         GPUPipelineStatistics
	FullCascades, ShadowPagesUpdated, ShadowDispatches int
	ShadowCache                                        [MaxCascades]ShadowCacheCounters
	Supported                                          bool
	Count, Dropped                                     int
	Passes                                             [maxTimedPasses]GPUPassTiming
}

// RenderCPUTiming measures CPU wall time for the same submitted frame as
// the GPU queries. Between includes the handoff and capture since the last
// present and optional pacing wait. Record covers drawing between ReadyFrame
// and SwapFrame. Pacing and Fence are both included in host wall time.
type RenderCPUTiming struct {
	Between, Fence, Acquire, Setup, Record, Submit, Present, Pacing time.Duration
}

type gpuTimer struct {
	jungle     jungleProfile
	clock      chrono.HighResolutionTimer
	previous   time.Duration
	started    bool
	enabled    atomic.Bool
	observers  atomic.Int32
	mu         sync.Mutex
	latest     GPUFrameTiming
	pool       vk.QueryPool
	statistics *gpuStatisticsPool
	tried      bool
	period     float64
	validBits  uint32
	values     [2 * maxTimedPasses]uint64
	active     *gpuQuerySlot
	capture    []GPUFrameTiming
	stream     func(GPUFrameTiming)
	slots      [maxFramesInFlight]gpuQuerySlot
}

// Each checkpoint is taken on the render thread. The ordinary Windows
// clock can round individual acquire and submit calls down to zero.
func (t *gpuTimer) checkpoint() time.Duration {
	if t == nil {
		return 0
	}
	if !t.started {
		t.clock.Start()
		t.started = true
		return 0
	}
	now := t.clock.Elapsed()
	d := now - t.previous
	t.previous = now
	return d
}

type gpuQuerySlot struct {
	surface                                                            SurfaceGIStats
	receiver                                                           *surfaceVisible
	opaqueDepthFrames, opaqueReplacementCount, opaqueReplacementFrames uint64
	stationary                                                         string
	omitted                                                            int // one-based index of an opaque timestamp pair that was never submitted
	stationaryCmds                                                     [maxTimedPasses]vk.CommandBuffer
	selectionFreeScenes                                                int
	sky                                                                SkylightStats
	output                                                             *GPUFrameTiming
	full, pages, dispatches                                            int
	shadowCache                                                        [MaxCascades]ShadowCacheCounters
	cpu                                                                RenderCPUTiming
	statistics                                                         gpuStatisticsSlot
	names                                                              [maxTimedPasses]string
	count, dropped                                                     int
	submitted                                                          bool
}

// CaptureGPUTimings assigns the next len(dst) submitted frames to dst in
// submission order. Unlike polling GPUTiming, this retains isolated spikes
// even when two query slots retire between host updates. Start on the
// render thread with timing enabled. Read the buffer only after synchronizing
// with that thread. A zero Sequence means the slot has not published. Passing
// nil stops assigning new frames. Already submitted slots retain their output
// until their fences retire, so don't reuse that storage before then.
func (g *GPUDevice) CaptureGPUTimings(dst []GPUFrameTiming) {
	clear(dst)
	if t := g.timing.Load(); t != nil && (!t.tried || t.pool != nil || g.LogicalDevice.backend != nil && t.period > 0) {
		t.jungle.endCapture()
		t.capture = dst
	}
}

// StreamGPUTimings observes each successfully retired timestamp sample,
// including submissions still in flight at registration. Call only on the
// render thread with timing enabled. The callback runs on that thread and
// must not block. Pass nil to stop. A second consumer is rejected.
func (g *GPUDevice) StreamGPUTimings(consume func(GPUFrameTiming)) bool {
	t := g.timing.Load()
	if t == nil || consume != nil && (t.stream != nil || !t.requested()) {
		return false
	}
	t.stream = consume
	return true
}

func (t *gpuTimer) submitted() {
	if len(t.capture) > 0 {
		t.active.output = &t.capture[0]
		t.capture = t.capture[1:]
		if len(t.capture) == 0 {
			t.capture = nil
			t.jungle.endCapture()
		}
	}
	t.active.submitted = true
	t.active = nil
}

// SetGPUTimingEnabled requests timestamp collection from the next frame.
// This can be called from the update thread. Query resources stay render-owned.
func (g *GPUDevice) SetGPUTimingEnabled(enabled bool) {
	if !enabled && g.timing.Load() == nil {
		return
	}
	g.gpuTimer().enabled.Store(enabled)
}

func (g *GPUDevice) gpuTimer() *gpuTimer {
	for {
		if t := g.timing.Load(); t != nil {
			return t
		}
		g.timing.CompareAndSwap(nil, new(gpuTimer))
	}
}

// ObserveGPUTiming requests samples until the returned function is called.
// Temporary profilers must not turn off a developer's existing timestamp stream.
func (g *GPUDevice) ObserveGPUTiming() func() {
	t := g.gpuTimer()
	t.observers.Add(1)
	return sync.OnceFunc(func() { t.observers.Add(-1) })
}

func (t *gpuTimer) requested() bool {
	return t.enabled.Load() || t.observers.Load() > 0
}

// GPUTiming returns a copy without waiting for the GPU. Sequence remains
// zero until a frame slot with available timestamps is recycled.
func (g *GPUDevice) GPUTiming() GPUFrameTiming {
	t := g.timing.Load()
	if t == nil {
		return GPUFrameTiming{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.latest
}

type gpuTimingScope struct {
	cmd   vk.CommandBuffer
	pool  vk.QueryPool
	query uint32
}

func (s gpuTimingScope) end() {
	if s.pool != nil {
		vk.CmdWriteTimestamp(s.cmd, vulkan_const.PipelineStageBottomOfPipeBit, s.pool, s.query+1)
	}
}

func (g *GPUDevice) beginGPUTiming(cmd vk.CommandBuffer, name string) gpuTimingScope {
	return g.beginGPUTimingAt(cmd, name, vulkan_const.PipelineStageTopOfPipeBit)
}

func (g *GPUDevice) beginGPUTimingAt(cmd vk.CommandBuffer, name string, stage vulkan_const.PipelineStageFlagBits) gpuTimingScope {
	t := g.timing.Load()
	if t == nil || t.active == nil {
		return gpuTimingScope{}
	}
	slot := t.active
	if slot.count >= maxTimedPasses {
		slot.dropped++
		return gpuTimingScope{}
	}
	scope := gpuTimingScope{cmd, t.pool, uint32(2 * (g.Painter.currentFrame*maxTimedPasses + slot.count))}
	slot.names[slot.count] = name
	if g.stationary.enabled {
		slot.stationaryCmds[slot.count] = cmd
	}
	slot.count++
	vk.CmdResetQueryPool(cmd, t.pool, scope.query, 2)
	vk.CmdWriteTimestamp(cmd, stage, t.pool, scope.query)
	return scope
}

func (t *gpuTimer) init(g *GPUDevice) {
	t.tried = true
	t.validBits = g.PhysicalDevice.FindGraphicsFamiliy().TimestampValidBits
	t.period = float64(g.PhysicalDevice.Properties.Limits.TimestampPeriod)
	if t.validBits == 0 || t.validBits > 64 || t.period <= 0 {
		slog.Warn("GPU timestamps unavailable on the graphics queue")
		return
	}
	info := vk.QueryPoolCreateInfo{
		SType:      vulkan_const.StructureTypeQueryPoolCreateInfo,
		QueryType:  vulkan_const.QueryTypeTimestamp,
		QueryCount: 2 * maxTimedPasses * maxFramesInFlight,
	}
	var pool vk.QueryPool
	if res := vk.CreateQueryPool(vk.Device(g.LogicalDevice.Handle), &info, nil, &pool); res != vulkan_const.Success {
		slog.Warn("Failed to create timestamp pool", "result", res)
		return
	}
	g.LogicalDevice.dbg.track(unsafe.Pointer(pool))
	t.pool = pool
	if g.LogicalDevice.pipelineStatistics {
		t.statistics = newGPUStatisticsPool(g)
	}
	t.mu.Lock()
	t.latest.Supported = true
	t.latest.Statistics.Supported = t.statistics != nil
	t.latest.Statistics.PreciseOcclusion = t.statistics != nil && t.statistics.occlusion != nil
	t.mu.Unlock()
}

// The existing slot fence has already signalled. Reset individual pairs in
// their own primary command buffers to allow shadow passes to be reordered.
// A failed submission never makes stale timestamps eligible for publication.
func (g *GPUDevice) recycleGPUTiming(frame int) {
	t := g.timing.Load()
	if t == nil {
		return
	}
	t.active = nil
	if !t.requested() {
		t.slots[frame] = gpuQuerySlot{}
		return
	}
	if !t.tried {
		t.init(g)
	}
	if t.pool == nil {
		return
	}
	slot := &t.slots[frame]
	if slot.submitted && slot.count > 0 {
		count := uint32(2 * slot.count)
		first := uint32(2 * maxTimedPasses * frame)
		read := func(offset, n, dst uint32) vulkan_const.Result {
			return vk.GetQueryPoolResults(vk.Device(g.LogicalDevice.Handle), t.pool, first+offset, n, uint(n)*8, unsafe.Pointer(&t.values[dst]), 8, vk.QueryResultFlags(vulkan_const.QueryResult64Bit))
		}
		res := slot.readSubmitted(count, read)
		if res == vulkan_const.Success {
			if t.statistics != nil {
				t.statistics.read(vk.Device(g.LogicalDevice.Handle), &slot.statistics, frame)
			}
			t.readJungleIDs(frame)
			if slot.receiver != nil {
				slot.receiver.completed(frame, &slot.surface)
			}
			t.publish(slot)
		} else if res != vulkan_const.NotReady {
			slog.Warn("GPU timestamp read failed", "result", res)
		}
	}
	*slot = gpuQuerySlot{}
	t.active = slot
}

func (t *gpuTimer) publish(slot *gpuQuerySlot) {
	sample := GPUFrameTiming{Supported: true, Count: slot.count, Dropped: slot.dropped, CPU: slot.cpu}
	sample.Statistics = slot.statistics.sample
	sample.Skylight = slot.sky
	sample.SurfaceGI = slot.surface
	sample.SelectionFreeScenes = slot.selectionFreeScenes
	sample.OpaqueDepthFrames, sample.OpaqueReplacementCount = slot.opaqueDepthFrames, slot.opaqueReplacementCount
	sample.StationaryProof = slot.stationary
	sample.OpaqueReplacementFrames = slot.opaqueReplacementFrames
	sample.FullCascades, sample.ShadowPagesUpdated, sample.ShadowDispatches = slot.full, slot.pages, slot.dispatches
	sample.ShadowCache = slot.shadowCache
	// Sign-extend differences from the first timestamp before converting
	// ticks to nanoseconds. Submission order can differ from recording order.
	// A frame must span less than half the timestamp counter's wrap period.
	shift := 64 - t.validBits
	offset := func(v uint64) int64 { return int64((v-t.values[0])<<shift) >> shift }
	ns := func(ticks int64) time.Duration { return time.Duration(float64(ticks)*t.period + 0.5) }
	var first, last int64
	for i := range slot.count {
		start, end := offset(t.values[i*2]), offset(t.values[i*2+1])
		if end < start {
			return
		}
		first = min(first, start)
		last = max(last, end)
		sample.Passes[i] = GPUPassTiming{Name: slot.names[i], Duration: ns(end - start)}
	}
	sample.Duration = ns(last - first)
	t.mu.Lock()
	sample.Sequence = t.latest.Sequence + 1
	t.latest = sample
	t.mu.Unlock()
	if slot.output != nil {
		*slot.output = sample
		slot.output = nil
	}
	if t.stream != nil {
		t.stream(sample)
	}
}

func (g *GPUDevice) destroyGPUTiming() {
	t := g.timing.Swap(nil)
	if t != nil && t.pool != nil {
		if t.statistics != nil {
			if pool := t.statistics.occlusion; pool != nil {
				vk.DestroyQueryPool(vk.Device(g.LogicalDevice.Handle), pool, nil)
				g.LogicalDevice.dbg.remove(unsafe.Pointer(pool))
			}
			vk.DestroyQueryPool(vk.Device(g.LogicalDevice.Handle), t.statistics.pool, nil)
			g.LogicalDevice.dbg.remove(unsafe.Pointer(t.statistics.pool))
		}
		vk.DestroyQueryPool(vk.Device(g.LogicalDevice.Handle), t.pool, nil)
		g.LogicalDevice.dbg.remove(unsafe.Pointer(t.pool))
	}
}
