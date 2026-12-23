// Copyright (c) 2015-present Brent Farris. MIT License.
package offscreen

import (
	"errors"
	"fmt"
	"slices"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	c "kaijuengine.com/rendering/vulkan_const"
)

// ResidentInfo describes the allocations selected for this session. Flags are
// Vulkan VkMemoryPropertyFlags. Byte counts include allocation alignment.
// Fallback indicates coherent mapping and CPU staging instead. In that case
// flags are unknown and byte counts cover only payloads, excluding padding.
type ResidentInfo struct {
	DeviceFlags, StagingFlags uint32
	DeviceBytes, StagingBytes uint64
	Fallback                  bool
}

// RunResidentSequence initializes a device-local storage buffer from words.
// The callback edits only the staging prefix and submits the number of words to upload
// (0 through readbackStart). Device state elsewhere survives across frames.
// Each submit waits for all passes and copies only [readbackStart:] back to
// staging. On success that tail is copied to words. A nil replay runs once.
// Use the mapped slice and submit serially and only during the callback.
func RunResidentSequence(passes []Pass, words []uint32, replay func([]uint32, func(int) error) error, readbackStart int) error {
	return RunResidentSequenceInfo(passes, words, replay, readbackStart, nil)
}

var errResidentMemory = errors.New("resident compute buffer unavailable")

// RunResidentSequenceInfo also fills info before replay for measurements.
func RunResidentSequenceInfo(passes []Pass, words []uint32, replay func([]uint32, func(int) error) error, readbackStart int, info *ResidentInfo) error {
	if len(words) == 0 || len(passes) == 0 || readbackStart < 0 || readbackStart > len(words) {
		return errors.New("invalid resident compute input or readback range")
	}
	if replay == nil {
		replay = func(_ []uint32, submit func(int) error) error { return submit(0) }
	}
	if info == nil {
		info = &ResidentInfo{}
	}
	*info = ResidentInfo{}
	started := false
	run := func(stage []uint32, submit func(int) error) error {
		started = true
		defer func() { submit = nil }()
		var failed error
		err := replay(stage, func(count int) error {
			if submit == nil || count < 0 || count > readbackStart {
				return errors.New("invalid resident submission")
			}
			// A failed GPU submission can leave the storage or command
			// state indeterminate. Do not reuse either until a new session.
			if failed == nil {
				failed = submit(count)
			}
			return failed
		})
		if err != nil {
			return err
		}
		return failed
	}
	size := vk.DeviceSize(len(words)) * 4
	err := withDevice(passes, uint64(size), 1, &started, func(dev vk.Device, pd vk.PhysicalDevice, family uint32, _ vk.DeviceSize) error {
		var props vk.PhysicalDeviceMemoryProperties
		vk.GetPhysicalDeviceMemoryProperties(pd, &props)
		var gpu, host transferBuffer
		defer gpu.release(dev)
		defer host.release(dev)
		if err := gpu.allocate(dev, &props, size, false); err != nil {
			return fmt.Errorf("%w: %w", errResidentMemory, err)
		}
		if err := host.allocate(dev, &props, size, true); err != nil {
			return fmt.Errorf("%w: %w", errResidentMemory, err)
		}
		var ptr unsafe.Pointer
		if err := vk.Error(vk.MapMemory(dev, host.memory, 0, size, 0, &ptr)); err != nil {
			return fmt.Errorf("%w: %w", errResidentMemory, err)
		}
		defer vk.UnmapMemory(dev, host.memory)
		mapped := unsafe.Slice((*uint32)(ptr), len(words))
		copy(mapped, words)
		*info = ResidentInfo{DeviceFlags: gpu.flags, StagingFlags: host.flags, DeviceBytes: gpu.bytes, StagingBytes: host.bytes}
		session := residentSession{storage: gpu.handle, staging: host.handle, mapped: mapped, output: readbackStart, replay: run}
		desc := []vk.DescriptorBufferInfo{{Buffer: gpu.handle, Range: size}}
		if err := runPipeline(dev, family, passes, desc, nil, nil, &session); err != nil {
			return err
		}
		copy(words[readbackStart:], mapped[readbackStart:])
		return nil
	})
	if !started && errors.Is(err, errResidentMemory) {
		// No application code has run. The direct mapping can emulate the
		// staging contract on a device without suitable local storage.
		*info = ResidentInfo{Fallback: true, DeviceBytes: uint64(size), StagingBytes: uint64(size)}
		return mappedFallback(passes, words, readbackStart, run)
	}
	return err
}

func mappedFallback(passes []Pass, words []uint32, output int, run func([]uint32, func(int) error) error) error {
	// Keep the user's input prefix untouched when RunMappedSequence copies
	// the entire binding back to the supplied words at shutdown.
	stage := slices.Clone(words)
	err := RunMappedSequence(passes, stage, func(mapped []uint32, submit func() error) error {
		return run(stage, func(count int) error {
			copy(mapped[:count], stage[:count])
			if err := submit(); err != nil {
				return err
			}
			copy(stage[output:], mapped[output:])
			return nil
		})
	})
	if err == nil {
		copy(words[output:], stage[output:])
	}
	return err
}

type transferBuffer struct {
	handle vk.Buffer
	memory vk.DeviceMemory
	flags  uint32
	bytes  uint64
}

func (b *transferBuffer) release(dev vk.Device) {
	if b.handle != vk.NullBuffer {
		vk.DestroyBuffer(dev, b.handle, nil)
	}
	if b.memory != vk.NullDeviceMemory {
		vk.FreeMemory(dev, b.memory, nil)
	}
}

func (b *transferBuffer) allocate(dev vk.Device, props *vk.PhysicalDeviceMemoryProperties, size vk.DeviceSize, staging bool) error {
	usage := vk.BufferUsageFlags(c.BufferUsageTransferSrcBit | c.BufferUsageTransferDstBit)
	required := vk.MemoryPropertyFlags(c.MemoryPropertyDeviceLocalBit)
	// Prefer a non-BAR type for compute and cached memory for CPU readback.
	if staging {
		required = vk.MemoryPropertyFlags(c.MemoryPropertyHostVisibleBit | c.MemoryPropertyHostCoherentBit)
	} else {
		usage |= vk.BufferUsageFlags(c.BufferUsageStorageBufferBit)
	}
	bi := vk.BufferCreateInfo{SType: c.StructureTypeBufferCreateInfo, Size: size, Usage: usage}
	var handle vk.Buffer
	if err := vk.Error(vk.CreateBuffer(dev, &bi, nil, &handle)); err != nil {
		return err
	}
	b.handle = handle
	var req vk.MemoryRequirements
	vk.GetBufferMemoryRequirements(dev, b.handle, &req)
	for _, preferred := range []bool{true, false} {
		for i := uint32(0); i < props.MemoryTypeCount; i++ {
			flags := props.MemoryTypes[i].PropertyFlags
			if req.MemoryTypeBits&(1<<i) == 0 || flags&required != required {
				continue
			}
			preferredType := flags&vk.MemoryPropertyFlags(c.MemoryPropertyHostVisibleBit) == 0
			if staging {
				preferredType = flags&vk.MemoryPropertyFlags(c.MemoryPropertyHostCachedBit) != 0
			}
			if preferredType != preferred {
				continue
			}
			alloc := vk.MemoryAllocateInfo{SType: c.StructureTypeMemoryAllocateInfo, AllocationSize: req.Size, MemoryTypeIndex: i}
			var mem vk.DeviceMemory
			if vk.AllocateMemory(dev, &alloc, nil, &mem) != c.Success {
				continue
			}
			b.memory, b.flags, b.bytes = mem, uint32(flags), uint64(req.Size)
			return vk.Error(vk.BindBufferMemory(dev, b.handle, mem, 0))
		}
	}
	return errors.New("no compatible transfer memory")
}

type residentSession struct {
	storage, staging vk.Buffer
	mapped           []uint32
	output           int
	replay           func([]uint32, func(int) error) error
}

// A frame reuses the compute and readback commands. Two cached upload
// commands cover alternating geometry and header updates. The cache remains
// bounded even if every submission has a different prefix length.
func (s *residentSession) run(dev vk.Device, queue vk.Queue, pool vk.CommandPool, compute vk.CommandBuffer) error {
	var commands [3]vk.CommandBuffer
	ba := vk.CommandBufferAllocateInfo{SType: c.StructureTypeCommandBufferAllocateInfo, CommandPool: pool, CommandBufferCount: uint32(len(commands))}
	if err := vk.Error(vk.AllocateCommandBuffers(dev, &ba, &commands[0])); err != nil {
		return err
	}
	var batch [3]vk.CommandBuffer
	submit := func(n uint32) error {
		si := vk.SubmitInfo{SType: c.StructureTypeSubmitInfo, CommandBufferCount: n, PCommandBuffers: &batch[0]}
		if err := vk.Error(vk.QueueSubmit(queue, 1, &si, vk.NullFence)); err != nil {
			return err
		}
		return vk.Error(vk.QueueWaitIdle(queue))
	}
	// Initialize the whole binding before giving staging to the caller.
	batch[0] = commands[0]
	if err := s.recordUpload(commands[0], len(s.mapped)); err != nil {
		return err
	}
	if err := submit(1); err != nil {
		return err
	}
	if s.output < len(s.mapped) {
		if err := s.recordDownload(commands[2]); err != nil {
			return err
		}
	}
	sizes := [2]int{len(s.mapped), 0}
	next := 1
	return s.replay(s.mapped, func(count int) error {
		n := uint32(0)
		if count != 0 {
			i := slices.Index(sizes[:], count)
			if i < 0 {
				i = next
				next = 1 - next
				if sizes[i] != 0 {
					if err := vk.Error(vk.ResetCommandBuffer(commands[i], 0)); err != nil {
						return err
					}
				}
				if err := s.recordUpload(commands[i], count); err != nil {
					return err
				}
				sizes[i] = count
			}
			batch[n] = commands[i]
			n++
		}
		batch[n] = compute
		n++
		if s.output < len(s.mapped) {
			batch[n] = commands[2]
			n++
		}
		return submit(n)
	})
}

func (s *residentSession) recordUpload(cmd vk.CommandBuffer, count int) error {
	if err := vk.Error(vk.BeginCommandBuffer(cmd, &vk.CommandBufferBeginInfo{SType: c.StructureTypeCommandBufferBeginInfo})); err != nil {
		return err
	}
	vk.CmdCopyBuffer(cmd, s.staging, s.storage, 1, &vk.BufferCopy{Size: vk.DeviceSize(count) * 4})
	barrier := vk.MemoryBarrier{SType: c.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(c.AccessTransferWriteBit), DstAccessMask: vk.AccessFlags(c.AccessShaderReadBit | c.AccessShaderWriteBit | c.AccessTransferReadBit | c.AccessTransferWriteBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(c.PipelineStageTransferBit), vk.PipelineStageFlags(c.PipelineStageComputeShaderBit|c.PipelineStageTransferBit), 0, 1, &barrier, 0, nil, 0, nil)
	return vk.Error(vk.EndCommandBuffer(cmd))
}

func (s *residentSession) recordDownload(cmd vk.CommandBuffer) error {
	if err := vk.Error(vk.BeginCommandBuffer(cmd, &vk.CommandBufferBeginInfo{SType: c.StructureTypeCommandBufferBeginInfo})); err != nil {
		return err
	}
	transfer := vk.PipelineStageFlags(c.PipelineStageTransferBit)
	barrier := vk.MemoryBarrier{SType: c.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(c.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(c.AccessTransferReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(c.PipelineStageComputeShaderBit), transfer, 0, 1, &barrier, 0, nil, 0, nil)
	offset := vk.DeviceSize(s.output) * 4
	vk.CmdCopyBuffer(cmd, s.storage, s.staging, 1, &vk.BufferCopy{SrcOffset: offset, DstOffset: offset, Size: vk.DeviceSize(len(s.mapped)-s.output) * 4})
	barrier.SrcAccessMask = vk.AccessFlags(c.AccessTransferWriteBit)
	barrier.DstAccessMask = vk.AccessFlags(c.AccessHostReadBit)
	vk.CmdPipelineBarrier(cmd, transfer, vk.PipelineStageFlags(c.PipelineStageHostBit), 0, 1, &barrier, 0, nil, 0, nil)
	return vk.Error(vk.EndCommandBuffer(cmd))
}
