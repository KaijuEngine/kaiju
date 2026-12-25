//go:build gipeak

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sync"
	"unsafe"
	"weak"

	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

const surfacePeakEnabled = true

// A diagnostic run can have multiple views and several generations waiting
// on fences. Keep the ledger itself bounded and never pin a view or buffer.
// Invalid is sticky. Any overflow or unsupported overlap voids the trial.
type peakViewID = weak.Pointer[globalUniformBufferSet]
type peakView struct {
	key                  peakViewID
	cpu                  uint64
	generation, retained uint64
}
type peakBlock struct {
	owner          peakViewID
	device, memory uintptr
	bytes          uint64
	retired        bool
	generation, id uint64
	kind           string
}
type peakLedger struct {
	sync.Mutex
	views           [16]peakView
	blocks          [256]peakBlock
	active          int
	intervalGPU     uint64
	pending         [32]peakBlock
	pendingOverflow bool
	trace           *intervalPeak
	peakTotals
}

type peakTotals struct {
	Seq, Prepare               uint64
	CPU, GPU, Retiring         uint64
	PeakGPU, PeakEstimate      uint64
	Allocations, Frees, Reuses uint64
	Invalid                    bool
}

type peakSample struct {
	Mode                                                  SurfaceGIMode
	Rebuild, Restored, Ready                              bool
	Sites, Donors, Updates                                uint64
	StartCPU, Incoming, GrossAlloc, IntervalGPU, Estimate uint64
	HeapBefore, HeapAfter, StackBefore, StackAfter        uint64
	Collections                                           uint32
}

var giPeak peakLedger

// All peaks are in bytes. Write while holding the ledger lock so sequence
// numbers also detect missing records on a filtered logcat stream.
func (p *peakLedger) record(event string, sample *peakSample) []byte {
	p.Seq++
	data, err := json.Marshal(struct {
		Event string
		peakTotals
		Sample *peakSample `json:",omitempty"`
	}{event, p.peakTotals, sample})
	if err != nil {
		panic(err)
	}
	return data
}

func (p *peakLedger) emit(event string, sample *peakSample) {
	if p.trace != nil {
		p.detail(event, p.trace.generation, peakBlock{}, sample)
		return
	}
	data := p.record(event, sample)
	if runtime.GOOS == "android" {
		logging.ExtPlatformLogInfo("GI_PEAK " + string(data))
	} else {
		fmt.Fprintln(os.Stderr, "GI_PEAK", string(data))
	}
}

func (p *peakLedger) setCPU(key peakViewID, bytes uint64) {
	slot := -1
	for i, v := range p.views {
		if v.key == key {
			p.CPU -= v.cpu
			p.views[i] = peakView{}
			slot = i
			break
		}
		if v.cpu == 0 {
			slot = i
		}
	}
	if bytes == 0 {
		return
	}
	if slot < 0 {
		p.Invalid = true
		return
	}
	p.views[slot] = peakView{key: key, cpu: bytes}
	if r := p.trace; r != nil {
		p.views[slot].generation, p.views[slot].retained = r.generation, r.held
	}
	p.CPU += bytes
}

func (p *peakLedger) add(b peakBlock) {
	slot := -1
	for i := range p.blocks {
		old := &p.blocks[i]
		if old.memory == 0 {
			slot = i
		} else if old.device == b.device && old.memory == b.memory {
			p.Invalid = true
			return
		}
	}
	if slot < 0 || b.bytes == 0 || b.memory == 0 || b.device == 0 {
		p.Invalid = true
		return
	}
	p.Allocations++
	b.id = p.Allocations
	p.blocks[slot] = b
	p.GPU += b.bytes
	p.intervalGPU = max(p.intervalGPU, p.GPU)
	p.PeakGPU = max(p.PeakGPU, p.GPU)
	if p.trace != nil {
		p.detail("alloc", b.generation, b, nil)
	}
}

func (p *peakLedger) release(key peakViewID, deferred bool, keep uintptr) {
	generation, _ := p.current(key)
	p.setCPU(key, 0)
	if deferred || p.trace != nil {
		for i := range p.blocks {
			b := &p.blocks[i]
			if b.owner == key && b.generation == generation && !b.retired && b.memory != 0 {
				if b.memory == keep {
					p.Reuses++
					keep = 0
					continue
				}
				p.Retiring += b.bytes
				b.retired = true
			}
		}
	}
	if keep != 0 {
		p.Invalid = true
	}
	if p.trace != nil {
		p.detail("release", generation, peakBlock{}, nil)
	}
}

func (p *peakLedger) free(device, memory uintptr) bool {
	if memory == 0 {
		return false
	}
	for i := range p.blocks {
		b := &p.blocks[i]
		if b.memory == memory && b.device == device {
			p.GPU -= b.bytes
			if b.retired {
				p.Retiring -= b.bytes
			}
			p.Frees++
			if p.trace != nil {
				p.detail("free", b.generation, *b, nil)
			}
			*b = peakBlock{}
			return true
		}
	}
	return false // unrelated Vulkan allocation
}

func surfacePeakRelease(state *globalUniformBufferSet, deferred bool, retained *geometryBlock) {
	p := &giPeak
	p.Lock()
	defer p.Unlock()
	var keep uintptr
	if retained != nil {
		keep = uintptr(retained.memory.Handle)
	}
	p.release(weak.Make(state), deferred, keep)
	if p.trace == nil {
		p.emit("release", nil)
	}
}

func surfacePeakFree(g *GPUDevice, memory gpu_types.DeviceMemory) {
	surfacePeakFreeMemory(&g.LogicalDevice, memory)
}

func surfacePeakFreeMemory(g *GPULogicalDevice, memory gpu_types.DeviceMemory) {
	p := &giPeak
	p.Lock()
	defer p.Unlock()
	device, handle := uintptr(g.Handle), uintptr(memory.Handle)
	if p.trace == nil {
		for i, b := range p.pending {
			if b.device == device && b.memory == handle {
				p.pending[i] = peakBlock{}
				return
			}
		}
	}
	if p.free(device, handle) && p.trace == nil {
		p.emit("free", nil)
	}
}

// These immutable inputs already exist before prepare. Count each mesh's
// GI-only UVs and each referenced ray tile once within a snapshot. Exclude
// resources in the prior scene from the incoming charge. Corner lengths
// are already in SurfaceGIStats.CPUBytes after a successful build.
func peakCapture(scene, prior *surfaceSnapshotGI, includeCorners bool) (uint64, bool) {
	return peakInputs(scene, prior, includeCorners, false)
}

func peakInputs(scene, prior *surfaceSnapshotGI, incoming, chart bool) (uint64, bool) {
	if scene == nil {
		return 0, true
	}
	if len(scene.objects) > 4096 || prior != nil && len(prior.objects) > 4096 {
		return 0, false
	}
	meshes := make(map[*skySurface]bool)
	tiles := make(map[*rayImage]bool)
	if prior != nil {
		for _, o := range prior.objects {
			meshes[o.mesh] = true
			tiles[o.material.base], tiles[o.material.orm], tiles[o.material.emission] = true, true, true
		}
	}
	n := unsafe.Sizeof(*scene) + uintptr(cap(scene.objects))*unsafe.Sizeof(surfacePlacement{})
	for _, o := range scene.objects {
		// prepareChartData charges complete vertex, UV and corner capacity.
		// Only bill those again for an incoming, previously unknown mesh.
		if m := o.mesh; m != nil && !meshes[m] && (!chart || incoming) {
			meshes[m] = true
			if chart {
				n += uintptr(cap(m.chartVertices)) * unsafe.Sizeof(gpuVertex{})
			}
			n += uintptr(cap(m.rayUV)) * unsafe.Sizeof(m.rayUV[0])
			count := cap(m.corners)
			if !incoming {
				count -= len(m.corners)
			}
			n += uintptr(count) * unsafe.Sizeof(surfaceCorner{})
		}
		for _, img := range [...]*rayImage{o.material.base, o.material.orm, o.material.emission} {
			if img != nil && !tiles[img] {
				tiles[img] = true
				n += unsafe.Sizeof(*img) + uintptr(cap(img.pixels))*4
			}
		}
	}
	return uint64(n), true
}

// Gross allocation includes allocations freed within the interval and other
// goroutines. Never add the resulting field a second time to this estimate.
func (p *peakLedger) finish(s *peakSample) bool {
	s.IntervalGPU = p.intervalGPU
	s.Estimate = max(p.CPU, s.StartCPU+s.Incoming+s.GrossAlloc) + s.IntervalGPU
	increased := s.Estimate > p.PeakEstimate
	p.PeakEstimate = max(p.PeakEstimate, s.Estimate)
	return increased
}

func (g *GPUDevice) measureSurfacePeak(state *globalUniformBufferSet, view RenderViewFrame, lights LightsForRender) {
	p := &giPeak
	key := weak.Make(state)
	s := peakSample{Mode: view.Options.surfaceGI.Mode}
	old := state.surface
	s.Rebuild = s.Mode != SurfaceGIOff && (old == nil || old.scene != view.surface || old.settings != view.Options.surfaceGI)
	valid := true
	if s.Rebuild && (old == nil || old.scene != view.surface) {
		var prior *surfaceSnapshotGI
		if old != nil {
			prior = old.scene
		}
		s.Incoming, valid = peakInputs(view.surface, prior, true, view.Options.surfaceGI.ChartCheck.usesPieces())
	}

	p.Lock()
	p.active++
	p.Invalid = p.Invalid || !valid || p.active != 1
	p.Prepare++
	p.beginInterval(key, view.Options.surfaceGI.ChartCheck, s.Rebuild)
	p.intervalGPU = p.GPU
	s.StartCPU = p.CPU
	initialAllocs := p.Allocations
	p.Unlock()

	// ReadMemStats stops the world. Never use this executable for timing.
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	g.prepareSurfaceBlocks(state, view, lights, func(g *GPUDevice, size int, usage gpu_types.BufferUsageFlags) *geometryBlock {
		b := surfaceAllocator(view.Options.surfaceGI)(g, size, usage)
		p.Lock()
		defer p.Unlock()
		if b == nil {
			p.Invalid = true // a failed bind or map could have allocated briefly
			return nil
		}
		var req vk.MemoryRequirements
		vk.GetBufferMemoryRequirements(vk.Device(g.LogicalDevice.Handle), vk.Buffer(b.buffer.Handle), &req)
		if uint64(req.Size) < uint64(size) {
			p.Invalid = true
		}
		kind := "address"
		if usage&gpu_types.BufferUsageTransferSrcBit != 0 {
			kind = "staging"
			if usage&gpu_types.BufferUsageStorageBufferBit != 0 {
				kind = "transfer"
			}
		}
		p.owned(peakBlock{owner: key, device: uintptr(g.LogicalDevice.Handle), memory: uintptr(b.memory.Handle), bytes: uint64(req.Size), kind: kind})
		return b
	})
	runtime.ReadMemStats(&after)
	s.GrossAlloc = after.TotalAlloc - before.TotalAlloc
	s.HeapBefore, s.HeapAfter = before.HeapAlloc, after.HeapAlloc
	s.StackBefore, s.StackAfter = before.StackInuse, after.StackInuse
	s.Collections = after.NumGC - before.NumGC

	p.Lock()
	defer p.Unlock()
	p.active--
	if cur := state.surface; cur != nil {
		s.Ready, s.Restored = cur.ready, cur.stats.Restored
		s.Sites, s.Donors, s.Updates = uint64(cur.stats.Sites), uint64(cur.stats.Donors), cur.stats.Updates
		extra, ok := peakInputs(cur.scene, nil, false, cur.settings.ChartCheck.usesPieces())
		p.Invalid = p.Invalid || !ok
		p.setCPU(key, uint64(cur.stats.CPUBytes)+uint64(unsafe.Sizeof(*cur))+extra)
	}
	p.Invalid = p.Invalid || s.Mode != SurfaceGIOff && !s.Ready
	increased := p.finish(&s)
	if increased || s.Rebuild || !s.Ready || p.Allocations != initialAllocs || p.Prepare%60 == 0 || p.trace != nil {
		p.emit("prepare", &s)
	}
}
