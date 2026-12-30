/******************************************************************************/
/* gpu_handle.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package gpu_types

import "unsafe"

// GpuHandle holds a non-dispatchable Vulkan handle. Drivers and layers
// may return arbitrary 64-bit tokens that the GC must never trace.
type GpuHandle struct{ Handle uint64 }

func (g *GpuHandle) Reset()                     { g.Handle = 0 }
func (g *GpuHandle) IsValid() bool              { return g.Handle != 0 }
func (g *GpuHandle) HandleAddr() unsafe.Pointer { return unsafe.Pointer(&g.Handle) }

// DispatchHandle holds a native dispatch pointer, e.g. for a device or queue.
type DispatchHandle struct{ Handle unsafe.Pointer }

func (g *DispatchHandle) Reset()                     { g.Handle = nil }
func (g *DispatchHandle) IsValid() bool              { return g.Handle != nil }
func (g *DispatchHandle) HandleAddr() unsafe.Pointer { return unsafe.Pointer(&g.Handle) }

type Fence struct{ GpuHandle }
type Queue struct{ DispatchHandle }
type Semaphore struct{ GpuHandle }
type DescriptorPool struct{ GpuHandle }
type DescriptorSet struct{ GpuHandle }
type DeviceMemory struct{ GpuHandle }
type Buffer struct{ GpuHandle }
type FrameBuffer struct{ GpuHandle }
type Pipeline struct{ GpuHandle }
type PipelineLayout struct{ GpuHandle }
type DescriptorSetLayout struct{ GpuHandle }
type ShaderModule struct{ GpuHandle }
