//go:build gipeak

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

// GI_INTERVAL_PEAK is independent of the original temporal16 replay.
// A generation is identified by its first prepare index, including when
// the next generation is already allocated before the old one retires.
// Device memory is charged until Vulkan frees it. IDs never expose handles.
type intervalPeak struct {
	owner            peakViewID
	generation, held uint64
	selector         int
	sink             func([]byte)
}

// Field includes its offsets and words. For device execution the host
// words and mapped device block overlap during packing, then only the
// guard remains. These backing capacities exclude allocation padding.
type peakBuild struct {
	Loaded                                                bool
	Terms, Reserved, Directory, Pages, Field, Guard, Taps uint64
}

func (p *peakLedger) current(key peakViewID) (uint64, uint64) {
	for _, v := range p.views {
		if v.key == key && v.cpu != 0 {
			return v.generation, v.retained
		}
	}
	return 0, 0
}

func (p *peakLedger) beginInterval(key peakViewID, selector SurfaceChartCheck, rebuild bool) {
	var trial int
	switch selector {
	case SurfaceChartIntervals:
		trial = 21
	case SurfaceChartTile:
		trial = 22
	case SurfaceChartDeviceIntervals:
		trial = 23
	case SurfaceChartTilePages:
		trial = 24
	case SurfaceChartFlux:
		trial = 25
	case SurfaceChartBands:
		trial = 27
	case SurfaceChartTileDemand:
		trial = 26
	}
	if p.trace == nil {
		if trial == 0 {
			return
		}
		// Require a fresh process for this trial, never silently adopt a
		// different model's CPU estimate or outstanding device memory.
		p.Invalid = p.Invalid || p.Allocations != 0 || p.CPU != 0 || p.pendingOverflow
		p.trace = &intervalPeak{selector: trial}
		p.Seq = 0
		for i, b := range p.pending {
			if b.memory != 0 {
				p.add(b)
				p.pending[i] = peakBlock{}
			}
		}
	}
	r := p.trace
	if selector != SurfaceChartOff && trial != r.selector {
		p.Invalid = true
	}
	r.owner = key
	r.generation, r.held = p.current(key)
	if rebuild {
		r.generation, r.held = p.Prepare, 0
	}
}

func (p *peakLedger) owned(b peakBlock) {
	if r := p.trace; r != nil {
		p.Invalid = p.Invalid || p.active != 1 || r.generation == 0
		b.owner, b.generation = r.owner, r.generation
	}
	p.add(b)
}

// Shared allocations can precede the first surface prepare. Keep just
// live ones until the interval path opts in. They have no view owner.
func (p *peakLedger) shared(b peakBlock) {
	if p.trace != nil {
		p.add(b)
		return
	}
	for i, x := range p.pending {
		if x.memory == 0 {
			p.pending[i] = b
			return
		}
	}
	p.pendingOverflow = true
}

func surfacePeakShared(g *GPUDevice, memory gpu_types.DeviceMemory, size uint64, kind string) {
	p := &giPeak
	p.Lock()
	defer p.Unlock()
	p.shared(peakBlock{device: uintptr(g.LogicalDevice.Handle), memory: uintptr(memory.Handle), bytes: size, kind: kind})
}

func surfacePeakOwned(g *GPUDevice, memory gpu_types.DeviceMemory, size uint64, kind string) {
	p := &giPeak
	p.Lock()
	defer p.Unlock()
	if p.trace != nil {
		p.owned(peakBlock{device: uintptr(g.LogicalDevice.Handle), memory: uintptr(memory.Handle), bytes: size, kind: kind})
	}
}

func surfacePeakMesh(g *GPUDevice, b *geometryBlock) {
	var req vk.MemoryRequirements
	vk.GetBufferMemoryRequirements(vk.Device(g.LogicalDevice.Handle), vk.Buffer(b.buffer.Handle), &req)
	surfacePeakOwned(g, b.memory, uint64(req.Size), "mesh")
}

func surfacePeakBuild(loaded bool, offsets, words []uint32, pages [][]uint32, field, guard, taps int) {
	b := peakBuild{Loaded: loaded, Terms: uint64(offsets[len(offsets)-1]), Reserved: uint64(cap(words)) * 4,
		Directory: uint64(cap(offsets))*4 + uint64(cap(pages))*uint64(unsafe.Sizeof([]uint32{})), Pages: uint64(len(pages)),
		Field: uint64(field), Guard: uint64(guard), Taps: uint64(taps)}
	for _, page := range pages {
		b.Reserved += uint64(cap(page)) * 4
	}
	p := &giPeak
	p.Lock()
	defer p.Unlock()
	p.operator(b)
}

func (p *peakLedger) operator(b peakBuild) {
	r := p.trace
	if r == nil || p.active != 1 || r.generation != p.Prepare || r.held != 0 {
		p.Invalid = true
		return
	}
	r.held = b.Guard + b.Field + b.Taps
	p.writeDetail("operator", r.generation, peakBlock{}, nil, &b)
}

func (p *peakLedger) detail(event string, generation uint64, b peakBlock, s *peakSample) {
	p.writeDetail(event, generation, b, s, nil)
}

// Core is a simultaneous subset: known live Vulkan allocations plus the
// retained operator, including its predecessor until handoff. Estimate
// separately includes gross process allocations across the entire prepare.
// Neither measures driver-private bytes, stack peaks or allocator slack.
func (p *peakLedger) writeDetail(event string, generation uint64, b peakBlock, s *peakSample, build *peakBuild) {
	r := p.trace
	core := p.GPU
	for _, v := range p.views {
		core += v.retained
	}
	if p.active == 1 && r.generation == p.Prepare {
		core += r.held
		if build != nil && build.Field == 0 {
			core += build.Directory + build.Reserved
		}
	}
	p.Seq++
	data, err := json.Marshal(struct {
		Event                          string
		Selector                       int
		Generation, Core, Block, Bytes uint64
		Kind                           string
		peakTotals
		Sample *peakSample `json:",omitempty"`
		Build  *peakBuild  `json:",omitempty"`
	}{event, r.selector, generation, core, b.id, b.bytes, b.kind, p.peakTotals, s, build})
	if err != nil {
		panic(err)
	}
	if r.sink != nil {
		r.sink(data)
		return
	}
	if runtime.GOOS == "android" {
		logging.ExtPlatformLogInfo("GI_INTERVAL_PEAK " + string(data))
	} else {
		fmt.Fprintln(os.Stderr, "GI_INTERVAL_PEAK", string(data))
	}
}
