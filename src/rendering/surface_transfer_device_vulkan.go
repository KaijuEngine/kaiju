//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"runtime"
	"unsafe"

	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Link only in a Windows surfacegi measurement build.
var freshOption string

func init() {
	surfaceQueryRequest = runtime.GOOS == "windows" && (freshOption == "1" || freshOption == "2" || freshOption == "3")
}

type freshGeometry struct {
	freshAccel
	built bool
}

func (s *surfaceGPU) prepareFresh(g *GPUDevice, allocate surfaceBlockAllocator, faces []incident.Triangle, materials []firsthit.MaterialFace, queries []firsthit.Query, taps []uint32, width, height int) error {
	pack, code := firsthit.PackFresh, firsthit.FreshShader
	if freshOption == "2" {
		limits := g.PhysicalDevice.Properties.Limits.MaxComputeWorkGroupCount
		if limits[0] < 1024 || int(limits[1]) < (len(taps)+1023)/1024 {
			return errors.New("firsthit: unsupported strata dispatch size")
		}
		pack, code = firsthit.PackStrata, firsthit.StrataShader
	}
	a := new(freshGeometry)
	address, size, err := a.prepare(g, faces)
	if err != nil {
		a.release(g)
		return err
	}
	err = s.prepareComputeTransfer(g, allocate, code, "fresh.comp.spv", func(alloc func(int) []uint32) error {
		return pack(address, faces, materials, queries, taps, width, height, alloc)
	})
	if err != nil {
		a.release(g)
		return err
	}
	s.transfer.device.fresh = a
	s.stats.GPUBytes += size
	s.stats.CPUBytes += int(unsafe.Sizeof(*a) + unsafe.Sizeof(*a.frame))
	s.stats.UploadedBytes += 36*len(faces) + int(rayInstanceSize)
	return nil
}

// All frames reference the same block. The host only initializes it once.
// Per-dispatch light and phase words are copied into the command buffer.
type deviceTransfer struct {
	fresh       *freshGeometry
	publisher   chartPublisher
	groupPerRow bool
	push        [16]uint32
}

func (t *surfaceTransfer) destroy(g *GPUDevice, deferred bool) {
	if t.device == nil {
		return
	}
	d := t.device
	release := func() {
		d.publisher.release(g)
		if d.fresh != nil {
			d.fresh.release(g)
		}
	}
	if deferred {
		g.afterGraphicsReaders(release)
	} else {
		release()
	}
}

func deviceTransferSupported(compute bool, limits GPUPhysicalDeviceLimits, size, tasks int) bool {
	return deviceDispatchSupported(compute, limits, size, tasks, pieceTexelLimit)
}

func deviceDispatchSupported(compute bool, limits GPUPhysicalDeviceLimits, size, tasks, limit int) bool {
	return compute && size > 0 && uint64(size) <= uint64(limits.MaxStorageBufferRange) &&
		limits.MaxPushConstantsSize >= 64 && limits.MaxComputeWorkGroupSize[0] >= 64 &&
		limits.MaxComputeWorkGroupInvocations >= 64 && tasks > 0 && tasks <= limit &&
		uint32((tasks+63)/64) <= limits.MaxComputeWorkGroupCount[0]
}

func (s *surfaceGPU) prepareDeviceTransfer(g *GPUDevice, allocate surfaceBlockAllocator, faces []incident.Triangle) error {
	if runtime.GOOS != "windows" {
		return errors.New("device transfer is only available for Windows evaluation")
	}
	t := s.transfer
	return s.prepareComputeTransfer(g, allocate, firsthit.DeviceTransferShader, "transfer_device.comp.spv", func(alloc func(int) []uint32) error {
		return firsthit.PackDeviceTransfer(t.field, faces, t.taps, t.width, t.height, alloc)
	})
}

func (s *surfaceGPU) prepareComputeTransfer(g *GPUDevice, allocate surfaceBlockAllocator, code []byte, name string, pack func(func(int) []uint32) error) error {
	t := s.transfer
	// Pack directly into the upload allocation. A second host serialization
	// can overlap the full CPU operator and its device copy at startup.
	pd := &g.PhysicalDevice
	perRow := name == "balance.comp.spv" || name == "cubature.comp.spv" || name == "pool.comp.spv" || name == "flexible.comp.spv"
	tasks := max(s.stats.Sites, s.stats.Donors)
	if perRow {
		tasks = max(s.stats.Sites*64, s.stats.Donors)
	}
	err := pack(func(words int) []uint32 {
		size := words * 4
		limit := pieceTexelLimit
		if name == "fresh.comp.spv" {
			limit *= firsthit.FreshDirections
			tasks = s.stats.Sites * firsthit.FreshDirections
		}
		if perRow {
			limit = 40000 * 64
			if name == "flexible.comp.spv" {
				limit = firsthit.FlexibleRows * 64
			}
		} else if name == "runtime_hit.comp.spv" {
			limit = 40000 * firsthit.RuntimeHitLanes
		}
		if !deviceDispatchSupported(pd.FindGraphicsFamiliy().IsCompute, pd.Properties.Limits, size, tasks, limit) {
			return nil
		}
		block := allocate(g, size, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferSrcBit)
		if block == nil {
			return nil
		}
		// All exit paths now use normal surface slot retirement.
		s.slots[0].block = block
		if len(block.mapped) < size || block.capacity < size || uint64(block.capacity) > uint64(pd.Properties.Limits.MaxStorageBufferRange) {
			return nil
		}
		s.stats.GPUBytes += block.capacity
		s.stats.UploadedBytes += size
		return unsafe.Slice((*uint32)(unsafe.Pointer(&block.mapped[0])), words)
	})
	if err != nil {
		return err
	}
	t.device = &deviceTransfer{groupPerRow: perRow}
	s.stats.CPUBytes += int(unsafe.Sizeof(*t.device))
	t.field, t.taps = nil, nil
	p := &t.device.publisher
	p.shader = newBuiltinComputeShader(name)
	if err := g.createComputeModule(p.shader, code); err != nil {
		return err
	}
	return p.describe(g, s.slots[0].block)
}

func (s *surfaceGPU) updateDeviceTransfer(src SurfaceSources, stats *SurfaceGIStats) error {
	t := s.transfer
	encode := firsthit.DeviceTransferPush
	if s.settings.ChartCheck.usesPieces() {
		encode = firsthit.DevicePieceTransferPush
	}
	push, err := encode(src.values[:src.count], t.width, t.height)
	if err != nil {
		return err
	}
	if (runtimeHitOption == "6" || flexibleRuntimeHits()) && t.device.groupPerRow {
		push[3] = 1 // Stable angular sequence keyed by the world point.
	}
	if t.submitted == nil || push != t.device.push {
		t.device.push = push
		t.submitted = new(bool)
		s.revision++
		s.stats.Updates++
	}
	stats.Updates = s.stats.Updates
	if !*t.submitted {
		stats.UploadedBytes += int(unsafe.Sizeof(push))
		if s.stats.Donors > 0 && (t.device.fresh == nil || freshOption == "2" && !t.device.fresh.built) {
			stats.UploadedBytes += int(unsafe.Sizeof(push))
		}
	}
	return nil
}

func (d *deviceTransfer) record(cmd vk.CommandBuffer, donors, rows int) {
	const (
		compute  = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
		transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
		read     = vk.AccessFlags(vc.AccessShaderReadBit)
		write    = vk.AccessFlags(vc.AccessShaderWriteBit)
		copyRead = vk.AccessFlags(vc.AccessTransferReadBit)
	)
	barrier := func(src, dst vk.PipelineStageFlags, before, after vk.AccessFlags) {
		b := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: before, DstAccessMask: after}
		vk.CmdPipelineBarrier(cmd, src, dst, 0, 1, &b, 0, nil, 0, nil)
	}
	layout := d.publisher.bind(cmd)
	push := d.push
	dispatch := func(phase uint32, n int) {
		push[0] = phase
		vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, uint32(unsafe.Sizeof(push)), unsafe.Pointer(&push[0]))
		vk.CmdDispatch(cmd, uint32((n+63)/64), 1, 1)
	}
	// Wait for both the previous gather's reads of lit donors and the image
	// copy's reads of its packed output before reusing either range.
	barrier(compute|transfer, compute, read|write|copyRead, read|write)
	if d.fresh != nil {
		phase := uint32(1)
		if freshOption == "2" {
			if !d.fresh.built {
				push[0] = 0
				vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vc.ShaderStageComputeBit), 0, uint32(unsafe.Sizeof(push)), unsafe.Pointer(&push[0]))
				vk.CmdDispatch(cmd, 1024, uint32((rows+1023)/1024), 1)
				barrier(compute, compute, write, read)
			}
			phase = ^uint32(0)
		}
		dispatch(phase, rows*firsthit.FreshDirections)
		barrier(compute, transfer, write, copyRead)
		return
	}
	if donors > 0 {
		dispatch(0, donors)
		barrier(compute, compute, write, read)
	}
	if d.groupPerRow {
		rows *= 64
	}
	dispatch(1, rows)
	barrier(compute, transfer, write, copyRead)
}
