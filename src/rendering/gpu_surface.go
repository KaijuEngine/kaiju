/******************************************************************************/
/* gpu_surface.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
)

type GPUSurface struct {
	handle   unsafe.Pointer
	revision uint64
}

func (g *GPUSurface) Create(instance *GPUInstance, window RenderingContainer) error {
	defer tracing.NewRegion("GPUSurface.Create").End()
	slog.Info("creating gpu surface")
	return g.createImpl(instance, window)
}

func (g *GPUSurface) Destroy(inst *GPUApplicationInstance) {
	defer tracing.NewRegion("GPUSurface.Destroy").End()
	if g.handle != nil {
		g.destroyImpl(inst)
		g.handle = nil
	}
}

// RefreshWindowSurface reconciles a NativeActivity's replacement window
// before acquiring an image. Android can reuse both the pointer and the
// extent after a picker, so neither identifies a live presentation surface.
func (inst *GPUApplicationInstance) RefreshWindowSurface(window RenderingContainer) bool {
	native, ok := window.(interface{ NativeSurfaceRevision() uint64 })
	if !ok {
		return true
	}
	surface := &inst.Surface
	revision := native.NativeSurfaceRevision()
	if surface.revision != revision {
		device := inst.PrimaryDevice()
		ld := &device.LogicalDevice
		ld.WaitIdle()
		// A swapchain may only be handed to its own surface as oldSwapchain.
		// Retain the render pass and clear color for the normal resize path.
		old := ld.SwapChain.CopyAndReset()
		device.presentation.invalidate()
		if old.IsValid() {
			old.Destroy(device)
		}
		if surface.handle != nil {
			surface.Destroy(inst)
		}
		surface.revision = revision
	}
	if window.PlatformInstance() == nil {
		return false
	}
	if surface.handle == nil {
		if err := surface.Create(&inst.GPUInstance, window); err != nil {
			slog.Error("could not restore window surface", "error", err)
			return false
		}
		// ReadyFrame rebuilds the invalidated swapchain and its dependents.
	}
	return true
}
