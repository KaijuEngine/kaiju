// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"unsafe"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/dxil"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
)

func (s *Shader) loadComputeProgram(db assets.Database) error {
	if err := s.data.validateInterface(); err != nil {
		return err
	}
	spv, err := s.data.readStage(db, "Compute", s.data.Compute)
	if err != nil {
		return err
	}
	code, err := loadComputeDXIL(db, spv)
	if err != nil {
		return fmt.Errorf("%s compute: %w", s.data.Name, err)
	}
	s.frameProgram = &frameProgram{compute: code}
	return nil
}

// Live camera graphs and custom compute shaders share the same fallback.
// Only the editor may compile uncooked SPIR-V on demand.
func loadComputeDXIL(db assets.Database, spv []byte) ([]byte, error) {
	code, err := ReadDXIL(db, spv)
	if err != nil && build.Editor {
		return dxil.Compile(spv, "Compute")
	}
	return code, err
}

type computeHost struct {
	mu      sync.Mutex
	current *computeRevision
}

// A submission captures this revision. Sequential dispatches on the same
// revision chain their results. A write during a pending frame allocates a
// new revision, so the previous frame cannot overwrite newer inputs.
type computeRevision struct {
	data    []byte
	pending int
	err     error
}

func (b *ComputeShaderBuffer) initFrameCompute(size uintptr) error {
	if b.Shader == nil || b.Shader.Type != ShaderTypeCompute || size == 0 || size%4 != 0 || size > 1<<29 {
		return errors.New("invalid D3D12 compute buffer")
	}
	layout := b.Shader.data.SelectLayout("Compute")
	if layout == nil || len(layout.Layouts) != 1 || layout.PushConstant != nil {
		return errors.New("D3D12 ComputeShaderBuffer requires one storage buffer without push constants")
	}
	l := layout.Layouts[0]
	if l.Kind != spirv.StorageBuffer || l.Set != 0 || l.Binding != 0 || l.Count != 1 || l.NonWritable ||
		(l.Block != nil && uint64(size) < l.Block.End) {
		return errors.New("D3D12 ComputeShaderBuffer requires a writable storage buffer at set 0 binding 0")
	}
	b.size = size
	b.host = &computeHost{current: &computeRevision{data: make([]byte, size)}}
	return nil
}

// WriteData replaces the full input before queuing work. For Vulkan, use
// host-visible coherent memory and run on the device owner thread.
func (b *ComputeShaderBuffer) WriteData(device *GPUDevice, src []byte) error {
	return b.transfer(device, src, false)
}

// Readback copies the last completed output. Call after the queued frame
// has been rendered. Direct3D reports an error if a dispatch is pending.
func (b *ComputeShaderBuffer) Readback(device *GPUDevice, dst []byte) error {
	return b.transfer(device, dst, true)
}

func (b *ComputeShaderBuffer) transfer(device *GPUDevice, data []byte, read bool) error {
	if len(data) == 0 || uintptr(len(data)) != b.size {
		return errors.New("compute data size mismatch")
	}
	if h := b.host; h != nil {
		h.mu.Lock()
		defer h.mu.Unlock()
		if read {
			if h.current.pending != 0 {
				return errors.New("compute dispatch pending")
			}
			if h.current.err != nil {
				return h.current.err
			}
			copy(data, h.current.data)
		} else {
			if h.current.pending != 0 {
				h.current = &computeRevision{data: make([]byte, len(data))}
			}
			h.current.err = nil
			copy(h.current.data, data)
		}
		return nil
	}
	const required = gpu_types.MemoryPropertyHostVisibleBit | gpu_types.MemoryPropertyHostCoherentBit
	if device.LogicalDevice.backend != nil || b.properties&required != required {
		return errors.New("compute data transfer requires host-visible coherent memory")
	}
	frame := device.Painter.currentFrame
	if read {
		frame = b.lastFrame
	}
	device.LogicalDevice.WaitForRender(device)
	mem := b.memories[frame]
	var p unsafe.Pointer
	if err := device.MapMemory(mem, 0, b.size, 0, &p); err != nil {
		return err
	}
	defer device.UnmapMemory(mem)
	raw := unsafe.Slice((*byte)(p), len(data))
	if read {
		copy(data, raw)
	} else {
		copy(raw, data)
	}
	return nil
}

type frameComputeQueue struct {
	mu   sync.Mutex
	jobs []computeJob
}

type computeJob struct {
	host     *computeHost
	revision *computeRevision
	code     []byte
	groups   [3]uint32
}

func (q *frameComputeQueue) enqueue(b *ComputeShaderBuffer, groups [3]uint32) error {
	p := b.Shader.frameProgram
	h := b.host
	if h == nil || p == nil || len(p.compute) == 0 {
		return errors.New("D3D12 compute buffer or shader not initialized")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.current.pending++
	q.jobs = append(q.jobs, computeJob{h, h.current, p.compute, groups})
	return nil
}

type frameDispatcher interface {
	Dispatch(code, data []byte, groups [3]uint32) error
}

func (g *GPUDevice) executeFrameCompute() {
	q := &g.Painter.frameCompute
	q.mu.Lock()
	jobs := q.jobs
	q.jobs = nil
	q.mu.Unlock()
	for _, job := range jobs {
		r := job.revision
		if r.err == nil {
			r.err = g.LogicalDevice.backend.Dispatch(job.code, r.data, job.groups)
			if r.err != nil {
				slog.Error("D3D12 compute dispatch", "error", r.err)
			}
		}
		job.host.mu.Lock()
		r.pending--
		job.host.mu.Unlock()
	}
}
