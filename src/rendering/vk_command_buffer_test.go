// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/build"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestCommandRecorderAllocation(t *testing.T) {
	for _, test := range []struct {
		name string
		fail int
		null bool
	}{
		{"success", 0, false},
		{"pool", 1, false}, {"buffer", 2, false}, {"fence", 3, false},
		{"null_pool", 1, true}, {"null_buffer", 2, true}, {"null_fence", 3, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var g GPUDevice
			g.PhysicalDevice.QueueFamilies = []GPUQueueFamily{{Index: 2, IsGraphics: true}}
			pool := vk.CommandPool(unsafe.Pointer(new(int)))
			buffer := vk.CommandBuffer(unsafe.Pointer(new(int)))
			fence := vk.Fence(unsafe.Pointer(new(int)))
			steps, freed := 0, 0
			// Failed API calls may leave a nonzero output. Never publish
			// or destroy one of those unowned handles.
			step := func() vc.Result {
				steps++
				if steps == test.fail && !test.null {
					return vc.ErrorOutOfHostMemory
				}
				return vc.Success
			}
			a := commandRecorderAllocator{
				createPool: func(_ vk.Device, info *vk.CommandPoolCreateInfo, _ *vk.AllocationCallbacks, out *vk.CommandPool) vc.Result {
					if info.QueueFamilyIndex != 2 {
						t.Fatal("wrong queue family")
					}
					if !test.null || test.fail != 1 {
						*out = pool
					}
					return step()
				},
				allocate: func(_ vk.Device, info *vk.CommandBufferAllocateInfo, out *vk.CommandBuffer) vc.Result {
					if info.CommandPool != pool || info.CommandBufferCount != 1 || info.Level != vc.CommandBufferLevelPrimary {
						t.Fatal("wrong buffer allocation", info)
					}
					if !test.null || test.fail != 2 {
						*out = buffer
					}
					return step()
				},
				createFence: func(_ vk.Device, info *vk.FenceCreateInfo, _ *vk.AllocationCallbacks, out *vk.Fence) vc.Result {
					if info.Flags != 0 {
						t.Fatal("expected an unsignaled fence")
					}
					if !test.null || test.fail != 3 {
						*out = fence
					}
					return step()
				},
				destroyPool: func(_ vk.Device, got vk.CommandPool, _ *vk.AllocationCallbacks) {
					if got != pool {
						t.Fatal("destroyed unowned pool")
					}
					freed++
				},
			}
			cmd, err := a.create(&g, vc.CommandBufferLevelPrimary)
			if test.fail == 0 {
				if err != nil || cmd.pool != pool || cmd.buffer != buffer || cmd.fence != fence || steps != 3 || freed != 0 {
					t.Fatal("incomplete allocation", cmd, err, steps, freed)
				}
			} else {
				if err == nil || cmd != (CommandRecorder{}) || steps != test.fail || (test.fail > 1 && freed != 1) || (test.fail == 1 && freed != 0) {
					t.Fatal("invalid rollback", cmd, err, steps, freed)
				}
			}
			for _, h := range []unsafe.Pointer{unsafe.Pointer(pool), unsafe.Pointer(buffer), unsafe.Pointer(fence)} {
				if _, tracked := g.LogicalDevice.dbg.asMap().Load(h); tracked != (test.fail == 0 && build.Debug) {
					t.Fatal("incorrect leak tracker publication")
				}
			}
		})
	}
}
